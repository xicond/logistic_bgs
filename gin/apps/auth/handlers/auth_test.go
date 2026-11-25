package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	authDatabase "logistic_bgs/apps/auth/database"
	"logistic_bgs/apps/auth/handlers"
	"logistic_bgs/apps/auth/services"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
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
	assert.NotEmpty(t, resp.Data.RefreshToken)
	assert.Equal(t, "admin", resp.Data.User.Username)
	assert.Contains(t, resp.Data.User.Menus, "users")
}

func TestAuthHandler_RefreshToken(t *testing.T) {
	_, _, _, _, authHandler := setupTestApp(t)

	r := gin.New()
	r.POST("/login", authHandler.Login)
	r.POST("/refresh", authHandler.RefreshToken)

	// 1. Login to obtain refresh token
	loginBody := []byte(`{"username":"admin","password":"password"}`)
	reqLogin, _ := http.NewRequest(http.MethodPost, "/login", bytes.NewBuffer(loginBody))
	reqLogin.Header.Set("Content-Type", "application/json")
	wLogin := httptest.NewRecorder()
	r.ServeHTTP(wLogin, reqLogin)

	var loginResp struct {
		Success bool                       `json:"success"`
		Data    handlers.LoginResponseData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wLogin.Body.Bytes(), &loginResp))

	// 2. Refresh token
	refreshBody, _ := json.Marshal(map[string]string{
		"refresh_token": loginResp.Data.RefreshToken,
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
	assert.NotEqual(t, loginResp.Data.RefreshToken, refreshResp.Data.RefreshToken)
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
