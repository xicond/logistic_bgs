package handlers

import (
	"logistic_bgs/pkg/auth"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/jwt"
)

// AuthHandler type alias forwarding to pkg/auth for backward compatibility.
type AuthHandler = auth.AuthHandler

// Request/Response type aliases forwarding to pkg/auth for backward compatibility.
type (
	LoginRequest          = auth.LoginRequest
	UpdateProfileRequest  = auth.UpdateProfileRequest
	ChangePasswordRequest = auth.ChangePasswordRequest
	RefreshRequest        = auth.RefreshRequest
	UserDTO               = auth.UserDTO
	LoginResponseData     = auth.LoginResponseData
)

// NewAuthHandler constructs an AuthHandler via the isolated pkg/auth implementation.
func NewAuthHandler(dbInstance *database.DBInstance, jwtService *jwt.JWTService) *AuthHandler {
	return auth.NewAuthHandler(dbInstance, jwtService)
}
