package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	authDatabase "logistic_bgs/apps/auth/database"
	"logistic_bgs/apps/auth/models"
	"logistic_bgs/apps/auth/services"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	_ "logistic_bgs/pkg/database/sqlite"
	"logistic_bgs/pkg/jwt"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestApp(t *testing.T) (*config.Config, *database.DBInstance, *jwt.JWTService, *services.AuthGRPCServer) {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "auth_test.db")

	dbInstance, err := database.Connect(cfg)
	require.NoError(t, err)

	err = authDatabase.AutoMigrate(context.Background(), dbInstance)
	require.NoError(t, err)

	jwtService, err := jwt.NewJWTService(cfg)
	require.NoError(t, err)

	grpcServer := services.NewAuthGRPCServer(dbInstance, jwtService, nil)
	return cfg, dbInstance, jwtService, grpcServer
}

func setTestAuth(req *http.Request, token string) {
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-User-Id", "1")
	req.Header.Set("X-User-Role", "Admin")
	req.Header.Set("X-User-Name", "admin")
}

func TestRouter_ValidateEndpoint(t *testing.T) {
	cfg, dbInstance, jwtService, grpcServer := setupTestApp(t)
	router := SetupRouter(cfg, dbInstance, jwtService, nil, grpcServer)

	// Create valid user token
	user := &models.User{
		ID:       1,
		Username: "admin",
		Role:     "Admin",
	}
	tokenPair, err := jwtService.GenerateTokenPair(user)
	require.NoError(t, err)

	t.Run("POST /v1/auth/validate - Valid Token", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{
			"access_token": tokenPair.AccessToken,
		})
		req, _ := http.NewRequest(http.MethodPost, "/v1/auth/validate", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp map[string]any
		err := json.Unmarshal(w.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.Equal(t, true, resp["valid"])
		assert.Equal(t, "1", resp["user_id"])
		assert.NotNil(t, resp["permissions"])
	})

	t.Run("POST /v1/auth/validate - Invalid Token", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{
			"access_token": "invalid.jwt.token",
		})
		req, _ := http.NewRequest(http.MethodPost, "/v1/auth/validate", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp map[string]any
		err := json.Unmarshal(w.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.Equal(t, false, resp["valid"])
		assert.NotNil(t, resp["errors"])
	})

	t.Run("POST /api/v1/auth/validate - Alias Prefix", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{
			"access_token": tokenPair.AccessToken,
		})
		req, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/validate", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp map[string]any
		err := json.Unmarshal(w.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.Equal(t, true, resp["valid"])
	})
}

func TestAuthFlow(t *testing.T) {
	cfg, dbInstance, jwtService, grpcServer := setupTestApp(t)
	router := SetupRouter(cfg, dbInstance, jwtService, nil, grpcServer)

	// 1. Invalid Login
	invalidBody, _ := json.Marshal(map[string]string{
		"username": "wronguser",
		"password": "wrongpassword",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(invalidBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)

	// 2. Successful Login with seeded admin
	validBody, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "password",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(validBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)

	var loginRes struct {
		Success bool `json:"success"`
		Data    struct {
			AccessToken string `json:"access_token"`
			User        struct {
				Permissions []string `json:"permissions"`
			} `json:"user"`
		} `json:"data"`
	}
	err := json.Unmarshal(w.Body.Bytes(), &loginRes)
	require.NoError(t, err)
	assert.NotEmpty(t, loginRes.Data.AccessToken)
	assert.NotEmpty(t, loginRes.Data.User.Permissions)
	assert.NotContains(t, loginRes.Data.User.Permissions, "*")

	accessToken := loginRes.Data.AccessToken
	// Seed a refresh token directly since /login no longer returns refresh_token
	var adminUser models.User
	require.NoError(t, dbInstance.DB.Where("username = ?", "admin").First(&adminUser).Error)
	tokenPair, err := jwtService.GenerateTokenPair(&adminUser, context.Background())
	require.NoError(t, err)
	sum := sha256.Sum256([]byte(tokenPair.RefreshToken))
	require.NoError(t, dbInstance.DB.Create(&models.RefreshToken{
		UserID:    adminUser.ID,
		TokenHash: hex.EncodeToString(sum[:]),
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
		Revoked:   false,
	}).Error)
	refreshToken := tokenPair.RefreshToken

	// 3. Forbidden access to /api/v1/auth/me without token
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusForbidden, w.Code)

	// 4. Authorized access to /api/v1/auth/me with Bearer token
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	setTestAuth(req, accessToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	// 5. Refresh token flow
	refreshBody, _ := json.Marshal(map[string]string{
		"refresh_token": refreshToken,
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewBuffer(refreshBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var refreshRes struct {
		Success bool `json:"success"`
		Data    struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	err = json.Unmarshal(w.Body.Bytes(), &refreshRes)
	require.NoError(t, err)
	assert.NotEmpty(t, refreshRes.Data.AccessToken)

	// 6. Logout
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	setTestAuth(req, refreshRes.Data.AccessToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestChangePassword(t *testing.T) {
	cfg, dbInstance, jwtService, grpcServer := setupTestApp(t)
	router := SetupRouter(cfg, dbInstance, jwtService, nil, grpcServer)

	// Step 1: Login to get token
	loginBody, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "password",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(loginBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var loginRes struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginRes)
	token := loginRes.Data.AccessToken

	// Step 2: Forbidden change password (no token) -> 403
	chReq, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewBuffer([]byte(`{}`)))
	chReq.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, chReq)
	assert.Equal(t, http.StatusForbidden, w.Code)

	// Step 3: Validation failure (mismatched password) -> 400
	mismatchBody, _ := json.Marshal(map[string]string{
		"old_password":     "password",
		"new_password":     "newsecret123",
		"confirm_password": "differentpassword",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewBuffer(mismatchBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// Step 4: Invalid old password -> 400
	wrongOldBody, _ := json.Marshal(map[string]string{
		"old_password":     "wrongoldpass",
		"new_password":     "newsecret123",
		"confirm_password": "newsecret123",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewBuffer(wrongOldBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// Step 5: Successful password change -> 200
	validChangeBody, _ := json.Marshal(map[string]string{
		"old_password":     "password",
		"new_password":     "newsecretpass123",
		"confirm_password": "newsecretpass123",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewBuffer(validChangeBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	// Step 6: Verify login with old password fails
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(loginBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusForbidden, w.Code)

	// Step 7: Verify login with new password succeeds
	newLoginBody, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "newsecretpass123",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(newLoginBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRBACEndpoints(t *testing.T) {
	cfg, dbInstance, jwtService, grpcServer := setupTestApp(t)
	router := SetupRouter(cfg, dbInstance, jwtService, nil, grpcServer)

	// Create test role "Staff" and test user "staff_user"
	staffRole := models.Role{Name: "Staff", Description: "Support staff"}
	if err := dbInstance.DB.Create(&staffRole).Error; err != nil {
		t.Fatalf("Failed to create staff role: %v", err)
	}

	staffUser := models.User{Username: "staff_user", FullName: "Staff User", PasswordHash: "hashed", Role: "user"}
	if err := dbInstance.DB.Create(&staffUser).Error; err != nil {
		t.Fatalf("Failed to create staff user: %v", err)
	}

	// Step 1: Acquire valid Bearer access token for admin
	user := &models.User{ID: 1, Username: "admin", Role: "Admin"}
	tokenPair, err := jwtService.GenerateTokenPair(user)
	require.NoError(t, err)
	token := tokenPair.AccessToken

	// Step 2: GET /api/v1/roles
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/roles", nil)
	setTestAuth(req, token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for GET /api/v1/roles, got %d", w.Code)
	}

	// Step 3: GET /api/v1/permissions
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/permissions", nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for GET /api/v1/permissions, got %d", w.Code)
	}

	// Step 4: GET /api/v1/role-permissions
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/role-permissions", nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for GET /api/v1/role-permissions, got %d", w.Code)
	}

	// Step 5: POST /api/v1/role-permissions validation error (missing role_id)
	badRolePerm, _ := json.Marshal(map[string]interface{}{
		"permission_id": 1,
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/role-permissions", bytes.NewBuffer(badRolePerm))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 for invalid role permission payload, got %d", w.Code)
	}

	// Step 6: POST /api/v1/role-permissions assign role permission
	assignBody, _ := json.Marshal(map[string]interface{}{
		"role_id":       staffRole.ID,
		"permission_id": 1,
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/role-permissions", bytes.NewBuffer(assignBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK && w.Code != http.StatusCreated {
		t.Errorf("Expected 200/201 for assign role permission, got %d: %s", w.Code, w.Body.String())
	}

	// Step 7: POST /api/v1/role-permissions/sync batch sync
	syncRoleBody, _ := json.Marshal(map[string]interface{}{
		"role_id":        staffRole.ID,
		"permission_ids": []uint{1, 2},
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/role-permissions/sync", bytes.NewBuffer(syncRoleBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for sync role permissions, got %d: %s", w.Code, w.Body.String())
	}

	// Step 8: DELETE /api/v1/role-permissions/:role_id/:permission_id
	delRolePermURL := fmt.Sprintf("/api/v1/role-permissions/%d/1", staffRole.ID)
	req, _ = http.NewRequest(http.MethodDelete, delRolePermURL, nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for delete role permission, got %d: %s", w.Code, w.Body.String())
	}

	// Step 9: GET /api/v1/user-roles
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/user-roles", nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for GET /api/v1/user-roles, got %d", w.Code)
	}

	// Step 10: POST /api/v1/user-roles validation error
	badUserRole, _ := json.Marshal(map[string]interface{}{
		"user_id": 0,
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/user-roles", bytes.NewBuffer(badUserRole))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 for invalid user role payload, got %d", w.Code)
	}

	// Step 11: POST /api/v1/user-roles assign user role
	assignUserRoleBody, _ := json.Marshal(map[string]interface{}{
		"user_id": staffUser.ID,
		"role_id": staffRole.ID,
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/user-roles", bytes.NewBuffer(assignUserRoleBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK && w.Code != http.StatusCreated {
		t.Errorf("Expected 200/201 for assign user role, got %d: %s", w.Code, w.Body.String())
	}

	// Step 12: POST /api/v1/user-roles/sync batch sync
	syncUserRoleBody, _ := json.Marshal(map[string]interface{}{
		"user_id":  staffUser.ID,
		"role_ids": []uint{staffRole.ID},
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/user-roles/sync", bytes.NewBuffer(syncUserRoleBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for sync user roles, got %d: %s", w.Code, w.Body.String())
	}

	// Step 13: DELETE /api/v1/user-roles/:user_id/:role_id
	delUserRoleURL := fmt.Sprintf("/api/v1/user-roles/%d/%d", staffUser.ID, staffRole.ID)
	req, _ = http.NewRequest(http.MethodDelete, delUserRoleURL, nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for delete user role, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUserEndpoints(t *testing.T) {
	cfg, dbInstance, jwtService, grpcServer := setupTestApp(t)
	router := SetupRouter(cfg, dbInstance, jwtService, nil, grpcServer)

	// Step 1: Acquire valid Bearer access token for admin
	user := &models.User{ID: 1, Username: "admin", Role: "Admin"}
	tokenPair, err := jwtService.GenerateTokenPair(user)
	require.NoError(t, err)
	token := tokenPair.AccessToken

	// Fetch seeded Admin role
	var adminRole models.Role
	if err := dbInstance.DB.Where("name = ?", "Admin").First(&adminRole).Error; err != nil {
		t.Fatalf("Admin role not found: %v", err)
	}

	// 1. GET /api/v1/users - List users
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/users?page=1&limit=10", nil)
	setTestAuth(req, token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for list users, got %d: %s", w.Code, w.Body.String())
	}

	// 2. POST /api/v1/users - Validation error (short password)
	invalidBody, _ := json.Marshal(map[string]interface{}{
		"username": "tester",
		"password": "123", // too short (min=6)
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBuffer(invalidBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 for short password, got %d", w.Code)
	}

	// 3. POST /api/v1/users - Create valid user with roles
	createBody, _ := json.Marshal(map[string]interface{}{
		"username":  "john_doe",
		"password":  "Secret123!",
		"full_name": "John Doe",
		"role":      "manager",
		"is_active": true,
		"role_ids":  []uint{adminRole.ID},
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBuffer(createBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Expected 201 for create user, got %d: %s", w.Code, w.Body.String())
	}

	var createdUserResp struct {
		Data struct {
			ID       uint          `json:"id"`
			Username string        `json:"username"`
			Roles    []models.Role `json:"roles"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &createdUserResp)
	newUserID := createdUserResp.Data.ID
	if newUserID == 0 {
		t.Fatalf("Created user ID should not be 0")
	}
	if len(createdUserResp.Data.Roles) != 1 {
		t.Errorf("Expected 1 assigned role, got %d", len(createdUserResp.Data.Roles))
	}

	// 4. GET /api/v1/users/:id - Read user by ID
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/users/%d", newUserID), nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for get user by ID, got %d: %s", w.Code, w.Body.String())
	}

	// 5. PATCH /api/v1/users/:id - Update user
	newName := "John Updated"
	updateBody, _ := json.Marshal(map[string]interface{}{
		"full_name": newName,
	})
	req, _ = http.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", newUserID), bytes.NewBuffer(updateBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for update user, got %d: %s", w.Code, w.Body.String())
	}

	// 6. POST /api/v1/users/:id/roles - Assign user roles
	assignRolesBody, _ := json.Marshal(map[string]interface{}{
		"role_ids": []uint{adminRole.ID},
	})
	req, _ = http.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/users/%d/roles", newUserID), bytes.NewBuffer(assignRolesBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for assign roles, got %d: %s", w.Code, w.Body.String())
	}

	// 7. DELETE /api/v1/users/1 - Prohibit deleting admin user
	req, _ = http.NewRequest(http.MethodDelete, "/api/v1/users/1", nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 when attempting to delete admin user, got %d", w.Code)
	}

	// 8. DELETE /api/v1/users/:id - Delete created user
	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/users/%d", newUserID), nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for delete user, got %d: %s", w.Code, w.Body.String())
	}
}
