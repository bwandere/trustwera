package worker

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

const (
	maxBioLength            = 1000
	maxLocationAreaLength   = 100
	maxTradeFilterLength    = 50
	maxLocationFilterLength = 100
)

// ErrValidation is returned when input validation fails.
var ErrValidation = errors.New("validation failed")

// ContactInfo holds the phone and direct WhatsApp link for a worker.
type ContactInfo struct {
	Phone       string `json:"phone"`
	WhatsAppURL string `json:"whatsapp_url"`
}

// FormatWhatsAppURL formats a phone number into a direct WhatsApp click-to-chat URL.
func FormatWhatsAppURL(phone string) string {
	var digits strings.Builder
	for _, c := range phone {
		if c >= '0' && c <= '9' {
			digits.WriteRune(c)
		}
	}
	return "https://wa.me/" + digits.String()
}

// RegisterWorkerInput holds the request payload required to register a worker profile.
type RegisterWorkerInput struct {
	UserID          int64    `json:"user_id"`
	Bio             *string  `json:"bio"`
	LocationArea    string   `json:"location_area"`
	LocationLat     *float64 `json:"location_lat"`
	LocationLng     *float64 `json:"location_lng"`
	YearsExperience *int16   `json:"years_experience"`
	IsAvailable     *bool    `json:"is_available"`
	ProfilePhotoURL *string  `json:"profile_photo_url"`
	SkillIDs        []int64  `json:"skill_ids"`
}

// UpdateWorkerInput holds fields that an owner can update on their worker profile.
type UpdateWorkerInput struct {
	Bio             *string `json:"bio"`
	LocationArea    string  `json:"location_area"`
	YearsExperience *int16  `json:"years_experience"`
	IsAvailable     *bool   `json:"is_available"`
	SkillIDs        []int64 `json:"skill_ids"`
}

// Service provides business logic and validation for worker profile operations.
type Service struct {
	repo Repository
}

// NewService creates a new worker Service instance wrapping the given Repository.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// RegisterWorker validates the input and delegates worker profile creation to the repository.
func (s *Service) RegisterWorker(ctx context.Context, input RegisterWorkerInput) (int64, error) {
	if input.UserID <= 0 {
		return 0, fmt.Errorf("%w: user_id must be a positive integer", ErrValidation)
	}

	locationArea := strings.TrimSpace(input.LocationArea)
	if locationArea == "" {
		return 0, fmt.Errorf("%w: location_area is required and cannot be empty", ErrValidation)
	}
	if len(locationArea) > maxLocationAreaLength {
		return 0, fmt.Errorf("%w: location_area exceeds maximum length of %d characters", ErrValidation, maxLocationAreaLength)
	}

	if len(input.SkillIDs) == 0 {
		return 0, fmt.Errorf("%w: at least one skill ID is required", ErrValidation)
	}

	seenSkills := make(map[int64]bool)
	var uniqueSkillIDs []int64
	for _, id := range input.SkillIDs {
		if id <= 0 {
			return 0, fmt.Errorf("%w: invalid skill ID: %d (must be a positive integer)", ErrValidation, id)
		}
		if !seenSkills[id] {
			seenSkills[id] = true
			uniqueSkillIDs = append(uniqueSkillIDs, id)
		}
	}

	if input.Bio != nil && len(*input.Bio) > maxBioLength {
		return 0, fmt.Errorf("%w: bio exceeds maximum allowed length of %d characters", ErrValidation, maxBioLength)
	}

	if input.YearsExperience != nil {
		if *input.YearsExperience < 0 || *input.YearsExperience > 60 {
			return 0, fmt.Errorf("%w: years_experience must be between 0 and 60", ErrValidation)
		}
	}

	isAvailable := true
	if input.IsAvailable != nil {
		isAvailable = *input.IsAvailable
	}

	profile := &WorkerProfile{
		UserID:          input.UserID,
		Bio:             input.Bio,
		LocationArea:    locationArea,
		LocationLat:     input.LocationLat,
		LocationLng:     input.LocationLng,
		YearsExperience: input.YearsExperience,
		IsAvailable:     isAvailable,
		IsVerified:      false,
		ProfilePhotoURL: input.ProfilePhotoURL,
	}

	return s.repo.Create(ctx, profile, uniqueSkillIDs)
}

// UpdateWorker validates input and updates the owner's worker profile.
func (s *Service) UpdateWorker(ctx context.Context, id int64, input UpdateWorkerInput) error {
	if id <= 0 {
		return ErrNotFound
	}

	locationArea := strings.TrimSpace(input.LocationArea)
	if locationArea == "" {
		return fmt.Errorf("%w: location_area is required and cannot be empty", ErrValidation)
	}
	if len(locationArea) > maxLocationAreaLength {
		return fmt.Errorf("%w: location_area exceeds maximum length of %d characters", ErrValidation, maxLocationAreaLength)
	}

	if len(input.SkillIDs) == 0 {
		return fmt.Errorf("%w: at least one skill ID is required", ErrValidation)
	}

	seenSkills := make(map[int64]bool)
	var uniqueSkillIDs []int64
	for _, sid := range input.SkillIDs {
		if sid <= 0 {
			return fmt.Errorf("%w: invalid skill ID: %d (must be a positive integer)", ErrValidation, sid)
		}
		if !seenSkills[sid] {
			seenSkills[sid] = true
			uniqueSkillIDs = append(uniqueSkillIDs, sid)
		}
	}

	if input.Bio != nil && len(*input.Bio) > maxBioLength {
		return fmt.Errorf("%w: bio exceeds maximum allowed length of %d characters", ErrValidation, maxBioLength)
	}

	if input.YearsExperience != nil {
		if *input.YearsExperience < 0 || *input.YearsExperience > 60 {
			return fmt.Errorf("%w: years_experience must be between 0 and 60", ErrValidation)
		}
	}

	isAvailable := true
	if input.IsAvailable != nil {
		isAvailable = *input.IsAvailable
	}

	profile := &WorkerProfile{
		ID:              id,
		Bio:             input.Bio,
		LocationArea:    locationArea,
		YearsExperience: input.YearsExperience,
		IsAvailable:     isAvailable,
	}

	return s.repo.Update(ctx, id, profile, uniqueSkillIDs)
}

// GetWorker fetches a worker profile by ID, passing through ErrNotFound if the worker does not exist.
func (s *Service) GetWorker(ctx context.Context, id int64) (*WorkerProfile, error) {
	if id <= 0 {
		return nil, ErrNotFound
	}
	return s.repo.GetByID(ctx, id)
}

// GetWorkerContact returns the contact information for a worker profile.
func (s *Service) GetWorkerContact(ctx context.Context, id int64) (*ContactInfo, error) {
	if id <= 0 {
		return nil, ErrNotFound
	}
	profile, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if profile.Phone == nil || *profile.Phone == "" {
		return nil, errors.New("contact phone unavailable")
	}

	return &ContactInfo{
		Phone:       *profile.Phone,
		WhatsAppURL: FormatWhatsAppURL(*profile.Phone),
	}, nil
}

// ListWorkers validates search filter lengths and fetches matching worker profiles from the repository.
func (s *Service) ListWorkers(ctx context.Context, filters WorkerFilters) ([]WorkerProfile, error) {
	filters.Trade = strings.TrimSpace(filters.Trade)
	if len(filters.Trade) > maxTradeFilterLength {
		return nil, fmt.Errorf("%w: trade filter exceeds maximum length of %d characters", ErrValidation, maxTradeFilterLength)
	}

	filters.Location = strings.TrimSpace(filters.Location)
	if len(filters.Location) > maxLocationFilterLength {
		return nil, fmt.Errorf("%w: location filter exceeds maximum length of %d characters", ErrValidation, maxLocationFilterLength)
	}

	return s.repo.List(ctx, filters)
}

// ListSkills returns all available trade skills.
func (s *Service) ListSkills(ctx context.Context) ([]Skill, error) {
	return s.repo.ListSkills(ctx)
}
