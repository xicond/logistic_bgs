package services_test

import (
	"context"
	"path/filepath"
	"testing"

	authDatabase "logistic_bgs/apps/auth/database"
	"logistic_bgs/apps/auth/models"
	"logistic_bgs/apps/auth/services"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	_ "logistic_bgs/pkg/database/sqlite"
	"logistic_bgs/pkg/jwt"
	v1 "logistic_bgs/pkg/proto/v1"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestDB(t *testing.T) (*database.DBInstance, *jwt.JWTService) {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "auth_svc_test.db")

	dbInstance, err := database.Connect(cfg)
	require.NoError(t, err)

	err = authDatabase.AutoMigrate(context.Background(), dbInstance)
	require.NoError(t, err)

	jwtService, err := jwt.NewJWTService(cfg)
	require.NoError(t, err)

	return dbInstance, jwtService
}

func TestAuthGRPCServer_Validate(t *testing.T) {
	dbInstance, jwtService := setupTestDB(t)
	grpcServer := services.NewAuthGRPCServer(dbInstance, jwtService, nil)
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
		assert.Contains(t, resp.Permissions, "*")
	})

	t.Run("Valid Token with Bearer prefix", func(t *testing.T) {
		resp, err := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: "Bearer " + tokenPair.AccessToken,
		})
		require.NoError(t, err)
		assert.True(t, resp.Valid)
		assert.Equal(t, uint64(1), resp.UserId)
	})

	t.Run("Empty Token", func(t *testing.T) {
		resp, err := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: "",
		})
		require.NoError(t, err)
		assert.False(t, resp.Valid)
		assert.Contains(t, resp.Errors, "access_token")
	})

	t.Run("Invalid Token", func(t *testing.T) {
		resp, err := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: "invalid.jwt.token",
		})
		require.NoError(t, err)
		assert.False(t, resp.Valid)
		assert.Contains(t, resp.Errors, "access_token")
	})

	t.Run("Deleted User Rejected", func(t *testing.T) {
		deletedUser := models.User{
			Username: "temp_deleted_user",
			FullName: "Temp Deleted",
			Role:     "User",
			IsActive: true,
		}
		require.NoError(t, deletedUser.SetPassword("password123"))
		require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&deletedUser).Error)

		deletedTokenPair, err := jwtService.GenerateTokenPair(&deletedUser)
		require.NoError(t, err)

		// Active before delete
		respBefore, err := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: deletedTokenPair.AccessToken,
		})
		require.NoError(t, err)
		assert.True(t, respBefore.Valid)

		// Soft-delete user -> Validate must reject token immediately
		require.NoError(t, dbInstance.DB.WithContext(ctx).Delete(&deletedUser).Error)
		respAfter, err := grpcServer.Validate(ctx, &v1.ValidateRequest{
			AccessToken: deletedTokenPair.AccessToken,
		})
		require.NoError(t, err)
		assert.False(t, respAfter.Valid)
	})
}
