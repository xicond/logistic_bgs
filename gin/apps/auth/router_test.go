package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"logistic_bgs/pkg/auth"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestApp(t *testing.T) (*config.Config, *database.DBInstance, *jwt.JWTService, *auth.AuthGRPCServer) {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "auth_test.db")

	dbInstance, err := database.Connect(cfg)
	require.NoError(t, err)

	jwtService, err := jwt.NewJWTService(cfg)
	require.NoError(t, err)

	grpcServer := auth.NewAuthGRPCServer(dbInstance, jwtService, nil)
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
			AccessToken  string   `json:"access_token"`
			RefreshToken string   `json:"refresh_token"`
			Permissions  []string `json:"permissions"`
		} `json:"data"`
	}
	err := json.Unmarshal(w.Body.Bytes(), &loginRes)
	require.NoError(t, err)
	assert.NotEmpty(t, loginRes.Data.AccessToken)
	assert.NotEmpty(t, loginRes.Data.RefreshToken)
	assert.NotEmpty(t, loginRes.Data.Permissions)

	accessToken := loginRes.Data.AccessToken
	refreshToken := loginRes.Data.RefreshToken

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
