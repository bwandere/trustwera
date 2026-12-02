package worker

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"trustwera/internal/auth"
)

// Handler handles HTTP requests for worker profile endpoints.
type Handler struct {
	service *Service
}

// NewHandler creates a new Handler wrapping the given Service.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// List handles GET /api/workers.
// It parses query parameters (trade, location, available, verified) and writes matching worker profiles as a JSON array.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	filters := WorkerFilters{
		Trade:    query.Get("trade"),
		Location: query.Get("location"),
	}

	if rawAvailable := strings.TrimSpace(query.Get("available")); rawAvailable != "" {
		switch strings.ToLower(rawAvailable) {
		case "true":
			val := true
			filters.Available = &val
		case "false":
			val := false
			filters.Available = &val
		default:
			writeError(w, http.StatusBadRequest, "available must be 'true' or 'false'")
			return
		}
	}

	if rawVerified := strings.TrimSpace(query.Get("verified")); rawVerified != "" {
		switch strings.ToLower(rawVerified) {
		case "true":
			val := true
			filters.Verified = &val
		case "false":
			val := false
			filters.Verified = &val
		default:
			writeError(w, http.StatusBadRequest, "verified must be 'true' or 'false'")
			return
		}
	}

	workers, err := h.service.ListWorkers(r.Context(), filters)
	if err != nil {
		if errors.Is(err, ErrValidation) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("failed to list workers: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to list workers")
		return
	}

	if workers == nil {
		workers = []WorkerProfile{}
	}

	writeJSON(w, http.StatusOK, workers)
}

// GetByID handles GET /api/workers/{id}.
// It fetches a single worker profile by ID. Never exposes phone number or email.
func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid worker ID")
		return
	}

	profile, err := h.service.GetWorker(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "worker profile not found")
			return
		}
		log.Printf("failed to get worker %d: %v", id, err)
		writeError(w, http.StatusInternalServerError, "failed to get worker profile")
		return
	}

	writeJSON(w, http.StatusOK, profile)
}

// Skills handles GET /api/skills.
// It returns a list of all trade skills [{id, name, category}].
func (h *Handler) Skills(w http.ResponseWriter, r *http.Request) {
	skills, err := h.service.ListSkills(r.Context())
	if err != nil {
		log.Printf("failed to list skills: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to list skills")
		return
	}
	writeJSON(w, http.StatusOK, skills)
}

// Contact handles GET /api/workers/{id}/contact.
// It requires an authenticated user and returns {phone, whatsapp_url}.
func (h *Handler) Contact(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid worker ID")
		return
	}

	contact, err := h.service.GetWorkerContact(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "worker profile not found")
			return
		}
		log.Printf("failed to get worker contact %d: %v", id, err)
		writeError(w, http.StatusInternalServerError, "failed to get worker contact")
		return
	}

	writeJSON(w, http.StatusOK, contact)
}

// Update handles PUT /api/workers/{id}.
// Only the owner of the worker profile may edit it.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid worker ID")
		return
	}

	// Fetch existing profile to verify ownership
	existing, err := h.service.GetWorker(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "worker profile not found")
			return
		}
		log.Printf("failed to check worker %d: %v", id, err)
		writeError(w, http.StatusInternalServerError, "failed to update worker profile")
		return
	}

	if existing.UserID != user.ID {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var input UpdateWorkerInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := h.service.UpdateWorker(r.Context(), id, input); err != nil {
		if errors.Is(err, ErrValidation) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("failed to update worker %d: %v", id, err)
		writeError(w, http.StatusInternalServerError, "failed to update worker profile")
		return
	}

	// Return updated profile
	updated, err := h.service.GetWorker(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// writeJSON writes a JSON response with the given status code and payload.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("failed to write JSON response: %v", err)
	}
}

// writeError writes a JSON error response with the format {"error": "..."}.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
