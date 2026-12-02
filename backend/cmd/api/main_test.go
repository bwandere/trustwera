package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"trustwera/internal/auth"
)

type dummyAuthRepo struct{}

func (d *dummyAuthRepo) Create(ctx context.Context, u *auth.User) (int64, error) {
	return 1, nil
}
func (d *dummyAuthRepo) CreateWorker(ctx context.Context, u *auth.User, bio *string, locationArea string, yearsExperience *int16, skillIDs []int64) (int64, int64, error) {
	return 1, 1, nil
}
func (d *dummyAuthRepo) GetByEmail(ctx context.Context, email string) (*auth.User, error) {
	return nil, auth.ErrNotFound
}
func (d *dummyAuthRepo) GetByID(ctx context.Context, id int64) (*auth.User, error) {
	return &auth.User{ID: id, FullName: "Test User", Role: auth.RoleClient}, nil
}
func (d *dummyAuthRepo) GetWorkerProfileByUserID(ctx context.Context, userID int64) (*int64, bool, error) {
	return nil, false, nil
}

func TestSecurityAndStaticRouting(t *testing.T) {
	tempRoot := t.TempDir()

	dummyFiles := []string{
		".env",
		filepath.Join(".git", "config"),
		filepath.Join("internal", "worker", "model.go"),
		filepath.Join("db", "migrations", "0001_init_schema.sql"),
		filepath.Join("assets", "css", "style.css"),
		"index.html",
		filepath.Join("home", "index.html"),
		filepath.Join("workers", "index.html"),
		filepath.Join("workers", "profile.html"),
		filepath.Join("become-a-worker", "index.html"),
		filepath.Join("register", "index.html"),
		filepath.Join("login", "index.html"),
		filepath.Join("about", "index.html"),
		filepath.Join("account", "index.html"),
	}

	for _, relPath := range dummyFiles {
		fullPath := filepath.Join(tempRoot, relPath)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			t.Fatalf("failed to create directory for %s: %v", relPath, err)
		}
		if err := os.WriteFile(fullPath, []byte("content of "+relPath), 0644); err != nil {
			t.Fatalf("failed to write dummy file %s: %v", relPath, err)
		}
	}

	authSvc, _ := auth.NewService(&dummyAuthRepo{}, "this-is-a-valid-jwt-secret-with-at-least-32-chars!")
	router := setupRouter(nil, authSvc, nil, nil, nil, nil, true, tempRoot)

	tests := []struct {
		name           string
		path           string
		expectedStatus int
	}{
		{
			name:           "block access to .env",
			path:           "/.env",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "block access to .git/config",
			path:           "/.git/config",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "block access to internal/worker/model.go",
			path:           "/internal/worker/model.go",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "block access to db/migrations/0001_init_schema.sql",
			path:           "/db/migrations/0001_init_schema.sql",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "block directory listing for /assets/",
			path:           "/assets/",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "serve static css file",
			path:           "/assets/css/style.css",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "serve index.html on root path without session",
			path:           "/",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "serve workers/index.html on /workers/",
			path:           "/workers/",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "redirect /workers to /workers/",
			path:           "/workers",
			expectedStatus: http.StatusMovedPermanently,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tc.expectedStatus {
				t.Errorf("GET %s returned status %d, expected %d", tc.path, rec.Code, tc.expectedStatus)
			}

			// Verify security headers
			headers := rec.Header()
			if headers.Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("expected X-Content-Type-Options nosniff")
			}
			if headers.Get("X-Frame-Options") != "DENY" {
				t.Errorf("expected X-Frame-Options DENY")
			}
			if headers.Get("Referrer-Policy") != "strict-origin-when-cross-origin" {
				t.Errorf("expected Referrer-Policy strict-origin-when-cross-origin")
			}
			if headers.Get("Permissions-Policy") != "geolocation=(self)" {
				t.Errorf("expected Permissions-Policy geolocation=(self)")
			}
			if !strings.Contains(headers.Get("Content-Security-Policy"), "default-src 'self'") {
				t.Errorf("missing CSP header")
			}
		})
	}

	t.Run("301 redirect preserves query string", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/workers?trade=plumber&location=Kisumu", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusMovedPermanently {
			t.Fatalf("expected 301, got %d", rec.Code)
		}
		location := rec.Header().Get("Location")
		if location != "/workers/?trade=plumber&location=Kisumu" {
			t.Errorf("expected Location /workers/?trade=plumber&location=Kisumu, got %s", location)
		}
	})

	t.Run("root serves welcome without session, home with session", func(t *testing.T) {
		// 1. Unauthenticated -> welcome
		req1 := httptest.NewRequest(http.MethodGet, "/", nil)
		rec1 := httptest.NewRecorder()
		router.ServeHTTP(rec1, req1)
		if !strings.Contains(rec1.Body.String(), "content of index.html") {
			t.Errorf("expected welcome page content, got %s", rec1.Body.String())
		}

		// 2. Authenticated -> home
		token, _ := authSvc.GenerateToken(&auth.User{ID: 1, Role: auth.RoleClient})
		req2 := httptest.NewRequest(http.MethodGet, "/", nil)
		req2.AddCookie(&http.Cookie{
			Name:  auth.CookieSessionName,
			Value: token,
		})
		rec2 := httptest.NewRecorder()
		router.ServeHTTP(rec2, req2)
		if !strings.Contains(rec2.Body.String(), "content of home/index.html") {
			t.Errorf("expected home page content, got %s", rec2.Body.String())
		}
	})
}

func TestStyled404Handler(t *testing.T) {
	tempDir := t.TempDir()
	custom404Content := "<html><body><h1>Custom 404 Page</h1></body></html>"
	err := os.WriteFile(filepath.Join(tempDir, "404.html"), []byte(custom404Content), 0644)
	if err != nil {
		t.Fatalf("failed to create temp 404.html: %v", err)
	}

	router := setupRouter(nil, nil, nil, nil, nil, nil, true, tempDir)

	req := httptest.NewRequest(http.MethodGet, "/non-existent-page", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Custom 404 Page") {
		t.Fatalf("expected body to contain custom 404 page content, got %q", rec.Body.String())
	}
}
