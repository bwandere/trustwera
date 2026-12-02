package auth

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
)

// Handler handles HTTP requests for authentication endpoints.
type Handler struct {
	service      *Service
	loginLimiter *ipRateLimiter
}

// NewHandler creates a new Handler wrapping the auth Service.
func NewHandler(service *Service) *Handler {
	return &Handler{
		service:      service,
		loginLimiter: newIPRateLimiter(5, time.Minute), // 5 attempts per minute per IP+email
	}
}

// RegisterClient handles POST /api/register.
func (h *Handler) RegisterClient(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var input RegisterClientInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeFieldError(w, http.StatusBadRequest, "invalid request body", "body")
		return
	}

	user, err := h.service.RegisterClient(r.Context(), input)
	if err != nil {
		var valErr *ValidationError
		if errors.As(err, &valErr) {
			writeFieldError(w, http.StatusBadRequest, valErr.Message, valErr.Field)
			return
		}
		if errors.Is(err, ErrDuplicateEmail) {
			writeFieldError(w, http.StatusConflict, "an account with this email already exists", "email")
			return
		}
		if errors.Is(err, ErrDuplicatePhone) {
			writeFieldError(w, http.StatusConflict, "an account with this phone number already exists", "phone")
			return
		}
		log.Printf("failed to register client: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to register account")
		return
	}

	token, err := h.service.GenerateToken(user)
	if err != nil {
		log.Printf("failed to generate token: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to issue session")
		return
	}

	SetSessionCookie(w, r, token)
	writeJSON(w, http.StatusCreated, RegisterResponse{
		ID:       user.ID,
		WorkerID: nil,
	})
}

// RegisterWorker handles POST /api/register/worker.
func (h *Handler) RegisterWorker(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var input RegisterWorkerInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeFieldError(w, http.StatusBadRequest, "invalid request body", "body")
		return
	}

	userID, profileID, user, err := h.service.RegisterWorker(r.Context(), input)
	if err != nil {
		var valErr *ValidationError
		if errors.As(err, &valErr) {
			writeFieldError(w, http.StatusBadRequest, valErr.Message, valErr.Field)
			return
		}
		if errors.Is(err, ErrDuplicateEmail) {
			writeFieldError(w, http.StatusConflict, "an account with this email already exists", "email")
			return
		}
		if errors.Is(err, ErrDuplicatePhone) {
			writeFieldError(w, http.StatusConflict, "an account with this phone number already exists", "phone")
			return
		}
		log.Printf("failed to register worker: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to register account")
		return
	}

	token, err := h.service.GenerateToken(user)
	if err != nil {
		log.Printf("failed to generate token: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to issue session")
		return
	}

	SetSessionCookie(w, r, token)
	writeJSON(w, http.StatusCreated, RegisterResponse{
		ID:       userID,
		WorkerID: &profileID,
	})
}

// Register handles POST /api/auth/register for backwards compatibility.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	h.RegisterClient(w, r)
}

// Login handles POST /api/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var input LoginInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	ip := clientIP(r)
	rateKey := ip + ":" + strings.ToLower(strings.TrimSpace(input.Email))
	if !h.loginLimiter.allow(rateKey) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "too many login attempts, please try again later")
		return
	}

	user, err := h.service.Login(r.Context(), input)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			writeError(w, http.StatusUnauthorized, "Invalid email or password")
			return
		}
		if errors.Is(err, ErrValidation) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("failed to log in: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to process login")
		return
	}

	token, err := h.service.GenerateToken(user)
	if err != nil {
		log.Printf("failed to generate token: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to issue session")
		return
	}

	SetSessionCookie(w, r, token)
	writeJSON(w, http.StatusOK, user.Safe())
}

// Logout handles POST /api/auth/logout.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	ClearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Me handles GET /api/auth/me.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(CookieSessionName)
	if err != nil || cookie.Value == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	claims, err := h.service.ValidateToken(cookie.Value)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	authUser, err := h.service.GetAuthUser(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	writeJSON(w, http.StatusOK, authUser)
}

func writeFieldError(w http.ResponseWriter, status int, message string, field string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error": message,
		"field": field,
	})
}
