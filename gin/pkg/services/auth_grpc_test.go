package services_test

import (
	"context"
	"testing"
	"time"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/models"
	v1 "logistic_bgs/pkg/proto/v1"
	"logistic_bgs/pkg/services"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthGRPCServer_Validate(t *testing.T) {
	dbInstance := setupTestDB(t)
	cfg := config.LoadTestConfig()
	jwtService, err := jwt.NewJWTService(cfg)
	require.NoError(t, err)

	grpcServer := services.NewAuthGRPCServer(dbInstance, jwtService, nil)
	ctx := context.Background()

	// 1. Create a user and generate a valid access token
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
		assert.NotNil(t, resp.Permissions)
		assert.Nil(t, resp.Errors)
	})

	t.Run("Empty Token", func(t *testing.T) {
		resp, err := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: "",
		})
		require.NoError(t, err)
		assert.False(t, resp.Valid)
		assert.Equal(t, uint64(0), resp.UserId)
		assert.Equal(t, int64(0), resp.ExpiresIn)
		assert.NotNil(t, resp.Errors)
		assert.Contains(t, resp.Errors, "access_token")
		assert.Contains(t, resp.Errors["access_token"].Errors, "access_token is required")
	})

	t.Run("Invalid Token string", func(t *testing.T) {
		resp, err := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: "invalid.jwt.token",
		})
		require.NoError(t, err)
		assert.False(t, resp.Valid)
		assert.Equal(t, uint64(0), resp.UserId)
		assert.Equal(t, int64(0), resp.ExpiresIn)
		assert.NotNil(t, resp.Errors)
		assert.Contains(t, resp.Errors, "access_token")
		assert.Contains(t, resp.Errors["access_token"].Errors, "invalid or expired token")
	})

	t.Run("Nil Request", func(t *testing.T) {
		resp, err := grpcServer.Validate(ctx, nil)
		require.NoError(t, err)
		assert.False(t, resp.Valid)
		assert.NotNil(t, resp.Errors)
		assert.Contains(t, resp.Errors, "access_token")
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

		start := time.Now()
		resp2, err2 := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: tokenPair.AccessToken,
		})
		duration := time.Since(start)
		require.NoError(t, err2)
		assert.True(t, resp2.Valid)
		assert.Equal(t, resp1.UserId, resp2.UserId)
		t.Logf("L1 cache retrieval duration: %v", duration)
	})
}
