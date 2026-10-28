package auth

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	CookieSessionName = "tw_session"
)

type contextKey string

const (
	userContextKey contextKey = "auth_user"
)

// WithUser places the authenticated User into the context.
func WithUser(ctx context.Context, user *User) context.Context {
	return context.WithValue(ctx, userContextKey, user)
}

// UserFromContext retrieves the authenticated User from the context.
func UserFromContext(ctx context.Context) (*User, bool) {
	u, ok := ctx.Value(userContextKey).(*User)
	return u, ok && u != nil
}

// Middleware provides HTTP middlewares for authentication, rate limiting, and CORS.
type Middleware struct {
	service       *Service
	allowedOrigin string
	rateLimiter   *ipRateLimiter
}

// NewMiddleware constructs a Middleware instance.
func NewMiddleware(service *Service, allowedOrigin string) *Middleware {
	return &Middleware{
		service:       service,
		allowedOrigin: strings.TrimSpace(allowedOrigin),
		rateLimiter:   newIPRateLimiter(10, time.Minute), // 10 requests per minute
	}
}

// isSecureCookie returns true if COOKIE_SECURE is true, connection is HTTPS, or not on localhost.
func isSecureCookie(r *http.Request) bool {
	if os.Getenv("COOKIE_SECURE") == "true" {
		return true
	}
	if r.Header.Get("X-Forwarded-Proto") == "https" || r.TLS != nil {
		return true
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return false
	}
	return true
}

// SetSessionCookie writes the tw_session HttpOnly, SameSite=Lax cookie.
func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieSessionName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(SessionDuration.Seconds()),
		HttpOnly: true,
		Secure:   isSecureCookie(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie clears the tw_session cookie.
func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieSessionName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   isSecureCookie(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// RequireAuth enforces that a valid session cookie is present and resolves the user.
func (m *Middleware) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(CookieSessionName)
		if err != nil || cookie.Value == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		claims, err := m.service.ValidateToken(cookie.Value)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		user, err := m.service.GetUserByID(r.Context(), claims.UserID)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		ctx := WithUser(r.Context(), user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireRole enforces that the user is authenticated and possesses the required role.
func (m *Middleware) RequireRole(role string, next http.Handler) http.Handler {
	return m.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFromContext(r.Context())
		if !ok || user.Role != role {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// OptionalAuth attempts to authenticate from the session cookie, attaching user if valid.
func (m *Middleware) OptionalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(CookieSessionName)
		if err == nil && cookie.Value != "" {
			if claims, err := m.service.ValidateToken(cookie.Value); err == nil {
				if user, err := m.service.GetUserByID(r.Context(), claims.UserID); err == nil {
					r = r.WithContext(WithUser(r.Context(), user))
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// RateLimit limits requests to sensitive endpoints (such as register & login).
func (m *Middleware) RateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if !m.rateLimiter.allow(ip) {
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "too many requests, please try again later")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// CORS wraps an http.Handler with CORS headers when ALLOWED_ORIGIN is set.
func (m *Middleware) CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m.allowedOrigin != "" {
			w.Header().Set("Access-Control-Allow-Origin", m.allowedOrigin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Authorization, Cookie")

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// In-memory per-IP rate limiter
type ipRateLimiter struct {
	mu      sync.Mutex
	limits  map[string][]time.Time
	max     int
	window  time.Duration
	cleanup time.Time
}

func newIPRateLimiter(max int, window time.Duration) *ipRateLimiter {
	return &ipRateLimiter{
		limits:  make(map[string][]time.Time),
		max:     max,
		window:  window,
		cleanup: time.Now().Add(window * 2),
	}
}

func (rl *ipRateLimiter) allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	// Periodic cleanup of stale IPs
	if now.After(rl.cleanup) {
		cutoff := now.Add(-rl.window)
		for k, timestamps := range rl.limits {
			validIdx := 0
			for _, ts := range timestamps {
				if ts.After(cutoff) {
					break
				}
				validIdx++
			}
			if validIdx >= len(timestamps) {
				delete(rl.limits, k)
			} else if validIdx > 0 {
				rl.limits[k] = timestamps[validIdx:]
			}
		}
		rl.cleanup = now.Add(rl.window * 2)
	}

	cutoff := now.Add(-rl.window)
	timestamps := rl.limits[ip]
	valid := make([]time.Time, 0, len(timestamps))
	for _, ts := range timestamps {
		if ts.After(cutoff) {
			valid = append(valid, ts)
		}
	}

	if len(valid) >= rl.max {
		rl.limits[ip] = valid
		return false
	}

	valid = append(valid, now)
	rl.limits[ip] = valid
	return true
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
