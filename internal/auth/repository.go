package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Common repository errors
var (
	ErrNotFound       = errors.New("user not found")
	ErrDuplicateEmail = errors.New("email already registered")
	ErrDuplicatePhone = errors.New("phone number already registered")
)

// Repository defines data access operations for users and worker registration.
type Repository interface {
	Create(ctx context.Context, user *User) (int64, error)
	CreateWorker(ctx context.Context, user *User, bio *string, locationArea string, yearsExperience *int16, skillIDs []int64) (userID int64, profileID int64, err error)
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetByID(ctx context.Context, id int64) (*User, error)
	GetWorkerProfileByUserID(ctx context.Context, userID int64) (workerID *int64, isVerified bool, err error)
}

type postgresRepository struct {
	pool *pgxpool.Pool
}

// Compile-time check that postgresRepository implements Repository.
var _ Repository = (*postgresRepository)(nil)

// NewRepository creates a new PostgreSQL-backed auth repository.
func NewRepository(pool *pgxpool.Pool) Repository {
	return &postgresRepository{pool: pool}
}

// Create inserts a new user record.
func (r *postgresRepository) Create(ctx context.Context, user *User) (int64, error) {
	query := `
		INSERT INTO users (email, phone, password_hash, full_name, role)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at
	`
	err := r.pool.QueryRow(ctx, query,
		user.Email,
		user.Phone,
		user.PasswordHash,
		user.FullName,
		user.Role,
	).Scan(&user.ID, &user.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "users_email_key" || strings.Contains(pgErr.Detail, "email") {
				return 0, ErrDuplicateEmail
			}
			if pgErr.ConstraintName == "users_phone_key" || strings.Contains(pgErr.Detail, "phone") {
				return 0, ErrDuplicatePhone
			}
		}
		return 0, fmt.Errorf("failed to create user: %w", err)
	}

	return user.ID, nil
}

// CreateWorker creates a user, worker profile, and skill associations in a single transaction.
func (r *postgresRepository) CreateWorker(ctx context.Context, user *User, bio *string, locationArea string, yearsExperience *int16, skillIDs []int64) (int64, int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	userQuery := `
		INSERT INTO users (email, phone, password_hash, full_name, role)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at
	`
	err = tx.QueryRow(ctx, userQuery,
		user.Email,
		user.Phone,
		user.PasswordHash,
		user.FullName,
		RoleWorker,
	).Scan(&user.ID, &user.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "users_email_key" || strings.Contains(pgErr.Detail, "email") {
				return 0, 0, ErrDuplicateEmail
			}
			if pgErr.ConstraintName == "users_phone_key" || strings.Contains(pgErr.Detail, "phone") {
				return 0, 0, ErrDuplicatePhone
			}
		}
		return 0, 0, fmt.Errorf("failed to create user: %w", err)
	}

	profileQuery := `
		INSERT INTO worker_profiles (user_id, bio, location_area, years_experience, is_available, is_verified)
		VALUES ($1, $2, $3, $4, true, false)
		RETURNING id
	`
	var profileID int64
	err = tx.QueryRow(ctx, profileQuery, user.ID, bio, locationArea, yearsExperience).Scan(&profileID)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to create worker profile: %w", err)
	}

	if len(skillIDs) > 0 {
		skillQuery := `INSERT INTO worker_skills (worker_profile_id, skill_id) VALUES ($1, $2)`
		for _, skillID := range skillIDs {
			_, err = tx.Exec(ctx, skillQuery, profileID, skillID)
			if err != nil {
				return 0, 0, fmt.Errorf("failed to associate skill %d: %w", skillID, err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, 0, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return user.ID, profileID, nil
}

// GetByEmail retrieves a user by email address.
func (r *postgresRepository) GetByEmail(ctx context.Context, email string) (*User, error) {
	query := `
		SELECT id, email, phone, password_hash, full_name, role, created_at
		FROM users
		WHERE email = $1
	`
	var u User
	err := r.pool.QueryRow(ctx, query, email).Scan(
		&u.ID,
		&u.Email,
		&u.Phone,
		&u.PasswordHash,
		&u.FullName,
		&u.Role,
		&u.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get user by email: %w", err)
	}

	return &u, nil
}

// GetByID retrieves a user by user ID.
func (r *postgresRepository) GetByID(ctx context.Context, id int64) (*User, error) {
	query := `
		SELECT id, email, phone, password_hash, full_name, role, created_at
		FROM users
		WHERE id = $1
	`
	var u User
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&u.ID,
		&u.Email,
		&u.Phone,
		&u.PasswordHash,
		&u.FullName,
		&u.Role,
		&u.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get user by ID: %w", err)
	}

	return &u, nil
}

// GetWorkerProfileByUserID retrieves the worker profile ID and verification status for a user.
func (r *postgresRepository) GetWorkerProfileByUserID(ctx context.Context, userID int64) (*int64, bool, error) {
	query := `
		SELECT id, is_verified
		FROM worker_profiles
		WHERE user_id = $1
	`
	var (
		workerID   int64
		isVerified bool
	)
	err := r.pool.QueryRow(ctx, query, userID).Scan(&workerID, &isVerified)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("failed to lookup worker profile: %w", err)
	}

	return &workerID, isVerified, nil
}
