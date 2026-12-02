package kyc

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository defines data access operations for KYC verification workflows.
type Repository interface {
	CreateVerification(ctx context.Context, v *VerificationRecord) error
	GetLatestVerification(ctx context.Context, userID int64) (*VerificationRecord, error)
	CountAttempts24h(ctx context.Context, userID int64) (int, error)
	GetWorkerProfile(ctx context.Context, userID int64) (workerID int64, isVerified bool, verifiedAt *time.Time, err error)
	ExpirePendingOlderThan(ctx context.Context, duration time.Duration) error
	CompleteVerification(ctx context.Context, providerRef string, status string, reasonCode *string) error
}

type postgresRepository struct {
	pool *pgxpool.Pool
}

// Compile-time check that postgresRepository implements Repository.
var _ Repository = (*postgresRepository)(nil)

// NewRepository creates a PostgreSQL-backed KYC repository.
func NewRepository(pool *pgxpool.Pool) Repository {
	return &postgresRepository{pool: pool}
}

func (r *postgresRepository) CreateVerification(ctx context.Context, v *VerificationRecord) error {
	query := `
		INSERT INTO kyc_verifications (user_id, provider, provider_ref, status, reason_code, created_at)
		VALUES ($1, $2, $3, $4, $5, now())
		RETURNING id, created_at
	`
	return r.pool.QueryRow(ctx, query,
		v.UserID,
		v.Provider,
		v.ProviderRef,
		v.Status,
		v.ReasonCode,
	).Scan(&v.ID, &v.CreatedAt)
}

func (r *postgresRepository) GetLatestVerification(ctx context.Context, userID int64) (*VerificationRecord, error) {
	query := `
		SELECT id, user_id, provider, provider_ref, status, reason_code, created_at, completed_at
		FROM kyc_verifications
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`
	var v VerificationRecord
	err := r.pool.QueryRow(ctx, query, userID).Scan(
		&v.ID,
		&v.UserID,
		&v.Provider,
		&v.ProviderRef,
		&v.Status,
		&v.ReasonCode,
		&v.CreatedAt,
		&v.CompletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get latest verification: %w", err)
	}
	return &v, nil
}

func (r *postgresRepository) CountAttempts24h(ctx context.Context, userID int64) (int, error) {
	query := `
		SELECT COUNT(*)
		FROM kyc_verifications
		WHERE user_id = $1 AND created_at >= (now() - INTERVAL '24 hours')
	`
	var count int
	if err := r.pool.QueryRow(ctx, query, userID).Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count verification attempts: %w", err)
	}
	return count, nil
}

func (r *postgresRepository) GetWorkerProfile(ctx context.Context, userID int64) (int64, bool, *time.Time, error) {
	query := `
		SELECT id, is_verified, verified_at
		FROM worker_profiles
		WHERE user_id = $1
	`
	var (
		workerID   int64
		isVerified bool
		verifiedAt *time.Time
	)
	err := r.pool.QueryRow(ctx, query, userID).Scan(&workerID, &isVerified, &verifiedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil, ErrWorkerNotFound
		}
		return 0, false, nil, fmt.Errorf("failed to query worker profile: %w", err)
	}
	return workerID, isVerified, verifiedAt, nil
}

func (r *postgresRepository) ExpirePendingOlderThan(ctx context.Context, duration time.Duration) error {
	query := `
		UPDATE kyc_verifications
		SET status = 'expired', completed_at = now()
		WHERE status = 'pending' AND created_at < (now() - $1::interval)
	`
	intervalStr := fmt.Sprintf("%d seconds", int(duration.Seconds()))
	_, err := r.pool.Exec(ctx, query, intervalStr)
	return err
}

func (r *postgresRepository) CompleteVerification(ctx context.Context, providerRef string, status string, reasonCode *string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var (
		id            int64
		userID        int64
		currentStatus string
	)
	checkQuery := `
		SELECT id, user_id, status
		FROM kyc_verifications
		WHERE provider_ref = $1
		FOR UPDATE
	`
	err = tx.QueryRow(ctx, checkQuery, providerRef).Scan(&id, &userID, &currentStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("failed to select verification: %w", err)
	}

	// Idempotency: if already processed, do not repeat update
	if currentStatus != StatusPending {
		return nil
	}

	updateKYCQuery := `
		UPDATE kyc_verifications
		SET status = $1, reason_code = $2, completed_at = now()
		WHERE id = $3
	`
	if _, err := tx.Exec(ctx, updateKYCQuery, status, reasonCode, id); err != nil {
		return fmt.Errorf("failed to update verification status: %w", err)
	}

	if status == StatusVerified {
		updateWorkerQuery := `
			UPDATE worker_profiles
			SET is_verified = true, verified_at = now()
			WHERE user_id = $1
		`
		if _, err := tx.Exec(ctx, updateWorkerQuery, userID); err != nil {
			return fmt.Errorf("failed to mark worker profile verified: %w", err)
		}
	}

	return tx.Commit(ctx)
}
