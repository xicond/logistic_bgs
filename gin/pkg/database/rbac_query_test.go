package database

import (
	"context"
	"path/filepath"
	"testing"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDBInstance_RBACQueriesRepeated(t *testing.T) {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "rbac_test.db")
	cfg.DBReplicaHosts = ""
	cfg.DBReplicaDSNs = ""

	inst, err := Connect(cfg)
	require.NoError(t, err)
	require.NotNil(t, inst)

	ctx := context.Background()

	// Seed role, permission, user_roles, role_permissions
	role := models.Role{Name: "Finance", Description: "Finance team"}
	require.NoError(t, inst.DB.Create(&role).Error)

	// Query or create permission (proforma:read might already be seeded during migration)
	var perm models.Permission
	err = inst.DB.Where("slug = ?", "proforma:read").First(&perm).Error
	if err != nil {
		perm = models.Permission{Slug: "proforma:read", Resource: "proforma", Action: "read"}
		require.NoError(t, inst.DB.Create(&perm).Error)
	}

	user := models.User{Username: "finance_user", FullName: "Finance User", Role: "user", IsActive: true}
	require.NoError(t, inst.DB.Create(&user).Error)

	userRole := models.UserRole{UserID: user.ID, RoleID: role.ID}
	require.NoError(t, inst.DB.Create(&userRole).Error)

	rolePerm := models.RolePermission{RoleID: role.ID, PermissionID: perm.ID}
	require.NoError(t, inst.DB.Create(&rolePerm).Error)

	// Test multiple repeated calls to verify queries and caches execute properly without panic
	for i := 0; i < 5; i++ {
		hasActive, err := inst.UserHasActiveRole(ctx, user.ID)
		assert.NoError(t, err)
		assert.True(t, hasActive)

		roles, err := inst.GetUserRoles(ctx, user.ID)
		assert.NoError(t, err)
		assert.Contains(t, roles, "Finance")

		perms, err := inst.GetUserPermissions(ctx, user.ID)
		assert.NoError(t, err)
		assert.Contains(t, perms, "proforma:read")

		rolePerms, err := inst.GetRolePermissions(ctx, "Finance")
		assert.NoError(t, err)
		assert.Contains(t, rolePerms, "proforma:read")

		hasPerm, err := inst.UserHasPermission(ctx, user.ID, "proforma:read")
		assert.NoError(t, err)
		assert.True(t, hasPerm)
	}
}
