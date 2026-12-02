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
	MaxFullNameLen  = 100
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

// Service provides authentication and registration business logic.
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

// NormalizeKenyanPhone normalizes Kenyan phone numbers to +254XXXXXXXXX.
// Accepts: 07..., 01..., 7..., 1..., 254..., +254...
func NormalizeKenyanPhone(raw string) (string, error) {
	re := regexp.MustCompile(`[\s\-\(\)\.]+`)
	cleaned := re.ReplaceAllString(raw, "")

	var digits string
	if strings.HasPrefix(cleaned, "+254") {
		digits = cleaned[4:]
	} else if strings.HasPrefix(cleaned, "254") {
		digits = cleaned[3:]
	} else if strings.HasPrefix(cleaned, "0") {
		digits = cleaned[1:]
	} else if len(cleaned) == 9 && (cleaned[0] == '7' || cleaned[0] == '1') {
		digits = cleaned
	} else {
		return "", &ValidationError{Field: "phone", Message: "phone number must start with 07, 01, 7, 1, +254, or 254"}
	}

	if len(digits) != 9 {
		return "", &ValidationError{Field: "phone", Message: "Kenyan phone number must have 9 digits after country/trunk code"}
	}
	if digits[0] != '7' && digits[0] != '1' {
		return "", &ValidationError{Field: "phone", Message: "phone number must begin with 7 or 1 (e.g. 07... or 01...)"}
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return "", &ValidationError{Field: "phone", Message: "phone number contains non-digit characters"}
		}
	}

	return "+254" + digits, nil
}

func validateFullName(name string) (string, error) {
	fullName := strings.TrimSpace(name)
	if len(fullName) < MinFullNameLen || len(fullName) > MaxFullNameLen {
		return "", &ValidationError{
			Field:   "full_name",
			Message: fmt.Sprintf("full_name must be between %d and %d characters", MinFullNameLen, MaxFullNameLen),
		}
	}
	return fullName, nil
}

func validateEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" {
		return "", &ValidationError{Field: "email", Message: "email is required"}
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return "", &ValidationError{Field: "email", Message: "invalid email address format"}
	}
	return email, nil
}

func validatePassword(password string) error {
	pBytes := []byte(password)
	if len(pBytes) < MinPasswordLen || len(pBytes) > MaxPasswordLen {
		return &ValidationError{
			Field:   "password",
			Message: fmt.Sprintf("password must be between %d and %d bytes", MinPasswordLen, MaxPasswordLen),
		}
	}
	return nil
}

// RegisterClient validates client input and creates a user with role 'client'.
func (s *Service) RegisterClient(ctx context.Context, input RegisterClientInput) (*User, error) {
	fullName, err := validateFullName(input.FullName)
	if err != nil {
		return nil, err
	}

	email, err := validateEmail(input.Email)
	if err != nil {
		return nil, err
	}

	phone, err := NormalizeKenyanPhone(input.Phone)
	if err != nil {
		return nil, err
	}

	if err := validatePassword(input.Password); err != nil {
		return nil, err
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
		Role:         RoleClient,
	}

	id, err := s.repo.Create(ctx, user)
	if err != nil {
		return nil, err
	}
	user.ID = id

	return user, nil
}

// RegisterWorker validates worker input and creates user, profile, and skill associations in one transaction.
func (s *Service) RegisterWorker(ctx context.Context, input RegisterWorkerInput) (int64, int64, *User, error) {
	fullName, err := validateFullName(input.FullName)
	if err != nil {
		return 0, 0, nil, err
	}

	email, err := validateEmail(input.Email)
	if err != nil {
		return 0, 0, nil, err
	}

	phone, err := NormalizeKenyanPhone(input.Phone)
	if err != nil {
		return 0, 0, nil, err
	}

	if err := validatePassword(input.Password); err != nil {
		return 0, 0, nil, err
	}

	locationArea := strings.TrimSpace(input.LocationArea)
	if locationArea == "" || len(locationArea) > 100 {
		return 0, 0, nil, &ValidationError{Field: "location_area", Message: "location_area is required and must be <= 100 characters"}
	}

	if len(input.SkillIDs) == 0 {
		return 0, 0, nil, &ValidationError{Field: "skill_ids", Message: "at least one skill ID is required"}
	}

	seenSkills := make(map[int64]bool)
	var uniqueSkillIDs []int64
	for _, sid := range input.SkillIDs {
		if sid <= 0 {
			return 0, 0, nil, &ValidationError{Field: "skill_ids", Message: "invalid skill ID: must be positive"}
		}
		if !seenSkills[sid] {
			seenSkills[sid] = true
			uniqueSkillIDs = append(uniqueSkillIDs, sid)
		}
	}

	if input.Bio != nil && len(*input.Bio) > 1000 {
		return 0, 0, nil, &ValidationError{Field: "bio", Message: "bio must not exceed 1000 characters"}
	}

	if input.YearsExperience != nil {
		if *input.YearsExperience < 0 || *input.YearsExperience > 60 {
			return 0, 0, nil, &ValidationError{Field: "years_experience", Message: "years_experience must be between 0 and 60"}
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), BcryptCost)
	if err != nil {
		return 0, 0, nil, fmt.Errorf("failed to hash password: %w", err)
	}

	user := &User{
		Email:        email,
		Phone:        phone,
		PasswordHash: string(hash),
		FullName:     fullName,
		Role:         RoleWorker,
	}

	userID, profileID, err := s.repo.CreateWorker(ctx, user, input.Bio, locationArea, input.YearsExperience, uniqueSkillIDs)
	if err != nil {
		return 0, 0, nil, err
	}
	user.ID = userID

	return userID, profileID, user, nil
}

// Register remains for generic registration backwards-compatibility.
func (s *Service) Register(ctx context.Context, input RegisterInput) (*User, error) {
	role := strings.ToLower(strings.TrimSpace(input.Role))
	if role == RoleWorker {
		return nil, &ValidationError{Field: "role", Message: "use /api/register/worker to register workers"}
	}
	return s.RegisterClient(ctx, RegisterClientInput{
		FullName: input.FullName,
		Phone:    input.Phone,
		Email:    input.Email,
		Password: input.Password,
	})
}

// Login validates credentials and returns the authenticated user.
func (s *Service) Login(ctx context.Context, input LoginInput) (*User, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	password := input.Password

	if email == "" || password == "" {
		return nil, ErrInvalidCredentials
	}

	user, err := s.repo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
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

// GetAuthUser fetches full user profile and worker metadata for GET /api/auth/me.
func (s *Service) GetAuthUser(ctx context.Context, userID int64) (*AuthUserResponse, error) {
	user, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	workerID, isVerified, err := s.repo.GetWorkerProfileByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	return &AuthUserResponse{
		ID:         user.ID,
		FullName:   user.FullName,
		Email:      user.Email,
		Role:       user.Role,
		WorkerID:   workerID,
		IsVerified: isVerified,
	}, nil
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
