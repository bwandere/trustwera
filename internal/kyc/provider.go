package kyc

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Provider defines the interface for an external or mock identity verification provider.
type Provider interface {
	Start(ctx context.Context, input StartInput) (StartResult, error)
	ParseWebhook(r *http.Request) (Event, error)
}

// MockProvider implements the Provider interface for local development and testing.
type MockProvider struct {
	webhookSecret string
}

// NewMockProvider creates a new MockProvider with the shared webhook secret.
func NewMockProvider(webhookSecret string) *MockProvider {
	return &MockProvider{webhookSecret: webhookSecret}
}

// Start creates a mock session and returns a redirection URL to the dev mock verification page.
func (m *MockProvider) Start(_ context.Context, _ StartInput) (StartResult, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return StartResult{}, fmt.Errorf("failed to generate provider ref: %w", err)
	}
	ref := "mock_" + hex.EncodeToString(b)

	return StartResult{
		RedirectURL: "/dev/kyc-mock?ref=" + ref,
		ProviderRef: ref,
	}, nil
}

// SignPayload generates the HMAC-SHA256 signature for the given timestamp and body.
func SignPayload(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte("."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

type mockWebhookPayload struct {
	Reference  string  `json:"reference"`
	Status     string  `json:"status"`
	ReasonCode *string `json:"reason_code"`
}

// ParseWebhook verifies the request signature and timestamp, and returns the normalized Event.
func (m *MockProvider) ParseWebhook(r *http.Request) (Event, error) {
	sigHeader := r.Header.Get("X-KYC-Signature")
	tsHeader := r.Header.Get("X-KYC-Timestamp")
	if sigHeader == "" || tsHeader == "" {
		return Event{}, ErrInvalidSignature
	}

	ts, err := strconv.ParseInt(tsHeader, 10, 64)
	if err != nil {
		return Event{}, ErrInvalidSignature
	}

	// 5-minute timestamp tolerance
	now := time.Now().Unix()
	if ts < now-300 || ts > now+300 {
		return Event{}, ErrStaleTimestamp
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		return Event{}, fmt.Errorf("failed to read webhook body: %w", err)
	}
	r.Body = io.NopCloser(bytes.NewBuffer(body))

	expectedSig := SignPayload(m.webhookSecret, ts, body)
	sigBytes, err := hex.DecodeString(sigHeader)
	if err != nil {
		return Event{}, ErrInvalidSignature
	}
	expectedBytes, err := hex.DecodeString(expectedSig)
	if err != nil {
		return Event{}, ErrInvalidSignature
	}

	if !hmac.Equal(sigBytes, expectedBytes) {
		return Event{}, ErrInvalidSignature
	}

	var payload mockWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return Event{}, fmt.Errorf("invalid webhook JSON: %w", err)
	}

	if payload.Reference == "" {
		return Event{}, fmt.Errorf("missing reference in webhook payload")
	}

	status := strings.ToLower(strings.TrimSpace(payload.Status))
	switch status {
	case StatusVerified:
		return Event{
			ProviderRef: payload.Reference,
			Status:      StatusVerified,
			ReasonCode:  nil,
		}, nil
	case StatusRejected:
		var code string = ReasonOther
		if payload.ReasonCode != nil {
			switch *payload.ReasonCode {
			case ReasonNoMatch, ReasonFaceMismatch, ReasonDocumentUnreadable, ReasonExpired:
				code = *payload.ReasonCode
			default:
				code = ReasonOther
			}
		}
		return Event{
			ProviderRef: payload.Reference,
			Status:      StatusRejected,
			ReasonCode:  &code,
		}, nil
	default:
		return Event{}, fmt.Errorf("unsupported webhook status: %s", status)
	}
}

// RealProviderStub implements Provider for a real hosted KYC provider.
// Kept as ErrNotConfigured until official API documentation is configured.
type RealProviderStub struct{}

func NewRealProviderStub() *RealProviderStub {
	return &RealProviderStub{}
}

func (r *RealProviderStub) Start(_ context.Context, _ StartInput) (StartResult, error) {
	return StartResult{}, ErrNotConfigured
}

func (r *RealProviderStub) ParseWebhook(_ *http.Request) (Event, error) {
	return Event{}, ErrNotConfigured
}
