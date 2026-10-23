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

func setupRouter(pool *pgxpool.Pool, authHandler *auth.Handler, authMiddleware *auth.Middleware, workerHandler *worker.Handler, rootDir string) http.Handler {
	mux := http.NewServeMux()

	// Auth API routes
	if authHandler != nil && authMiddleware != nil {
		mux.Handle("POST /api/auth/register", authMiddleware.RateLimit(http.HandlerFunc(authHandler.Register)))
		mux.Handle("POST /api/auth/login", authMiddleware.RateLimit(http.HandlerFunc(authHandler.Login)))
		mux.HandleFunc("POST /api/auth/logout", authHandler.Logout)
		mux.Handle("GET /api/auth/me", authMiddleware.RequireAuth(http.HandlerFunc(authHandler.Me)))
	}

	// Worker profile API routes
	if workerHandler != nil {
		if authMiddleware != nil {
			mux.Handle("GET /api/workers", authMiddleware.OptionalAuth(http.HandlerFunc(workerHandler.List)))
			mux.Handle("POST /api/workers", authMiddleware.RequireRole(auth.RoleWorker, http.HandlerFunc(workerHandler.Create)))
			mux.Handle("GET /api/workers/{id}", authMiddleware.OptionalAuth(http.HandlerFunc(workerHandler.GetByID)))
		} else {
			mux.HandleFunc("GET /api/workers", workerHandler.List)
			mux.HandleFunc("POST /api/workers", workerHandler.Create)
			mux.HandleFunc("GET /api/workers/{id}", workerHandler.GetByID)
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

	// Assets: serve only /assets/ directory via StripPrefix + FileServer rooted at ./assets,
	// wrapped so requests for directories return 404 (no directory listings).
	assetsDir := filepath.Join(rootDir, "assets")
	fileServer := http.FileServer(noDirFS{fs: http.Dir(assetsDir)})
	mux.Handle("/assets/", http.StripPrefix("/assets/", fileServer))
	mux.HandleFunc("GET /assets", notFoundHandler(rootDir))

	// Explicit HTML routes
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(rootDir, "index.html"))
	})
	mux.HandleFunc("GET /workers", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(rootDir, "workers", "index.html"))
	})
	mux.HandleFunc("GET /workers/{id}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(rootDir, "workers", "profile.html"))
	})
	mux.HandleFunc("GET /become-a-worker", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(rootDir, "become-a-worker", "index.html"))
	})
	mux.HandleFunc("GET /register", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(rootDir, "register", "index.html"))
	})
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(rootDir, "login", "index.html"))
	})
	mux.HandleFunc("GET /about", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(rootDir, "about", "index.html"))
	})

	// Unknown paths return styled 404 (or plain 404 if 404.html is missing)
	mux.HandleFunc("/", notFoundHandler(rootDir))

	if authMiddleware != nil {
		return authMiddleware.CORS(mux)
	}
	return mux
}

func main() {
	_ = godotenv.Load()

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

	router := setupRouter(pool, authHandler, authMiddleware, workerHandler, webRoot())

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
	return "."
}

func port() string {
	if p := os.Getenv("PORT"); p != "" {
		return p
	}
	return "8080"
}
