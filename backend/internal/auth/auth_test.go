package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type mockAuthRepo struct {
	mu          sync.Mutex
	users       map[int64]*User
	byEmail     map[string]*User
	byPhone     map[string]*User
	workerMap   map[int64]int64 // userID -> workerID
	verifiedMap map[int64]bool  // workerID -> isVerified
	nextID      int64
	nextWID     int64
}

func newMockAuthRepo() *mockAuthRepo {
	return &mockAuthRepo{
		users:       make(map[int64]*User),
		byEmail:     make(map[string]*User),
		byPhone:     make(map[string]*User),
		workerMap:   make(map[int64]int64),
		verifiedMap: make(map[int64]bool),
		nextID:      1,
		nextWID:     100,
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

func (m *mockAuthRepo) CreateWorker(ctx context.Context, u *User, bio *string, locationArea string, yearsExperience *int16, skillIDs []int64) (int64, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.byEmail[u.Email]; exists {
		return 0, 0, ErrDuplicateEmail
	}
	if _, exists := m.byPhone[u.Phone]; exists {
		return 0, 0, ErrDuplicatePhone
	}

	userID := m.nextID
	m.nextID++
	u.ID = userID
	u.CreatedAt = time.Now()

	userCopy := *u
	m.users[userID] = &userCopy
	m.byEmail[u.Email] = &userCopy
	m.byPhone[u.Phone] = &userCopy

	workerID := m.nextWID
	m.nextWID++
	m.workerMap[userID] = workerID
	m.verifiedMap[workerID] = false

	return userID, workerID, nil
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

func (m *mockAuthRepo) GetWorkerProfileByUserID(ctx context.Context, userID int64) (*int64, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	wid, exists := m.workerMap[userID]
	if !exists {
		return nil, false, nil
	}
	verified := m.verifiedMap[wid]
	widCopy := wid
	return &widCopy, verified, nil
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
		{"Raw 7 digits", "712345678", "+254712345678", false},
		{"Raw 1 digits", "112345678", "+254112345678", false},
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
	svc, _, _, _ := setupTestAuth(t)
	ctx := context.Background()

	// Seed one user
	_, err := svc.RegisterClient(ctx, RegisterClientInput{
		FullName: "Existing Person",
		Email:    "existing@example.com",
		Phone:    "0711111111",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("failed to seed initial user: %v", err)
	}

	t.Run("Valid client registration", func(t *testing.T) {
		u, err := svc.RegisterClient(ctx, RegisterClientInput{
			FullName: "Jane Doe",
			Email:    "jane@example.com",
			Phone:    "0722222222",
			Password: "password123",
		})
		if err != nil {
			t.Fatalf("RegisterClient failed: %v", err)
		}
		if u.Role != RoleClient {
			t.Errorf("expected role client, got %s", u.Role)
		}
	})

	t.Run("Valid worker registration", func(t *testing.T) {
		years := int16(5)
		uID, wID, u, err := svc.RegisterWorker(ctx, RegisterWorkerInput{
			FullName:        "John Fundi",
			Email:           "fundi@example.com",
			Phone:           "0733333333",
			Password:        "password123",
			LocationArea:    "Kisumu",
			SkillIDs:        []int64{1, 2},
			YearsExperience: &years,
		})
		if err != nil {
			t.Fatalf("RegisterWorker failed: %v", err)
		}
		if uID <= 0 || wID <= 0 {
			t.Errorf("expected positive IDs, got uID=%d, wID=%d", uID, wID)
		}
		if u.Role != RoleWorker {
			t.Errorf("expected role worker, got %s", u.Role)
		}
	})

	t.Run("Duplicate email returns ErrDuplicateEmail", func(t *testing.T) {
		_, err := svc.RegisterClient(ctx, RegisterClientInput{
			FullName: "Another Person",
			Email:    "existing@example.com",
			Phone:    "0744444444",
			Password: "password123",
		})
		if !errors.Is(err, ErrDuplicateEmail) {
			t.Errorf("expected ErrDuplicateEmail, got %v", err)
		}
	})

	t.Run("Duplicate phone returns ErrDuplicatePhone", func(t *testing.T) {
		_, err := svc.RegisterClient(ctx, RegisterClientInput{
			FullName: "Another Person",
			Email:    "another@example.com",
			Phone:    "0711111111",
			Password: "password123",
		})
		if !errors.Is(err, ErrDuplicatePhone) {
			t.Errorf("expected ErrDuplicatePhone, got %v", err)
		}
	})

	t.Run("Invalid years of experience returns ValidationError", func(t *testing.T) {
		badYears := int16(70)
		_, _, _, err := svc.RegisterWorker(ctx, RegisterWorkerInput{
			FullName:        "Old Worker",
			Email:           "old@example.com",
			Phone:           "0755555555",
			Password:        "password123",
			LocationArea:    "Kisumu",
			SkillIDs:        []int64{1},
			YearsExperience: &badYears,
		})
		var valErr *ValidationError
		if !errors.As(err, &valErr) || valErr.Field != "years_experience" {
			t.Errorf("expected validation error on years_experience, got %v", err)
		}
	})

	t.Run("Missing skills returns ValidationError", func(t *testing.T) {
		_, _, _, err := svc.RegisterWorker(ctx, RegisterWorkerInput{
			FullName:     "No Skills Worker",
			Email:        "noskills@example.com",
			Phone:        "0766666666",
			Password:     "password123",
			LocationArea: "Kisumu",
			SkillIDs:     []int64{},
		})
		var valErr *ValidationError
		if !errors.As(err, &valErr) || valErr.Field != "skill_ids" {
			t.Errorf("expected validation error on skill_ids, got %v", err)
		}
	})
}

func TestService_Login(t *testing.T) {
	svc, _, _, _ := setupTestAuth(t)
	ctx := context.Background()

	rawPassword := "correctHorseBattery99!"
	registered, err := svc.RegisterClient(ctx, RegisterClientInput{
		FullName: "Auth User",
		Email:    "loginuser@example.com",
		Phone:    "0788888888",
		Password: rawPassword,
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
	mux.HandleFunc("POST /api/register", handler.RegisterClient)
	mux.HandleFunc("POST /api/register/worker", handler.RegisterWorker)
	mux.HandleFunc("POST /api/auth/login", handler.Login)
	mux.HandleFunc("POST /api/auth/logout", handler.Logout)
	mux.Handle("GET /api/auth/me", mw.RequireAuth(http.HandlerFunc(handler.Me)))

	// 1. Register a new client
	regPayload := `{"full_name":"Alice Client","phone":"0712345678","email":"alice@example.com","password":"mypassword123"}`
	req := httptest.NewRequest("POST", "/api/register", strings.NewReader(regPayload))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", w.Code, w.Body.String())
	}

	var regResp RegisterResponse
	if err := json.Unmarshal(w.Body.Bytes(), &regResp); err != nil {
		t.Fatalf("failed to unmarshal RegisterResponse: %v", err)
	}
	if regResp.ID == 0 || regResp.WorkerID != nil {
		t.Errorf("unexpected RegisterResponse: %+v", regResp)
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

	var authUser AuthUserResponse
	if err := json.Unmarshal(meW.Body.Bytes(), &authUser); err != nil {
		t.Fatalf("failed to parse /me response: %v", err)
	}
	if authUser.ID != regResp.ID || authUser.Role != RoleClient {
		t.Errorf("unexpected AuthUserResponse: %+v", authUser)
	}

	// 3. Call /api/auth/me without cookie -> 401
	unauthReq := httptest.NewRequest("GET", "/api/auth/me", nil)
	unauthW := httptest.NewRecorder()
	mux.ServeHTTP(unauthW, unauthReq)
	if unauthW.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized, got %d", unauthW.Code)
	}

	// 4. Duplicate register -> 409 {"error": "...", "field": "email"}
	dupReq := httptest.NewRequest("POST", "/api/register", strings.NewReader(regPayload))
	dupW := httptest.NewRecorder()
	mux.ServeHTTP(dupW, dupReq)
	if dupW.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict for duplicate registration, got %d: %s", dupW.Code, dupW.Body.String())
	}
	var dupResp map[string]string
	_ = json.Unmarshal(dupW.Body.Bytes(), &dupResp)
	if dupResp["field"] != "email" {
		t.Errorf("expected field 'email', got %s", dupResp["field"])
	}

	// 5. Worker registration
	workerPayload := `{"full_name":"Bob Worker","phone":"0722334455","email":"bob@example.com","password":"password123","location_area":"Kisumu","skill_ids":[1]}`
	wReq := httptest.NewRequest("POST", "/api/register/worker", strings.NewReader(workerPayload))
	wReq.Header.Set("Content-Type", "application/json")
	wRec := httptest.NewRecorder()
	mux.ServeHTTP(wRec, wReq)
	if wRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for worker, got %d: %s", wRec.Code, wRec.Body.String())
	}
	var wResp RegisterResponse
	_ = json.Unmarshal(wRec.Body.Bytes(), &wResp)
	if wResp.WorkerID == nil || *wResp.WorkerID <= 0 {
		t.Errorf("expected worker_id to be populated, got %v", wResp.WorkerID)
	}

	// 6. Login rate limiting (5 attempts/min per IP+email -> 429)
	loginBad := `{"email":"unknown@example.com","password":"wrong"}`
	for i := 0; i < 5; i++ {
		lReq := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(loginBad))
		lReq.RemoteAddr = "10.0.0.1:12345"
		lRec := httptest.NewRecorder()
		mux.ServeHTTP(lRec, lReq)
		if lRec.Code != http.StatusUnauthorized {
			t.Fatalf("expected attempt %d to be 401, got %d", i+1, lRec.Code)
		}
	}
	// 6th attempt should be 429 with Retry-After
	lReq6 := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(loginBad))
	lReq6.RemoteAddr = "10.0.0.1:12345"
	lRec6 := httptest.NewRecorder()
	mux.ServeHTTP(lRec6, lReq6)
	if lRec6.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 6th attempt to get 429, got %d", lRec6.Code)
	}
	if lRec6.Header().Get("Retry-After") != "60" {
		t.Errorf("expected Retry-After 60, got %s", lRec6.Header().Get("Retry-After"))
	}

	// 7. Cookie secure check
	os.Setenv("COOKIE_SECURE", "true")
	defer os.Unsetenv("COOKIE_SECURE")
	loginGood := `{"email":"alice@example.com","password":"mypassword123"}`
	lgReq := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(loginGood))
	lgRec := httptest.NewRecorder()
	mux.ServeHTTP(lgRec, lgReq)
	if lgRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK login, got %d", lgRec.Code)
	}
	var secCookie *http.Cookie
	for _, c := range lgRec.Result().Cookies() {
		if c.Name == CookieSessionName {
			secCookie = c
			break
		}
	}
	if secCookie == nil || !secCookie.Secure {
		t.Errorf("expected Secure=true cookie when COOKIE_SECURE=true, got %+v", secCookie)
	}
}
