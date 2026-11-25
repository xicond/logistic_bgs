package dtos

import (
	"time"

	"logistic_bgs/apps/auth/models"
)

// UserRequest defines payload validation for creating or modifying a user account.
type UserRequest struct {
	Username *string `json:"username" validate:"omitempty,min=3,max=64"`
	Password *string `json:"password" validate:"omitempty,min=6,max=72"`
	FullName *string `json:"full_name" validate:"omitempty,max=128"`
	Role     *string `json:"role" validate:"omitempty,max=32"`
	IsActive *bool   `json:"is_active" validate:"omitempty"`
	RoleIDs  *[]uint `json:"role_ids" validate:"omitempty,dive,db_exists=roles.id"`
}

// AssignUserRolesRequest defines payload validation for synchronizing user roles.
type AssignUserRolesRequest struct {
	RoleIDs []uint `json:"role_ids" validate:"required,min=1,dive,db_exists=roles.id"`
}

// UserFilter encapsulates filtering parameters for user queries.
type UserFilter struct {
	Search string
	Role   string
	Page   int
	Limit  int
}

// UserResponse represents a sanitized public user object with roles.
type UserResponse struct {
	ID        uint          `json:"id"`
	Username  string        `json:"username"`
	FullName  string        `json:"full_name"`
	Role      string        `json:"role"`
	IsActive  bool          `json:"is_active"`
	Roles     []models.Role `json:"roles"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

// UserPagination wraps paginated user list results with metadata.
type UserPagination struct {
	Total int64          `json:"total"`
	Page  int            `json:"page"`
	Limit int            `json:"limit"`
	Items []UserResponse `json:"items"`
}

// CreateUserDTO defines payload attributes for creating a user account.
type CreateUserDTO struct {
	Username string
	Password string
	FullName string
	Role     string
	IsActive bool
	RoleIDs  []uint
}

// UpdateUserDTO defines payload attributes for updating a user account.
type UpdateUserDTO struct {
	FullName *string
	Password *string
	Role     *string
	IsActive *bool
	RoleIDs  *[]uint
}
