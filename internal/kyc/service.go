package kyc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const (
	MaxAttemptsPer24h = 3
	PendingExpiry     = 30 * time.Minute
)

// Service coordinates verification workflows and enforces business policies.
type Service struct {
	repo     Repository
	provider Provider
	mode     string // "off", "mock", or provider name
}

// NewService instantiates a new KYC service.
func NewService(repo Repository, provider Provider, mode string) *Service {
	return &Service{
		repo:     repo,
		provider: provider,
		mode:     mode,
	}
}

// IsAvailable returns true if a valid KYC provider is enabled.
func (s *Service) IsAvailable() bool {
	return s.mode != "off" && s.provider != nil
}

// Start initiates a verification session for a worker.
func (s *Service) Start(ctx context.Context, userID int64) (*StartResult, error) {
	if !s.IsAvailable() {
		return nil, ErrNotConfigured
	}

	workerID, isVerified, _, err := s.repo.GetWorkerProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	if isVerified {
		return nil, ErrAlreadyVerified
	}

	// Clean up stale pending verifications
	_ = s.repo.ExpirePendingOlderThan(ctx, PendingExpiry)

	// Check for active pending verification
	latest, err := s.repo.GetLatestVerification(ctx, userID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if latest != nil && latest.Status == StatusPending {
		if time.Since(latest.CreatedAt) < PendingExpiry {
			return nil, ErrPendingActive
		}
	}

	// Check 24-hour rate limit
	count, err := s.repo.CountAttempts24h(ctx, userID)
	if err != nil {
		return nil, err
	}
	if count >= MaxAttemptsPer24h {
		return nil, ErrLimitExceeded
	}

	startRes, err := s.provider.Start(ctx, StartInput{
		UserID:   userID,
		WorkerID: workerID,
	})
	if err != nil {
		return nil, err
	}

	rec := &VerificationRecord{
		UserID:      userID,
		Provider:    s.mode,
		ProviderRef: startRes.ProviderRef,
		Status:      StatusPending,
		ReasonCode:  nil,
	}
	if err := s.repo.CreateVerification(ctx, rec); err != nil {
		return nil, fmt.Errorf("failed to record pending verification: %w", err)
	}

	return &startRes, nil
}

// Status returns the current verification state, limits, and status for the user.
func (s *Service) Status(ctx context.Context, userID int64) (*StatusResponse, error) {
	available := s.IsAvailable()

	_, isVerified, verifiedAt, err := s.repo.GetWorkerProfile(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrWorkerNotFound) {
			return &StatusResponse{
				Available:    available,
				Status:       nil,
				AttemptsLeft: 0,
				CanRetry:     false,
				VerifiedAt:   nil,
			}, nil
		}
		return nil, err
	}

	if isVerified {
		status := StatusVerified
		return &StatusResponse{
			Available:    available,
			Status:       &status,
			AttemptsLeft: 0,
			CanRetry:     false,
			VerifiedAt:   verifiedAt,
		}, nil
	}

	// Expire stale pending verifications
	_ = s.repo.ExpirePendingOlderThan(ctx, PendingExpiry)

	attemptsUsed, err := s.repo.CountAttempts24h(ctx, userID)
	if err != nil {
		return nil, err
	}
	attemptsLeft := MaxAttemptsPer24h - attemptsUsed
	if attemptsLeft < 0 {
		attemptsLeft = 0
	}

	latest, err := s.repo.GetLatestVerification(ctx, userID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	var currentStatus *string
	canRetry := available && attemptsLeft > 0

	if latest != nil {
		currentStatus = &latest.Status
		if latest.Status == StatusPending && time.Since(latest.CreatedAt) < PendingExpiry {
			canRetry = false
		}
	}

	return &StatusResponse{
		Available:    available,
		Status:       currentStatus,
		AttemptsLeft: attemptsLeft,
		CanRetry:     canRetry,
		VerifiedAt:   nil,
	}, nil
}

// HandleWebhook processes an incoming provider webhook.
func (s *Service) HandleWebhook(ctx context.Context, r *http.Request) error {
	if s.provider == nil {
		return ErrNotConfigured
	}

	event, err := s.provider.ParseWebhook(r)
	if err != nil {
		return err
	}

	return s.repo.CompleteVerification(ctx, event.ProviderRef, event.Status, event.ReasonCode)
}
