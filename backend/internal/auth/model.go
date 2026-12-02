package auth

import "time"

// Role constants
const (
	RoleClient = "client"
	RoleWorker = "worker"
	RoleAdmin  = "admin"
)

// ValidationError represents a field-specific validation failure.
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"error"`
}

func (v *ValidationError) Error() string {
	return v.Message
}

// User represents an account in the users table.
type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	PasswordHash string    `json:"-"`
	FullName     string    `json:"full_name"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}

// SafeUser represents the public/safe user object without sensitive fields.
type SafeUser struct {
	ID       int64  `json:"id"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Role     string `json:"role"`
}

// Safe returns the SafeUser representation of a User.
func (u *User) Safe() SafeUser {
	return SafeUser{
		ID:       u.ID,
		FullName: u.FullName,
		Email:    u.Email,
		Phone:    u.Phone,
		Role:     u.Role,
	}
}

// RegisterInput holds user registration input.
type RegisterInput struct {
	FullName string `json:"full_name"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

// RegisterClientInput holds input for client registration (POST /api/register).
type RegisterClientInput struct {
	FullName string `json:"full_name"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// RegisterWorkerInput holds input for worker registration (POST /api/register/worker).
type RegisterWorkerInput struct {
	FullName        string  `json:"full_name"`
	Phone           string  `json:"phone"`
	Email           string  `json:"email"`
	Password        string  `json:"password"`
	Bio             *string `json:"bio"`
	LocationArea    string  `json:"location_area"`
	YearsExperience *int16  `json:"years_experience"`
	SkillIDs        []int64 `json:"skill_ids"`
}

// RegisterResponse holds the response payload for registration endpoints.
type RegisterResponse struct {
	ID       int64  `json:"id"`
	WorkerID *int64 `json:"worker_id"`
}

// AuthUserResponse represents the response format for GET /api/auth/me.
type AuthUserResponse struct {
	ID         int64  `json:"id"`
	FullName   string `json:"full_name"`
	Email      string `json:"email"`
	Role       string `json:"role"`
	WorkerID   *int64 `json:"worker_id"`
	IsVerified bool   `json:"is_verified"`
}

// LoginInput holds user login input.
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
