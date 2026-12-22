package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"time"

	"logistic_bgs/apps/auth/dtos"
	"logistic_bgs/apps/auth/models"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/middleware"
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
func NewAuthHandler(dbInstance *database.DBInstance, jwtService *jwt.JWTService) *AuthHandler {
	return &AuthHandler{
		dbInstance: dbInstance,
		jwtService: jwtService,
	}
}

// LoginResponseData encapsulates issued access/refresh tokens and sanitized user info (with roles, leaf permissions, and menus).
type LoginResponseData struct {
	AccessToken  string        `json:"access_token"`
	RefreshToken string        `json:"refresh_token,omitempty"`
	TokenType    string        `json:"token_type"`
	ExpiresIn    int64         `json:"expires_in"`
	User         *dtos.UserDTO `json:"user"`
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

// resolveLeafPermissions expands any wildcard permissions (* or resource:*) and deduplicates
// against all concrete lowest-level permissions stored in the permissions table.
func (h *AuthHandler) resolveLeafPermissions(ctx context.Context, rawPerms []string, isAdmin bool) []string {
	var allLeafPerms []string
	if err := h.dbInstance.DB.WithContext(ctx).
		Table("permissions").
		Where("action <> ? AND slug <> ? AND slug NOT LIKE ?", "all", "*", "%:*").
		Order("id ASC").
		Pluck("slug", &allLeafPerms).Error; err != nil {
		// Fallback to non-wildcard raw permissions if DB query fails
		seen := make(map[string]struct{}, len(rawPerms))
		res := make([]string, 0, len(rawPerms))
		for _, p := range rawPerms {
			if p == "*" || strings.HasSuffix(p, ":*") {
				continue
			}
			if _, ok := seen[p]; !ok {
				seen[p] = struct{}{}
				res = append(res, p)
			}
		}
		return res
	}

	hasWildcardAll := isAdmin
	if !hasWildcardAll {
		for _, p := range rawPerms {
			if p == "*" {
				hasWildcardAll = true
				break
			}
		}
	}

	seen := make(map[string]struct{}, len(allLeafPerms))
	resolved := make([]string, 0, len(allLeafPerms))
	for _, leaf := range allLeafPerms {
		if _, ok := seen[leaf]; ok {
			continue
		}
		if hasWildcardAll {
			seen[leaf] = struct{}{}
			resolved = append(resolved, leaf)
			continue
		}
		for _, p := range rawPerms {
			if models.MatchPermission(p, leaf) {
				seen[leaf] = struct{}{}
				resolved = append(resolved, leaf)
				break
			}
		}
	}
	return resolved
}

func (h *AuthHandler) buildUserDTOAndResponse(ctx context.Context, user *models.User) *dtos.UserDTO {
	rawPermissions, _ := h.dbInstance.GetUserPermissions(ctx, user.ID)
	roles, _ := h.dbInstance.GetUserRoles(ctx, user.ID)

	primaryRole := ""
	isAdmin := strings.EqualFold(user.Role, "admin")
	if len(roles) > 0 {
		primaryRole = roles[0]
		for _, r := range roles {
			if strings.EqualFold(r, "admin") {
				isAdmin = true
			}
			if strings.EqualFold(r, user.Role) {
				primaryRole = r
			}
		}
	}

	permissions := h.resolveLeafPermissions(ctx, rawPermissions, isAdmin)
	menus := computeUserMenus(primaryRole, roles, permissions)

	return &dtos.UserDTO{
		ID:          user.ID,
		Username:    user.Username,
		FullName:    user.FullName,
		Role:        primaryRole,
		Roles:       roles,
		Permissions: permissions,
		Menus:       menus,
	}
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

// Login authenticates a user via username/password, verifies credentials with bcrypt, and issues token pairs.
func (h *AuthHandler) Login(c *gin.Context) {
	ctx := c.Request.Context()

	var req dtos.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if err := validate.StructCtx(ctx, &req); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, "Validation failed", formatValidationErrors(err))
		return
	}

	plainPassword := req.Password
	if req.EncryptedPassword != "" {
		decrypted, err := h.jwtService.DecryptAsymmetricPassword(req.EncryptedPassword)
		if err != nil {
			response.Error(c, http.StatusForbidden, "Failed to decrypt asymmetric credentials", err.Error())
			return
		}
		plainPassword = decrypted
	} else if len(req.Password) > 100 {
		if decrypted, err := h.jwtService.DecryptAsymmetricPassword(req.Password); err == nil {
			plainPassword = decrypted
		}
	}

	if plainPassword == "" {
		response.Error(c, http.StatusBadRequest, "Validation failed", []string{"password or encrypted_password is required"})
		return
	}

	var user models.User
	if err := h.dbInstance.DB.WithContext(ctx).
		Where("username = ?", req.Username).
		First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, http.StatusForbidden, "Username or password incorrect", "Invalid credentials")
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
		response.Error(c, http.StatusForbidden, "Username or password incorrect", "Invalid credentials")
		return
	}

	activeRoles, err := h.dbInstance.GetUserRoles(ctx, user.ID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Database error", err.Error())
		return
	}
	if len(activeRoles) == 0 {
		response.Error(c, http.StatusForbidden, "No active role", "Your account does not have an active role assigned")
		return
	}

	user.Role = activeRoles[0]
	for _, r := range activeRoles {
		if strings.EqualFold(r, user.Role) {
			user.Role = r
			break
		}
	}

	tokenPair, err := h.jwtService.GenerateTokenPair(&user, ctx)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to generate tokens", err.Error())
		return
	}

	// Commented out refresh token persistence & delivery on login (planned migration to WebAuthn remember-me).
	// tokenHash := hashToken(tokenPair.RefreshToken)
	// err = h.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
	// 	refreshToken := models.RefreshToken{
	// 		UserID:    user.ID,
	// 		TokenHash: tokenHash,
	// 		ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
	// 		Revoked:   false,
	// 	}
	// 	return tx.Create(&refreshToken).Error
	// })
	// if err != nil {
	// 	response.Error(c, http.StatusInternalServerError, "Failed to store session", err.Error())
	// 	return
	// }

	userDTO := h.buildUserDTOAndResponse(ctx, &user)

	response.Success(c, http.StatusOK, "Login successful", &LoginResponseData{
		AccessToken: tokenPair.AccessToken,
		// RefreshToken: tokenPair.RefreshToken,
		TokenType: tokenPair.TokenType,
		ExpiresIn: tokenPair.ExpiresIn,
		User:      userDTO,
	})
}

// RefreshToken validates an RS256 refresh token and rotates new token pair.
func (h *AuthHandler) RefreshToken(c *gin.Context) {
	ctx := c.Request.Context()

	var req dtos.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", appValidator.FormatBindError(err))
		return
	}

	if err := validate.StructCtx(ctx, &req); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, "Validation failed", formatValidationErrors(err))
		return
	}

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

	activeRoles, err := h.dbInstance.GetUserRoles(ctx, user.ID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Database error", err.Error())
		return
	}
	if len(activeRoles) == 0 {
		response.Error(c, http.StatusForbidden, "No active role", "Your account does not have an active role assigned")
		return
	}

	user.Role = activeRoles[0]
	for _, r := range activeRoles {
		if strings.EqualFold(r, user.Role) {
			user.Role = r
			break
		}
	}

	newTokenPair, err := h.jwtService.GenerateTokenPair(&user, ctx)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to generate tokens", err.Error())
		return
	}

	newTokenHash := hashToken(newTokenPair.RefreshToken)
	err = h.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&storedToken).Update("revoked", true).Error; err != nil {
			return err
		}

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

	userDTO := h.buildUserDTOAndResponse(ctx, &user)

	response.Success(c, http.StatusOK, "Token refreshed successfully", &LoginResponseData{
		AccessToken:  newTokenPair.AccessToken,
		RefreshToken: newTokenPair.RefreshToken,
		TokenType:    newTokenPair.TokenType,
		ExpiresIn:    newTokenPair.ExpiresIn,
		User:         userDTO,
	})
}

// Me retrieves the authenticated caller's profile details based on context claims.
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

	userDTO := h.buildUserDTOAndResponse(ctx, &user)

	response.Success(c, http.StatusOK, "Profile retrieved", userDTO)
}

// extractBearerToken extracts the raw JWT access token from Authorization or X-Token headers.
func extractBearerToken(c *gin.Context) string {
	tokenStr := strings.TrimSpace(c.GetHeader("Authorization"))
	if strings.HasPrefix(strings.ToLower(tokenStr), "bearer ") {
		tokenStr = strings.TrimSpace(tokenStr[7:])
	}
	if tokenStr == "" {
		tokenStr = strings.TrimSpace(c.GetHeader("X-Token"))
	}
	return tokenStr
}

// Logout revokes all active refresh tokens associated with the authenticated user.
func (h *AuthHandler) Logout(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get(middleware.ContextKeyUserID)
	if !exists {
		response.Error(c, http.StatusForbidden, "Forbidden", "User context missing")
		return
	}

	userID := userIDVal.(uint)

	if err := h.dbInstance.DB.WithContext(ctx).
		Model(&models.RefreshToken{}).
		Where("user_id = ? AND revoked = false", userID).
		Update("revoked", true).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to revoke sessions", err.Error())
		return
	}

	if tokenStr := extractBearerToken(c); tokenStr != "" {
		_ = redis.DeleteCachedJWT(ctx, tokenStr)
	}

	response.Success(c, http.StatusOK, "Logged out successfully", nil)
}

// ChangePassword handles password updates for the authenticated user.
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

	var req dtos.ChangePasswordRequest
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

	if !user.CheckPassword(req.OldPassword) {
		response.ValidationError(c, http.StatusBadRequest, "Invalid credentials", map[string][]string{
			"old_password": {"Old password is incorrect"},
		})
		return
	}

	if err := user.SetPassword(req.NewPassword); err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to hash password", err.Error())
		return
	}

	if err := h.dbInstance.DB.WithContext(ctx).Model(&user).Update("password_hash", user.PasswordHash).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to update password", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Password changed successfully", nil)
}

// UpdateProfile updates authenticated user metadata such as FullName.
func (h *AuthHandler) UpdateProfile(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get(middleware.ContextKeyUserID)
	if !exists {
		response.Error(c, http.StatusForbidden, "Forbidden", "User context missing")
		return
	}
	userID := userIDVal.(uint)

	var req dtos.UpdateProfileRequest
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

	userDTO := h.buildUserDTOAndResponse(ctx, &user)
	response.Success(c, http.StatusOK, "Profile updated successfully", userDTO)
}

// DeleteAccount performs a soft delete on the authenticated user record via GORM,
// revokes active refresh tokens, and invalidates cached JWTs across services.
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

	if err := h.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&models.RefreshToken{}).Error; err != nil {
			return err
		}
		return tx.Delete(&user).Error
	}); err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to soft-delete account", err.Error())
		return
	}

	if tokenStr := extractBearerToken(c); tokenStr != "" {
		_ = redis.DeleteCachedJWT(ctx, tokenStr)
	}
	_ = redis.InvalidateUserJWT(ctx, userID)

	response.Success(c, http.StatusOK, "Account soft-deleted successfully", nil)
}
