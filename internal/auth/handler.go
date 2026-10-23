package auth

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
)

// Handler handles HTTP requests for authentication endpoints.
type Handler struct {
	service *Service
}

// NewHandler creates a new Handler wrapping the auth Service.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// Register handles POST /api/auth/register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var input RegisterInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, err := h.service.Register(r.Context(), input)
	if err != nil {
		if errors.Is(err, ErrValidation) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if errors.Is(err, ErrDuplicateEmail) {
			writeError(w, http.StatusConflict, "an account with this email already exists")
			return
		}
		if errors.Is(err, ErrDuplicatePhone) {
			writeError(w, http.StatusConflict, "an account with this phone number already exists")
			return
		}
		log.Printf("failed to register user: %v", err)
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
	writeJSON(w, http.StatusCreated, user.Safe())
}

// Login handles POST /api/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var input LoginInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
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

	user, err := h.service.GetUserByID(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	writeJSON(w, http.StatusOK, user.Safe())
}
