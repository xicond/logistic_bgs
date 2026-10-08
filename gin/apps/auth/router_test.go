package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/services"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestApp(t *testing.T) (*config.Config, *database.DBInstance, *jwt.JWTService, *services.AuthGRPCServer) {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "auth_test.db")

	dbInstance, err := database.Connect(cfg)
	require.NoError(t, err)

	jwtService, err := jwt.NewJWTService(cfg)
	require.NoError(t, err)

	grpcServer := services.NewAuthGRPCServer(dbInstance, jwtService, nil)
	return cfg, dbInstance, jwtService, grpcServer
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
