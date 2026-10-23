package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type mockAuthRepo struct {
	mu      sync.Mutex
	users   map[int64]*User
	byEmail map[string]*User
	byPhone map[string]*User
	nextID  int64
}

func newMockAuthRepo() *mockAuthRepo {
	return &mockAuthRepo{
		users:   make(map[int64]*User),
		byEmail: make(map[string]*User),
		byPhone: make(map[string]*User),
		nextID:  1,
	}
}

func (m *mockAuthRepo) Create(ctx context.Context, u *User) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.byEmail[u.Email]; exists {
		return 0, ErrDuplicateEmail
	}
	if _, exists := m.byPhone[u.Phone]; exists {
		return 0, ErrDuplicatePhone
	}

	id := m.nextID
	m.nextID++
	u.ID = id
	u.CreatedAt = time.Now()

	userCopy := *u
	m.users[id] = &userCopy
	m.byEmail[u.Email] = &userCopy
	m.byPhone[u.Phone] = &userCopy

	return id, nil
}

func (m *mockAuthRepo) GetByEmail(ctx context.Context, email string) (*User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, exists := m.byEmail[email]
	if !exists {
		return nil, ErrNotFound
	}
	copyUser := *u
	return &copyUser, nil
}

func (m *mockAuthRepo) GetByID(ctx context.Context, id int64) (*User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, exists := m.users[id]
	if !exists {
		return nil, ErrNotFound
	}
	copyUser := *u
	return &copyUser, nil
}

const testJWTSecret = "test-jwt-secret-string-of-at-least-32-bytes!!"

func setupTestAuth(t *testing.T) (*Service, *Handler, *Middleware, *mockAuthRepo) {
	t.Helper()
	repo := newMockAuthRepo()
	svc, err := NewService(repo, testJWTSecret)
	if err != nil {
		t.Fatalf("failed to create auth service: %v", err)
	}
	handler := NewHandler(svc)
	mw := NewMiddleware(svc, "")
	return svc, handler, mw, repo
}

func TestService_JWTSecretValidation(t *testing.T) {
	repo := newMockAuthRepo()

	tests := []struct {
		name    string
		secret  string
		wantErr bool
	}{
		{"Too short", "short-secret", true},
		{"Placeholder replace-with", "replace-with-at-least-32-chars-secret-key-12345", true},
		{"Placeholder CHANGE_ME", "CHANGE_ME_secret_key_that_is_long_enough_12345", true},
		{"Whitespace only", "                                ", true},
		{"Valid random secret", "4a7b9c1d2e3f4a7b9c1d2e3f4a7b9c1d2e3f4a7b9c1d2e3f", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewService(repo, tt.secret)
			if (err != nil) != tt.wantErr {
				t.Errorf("NewService() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestService_PhoneNormalization(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"Safaricom 07", "0712345678", "+254712345678", false},
		{"Airtel 01", "0112345678", "+254112345678", false},
		{"With country code +254", "+254712345678", "+254712345678", false},
		{"Without plus 254", "254712345678", "+254712345678", false},
		{"With spaces and dashes", "07 12-345-678", "+254712345678", false},
		{"Invalid prefix 02", "0201234567", "", true},
		{"Too short", "0712345", "", true},
		{"Too long", "071234567890", "", true},
		{"Letters in number", "071234567a", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeKenyanPhone(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NormalizeKenyanPhone() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("NormalizeKenyanPhone() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestService_RegisterValidation(t *testing.T) {
	svc, _, _, repo := setupTestAuth(t)
	ctx := context.Background()

	// Seed one existing user for collision checks
	_, err := svc.Register(ctx, RegisterInput{
		FullName: "Existing Person",
		Email:    "existing@example.com",
		Phone:    "0711111111",
		Password: "password123",
		Role:     RoleClient,
	})
	if err != nil {
		t.Fatalf("failed to seed initial user: %v", err)
	}

	tests := []struct {
		name        string
		input       RegisterInput
		wantErr     bool
		expectedErr error
	}{
		{
			name: "Success client",
			input: RegisterInput{
				FullName: "Jane Doe",
				Email:    "jane@example.com",
				Phone:    "0722222222",
				Password: "password123",
				Role:     "client",
			},
			wantErr: false,
		},
		{
			name: "Success worker",
			input: RegisterInput{
				FullName: "John Fundi",
				Email:    "fundi@example.com",
				Phone:    "0733333333",
				Password: "securePassword12",
				Role:     "worker",
			},
			wantErr: false,
		},
		{
			name: "Admin role explicitly rejected",
			input: RegisterInput{
				FullName: "Admin User",
				Email:    "admin@example.com",
				Phone:    "0744444444",
				Password: "password123",
				Role:     "admin",
			},
			wantErr:     true,
			expectedErr: ErrValidation,
		},
		{
			name: "Weak password under 8 chars",
			input: RegisterInput{
				FullName: "Weak Pass",
				Email:    "weak@example.com",
				Phone:    "0755555555",
				Password: "short",
				Role:     "client",
			},
			wantErr:     true,
			expectedErr: ErrValidation,
		},
		{
			name: "Bad Kenyan phone",
			input: RegisterInput{
				FullName: "Bad Phone",
				Email:    "badphone@example.com",
				Phone:    "123456",
				Password: "password123",
				Role:     "client",
			},
			wantErr:     true,
			expectedErr: ErrValidation,
		},
		{
			name: "Duplicate email",
			input: RegisterInput{
				FullName: "Another Person",
				Email:    "existing@example.com",
				Phone:    "0766666666",
				Password: "password123",
				Role:     "client",
			},
			wantErr:     true,
			expectedErr: ErrDuplicateEmail,
		},
		{
			name: "Duplicate phone",
			input: RegisterInput{
				FullName: "Third Person",
				Email:    "unique@example.com",
				Phone:    "0711111111", // same as initial user
				Password: "password123",
				Role:     "client",
			},
			wantErr:     true,
			expectedErr: ErrDuplicatePhone,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user, err := svc.Register(ctx, tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Register() err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				if tt.expectedErr != nil && !errors.Is(err, tt.expectedErr) {
					t.Errorf("Register() err = %v, expected %v", err, tt.expectedErr)
				}
				return
			}
			if user.ID == 0 {
				t.Errorf("expected non-zero ID")
			}
			if user.PasswordHash == "" {
				t.Errorf("expected non-empty PasswordHash")
			}
			// Verify password hash can be verified by bcrypt
			if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(tt.input.Password)); err != nil {
				t.Errorf("bcrypt hash verification failed: %v", err)
			}
		})
	}

	_ = repo
}

func TestService_Login(t *testing.T) {
	svc, _, _, _ := setupTestAuth(t)
	ctx := context.Background()

	rawPassword := "correctHorseBattery99!"
	registered, err := svc.Register(ctx, RegisterInput{
		FullName: "Auth User",
		Email:    "loginuser@example.com",
		Phone:    "0788888888",
		Password: rawPassword,
		Role:     RoleWorker,
	})
	if err != nil {
		t.Fatalf("failed to register user: %v", err)
	}

	t.Run("Valid login", func(t *testing.T) {
		user, err := svc.Login(ctx, LoginInput{
			Email:    "loginuser@example.com",
			Password: rawPassword,
		})
		if err != nil {
			t.Fatalf("Login() failed: %v", err)
		}
		if user.ID != registered.ID {
			t.Errorf("expected user ID %d, got %d", registered.ID, user.ID)
		}
	})

	t.Run("Case insensitive email login", func(t *testing.T) {
		user, err := svc.Login(ctx, LoginInput{
			Email:    "LoGiNuSeR@example.com",
			Password: rawPassword,
		})
		if err != nil {
			t.Fatalf("Login() failed: %v", err)
		}
		if user.ID != registered.ID {
			t.Errorf("expected user ID %d, got %d", registered.ID, user.ID)
		}
	})

	t.Run("Wrong password returns ErrInvalidCredentials", func(t *testing.T) {
		_, err := svc.Login(ctx, LoginInput{
			Email:    "loginuser@example.com",
			Password: "wrongPassword!",
		})
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("expected ErrInvalidCredentials, got %v", err)
		}
	})

	t.Run("Unknown email returns identical ErrInvalidCredentials", func(t *testing.T) {
		_, err := svc.Login(ctx, LoginInput{
			Email:    "doesnotexist@example.com",
			Password: rawPassword,
		})
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("expected ErrInvalidCredentials, got %v", err)
		}
	})
}

func TestToken_TamperedAndExpired(t *testing.T) {
	svc, _, _, _ := setupTestAuth(t)

	user := &User{
		ID:       42,
		Role:     RoleWorker,
		FullName: "Test Worker",
	}

	tokenStr, err := svc.GenerateToken(user)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	claims, err := svc.ValidateToken(tokenStr)
	if err != nil {
		t.Fatalf("ValidateToken failed on valid token: %v", err)
	}
	if claims.UserID != 42 || claims.Role != RoleWorker {
		t.Errorf("unexpected claims: %+v", claims)
	}

	t.Run("Tampered signature", func(t *testing.T) {
		tampered := tokenStr[:len(tokenStr)-4] + "abcd"
		_, err := svc.ValidateToken(tampered)
		if err == nil || !errors.Is(err, ErrInvalidToken) {
			t.Errorf("expected ErrInvalidToken for tampered token, got %v", err)
		}
	})

	t.Run("Expired token", func(t *testing.T) {
		expiredClaims := &Claims{
			UserID:   42,
			Role:     RoleWorker,
			FullName: "Expired User",
			RegisteredClaims: jwt.RegisteredClaims{
				IssuedAt:  jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(-1 * time.Hour)),
			},
		}
		expiredToken := jwt.NewWithClaims(jwt.SigningMethodHS256, expiredClaims)
		signedExpired, err := expiredToken.SignedString([]byte(testJWTSecret))
		if err != nil {
			t.Fatalf("failed to sign expired token: %v", err)
		}

		_, err = svc.ValidateToken(signedExpired)
		if err == nil || !errors.Is(err, ErrInvalidToken) {
			t.Errorf("expected ErrInvalidToken for expired token, got %v", err)
		}
	})
}

func TestHandler_HTTPFlows(t *testing.T) {
	_, handler, mw, _ := setupTestAuth(t)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/register", handler.Register)
	mux.HandleFunc("POST /api/auth/login", handler.Login)
	mux.HandleFunc("POST /api/auth/logout", handler.Logout)
	mux.Handle("GET /api/auth/me", mw.RequireAuth(http.HandlerFunc(handler.Me)))

	// 1. Register a new user
	regPayload := `{"full_name":"Alice Client","phone":"0712345678","email":"alice@example.com","password":"mypassword123","role":"client"}`
	req := httptest.NewRequest("POST", "/api/auth/register", strings.NewReader(regPayload))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", w.Code, w.Body.String())
	}

	var safeUser SafeUser
	if err := json.Unmarshal(w.Body.Bytes(), &safeUser); err != nil {
		t.Fatalf("failed to unmarshal SafeUser: %v", err)
	}
	if safeUser.FullName != "Alice Client" || safeUser.Email != "alice@example.com" {
		t.Errorf("unexpected SafeUser: %+v", safeUser)
	}

	// Verify session cookie was set
	cookies := w.Result().Cookies()
	var sessionCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == CookieSessionName {
			sessionCookie = c
			break
		}
	}
	if sessionCookie == nil {
		t.Fatalf("expected %s cookie in response", CookieSessionName)
	}
	if !sessionCookie.HttpOnly {
		t.Errorf("expected HttpOnly cookie")
	}

	// 2. Call /api/auth/me with cookie
	meReq := httptest.NewRequest("GET", "/api/auth/me", nil)
	meReq.AddCookie(sessionCookie)
	meW := httptest.NewRecorder()
	mux.ServeHTTP(meW, meReq)

	if meW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /me, got %d: %s", meW.Code, meW.Body.String())
	}

	var meUser SafeUser
	if err := json.Unmarshal(meW.Body.Bytes(), &meUser); err != nil {
		t.Fatalf("failed to parse /me response: %v", err)
	}
	if meUser.ID != safeUser.ID {
		t.Errorf("expected ID %d, got %d", safeUser.ID, meUser.ID)
	}

	// 3. Call /api/auth/me without cookie -> 401
	unauthReq := httptest.NewRequest("GET", "/api/auth/me", nil)
	unauthW := httptest.NewRecorder()
	mux.ServeHTTP(unauthW, unauthReq)
	if unauthW.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized, got %d", unauthW.Code)
	}

	// 4. Duplicate register -> 409
	dupReq := httptest.NewRequest("POST", "/api/auth/register", strings.NewReader(regPayload))
	dupW := httptest.NewRecorder()
	mux.ServeHTTP(dupW, dupReq)
	if dupW.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict for duplicate registration, got %d: %s", dupW.Code, dupW.Body.String())
	}

	// 5. Logout clears cookie
	logoutReq := httptest.NewRequest("POST", "/api/auth/logout", nil)
	logoutW := httptest.NewRecorder()
	mux.ServeHTTP(logoutW, logoutReq)
	if logoutW.Code != http.StatusOK {
		t.Errorf("expected 200 OK for logout, got %d", logoutW.Code)
	}
	clearedCookies := logoutW.Result().Cookies()
	var clearedSession *http.Cookie
	for _, c := range clearedCookies {
		if c.Name == CookieSessionName {
			clearedSession = c
			break
		}
	}
	if clearedSession == nil || clearedSession.MaxAge > 0 {
		t.Errorf("expected cleared session cookie with MaxAge < 0, got: %+v", clearedSession)
	}
}

func TestRateLimiter(t *testing.T) {
	svc, _, mw, _ := setupTestAuth(t)
	_ = svc

	limitedHandler := mw.RateLimit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Limit is 10/min. Make 10 requests -> all ok.
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest("POST", "/test", nil)
		req.RemoteAddr = "192.168.1.100:12345"
		w := httptest.NewRecorder()
		limitedHandler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected request %d to succeed, got %d", i+1, w.Code)
		}
	}

	// 11th request from same IP should get 429
	req := httptest.NewRequest("POST", "/test", nil)
	req.RemoteAddr = "192.168.1.100:12345"
	w := httptest.NewRecorder()
	limitedHandler.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 Too Many Requests, got %d", w.Code)
	}

	// Different IP should still succeed
	diffReq := httptest.NewRequest("POST", "/test", nil)
	diffReq.RemoteAddr = "192.168.1.101:12345"
	diffW := httptest.NewRecorder()
	limitedHandler.ServeHTTP(diffW, diffReq)
	if diffW.Code != http.StatusOK {
		t.Fatalf("expected different IP to succeed, got %d", diffW.Code)
	}
}
