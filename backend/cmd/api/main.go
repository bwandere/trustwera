package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"trustwera/internal/auth"
	"trustwera/internal/db"
	"trustwera/internal/kyc"
	"trustwera/internal/worker"
)

type noDirFS struct {
	fs http.FileSystem
}

func (nfs noDirFS) Open(name string) (http.File, error) {
	f, err := nfs.fs.Open(name)
	if err != nil {
		return nil, err
	}
	stat, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if stat.IsDir() {
		_ = f.Close()
		return nil, os.ErrNotExist
	}
	return f, nil
}

func notFoundHandler(rootDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		custom404 := filepath.Join(rootDir, "404.html")
		if content, err := os.ReadFile(custom404); err == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write(content)
			return
		}
		http.NotFound(w, r)
	}
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "geolocation=(self)")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' https://cdn.jsdelivr.net; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src https://fonts.gstatic.com; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func redirectWithQuery(target string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := *r.URL
		u.Path = target
		http.Redirect(w, r, u.String(), http.StatusMovedPermanently)
	}
}

func setupRouter(pool *pgxpool.Pool, authService *auth.Service, authHandler *auth.Handler, authMiddleware *auth.Middleware, workerHandler *worker.Handler, kycHandler *kyc.Handler, isDev bool, rootDir string) http.Handler {
	mux := http.NewServeMux()

	// Auth and registration API routes
	if authHandler != nil && authMiddleware != nil {
		mux.Handle("POST /api/register", authMiddleware.RateLimit(http.HandlerFunc(authHandler.RegisterClient)))
		mux.Handle("POST /api/register/worker", authMiddleware.RateLimit(http.HandlerFunc(authHandler.RegisterWorker)))
		mux.Handle("POST /api/auth/register", authMiddleware.RateLimit(http.HandlerFunc(authHandler.RegisterClient)))
		mux.HandleFunc("POST /api/auth/login", authHandler.Login)
		mux.HandleFunc("POST /api/auth/logout", authHandler.Logout)
		mux.Handle("GET /api/auth/me", authMiddleware.RequireAuth(http.HandlerFunc(authHandler.Me)))
	}

	// Worker profile and skills API routes
	if workerHandler != nil {
		mux.HandleFunc("GET /api/skills", workerHandler.Skills)
		mux.HandleFunc("GET /api/workers", workerHandler.List)
		mux.HandleFunc("GET /api/workers/{id}", workerHandler.GetByID)

		if authMiddleware != nil {
			mux.Handle("GET /api/workers/{id}/contact", authMiddleware.RequireAuth(http.HandlerFunc(workerHandler.Contact)))
			mux.Handle("PUT /api/workers/{id}", authMiddleware.RequireAuth(http.HandlerFunc(workerHandler.Update)))
		} else {
			mux.HandleFunc("GET /api/workers/{id}/contact", workerHandler.Contact)
			mux.HandleFunc("PUT /api/workers/{id}", workerHandler.Update)
		}
	}

	// KYC verification API routes
	if kycHandler != nil {
		mux.HandleFunc("POST /api/kyc/webhook", kycHandler.Webhook)

		if authMiddleware != nil {
			mux.Handle("POST /api/kyc/start", authMiddleware.RequireRole(auth.RoleWorker, http.HandlerFunc(kycHandler.Start)))
			mux.Handle("GET /api/kyc/status", authMiddleware.RequireAuth(http.HandlerFunc(kycHandler.Status)))
		} else {
			mux.HandleFunc("POST /api/kyc/start", kycHandler.Start)
			mux.HandleFunc("GET /api/kyc/status", kycHandler.Status)
		}

		if isDev {
			mux.HandleFunc("GET /dev/kyc-mock", kycHandler.ServeDevMock)
			mux.HandleFunc("POST /dev/kyc-mock/submit", kycHandler.SubmitDevMock)
		}
	}

	// Health check endpoint
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if pool == nil || pool.Ping(r.Context()) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "db unreachable"})
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	// Assets: serve only /assets/ directory via StripPrefix + FileServer rooted at ./assets
	assetsDir := filepath.Join(rootDir, "assets")
	fileServer := http.FileServer(noDirFS{fs: http.Dir(assetsDir)})
	mux.Handle("/assets/", http.StripPrefix("/assets/", fileServer))
	mux.HandleFunc("GET /assets", notFoundHandler(rootDir))

	// Protected internal and configuration paths
	protectPath := func(prefix string) {
		mux.HandleFunc(prefix, notFoundHandler(rootDir))
	}
	protectPath("GET /.env")
	protectPath("GET /.git")
	protectPath("GET /.git/")
	protectPath("GET /internal/")
	protectPath("GET /db/")
	protectPath("GET /cmd/")

	// Root route: serves home/index.html when session is valid, otherwise index.html (welcome)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		var hasValidSession bool
		if cookie, err := r.Cookie(auth.CookieSessionName); err == nil && cookie.Value != "" && authService != nil {
			if _, err := authService.ValidateToken(cookie.Value); err == nil {
				hasValidSession = true
			}
		}

		if hasValidSession {
			homePath := filepath.Join(rootDir, "home", "index.html")
			if _, err := os.Stat(homePath); err == nil {
				http.ServeFile(w, r, homePath)
				return
			}
		}
		http.ServeFile(w, r, filepath.Join(rootDir, "index.html"))
	})

	// Folder-style routes (trailing slash) and 301 redirects (without trailing slash)
	routes := []struct {
		folder string
		file   string
	}{
		{"workers", filepath.Join("workers", "index.html")},
		{"become-a-worker", filepath.Join("become-a-worker", "index.html")},
		{"register", filepath.Join("register", "index.html")},
		{"login", filepath.Join("login", "index.html")},
		{"about", filepath.Join("about", "index.html")},
		{"account", filepath.Join("account", "index.html")},
		{"home", filepath.Join("home", "index.html")},
	}

	for _, route := range routes {
		folderPath := "/" + route.folder
		targetSlash := folderPath + "/"
		filePath := filepath.Join(rootDir, route.file)

		mux.HandleFunc("GET "+folderPath+"/{$}", func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, filePath)
		})
		mux.HandleFunc("GET "+folderPath, redirectWithQuery(targetSlash))
	}

	// Worker profile details page
	mux.HandleFunc("GET /workers/{id}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(rootDir, "workers", "profile.html"))
	})

	// Unknown paths return styled 404
	mux.HandleFunc("/", notFoundHandler(rootDir))

	var handler http.Handler = mux
	if authMiddleware != nil {
		handler = authMiddleware.CORS(handler)
	}
	return securityHeadersMiddleware(handler)
}

func main() {
	_ = godotenv.Load()
	_ = godotenv.Load("../.env")

	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if len(jwtSecret) < 32 || strings.Contains(jwtSecret, "replace-with") || strings.Contains(jwtSecret, "CHANGE_ME") {
		log.Fatalf("JWT_SECRET environment variable is missing, under 32 characters, or contains an insecure placeholder")
	}

	allowedOrigin := os.Getenv("ALLOWED_ORIGIN")

	ctx := context.Background()
	pool, err := db.Connect(ctx)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer db.Close(pool)

	authRepo := auth.NewRepository(pool)
	authService, err := auth.NewService(authRepo, jwtSecret)
	if err != nil {
		log.Fatalf("failed to initialize auth service: %v", err)
	}
	authHandler := auth.NewHandler(authService)
	authMiddleware := auth.NewMiddleware(authService, allowedOrigin)

	workerRepo := worker.NewRepository(pool)
	workerService := worker.NewService(workerRepo)
	workerHandler := worker.NewHandler(workerService)

	appEnv := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if appEnv == "" {
		appEnv = "dev"
	}

	kycProviderName := strings.ToLower(strings.TrimSpace(os.Getenv("KYC_PROVIDER")))
	if kycProviderName == "" {
		kycProviderName = "off"
	}

	if appEnv == "prod" && kycProviderName == "mock" {
		log.Fatalf("FATAL: KYC_PROVIDER=mock is not allowed when APP_ENV=prod")
	}

	var kycProv kyc.Provider
	var webhookSecret string
	if kycProviderName == "mock" {
		webhookSecret = strings.TrimSpace(os.Getenv("KYC_WEBHOOK_SECRET"))
		if len(webhookSecret) < 32 || strings.Contains(webhookSecret, "replace-with") || strings.Contains(webhookSecret, "CHANGE_ME") {
			log.Fatalf("KYC_WEBHOOK_SECRET is required, must be at least 32 characters, and cannot contain placeholder text")
		}
		kycProv = kyc.NewMockProvider(webhookSecret)
	} else if kycProviderName == "off" {
		kycProv = nil
	} else {
		kycProv = kyc.NewRealProviderStub()
	}

	kycRepo := kyc.NewRepository(pool)
	kycService := kyc.NewService(kycRepo, kycProv, kycProviderName)
	kycHandler := kyc.NewHandler(kycService, webhookSecret)

	isDev := appEnv == "dev"
	router := setupRouter(pool, authService, authHandler, authMiddleware, workerHandler, kycHandler, isDev, webRoot())

	addr := ":" + port()
	log.Printf("TrustWera server serving on http://localhost%s", addr)

	if err := http.ListenAndServe(addr, router); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}

func webRoot() string {
	if root := os.Getenv("WEB_ROOT"); root != "" {
		return root
	}
	candidates := []string{"./frontend", "../frontend", "."}
	for _, c := range candidates {
		if info, err := os.Stat(filepath.Join(c, "index.html")); err == nil && !info.IsDir() {
			return c
		}
	}
	return "."
}

func port() string {
	if p := os.Getenv("PORT"); p != "" {
		return p
	}
	return "8082"
}
