package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	BcryptCost      = 12
	SessionDuration = 7 * 24 * time.Hour
	MinPasswordLen  = 8
	MaxPasswordLen  = 72
	MinFullNameLen  = 2
	MaxFullNameLen  = 120
	MinSecretLen    = 32
)

var (
	ErrValidation         = errors.New("validation failed")
	ErrInvalidCredentials = errors.New("Invalid email or password")
	ErrInvalidToken       = errors.New("invalid or expired token")
)

// precomputed dummy hash for timing-attack mitigation on non-existent users
var dummyBcryptHash []byte

func init() {
	var err error
	dummyBcryptHash, err = bcrypt.GenerateFromPassword([]byte("dummy-timing-attack-protection-password"), BcryptCost)
	if err != nil {
		panic(fmt.Sprintf("failed to generate dummy bcrypt hash: %v", err))
	}
}

// Claims represents the JWT claims stored in the session cookie.
type Claims struct {
	UserID   int64  `json:"user_id"`
	Role     string `json:"role"`
	FullName string `json:"full_name"`
	jwt.RegisteredClaims
}

// Service provides authentication business logic.
type Service struct {
	repo      Repository
	jwtSecret []byte
}

// NewService creates a new auth service, failing if the JWT secret is too short or contains placeholder values.
func NewService(repo Repository, jwtSecret string) (*Service, error) {
	trimmed := strings.TrimSpace(jwtSecret)
	if len(trimmed) < MinSecretLen {
		return nil, fmt.Errorf("JWT_SECRET must be at least %d characters long", MinSecretLen)
	}
	if strings.Contains(trimmed, "replace-with") || strings.Contains(trimmed, "CHANGE_ME") {
		return nil, errors.New("JWT_SECRET must not contain placeholder values ('replace-with' or 'CHANGE_ME')")
	}
	return &Service{
		repo:      repo,
		jwtSecret: []byte(trimmed),
	}, nil
}

// NormalizeKenyanPhone normalizes Kenyan phone numbers to +2547XXXXXXXX or +2541XXXXXXXX.
// Accepts: 07..., 01..., 2547..., 2541..., +2547..., +2541...
func NormalizeKenyanPhone(raw string) (string, error) {
	// Strip all whitespace, hyphens, parentheses
	re := regexp.MustCompile(`[\s\-\(\)\.]+`)
	cleaned := re.ReplaceAllString(raw, "")

	var digits string
	if strings.HasPrefix(cleaned, "+254") {
		digits = cleaned[4:]
	} else if strings.HasPrefix(cleaned, "254") {
		digits = cleaned[3:]
	} else if strings.HasPrefix(cleaned, "0") {
		digits = cleaned[1:]
	} else {
		return "", fmt.Errorf("%w: phone number must start with 07, 01, +254, or 254", ErrValidation)
	}

	// Must be exactly 9 digits and start with 7 or 1
	if len(digits) != 9 {
		return "", fmt.Errorf("%w: Kenyan phone number must have 9 digits after country/trunk code", ErrValidation)
	}
	if digits[0] != '7' && digits[0] != '1' {
		return "", fmt.Errorf("%w: phone number must begin with 7 or 1 (e.g. 07... or 01...)", ErrValidation)
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return "", fmt.Errorf("%w: phone number contains non-digit characters", ErrValidation)
		}
	}

	return "+254" + digits, nil
}

// Register validates input, hashes password with bcrypt (cost 12), and creates the user.
func (s *Service) Register(ctx context.Context, input RegisterInput) (*User, error) {
	fullName := strings.TrimSpace(input.FullName)
	if len(fullName) < MinFullNameLen || len(fullName) > MaxFullNameLen {
		return nil, fmt.Errorf("%w: full_name must be between %d and %d characters", ErrValidation, MinFullNameLen, MaxFullNameLen)
	}

	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" {
		return nil, fmt.Errorf("%w: email is required", ErrValidation)
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, fmt.Errorf("%w: invalid email address format", ErrValidation)
	}

	phone, err := NormalizeKenyanPhone(input.Phone)
	if err != nil {
		return nil, err
	}

	if len(input.Password) < MinPasswordLen || len(input.Password) > MaxPasswordLen {
		return nil, fmt.Errorf("%w: password must be between %d and %d characters", ErrValidation, MinPasswordLen, MaxPasswordLen)
	}

	role := strings.ToLower(strings.TrimSpace(input.Role))
	if role != RoleClient && role != RoleWorker {
		return nil, fmt.Errorf("%w: role must be 'client' or 'worker'", ErrValidation)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), BcryptCost)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	user := &User{
		Email:        email,
		Phone:        phone,
		PasswordHash: string(hash),
		FullName:     fullName,
		Role:         role,
	}

	id, err := s.repo.Create(ctx, user)
	if err != nil {
		return nil, err
	}
	user.ID = id

	return user, nil
}

// Login validates credentials and returns the authenticated user.
// Uses a dummy bcrypt compare when the user is not found to prevent timing attacks.
func (s *Service) Login(ctx context.Context, input LoginInput) (*User, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	password := input.Password

	if email == "" || password == "" {
		return nil, ErrInvalidCredentials
	}

	user, err := s.repo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Equalize timing by running dummy compare
			_ = bcrypt.CompareHashAndPassword(dummyBcryptHash, []byte(password))
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("failed to lookup user: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	return user, nil
}

// GetUserByID fetches a user by their ID.
func (s *Service) GetUserByID(ctx context.Context, id int64) (*User, error) {
	if id <= 0 {
		return nil, ErrNotFound
	}
	return s.repo.GetByID(ctx, id)
}

// GenerateToken generates a signed HS256 JWT for the user with a 7-day expiration.
func (s *Service) GenerateToken(user *User) (string, error) {
	now := time.Now()
	claims := &Claims{
		UserID:   user.ID,
		Role:     user.Role,
		FullName: user.FullName,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(user.ID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(SessionDuration)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.jwtSecret)
}

// ValidateToken parses and validates an HS256 JWT, returning the claims if valid.
func (s *Service) ValidateToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return s.jwtSecret, nil
	})

	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}

	return claims, nil
}
