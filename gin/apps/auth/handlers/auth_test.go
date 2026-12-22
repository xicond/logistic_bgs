package handlers_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	authDatabase "logistic_bgs/apps/auth/database"
	"logistic_bgs/apps/auth/handlers"
	"logistic_bgs/apps/auth/models"
	"logistic_bgs/apps/auth/services"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	_ "logistic_bgs/pkg/database/sqlite"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/middleware"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestApp(t *testing.T) (*config.Config, *database.DBInstance, *jwt.JWTService, *services.AuthGRPCServer, *handlers.AuthHandler) {
	gin.SetMode(gin.TestMode)
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "auth_handler_test.db")

	dbInstance, err := database.Connect(cfg)
	require.NoError(t, err)

	err = authDatabase.AutoMigrate(context.Background(), dbInstance)
	require.NoError(t, err)

	jwtService, err := jwt.NewJWTService(cfg)
	require.NoError(t, err)

	grpcServer := services.NewAuthGRPCServer(dbInstance, jwtService, nil)
	authHandler := handlers.NewAuthHandler(dbInstance, jwtService)
	return cfg, dbInstance, jwtService, grpcServer, authHandler
}

func TestAuthHandler_Login_Success(t *testing.T) {
	_, _, _, _, authHandler := setupTestApp(t)

	r := gin.New()
	r.POST("/login", authHandler.Login)

	body := []byte(`{"username":"admin","password":"password"}`)
	req, _ := http.NewRequest(http.MethodPost, "/login", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp struct {
		Success bool                       `json:"success"`
		Data    handlers.LoginResponseData `json:"data"`
	}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.NotEmpty(t, resp.Data.AccessToken)
	assert.Empty(t, resp.Data.RefreshToken)
	assert.Equal(t, "admin", resp.Data.User.Username)
	assert.Contains(t, resp.Data.User.Menus, "users")
	assert.NotEmpty(t, resp.Data.User.Permissions)
	assert.NotContains(t, resp.Data.User.Permissions, "*")
	assert.Contains(t, resp.Data.User.Permissions, "client:read")
	assert.Contains(t, resp.Data.User.Permissions, "quotation:read")
	// Ensure no duplicates and no wildcard permissions in response
	seen := make(map[string]struct{}, len(resp.Data.User.Permissions))
	for _, p := range resp.Data.User.Permissions {
		assert.NotContains(t, p, "*")
		_, dup := seen[p]
		assert.False(t, dup, "duplicate permission: %s", p)
		seen[p] = struct{}{}
	}
	// Ensure raw JSON does not contain duplicate top-level data.permissions
	var rawResp struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &rawResp))
	_, hasTopLevelPerms := rawResp.Data["permissions"]
	assert.False(t, hasTopLevelPerms)
}

func TestAuthHandler_RefreshToken(t *testing.T) {
	_, dbInstance, jwtService, _, authHandler := setupTestApp(t)

	r := gin.New()
	r.POST("/refresh", authHandler.RefreshToken)

	// 1. Seed a refresh token directly since /login no longer returns refresh_token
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

	// 2. Refresh token
	refreshBody, _ := json.Marshal(map[string]string{
		"refresh_token": tokenPair.RefreshToken,
	})
	reqRefresh, _ := http.NewRequest(http.MethodPost, "/refresh", bytes.NewBuffer(refreshBody))
	reqRefresh.Header.Set("Content-Type", "application/json")
	wRefresh := httptest.NewRecorder()
	r.ServeHTTP(wRefresh, reqRefresh)

	assert.Equal(t, http.StatusOK, wRefresh.Code)
	var refreshResp struct {
		Success bool                       `json:"success"`
		Data    handlers.LoginResponseData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wRefresh.Body.Bytes(), &refreshResp))
	assert.True(t, refreshResp.Success)
	assert.NotEmpty(t, refreshResp.Data.AccessToken)
	assert.NotEqual(t, tokenPair.RefreshToken, refreshResp.Data.RefreshToken)
	assert.NotEmpty(t, refreshResp.Data.User.Permissions)
	assert.NotContains(t, refreshResp.Data.User.Permissions, "*")
	assert.Contains(t, refreshResp.Data.User.Permissions, "client:read")
	assert.Contains(t, refreshResp.Data.User.Permissions, "quotation:read")
}

func TestAuthHandler_Me(t *testing.T) {
	_, _, jwtService, _, authHandler := setupTestApp(t)

	r := gin.New()
	r.GET("/me", func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, uint(1))
		authHandler.Me(c)
	})

	req, _ := http.NewRequest(http.MethodGet, "/me", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	_ = jwtService
}
