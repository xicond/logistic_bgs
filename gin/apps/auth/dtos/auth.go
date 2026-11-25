package dtos

// LoginRequest defines incoming credentials for authentication supporting either
// plaintext or RSA asymmetrically encrypted password ciphertext.
type LoginRequest struct {
	Username          string `json:"username" validate:"required,min=3,max=64"`
	Password          string `json:"password" validate:"omitempty"`
	EncryptedPassword string `json:"encrypted_password" validate:"omitempty"`
}

// UpdateProfileRequest defines the allowed user profile fields for PATCH updates.
type UpdateProfileRequest struct {
	FullName string `json:"full_name" validate:"omitempty,max=128"`
}

// ChangePasswordRequest defines validation rules for changing the authenticated user's password.
type ChangePasswordRequest struct {
	OldPassword     string `json:"old_password" validate:"required"`
	NewPassword     string `json:"new_password" validate:"required,min=6,max=100"`
	ConfirmPassword string `json:"confirm_password" validate:"required,eqfield=NewPassword"`
}

// RefreshRequest encapsulates the refresh token payload for session extension.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// UserDTO provides a sanitized public representation of a user account with RBAC permissions, roles, and accessible menus.
type UserDTO struct {
	ID          uint     `json:"id"`
	Username    string   `json:"username"`
	FullName    string   `json:"full_name"`
	Role        string   `json:"role"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
	Menus       []string `json:"menus"`
}
