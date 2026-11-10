package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"time"

	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/middleware"
	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/redis"
	"logistic_bgs/pkg/response"
	appValidator "logistic_bgs/pkg/validator"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"gorm.io/gorm"
)

var validate = validator.New()

var authValidator = func() *validator.Validate {
	v := validator.New()
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "-" {
			return ""
		}
		return name
	})
	return v
}()

// AuthHandler handles authentication-related HTTP endpoints including login,
// token refresh, profile queries, and session management.
type AuthHandler struct {
	dbInstance *database.DBInstance
	jwtService *jwt.JWTService
}

// NewAuthHandler constructs a new AuthHandler with database and JWT dependencies.
//
// Params:
//   - dbInstance: *database.DBInstance encapsulating the active database handle.
//   - jwtService: *jwt.JWTService handling RS256 token operations.
//
// Returns:
//   - *AuthHandler: initialized authentication handler instance.
func NewAuthHandler(dbInstance *database.DBInstance, jwtService *jwt.JWTService) *AuthHandler {
	return &AuthHandler{
		dbInstance: dbInstance,
		jwtService: jwtService,
	}
}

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

// LoginResponseData encapsulates issued access/refresh tokens, sanitized user info, and RBAC permissions.
type LoginResponseData struct {
	AccessToken  string   `json:"access_token"`
	RefreshToken string   `json:"refresh_token"`
	TokenType    string   `json:"token_type"`
	ExpiresIn    int64    `json:"expires_in"`
	User         *UserDTO `json:"user"`
	Roles        []string `json:"roles,omitempty"`
	Permissions  []string `json:"permissions"`
	Menus        []string `json:"menus,omitempty"`
}

// computeUserMenus calculates the accessible navigation menu tabs based on user permissions and roles.
func computeUserMenus(role string, roles []string, permissions []string) []string {
	menus := []string{"dashboard", "profile"}

	isAdmin := strings.EqualFold(role, "admin")
	for _, r := range roles {
		if strings.EqualFold(r, "admin") {
			isAdmin = true
			break
		}
	}

	hasPerm := func(targetSlug string) bool {
		if isAdmin {
			return true
		}
		for _, p := range permissions {
			if models.MatchPermission(p, targetSlug) {
				return true
			}
		}
		return false
	}

	if hasPerm("user_login:read") {
		menus = append(menus, "users", "rbac")
	}
	if hasPerm("client:read") {
		menus = append(menus, "clients")
	}
	if hasPerm("quotation:read") {
		menus = append(menus, "quotations")
	}
	if hasPerm("activity:read") {
		menus = append(menus, "activities")
	}
	if hasPerm("proforma:read") {
		menus = append(menus, "proforma")
	}
	if isAdmin {
		menus = append(menus, "diagnostics")
	}

	return menus
}

func (h *AuthHandler) buildUserDTOAndResponse(ctx context.Context, user *models.User) (*UserDTO, []string, []string, []string) {
	permissions, _ := h.dbInstance.GetUserPermissions(ctx, user.ID)
	roles, _ := h.dbInstance.GetUserRoles(ctx, user.ID)

	// Ensure user's primary role is accounted for in roles slice
	if len(roles) == 0 && user.Role != "" {
		roles = []string{user.Role}
	} else if user.Role != "" {
		hasPrimary := false
		for _, r := range roles {
			if strings.EqualFold(r, user.Role) {
				hasPrimary = true
				break
			}
		}
		if !hasPrimary {
			roles = append([]string{user.Role}, roles...)
		}
	}

	primaryRole := user.Role
	if primaryRole == "" && len(roles) > 0 {
		primaryRole = roles[0]
	}

	menus := computeUserMenus(primaryRole, roles, permissions)

	userDTO := &UserDTO{
		ID:          user.ID,
		Username:    user.Username,
		FullName:    user.FullName,
		Role:        primaryRole,
		Roles:       roles,
		Permissions: permissions,
		Menus:       menus,
	}

	return userDTO, roles, permissions, menus
}

// formatAuthValidationErrors groups validator.ValidationErrors into map[string][]string.
func formatAuthValidationErrors(err error) map[string][]string {
	errMap := make(map[string][]string)
	var valErrors validator.ValidationErrors
	if errors.As(err, &valErrors) {
		for _, v := range valErrors {
			fieldName := v.Field()
			var msg string
			switch v.Tag() {
			case "required":
				msg = fieldName + " is required"
			case "min":
				msg = fieldName + " must be at least " + v.Param() + " characters"
			case "max":
				msg = fieldName + " must not exceed " + v.Param() + " characters"
			case "eqfield":
				msg = fieldName + " must match new_password"
			default:
				msg = fieldName + " failed validation on " + v.Tag()
			}
			errMap[fieldName] = append(errMap[fieldName], msg)
		}
		return errMap
	}
	errMap["request"] = []string{err.Error()}
	return errMap
}

// formatValidationErrors formats validator errors into a structured slice
func formatValidationErrors(err error) []string {
	var valErrors validator.ValidationErrors
	if errors.As(err, &valErrors) {
		// Pre-allocate slice with capacity to minimize GC pressure
		errMessages := make([]string, 0, len(valErrors))
		for _, v := range valErrors {
			errMessages = append(errMessages, v.Field()+": failed validation on "+v.Tag())
		}
		return errMessages
	}
	return []string{err.Error()}
}

// hashToken computes a SHA-256 hex string for secure refresh token storage and lookup.
func hashToken(token string) string {
	hasher := sha256.New()
	hasher.Write([]byte(token))
	return hex.EncodeToString(hasher.Sum(nil))
}

// Login authenticates a user via username/password (supporting asymmetric RSA encryption),
// verifies credentials with bcrypt, and issues RS256 access and refresh token pairs.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *AuthHandler) Login(c *gin.Context) {
	ctx := c.Request.Context()

	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if err := validate.StructCtx(ctx, &req); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, "Validation failed", formatValidationErrors(err))
		return
	}

	// Determine plaintext password (supporting asymmetric RSA encryption)
	plainPassword := req.Password
	if req.EncryptedPassword != "" {
		decrypted, err := h.jwtService.DecryptAsymmetricPassword(req.EncryptedPassword)
		if err != nil {
			response.Error(c, http.StatusForbidden, "Failed to decrypt asymmetric credentials", err.Error())
			return
		}
		plainPassword = decrypted
	} else if len(req.Password) > 100 {
		// Attempt asymmetric decryption on base64 ciphertext
		if decrypted, err := h.jwtService.DecryptAsymmetricPassword(req.Password); err == nil {
			plainPassword = decrypted
		}
	}

	if plainPassword == "" {
		response.Error(c, http.StatusBadRequest, "Validation failed", []string{"password or encrypted_password is required"})
		return
	}

	// Fetch user by username with context cancellation support
	var user models.User
	if err := h.dbInstance.DB.WithContext(ctx).
		Where("username = ?", req.Username).
		First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, http.StatusForbidden, "Invalid credentials", "Username or password incorrect")
			return
		}
		response.Error(c, http.StatusInternalServerError, "Database error", err.Error())
		return
	}

	if !user.IsActive {
		response.Error(c, http.StatusForbidden, "Account deactivated", "Your account is not active")
		return
	}

	if !user.CheckPassword(plainPassword) {
		response.Error(c, http.StatusForbidden, "Invalid credentials", "Username or password incorrect")
		return
	}

	// Verify that user has an active role
	hasRole, err := h.dbInstance.UserHasActiveRole(ctx, user.ID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Database error", err.Error())
		return
	}
	if !hasRole {
		response.Error(c, http.StatusForbidden, "No active role", "Your account does not have an active role assigned")
		return
	}

	// Generate RS256 Token Pair (automatically caches access token in Redis)
	tokenPair, err := h.jwtService.GenerateTokenPair(&user, ctx)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to generate tokens", err.Error())
		return
	}

	// Store refresh token hash in DB with transaction
	tokenHash := hashToken(tokenPair.RefreshToken)
	err = h.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		refreshToken := models.RefreshToken{
			UserID:    user.ID,
			TokenHash: tokenHash,
			ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
			Revoked:   false,
		}
		return tx.Create(&refreshToken).Error
	})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to store session", err.Error())
		return
	}

	userDTO, roles, permissions, menus := h.buildUserDTOAndResponse(ctx, &user)

	response.Success(c, http.StatusOK, "Login successful", &LoginResponseData{
		AccessToken:  tokenPair.AccessToken,
		RefreshToken: tokenPair.RefreshToken,
		TokenType:    tokenPair.TokenType,
		ExpiresIn:    tokenPair.ExpiresIn,
		User:         userDTO,
		Roles:        roles,
		Permissions:  permissions,
		Menus:        menus,
	})
}

// RefreshToken validates an RS256 refresh token, checks for database revocation,
// and issues a rotated new token pair inside an atomic database transaction.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *AuthHandler) RefreshToken(c *gin.Context) {
	ctx := c.Request.Context()

	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", appValidator.FormatBindError(err))
		return
	}

	if err := validate.StructCtx(ctx, &req); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, "Validation failed", formatValidationErrors(err))
		return
	}

	// Validate RS256 token signature & claims
	claims, err := h.jwtService.ValidateRefreshToken(req.RefreshToken)
	if err != nil {
		response.Error(c, http.StatusForbidden, "Invalid or expired refresh token", err.Error())
		return
	}

	tokenHash := hashToken(req.RefreshToken)

	var storedToken models.RefreshToken
	if err := h.dbInstance.DB.WithContext(ctx).
		Where("token_hash = ? AND revoked = false AND expires_at > ?", tokenHash, time.Now()).
		First(&storedToken).Error; err != nil {
		response.Error(c, http.StatusForbidden, "Invalid or revoked refresh token", "Session expired or revoked")
		return
	}

	var user models.User
	if err := h.dbInstance.DB.WithContext(ctx).First(&user, claims.UserID).Error; err != nil {
		response.Error(c, http.StatusForbidden, "User not found", "Associated user account no longer exists")
		return
	}

	if !user.IsActive {
		response.Error(c, http.StatusForbidden, "Account deactivated", "Your account is not active")
		return
	}

	// Verify that user has an active role
	hasRole, err := h.dbInstance.UserHasActiveRole(ctx, user.ID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Database error", err.Error())
		return
	}
	if !hasRole {
		response.Error(c, http.StatusForbidden, "No active role", "Your account does not have an active role assigned")
		return
	}

	// Generate new token pair (automatically caches access token in Redis)
	newTokenPair, err := h.jwtService.GenerateTokenPair(&user, ctx)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to generate tokens", err.Error())
		return
	}

	// Rotate refresh token inside database transaction
	newTokenHash := hashToken(newTokenPair.RefreshToken)
	err = h.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Revoke old token
		if err := tx.Model(&storedToken).Update("revoked", true).Error; err != nil {
			return err
		}

		// Insert new token
		newRefreshToken := models.RefreshToken{
			UserID:    user.ID,
			TokenHash: newTokenHash,
			ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
			Revoked:   false,
		}
		return tx.Create(&newRefreshToken).Error
	})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to rotate refresh token", err.Error())
		return
	}

	userDTO, roles, permissions, menus := h.buildUserDTOAndResponse(ctx, &user)

	response.Success(c, http.StatusOK, "Token refreshed successfully", &LoginResponseData{
		AccessToken:  newTokenPair.AccessToken,
		RefreshToken: newTokenPair.RefreshToken,
		TokenType:    newTokenPair.TokenType,
		ExpiresIn:    newTokenPair.ExpiresIn,
		User:         userDTO,
		Roles:        roles,
		Permissions:  permissions,
		Menus:        menus,
	})
}

// Me retrieves the authenticated caller's profile details based on context claims.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *AuthHandler) Me(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get(middleware.ContextKeyUserID)
	if !exists {
		response.Error(c, http.StatusForbidden, "Forbidden", "User context missing")
		return
	}

	userID := userIDVal.(uint)

	var user models.User
	if err := h.dbInstance.DB.WithContext(ctx).First(&user, userID).Error; err != nil {
		response.Error(c, http.StatusNotFound, "User not found", err.Error())
		return
	}

	hasRole, err := h.dbInstance.UserHasActiveRole(ctx, user.ID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Database error", err.Error())
		return
	}
	if !hasRole {
		response.Error(c, http.StatusForbidden, "No active role", "Your account does not have an active role assigned")
		return
	}

	userDTO, _, _, _ := h.buildUserDTOAndResponse(ctx, &user)

	response.Success(c, http.StatusOK, "Profile retrieved", userDTO)
}

// Logout revokes all active refresh tokens associated with the authenticated user.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *AuthHandler) Logout(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get(middleware.ContextKeyUserID)
	if !exists {
		response.Error(c, http.StatusForbidden, "Forbidden", "User context missing")
		return
	}

	userID := userIDVal.(uint)

	// Revoke all refresh tokens for this user
	if err := h.dbInstance.DB.WithContext(ctx).
		Model(&models.RefreshToken{}).
		Where("user_id = ? AND revoked = false", userID).
		Update("revoked", true).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to revoke sessions", err.Error())
		return
	}

	// Remove access token from Redis cache
	tokenStr := strings.TrimSpace(c.GetHeader("Authorization"))
	if strings.HasPrefix(strings.ToLower(tokenStr), "bearer ") {
		tokenStr = strings.TrimSpace(tokenStr[7:])
	}
	if tokenStr == "" {
		tokenStr = strings.TrimSpace(c.GetHeader("X-Token"))
	}
	if tokenStr != "" {
		_ = redis.DeleteCachedJWT(ctx, tokenStr)
	}

	response.Success(c, http.StatusOK, "Logged out successfully", nil)
}

// ChangePassword handles password updates for the authenticated user.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	userIDVal, exists := c.Get(middleware.ContextKeyUserID)
	if !exists {
		response.Error(c, http.StatusForbidden, "Forbidden", "User context missing")
		return
	}
	userID := userIDVal.(uint)

	var req ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", map[string][]string{
			"body": {"Invalid request body payload"},
		})
		return
	}

	if err := authValidator.StructCtx(ctx, &req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", formatAuthValidationErrors(err))
		return
	}

	var user models.User
	if err := h.dbInstance.DB.WithContext(ctx).First(&user, userID).Error; err != nil {
		response.Error(c, http.StatusNotFound, "User not found", err.Error())
		return
	}

	// Verify old password
	if !user.CheckPassword(req.OldPassword) {
		response.ValidationError(c, http.StatusBadRequest, "Invalid credentials", map[string][]string{
			"old_password": {"Old password is incorrect"},
		})
		return
	}

	// Hash new password
	if err := user.SetPassword(req.NewPassword); err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to hash password", err.Error())
		return
	}

	// Update password_hash in DB
	if err := h.dbInstance.DB.WithContext(ctx).Model(&user).Update("password_hash", user.PasswordHash).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to update password", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Password changed successfully", nil)
}

// UpdateProfile updates authenticated user metadata such as FullName.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *AuthHandler) UpdateProfile(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get(middleware.ContextKeyUserID)
	if !exists {
		response.Error(c, http.StatusForbidden, "Forbidden", "User context missing")
		return
	}
	userID := userIDVal.(uint)

	var req UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if err := validate.StructCtx(ctx, &req); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, "Validation failed", formatValidationErrors(err))
		return
	}

	var user models.User
	if err := h.dbInstance.DB.WithContext(ctx).First(&user, userID).Error; err != nil {
		response.Error(c, http.StatusNotFound, "User not found", err.Error())
		return
	}

	updates := map[string]interface{}{}
	if req.FullName != "" {
		updates["full_name"] = req.FullName
		user.FullName = req.FullName
	}

	if len(updates) > 0 {
		if err := h.dbInstance.DB.WithContext(ctx).Model(&user).Updates(updates).Error; err != nil {
			response.Error(c, http.StatusInternalServerError, "Failed to update profile", err.Error())
			return
		}
	}

	userDTO, _, _, _ := h.buildUserDTOAndResponse(ctx, &user)
	response.Success(c, http.StatusOK, "Profile updated successfully", userDTO)
}

// DeleteAccount performs a soft delete on the authenticated user record via GORM.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *AuthHandler) DeleteAccount(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get(middleware.ContextKeyUserID)
	if !exists {
		response.Error(c, http.StatusForbidden, "Forbidden", "User context missing")
		return
	}
	userID := userIDVal.(uint)

	var user models.User
	if err := h.dbInstance.DB.WithContext(ctx).First(&user, userID).Error; err != nil {
		response.Error(c, http.StatusNotFound, "User not found", err.Error())
		return
	}

	// GORM soft-delete (sets deleted_at timestamp)
	if err := h.dbInstance.DB.WithContext(ctx).Delete(&user).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to soft-delete account", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Account soft-deleted successfully", nil)
}
