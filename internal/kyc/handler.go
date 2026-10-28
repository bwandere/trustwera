package kyc

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"trustwera/internal/auth"
)

// Handler provides HTTP handlers for KYC operations.
type Handler struct {
	service       *Service
	webhookSecret string
}

// NewHandler creates a new KYC Handler.
func NewHandler(service *Service, webhookSecret string) *Handler {
	return &Handler{
		service:       service,
		webhookSecret: webhookSecret,
	}
}

// Start handles POST /api/kyc/start.
func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if user.Role != auth.RoleWorker {
		writeError(w, http.StatusForbidden, "only workers can request identity verification")
		return
	}

	res, err := h.service.Start(r.Context(), user.ID)
	if err != nil {
		if errors.Is(err, ErrNotConfigured) {
			writeError(w, http.StatusServiceUnavailable, "Identity verification is not available yet")
			return
		}
		if errors.Is(err, ErrAlreadyVerified) {
			writeError(w, http.StatusBadRequest, "Worker profile is already verified")
			return
		}
		if errors.Is(err, ErrPendingActive) {
			writeError(w, http.StatusConflict, "A verification check is already in progress")
			return
		}
		if errors.Is(err, ErrLimitExceeded) {
			writeError(w, http.StatusTooManyRequests, "Maximum verification attempts reached for today. Please try again in 24 hours.")
			return
		}
		if errors.Is(err, ErrWorkerNotFound) {
			writeError(w, http.StatusNotFound, "Worker profile not found")
			return
		}
		log.Printf("failed to start KYC verification: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to initiate verification")
		return
	}

	writeJSON(w, http.StatusOK, res)
}

// Status handles GET /api/kyc/status.
func (h *Handler) Status(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	status, err := h.service.Status(r.Context(), user.ID)
	if err != nil {
		log.Printf("failed to get KYC status: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to get verification status")
		return
	}

	writeJSON(w, http.StatusOK, status)
}

// Webhook handles POST /api/kyc/webhook.
func (h *Handler) Webhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	if err := h.service.HandleWebhook(r.Context(), r); err != nil {
		if errors.Is(err, ErrInvalidSignature) || errors.Is(err, ErrStaleTimestamp) {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "verification record not found")
			return
		}
		if errors.Is(err, ErrNotConfigured) {
			writeError(w, http.StatusServiceUnavailable, "Identity verification is not available yet")
			return
		}
		log.Printf("failed to handle KYC webhook: %v", err)
		writeError(w, http.StatusBadRequest, "failed to process webhook")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ServeDevMock serves the interactive dev-only mock verification page.
func (h *Handler) ServeDevMock(w http.ResponseWriter, r *http.Request) {
	ref := r.URL.Query().Get("ref")
	if ref == "" {
		http.Error(w, "missing ref query parameter", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>Mock KYC Verification — TrustWera Dev</title>
  <style>
    body { font-family: system-ui, sans-serif; max-width: 500px; margin: 40px auto; padding: 20px; line-height: 1.5; }
    .card { border: 1px solid #ccc; border-radius: 8px; padding: 24px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
    .btn { display: inline-block; padding: 10px 16px; border-radius: 4px; font-weight: 600; text-decoration: none; border: none; cursor: pointer; margin-right: 8px; }
    .btn--success { background: #16a34a; color: #fff; }
    .btn--danger { background: #dc2626; color: #fff; }
    .ref-code { background: #f3f4f6; padding: 4px 8px; border-radius: 4px; font-family: monospace; }
  </style>
</head>
<body>
  <div class="card">
    <h2>Mock Identity Verification Flow</h2>
    <p>Simulating third-party hosted selfie & ID verification for reference:</p>
    <p><span class="ref-code">%s</span></p>
    <form method="POST" action="/dev/kyc-mock/submit">
      <input type="hidden" name="ref" value="%s">
      <div style="margin-top: 24px;">
        <button type="submit" name="decision" value="approve" class="btn btn--success">Simulate Approval (Verified)</button>
        <button type="submit" name="decision" value="reject" class="btn btn--danger">Simulate Rejection (No Match)</button>
      </div>
    </form>
  </div>
</body>
</html>`, ref, ref)
	_, _ = w.Write([]byte(html))
}

// SubmitDevMock handles submission from the dev mock page.
func (h *Handler) SubmitDevMock(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	ref := r.FormValue("ref")
	decision := r.FormValue("decision")
	if ref == "" {
		http.Error(w, "missing reference", http.StatusBadRequest)
		return
	}

	status := StatusVerified
	var reasonCode *string
	if decision == "reject" {
		status = StatusRejected
		code := ReasonNoMatch
		reasonCode = &code
	}

	payload := mockWebhookPayload{
		Reference:  ref,
		Status:     status,
		ReasonCode: reasonCode,
	}
	body, _ := json.Marshal(payload)

	now := time.Now().Unix()
	sig := SignPayload(h.webhookSecret, now, body)

	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, "/api/kyc/webhook", strings.NewReader(string(body)))
	if err != nil {
		http.Error(w, "failed to create webhook request", http.StatusInternalServerError)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-KYC-Signature", sig)
	req.Header.Set("X-KYC-Timestamp", fmt.Sprintf("%d", now))

	if err := h.service.HandleWebhook(r.Context(), req); err != nil {
		http.Error(w, fmt.Sprintf("webhook failed: %v", err), http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/account/", http.StatusSeeOther)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
