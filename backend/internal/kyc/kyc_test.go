package kyc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"trustwera/internal/auth"
)

type mockKYCRepo struct {
	mu            sync.Mutex
	verifications []*VerificationRecord
	workerID      int64
	isVerified    bool
	verifiedAt    *time.Time
}

func newMockKYCRepo() *mockKYCRepo {
	return &mockKYCRepo{
		workerID: 10,
	}
}

func (m *mockKYCRepo) CreateVerification(_ context.Context, v *VerificationRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v.ID = int64(len(m.verifications) + 1)
	v.CreatedAt = time.Now()
	rec := *v
	m.verifications = append(m.verifications, &rec)
	return nil
}

func (m *mockKYCRepo) GetLatestVerification(_ context.Context, userID int64) (*VerificationRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.verifications) - 1; i >= 0; i-- {
		if m.verifications[i].UserID == userID {
			rec := *m.verifications[i]
			return &rec, nil
		}
	}
	return nil, ErrNotFound
}

func (m *mockKYCRepo) CountAttempts24h(_ context.Context, userID int64) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	cutoff := time.Now().Add(-24 * time.Hour)
	for _, v := range m.verifications {
		if v.UserID == userID && v.CreatedAt.After(cutoff) {
			count++
		}
	}
	return count, nil
}

func (m *mockKYCRepo) GetWorkerProfile(_ context.Context, _ int64) (int64, bool, *time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.workerID == 0 {
		return 0, false, nil, ErrWorkerNotFound
	}
	return m.workerID, m.isVerified, m.verifiedAt, nil
}

func (m *mockKYCRepo) ExpirePendingOlderThan(_ context.Context, duration time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cutoff := time.Now().Add(-duration)
	for _, v := range m.verifications {
		if v.Status == StatusPending && v.CreatedAt.Before(cutoff) {
			v.Status = StatusExpired
			now := time.Now()
			v.CompletedAt = &now
		}
	}
	return nil
}

func (m *mockKYCRepo) CompleteVerification(_ context.Context, providerRef string, status string, reasonCode *string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range m.verifications {
		if v.ProviderRef == providerRef {
			if v.Status != StatusPending {
				return nil // idempotent
			}
			v.Status = status
			v.ReasonCode = reasonCode
			now := time.Now()
			v.CompletedAt = &now
			if status == StatusVerified {
				m.isVerified = true
				m.verifiedAt = &now
			}
			return nil
		}
	}
	return ErrNotFound
}

const testSecret = "webhook-secret-at-least-32-chars-length!!"

func TestKYC_SignatureVerification(t *testing.T) {
	mockProv := NewMockProvider(testSecret)
	body := []byte(`{"reference":"mock_123","status":"verified"}`)
	now := time.Now().Unix()

	t.Run("valid signature succeeds", func(t *testing.T) {
		sig := SignPayload(testSecret, now, body)
		req := httptest.NewRequest("POST", "/api/kyc/webhook", bytes.NewBuffer(body))
		req.Header.Set("X-KYC-Signature", sig)
		req.Header.Set("X-KYC-Timestamp", fmt.Sprintf("%d", now))

		ev, err := mockProv.ParseWebhook(req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ev.ProviderRef != "mock_123" || ev.Status != StatusVerified {
			t.Errorf("unexpected event: %+v", ev)
		}
	})

	t.Run("bad signature returns ErrInvalidSignature", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/kyc/webhook", bytes.NewBuffer(body))
		req.Header.Set("X-KYC-Signature", "invalidhexsig")
		req.Header.Set("X-KYC-Timestamp", fmt.Sprintf("%d", now))

		_, err := mockProv.ParseWebhook(req)
		if !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("expected ErrInvalidSignature, got %v", err)
		}
	})

	t.Run("stale timestamp rejected", func(t *testing.T) {
		stale := now - 600
		sig := SignPayload(testSecret, stale, body)
		req := httptest.NewRequest("POST", "/api/kyc/webhook", bytes.NewBuffer(body))
		req.Header.Set("X-KYC-Signature", sig)
		req.Header.Set("X-KYC-Timestamp", fmt.Sprintf("%d", stale))

		_, err := mockProv.ParseWebhook(req)
		if !errors.Is(err, ErrStaleTimestamp) {
			t.Fatalf("expected ErrStaleTimestamp, got %v", err)
		}
	})
}

func TestKYC_StartAndStatusFlows(t *testing.T) {
	repo := newMockKYCRepo()
	prov := NewMockProvider(testSecret)
	svc := NewService(repo, prov, "mock")
	handler := NewHandler(svc, testSecret)

	workerUser := &auth.User{ID: 1, Role: auth.RoleWorker}
	clientUser := &auth.User{ID: 2, Role: auth.RoleClient}

	t.Run("client role forbidden from starting KYC", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/kyc/start", nil)
		req = req.WithContext(auth.WithUser(req.Context(), clientUser))
		rec := httptest.NewRecorder()
		handler.Start(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("expected 403, got %d", rec.Code)
		}
	})

	t.Run("worker start succeeds", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/kyc/start", nil)
		req = req.WithContext(auth.WithUser(req.Context(), workerUser))
		rec := httptest.NewRecorder()
		handler.Start(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var res StartResult
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if !strings.HasPrefix(res.RedirectURL, "/dev/kyc-mock?ref=mock_") {
			t.Errorf("unexpected redirect url: %s", res.RedirectURL)
		}
	})

	t.Run("concurrent pending attempt returns 409", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/kyc/start", nil)
		req = req.WithContext(auth.WithUser(req.Context(), workerUser))
		rec := httptest.NewRecorder()
		handler.Start(rec, req)
		if rec.Code != http.StatusConflict {
			t.Errorf("expected 409, got %d", rec.Code)
		}
	})

	t.Run("status shows pending", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/kyc/status", nil)
		req = req.WithContext(auth.WithUser(req.Context(), workerUser))
		rec := httptest.NewRecorder()
		handler.Status(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var st StatusResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatalf("failed to decode status: %v", err)
		}
		if !st.Available || st.Status == nil || *st.Status != StatusPending || st.CanRetry {
			t.Errorf("unexpected status response: %+v", st)
		}
	})

	t.Run("webhook completes verification", func(t *testing.T) {
		latest, _ := repo.GetLatestVerification(context.Background(), workerUser.ID)
		body := []byte(fmt.Sprintf(`{"reference":"%s","status":"verified"}`, latest.ProviderRef))
		now := time.Now().Unix()
		sig := SignPayload(testSecret, now, body)

		req := httptest.NewRequest("POST", "/api/kyc/webhook", bytes.NewBuffer(body))
		req.Header.Set("X-KYC-Signature", sig)
		req.Header.Set("X-KYC-Timestamp", fmt.Sprintf("%d", now))
		rec := httptest.NewRecorder()
		handler.Webhook(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 webhook, got %d: %s", rec.Code, rec.Body.String())
		}

		if !repo.isVerified || repo.verifiedAt == nil {
			t.Errorf("expected worker to be marked verified")
		}
	})

	t.Run("duplicate webhook is idempotent", func(t *testing.T) {
		latest, _ := repo.GetLatestVerification(context.Background(), workerUser.ID)
		body := []byte(fmt.Sprintf(`{"reference":"%s","status":"verified"}`, latest.ProviderRef))
		now := time.Now().Unix()
		sig := SignPayload(testSecret, now, body)

		req := httptest.NewRequest("POST", "/api/kyc/webhook", bytes.NewBuffer(body))
		req.Header.Set("X-KYC-Signature", sig)
		req.Header.Set("X-KYC-Timestamp", fmt.Sprintf("%d", now))
		rec := httptest.NewRecorder()
		handler.Webhook(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for duplicate webhook, got %d", rec.Code)
		}
	})

	t.Run("already verified start returns 400", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/kyc/start", nil)
		req = req.WithContext(auth.WithUser(req.Context(), workerUser))
		rec := httptest.NewRecorder()
		handler.Start(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected 400 when already verified, got %d", rec.Code)
		}
	})
}

func TestKYC_OffOrNotConfigured(t *testing.T) {
	repo := newMockKYCRepo()
	svc := NewService(repo, nil, "off")
	handler := NewHandler(svc, "")

	workerUser := &auth.User{ID: 1, Role: auth.RoleWorker}
	req := httptest.NewRequest("POST", "/api/kyc/start", nil)
	req = req.WithContext(auth.WithUser(req.Context(), workerUser))
	rec := httptest.NewRecorder()
	handler.Start(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 for KYC disabled, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Identity verification is not available yet") {
		t.Errorf("unexpected error message: %s", rec.Body.String())
	}
}
