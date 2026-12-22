package services_test

import (
	"context"
	"testing"
	"time"

	"logistic_bgs/apps/auth/dtos"
	"logistic_bgs/apps/auth/models"
	"logistic_bgs/apps/auth/services"
	"logistic_bgs/pkg/redis"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRBACService_CacheInvalidationOnRoleMutations(t *testing.T) {
	ctx := context.Background()
	dbInstance, _ := setupTestDB(t)
	svc := services.NewRBACService(dbInstance)

	perms, err := svc.ListPermissions(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, perms)

	perm1 := perms[0].ID
	var perm2 uint
	if len(perms) > 1 {
		perm2 = perms[1].ID
	} else {
		perm2 = perm1
	}

	roleName := "Finance"
	err = redis.SetRolePermissions(ctx, roleName, []string{"old:permission"}, 24*time.Hour)
	redisAvailable := err == nil && redis.GetClient() != nil && redis.IsAvailable()
	if redisAvailable {
		cached, _ := redis.GetRolePermissions(ctx, roleName)
		if cached == nil {
			redisAvailable = false
		} else {
			assert.Equal(t, []string{"old:permission"}, cached)
		}
	}

	roleReq := &dtos.RoleRequest{
		Name:          roleName,
		Description:   "Finance Department",
		PermissionIDs: &[]uint{perm1},
	}
	createdRole, err := svc.CreateRole(ctx, roleReq)
	require.NoError(t, err)
	require.NotNil(t, createdRole)
	assert.Equal(t, roleName, createdRole.Name)

	cachedAfterCreate, _ := redis.GetRolePermissions(ctx, roleName)
	assert.Nil(t, cachedAfterCreate)

	if redisAvailable {
		require.NoError(t, redis.SetRolePermissions(ctx, roleName, []string{"stale:perm"}, 24*time.Hour))
		cachedBeforeUpdate, _ := redis.GetRolePermissions(ctx, roleName)
		assert.Equal(t, []string{"stale:perm"}, cachedBeforeUpdate)
	}

	updateReq := &dtos.RoleRequest{
		Name:          roleName,
		Description:   "Updated Finance Dept",
		PermissionIDs: &[]uint{perm1, perm2},
	}
	updatedRole, err := svc.UpdateRole(ctx, createdRole.ID, updateReq)
	require.NoError(t, err)
	require.NotNil(t, updatedRole)

	cachedAfterUpdate, _ := redis.GetRolePermissions(ctx, roleName)
	assert.Nil(t, cachedAfterUpdate)

	newRoleName := "Accounting"
	_ = redis.SetRolePermissions(ctx, roleName, []string{"old:role:perm"}, 24*time.Hour)
	_ = redis.SetRolePermissions(ctx, newRoleName, []string{"new:role:perm"}, 24*time.Hour)

	renameReq := &dtos.RoleRequest{
		Name:          newRoleName,
		Description:   "Accounting Dept",
		PermissionIDs: &[]uint{perm2},
	}
	renamedRole, err := svc.UpdateRole(ctx, createdRole.ID, renameReq)
	require.NoError(t, err)
	require.NotNil(t, renamedRole)
	assert.Equal(t, newRoleName, renamedRole.Name)

	cachedOld, _ := redis.GetRolePermissions(ctx, roleName)
	assert.Nil(t, cachedOld)
	cachedNew, _ := redis.GetRolePermissions(ctx, newRoleName)
	assert.Nil(t, cachedNew)

	_ = redis.SetRolePermissions(ctx, newRoleName, []string{"delete:test"}, 24*time.Hour)
	err = svc.DeleteRole(ctx, createdRole.ID)
	require.NoError(t, err)

	cachedAfterDelete, _ := redis.GetRolePermissions(ctx, newRoleName)
	assert.Nil(t, cachedAfterDelete)
}

func TestRBACService_SoftDeleteRoleAndUserIsolation(t *testing.T) {
	ctx := context.Background()
	dbInstance, _ := setupTestDB(t)
	svc := services.NewRBACService(dbInstance)

	roleName := "QualityAssurance"
	createdRole, err := svc.CreateRole(ctx, &dtos.RoleRequest{
		Name:        roleName,
		Description: "QA Testing Role",
	})
	require.NoError(t, err)
	require.NotNil(t, createdRole)

	testUser := models.User{
		Username: "qa_tester_user",
		FullName: "QA Tester",
		Role:     roleName,
		IsActive: true,
	}
	err = testUser.SetPassword("password123")
	require.NoError(t, err)
	err = dbInstance.DB.WithContext(ctx).Create(&testUser).Error
	require.NoError(t, err)

	_, err = svc.AssignUserRole(ctx, testUser.ID, createdRole.ID)
	require.NoError(t, err)

	hasRoleBefore, err := dbInstance.UserHasActiveRole(ctx, testUser.ID)
	require.NoError(t, err)
	assert.True(t, hasRoleBefore)

	userRolesBefore, err := dbInstance.GetUserRoles(ctx, testUser.ID)
	require.NoError(t, err)
	assert.Contains(t, userRolesBefore, roleName)

	dummyToken := "qa_dummy_token_12345"
	cachedData := &redis.CachedJWT{
		UserID:    testUser.ID,
		Username:  testUser.Username,
		Role:      roleName,
		IssuedAt:  time.Now(),
		ExpiresAt: time.Now().Add(1 * time.Hour),
	}
	_ = redis.CacheJWT(ctx, dummyToken, cachedData, 1*time.Hour)

	tokenCachedBefore, _ := redis.GetCachedJWT(ctx, dummyToken)
	if tokenCachedBefore != nil {
		assert.Equal(t, testUser.ID, tokenCachedBefore.UserID)
	}

	err = svc.DeleteRole(ctx, createdRole.ID)
	require.NoError(t, err)

	var findNormal models.Role
	err = dbInstance.DB.WithContext(ctx).First(&findNormal, createdRole.ID).Error
	assert.Error(t, err)

	var findUnscoped models.Role
	err = dbInstance.DB.WithContext(ctx).Unscoped().First(&findUnscoped, createdRole.ID).Error
	require.NoError(t, err)
	assert.True(t, findUnscoped.DeletedAt.Valid)

	tokenCachedAfter, _ := redis.GetCachedJWT(ctx, dummyToken)
	assert.Nil(t, tokenCachedAfter)

	hasRoleAfter, err := dbInstance.UserHasActiveRole(ctx, testUser.ID)
	require.NoError(t, err)
	assert.False(t, hasRoleAfter)

	userRolesAfter, err := dbInstance.GetUserRoles(ctx, testUser.ID)
	require.NoError(t, err)
	assert.NotContains(t, userRolesAfter, roleName)
	assert.Empty(t, userRolesAfter)
}
