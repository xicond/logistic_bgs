package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"logistic_bgs/pkg/auth"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/middleware"
	"logistic_bgs/pkg/models"
	v1 "logistic_bgs/pkg/proto/v1"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestApp(t *testing.T) (*config.Config, *database.DBInstance, *jwt.JWTService, *auth.AuthGRPCServer, *auth.AuthHandler) {
	gin.SetMode(gin.TestMode)
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "auth_pkg_test.db")

	dbInstance, err := database.Connect(cfg)
	require.NoError(t, err)

	jwtService, err := jwt.NewJWTService(cfg)
	require.NoError(t, err)

	grpcServer := auth.NewAuthGRPCServer(dbInstance, jwtService, nil)
	authHandler := auth.NewAuthHandler(dbInstance, jwtService)
	return cfg, dbInstance, jwtService, grpcServer, authHandler
}

func TestAuthGRPCServer_Validate(t *testing.T) {
	_, _, jwtService, grpcServer, _ := setupTestApp(t)
	ctx := context.Background()

	user := &models.User{
		ID:       1,
		Username: "admin",
		Role:     "Admin",
	}
	tokenPair, err := jwtService.GenerateTokenPair(user)
	require.NoError(t, err)

	t.Run("Valid Token without prefix", func(t *testing.T) {
		resp, err := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: tokenPair.AccessToken,
		})
		require.NoError(t, err)
		assert.True(t, resp.Valid)
		assert.Equal(t, uint64(1), resp.UserId)
		assert.Greater(t, resp.ExpiresIn, int64(0))
		assert.NotNil(t, resp.Permissions)
		assert.Nil(t, resp.Errors)
	})

	t.Run("Valid Token with Bearer prefix", func(t *testing.T) {
		resp, err := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: "Bearer " + tokenPair.AccessToken,
		})
		require.NoError(t, err)
		assert.True(t, resp.Valid)
		assert.Equal(t, uint64(1), resp.UserId)
		assert.Greater(t, resp.ExpiresIn, int64(0))
	})

	t.Run("Empty Token", func(t *testing.T) {
		resp, err := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: "",
		})
		require.NoError(t, err)
		assert.False(t, resp.Valid)
		assert.Equal(t, uint64(0), resp.UserId)
		assert.NotNil(t, resp.Errors)
	})

	t.Run("Invalid Token string", func(t *testing.T) {
		resp, err := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: "invalid.jwt.token",
		})
		require.NoError(t, err)
		assert.False(t, resp.Valid)
		assert.NotNil(t, resp.Errors)
	})

	t.Run("Nil Request", func(t *testing.T) {
		resp, err := grpcServer.Validate(ctx, nil)
		require.NoError(t, err)
		assert.False(t, resp.Valid)
	})

	t.Run("Context Cancelled", func(t *testing.T) {
		canceledCtx, cancel := context.WithCancel(ctx)
		cancel()
		_, err := grpcServer.Validate(canceledCtx, &v1.ValidateRequest{
			AccessToken: tokenPair.AccessToken,
		})
		assert.Error(t, err)
	})

	t.Run("L1 In-Memory Caching", func(t *testing.T) {
		resp1, err1 := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: tokenPair.AccessToken,
		})
		require.NoError(t, err1)
		assert.True(t, resp1.Valid)

		resp2, err2 := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: tokenPair.AccessToken,
		})
		require.NoError(t, err2)
		assert.True(t, resp2.Valid)
		assert.Equal(t, resp1.UserId, resp2.UserId)
	})
}

func TestAuthHandler_LoginAndEndpoints(t *testing.T) {
	_, dbInstance, jwtService, _, authHandler := setupTestApp(t)

	r := gin.New()
	r.POST("/login", authHandler.Login)
	r.POST("/refresh", authHandler.RefreshToken)

	protected := r.Group("")
	protected.Use(middleware.AuthMiddleware(jwtService))
	{
		protected.GET("/me", authHandler.Me)
		protected.PATCH("/me", authHandler.UpdateProfile)
		protected.POST("/change-password", authHandler.ChangePassword)
		protected.POST("/logout", authHandler.Logout)
	}

	t.Run("Login Successful and Token Flow", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{
			"username": "admin",
			"password": "password",
		})
		req, _ := http.NewRequest(http.MethodPost, "/login", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp map[string]any
		err := json.Unmarshal(w.Body.Bytes(), &resp)
		require.NoError(t, err)
		data := resp["data"].(map[string]any)
		accessToken := data["access_token"].(string)
		refreshToken := data["refresh_token"].(string)

		// Test /me with gateway headers
		reqMe, _ := http.NewRequest(http.MethodGet, "/me", nil)
		reqMe.Header.Set("Authorization", "Bearer "+accessToken)
		reqMe.Header.Set("X-User-Id", "1")
		reqMe.Header.Set("X-User-Role", "Admin")
		reqMe.Header.Set("X-User-Name", "admin")
		wMe := httptest.NewRecorder()
		r.ServeHTTP(wMe, reqMe)
		assert.Equal(t, http.StatusOK, wMe.Code)

		// Test /refresh with refresh token
		refreshBody, _ := json.Marshal(map[string]string{
			"refresh_token": refreshToken,
		})
		reqRefresh, _ := http.NewRequest(http.MethodPost, "/refresh", bytes.NewBuffer(refreshBody))
		reqRefresh.Header.Set("Content-Type", "application/json")
		wRefresh := httptest.NewRecorder()
		r.ServeHTTP(wRefresh, reqRefresh)
		assert.Equal(t, http.StatusOK, wRefresh.Code)

		// Test /change-password
		pwdBody, _ := json.Marshal(map[string]string{
			"old_password":     "password",
			"new_password":     "newpassword123",
			"confirm_password": "newpassword123",
		})
		reqPwd, _ := http.NewRequest(http.MethodPost, "/change-password", bytes.NewBuffer(pwdBody))
		reqPwd.Header.Set("Authorization", "Bearer "+accessToken)
		reqPwd.Header.Set("X-User-Id", "1")
		reqPwd.Header.Set("X-User-Role", "Admin")
		reqPwd.Header.Set("X-User-Name", "admin")
		reqPwd.Header.Set("Content-Type", "application/json")
		wPwd := httptest.NewRecorder()
		r.ServeHTTP(wPwd, reqPwd)
		assert.Equal(t, http.StatusOK, wPwd.Code)

		// Test /logout
		reqLogout, _ := http.NewRequest(http.MethodPost, "/logout", nil)
		reqLogout.Header.Set("Authorization", "Bearer "+accessToken)
		reqLogout.Header.Set("X-User-Id", "1")
		reqLogout.Header.Set("X-User-Role", "Admin")
		reqLogout.Header.Set("X-User-Name", "admin")
		wLogout := httptest.NewRecorder()
		r.ServeHTTP(wLogout, reqLogout)
		assert.Equal(t, http.StatusOK, wLogout.Code)
	})

	_ = dbInstance
	_ = time.Second
}
