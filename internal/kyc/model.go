package kyc

import (
	"errors"
	"time"
)

// Reason codes for identity verification results.
// Must always be our internal enum, never raw provider text.
const (
	ReasonNoMatch            = "no_match"
	ReasonFaceMismatch       = "face_mismatch"
	ReasonDocumentUnreadable = "document_unreadable"
	ReasonExpired            = "expired"
	ReasonOther              = "other"
)

// Verification status enum matching the database constraint.
const (
	StatusPending  = "pending"
	StatusVerified = "verified"
	StatusRejected = "rejected"
	StatusError    = "error"
	StatusExpired  = "expired"
)

// Sentinel errors for the kyc package.
var (
	ErrNotConfigured    = errors.New("identity verification is not configured")
	ErrInvalidSignature = errors.New("invalid signature")
	ErrStaleTimestamp   = errors.New("stale timestamp")
	ErrPendingActive    = errors.New("a verification check is already in progress")
	ErrLimitExceeded    = errors.New("verification attempt limit exceeded")
	ErrWorkerNotFound   = errors.New("worker profile not found")
	ErrAlreadyVerified  = errors.New("worker profile is already verified")
	ErrVerificationDone = errors.New("verification already completed")
	ErrNotFound         = errors.New("verification record not found")
)

// StartInput contains the worker information needed to initiate verification.
type StartInput struct {
	UserID   int64
	WorkerID int64
}

// StartResult is returned to the client when verification begins.
type StartResult struct {
	RedirectURL string `json:"redirect_url"`
	ProviderRef string `json:"reference"`
}

// Event represents a parsed and verified webhook callback from a KYC provider.
type Event struct {
	ProviderRef string
	Status      string
	ReasonCode  *string
}

// StatusResponse is returned by GET /api/kyc/status.
type StatusResponse struct {
	Available    bool       `json:"available"`
	Status       *string    `json:"status"`
	AttemptsLeft int        `json:"attempts_left"`
	CanRetry     bool       `json:"can_retry"`
	VerifiedAt   *time.Time `json:"verified_at"`
}

// VerificationRecord models a row in the kyc_verifications table.
type VerificationRecord struct {
	ID          int64
	UserID      int64
	Provider    string
	ProviderRef string
	Status      string
	ReasonCode  *string
	CreatedAt   time.Time
	CompletedAt *time.Time
}
