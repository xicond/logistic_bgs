package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"logistic_bgs/apps/auth/dtos"
	"logistic_bgs/apps/auth/models"
	"logistic_bgs/apps/auth/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockRBACService struct {
	createRoleFn           func(ctx context.Context, req *dtos.RoleRequest) (*models.Role, error)
	getRoleFn              func(ctx context.Context, roleID uint) (*models.Role, error)
	updateRoleFn           func(ctx context.Context, roleID uint, req *dtos.RoleRequest) (*models.Role, error)
	deleteRoleFn           func(ctx context.Context, roleID uint) error
	listRolePermissionsFn  func(ctx context.Context, roleID, permissionID uint) ([]models.RolePermission, error)
	assignRolePermissionFn func(ctx context.Context, roleID, permissionID uint) (*models.RolePermission, error)
	syncRolePermissionsFn  func(ctx context.Context, roleID uint, permissionIDs []uint) ([]models.RolePermission, error)
	deleteRolePermissionFn func(ctx context.Context, roleID, permissionID uint) error
	listUserRolesFn        func(ctx context.Context, userID, roleID uint) ([]models.UserRole, error)
	assignUserRoleFn       func(ctx context.Context, userID, roleID uint) (*models.UserRole, error)
	syncUserRolesFn        func(ctx context.Context, userID uint, roleIDs []uint) ([]models.UserRole, error)
	deleteUserRoleFn       func(ctx context.Context, userID, roleID uint) error
	listRolesFn            func(ctx context.Context) ([]models.Role, error)
	listPermissionsFn      func(ctx context.Context) ([]models.Permission, error)
}

func (m *mockRBACService) CreateRole(ctx context.Context, req *dtos.RoleRequest) (*models.Role, error) {
	if m.createRoleFn != nil {
		return m.createRoleFn(ctx, req)
	}
	return nil, nil
}

func (m *mockRBACService) GetRole(ctx context.Context, roleID uint) (*models.Role, error) {
	if m.getRoleFn != nil {
		return m.getRoleFn(ctx, roleID)
	}
	return nil, nil
}

func (m *mockRBACService) UpdateRole(ctx context.Context, roleID uint, req *dtos.RoleRequest) (*models.Role, error) {
	if m.updateRoleFn != nil {
		return m.updateRoleFn(ctx, roleID, req)
	}
	return nil, nil
}

func (m *mockRBACService) DeleteRole(ctx context.Context, roleID uint) error {
	if m.deleteRoleFn != nil {
		return m.deleteRoleFn(ctx, roleID)
	}
	return nil
}

func (m *mockRBACService) ListRolePermissions(ctx context.Context, roleID, permissionID uint) ([]models.RolePermission, error) {
	if m.listRolePermissionsFn != nil {
		return m.listRolePermissionsFn(ctx, roleID, permissionID)
	}
	return nil, nil
}

func (m *mockRBACService) AssignRolePermission(ctx context.Context, roleID, permissionID uint) (*models.RolePermission, error) {
	if m.assignRolePermissionFn != nil {
		return m.assignRolePermissionFn(ctx, roleID, permissionID)
	}
	return nil, nil
}

func (m *mockRBACService) SyncRolePermissions(ctx context.Context, roleID uint, permissionIDs []uint) ([]models.RolePermission, error) {
	if m.syncRolePermissionsFn != nil {
		return m.syncRolePermissionsFn(ctx, roleID, permissionIDs)
	}
	return nil, nil
}

func (m *mockRBACService) DeleteRolePermission(ctx context.Context, roleID, permissionID uint) error {
	if m.deleteRolePermissionFn != nil {
		return m.deleteRolePermissionFn(ctx, roleID, permissionID)
	}
	return nil
}

func (m *mockRBACService) ListUserRoles(ctx context.Context, userID, roleID uint) ([]models.UserRole, error) {
	if m.listUserRolesFn != nil {
		return m.listUserRolesFn(ctx, userID, roleID)
	}
	return nil, nil
}

func (m *mockRBACService) AssignUserRole(ctx context.Context, userID, roleID uint) (*models.UserRole, error) {
	if m.assignUserRoleFn != nil {
		return m.assignUserRoleFn(ctx, userID, roleID)
	}
	return nil, nil
}

func (m *mockRBACService) SyncUserRoles(ctx context.Context, userID uint, roleIDs []uint) ([]models.UserRole, error) {
	if m.syncUserRolesFn != nil {
		return m.syncUserRolesFn(ctx, userID, roleIDs)
	}
	return nil, nil
}

func (m *mockRBACService) DeleteUserRole(ctx context.Context, userID, roleID uint) error {
	if m.deleteUserRoleFn != nil {
		return m.deleteUserRoleFn(ctx, userID, roleID)
	}
	return nil
}

func (m *mockRBACService) ListRoles(ctx context.Context) ([]models.Role, error) {
	if m.listRolesFn != nil {
		return m.listRolesFn(ctx)
	}
	return nil, nil
}

func (m *mockRBACService) ListPermissions(ctx context.Context) ([]models.Permission, error) {
	if m.listPermissionsFn != nil {
		return m.listPermissionsFn(ctx)
	}
	return nil, nil
}

func setupRBACTestRouter(svc services.RBACService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewRBACHandler(svc)
	r.GET("/roles", h.ListRoles)
	r.POST("/roles", h.CreateRole)
	r.PATCH("/roles/:id", h.UpdateRole)
	r.DELETE("/roles/:id", h.DeleteRole)
	r.GET("/permissions", h.ListPermissions)
	r.PUT("/role-permissions/sync", h.SyncRolePermissions)
	r.DELETE("/role-permissions/:role_id/:permission_id", h.DeleteRolePermission)
	return r
}

func TestRBACHandler_ListRolesAndPermissions(t *testing.T) {
	svc := &mockRBACService{
		listRolesFn: func(ctx context.Context) ([]models.Role, error) {
			return []models.Role{{ID: 1, Name: "Admin"}}, nil
		},
		listPermissionsFn: func(ctx context.Context) ([]models.Permission, error) {
			return []models.Permission{{ID: 1, Resource: "clients", Action: "read", Slug: "clients.read"}}, nil
		},
	}
	router := setupRBACTestRouter(svc)

	req := httptest.NewRequest(http.MethodGet, "/roles", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	req2 := httptest.NewRequest(http.MethodGet, "/permissions", nil)
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, req2)
	assert.Equal(t, http.StatusOK, w2.Code)
}

func TestRBACHandler_CreateRole(t *testing.T) {
	t.Run("missing role name returns 400", func(t *testing.T) {
		router := setupRBACTestRouter(&mockRBACService{})
		body := []byte(`{"name":"   ","description":"desc"}`)
		req := httptest.NewRequest(http.MethodPost, "/roles", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("duplicate role name returns 409", func(t *testing.T) {
		svc := &mockRBACService{
			createRoleFn: func(ctx context.Context, req *dtos.RoleRequest) (*models.Role, error) {
				return nil, services.ErrRoleNameExists
			},
		}
		router := setupRBACTestRouter(svc)
		body := []byte(`{"name":"Manager","description":"Ops manager"}`)
		req := httptest.NewRequest(http.MethodPost, "/roles", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusConflict, w.Code)
	})

	t.Run("valid payload returns 201", func(t *testing.T) {
		svc := &mockRBACService{
			createRoleFn: func(ctx context.Context, req *dtos.RoleRequest) (*models.Role, error) {
				assert.Equal(t, "Manager", req.Name)
				return &models.Role{ID: 2, Name: req.Name, Description: req.Description}, nil
			},
		}
		router := setupRBACTestRouter(svc)
		body := []byte(`{"name":"Manager","description":"Ops manager","permission_ids":[1,2]}`)
		req := httptest.NewRequest(http.MethodPost, "/roles", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusCreated, w.Code)

		var resp map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, true, resp["status"])
	})
}

func TestRBACHandler_UpdateAndDeleteRole(t *testing.T) {
	t.Run("update protected admin role returns 403", func(t *testing.T) {
		svc := &mockRBACService{
			updateRoleFn: func(ctx context.Context, roleID uint, req *dtos.RoleRequest) (*models.Role, error) {
				return nil, services.ErrAdminRoleProtected
			},
		}
		router := setupRBACTestRouter(svc)
		body := []byte(`{"name":"SuperAdmin"}`)
		req := httptest.NewRequest(http.MethodPatch, "/roles/1", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("update missing role returns 404", func(t *testing.T) {
		svc := &mockRBACService{
			updateRoleFn: func(ctx context.Context, roleID uint, req *dtos.RoleRequest) (*models.Role, error) {
				return nil, services.ErrRoleNotFound
			},
		}
		router := setupRBACTestRouter(svc)
		body := []byte(`{"name":"Ops"}`)
		req := httptest.NewRequest(http.MethodPatch, "/roles/99", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("delete protected admin role returns 403", func(t *testing.T) {
		svc := &mockRBACService{
			deleteRoleFn: func(ctx context.Context, roleID uint) error {
				return services.ErrAdminRoleProtected
			},
		}
		router := setupRBACTestRouter(svc)
		req := httptest.NewRequest(http.MethodDelete, "/roles/1", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("delete role succeeds with 200", func(t *testing.T) {
		svc := &mockRBACService{
			deleteRoleFn: func(ctx context.Context, roleID uint) error {
				assert.Equal(t, uint(2), roleID)
				return nil
			},
		}
		router := setupRBACTestRouter(svc)
		req := httptest.NewRequest(http.MethodDelete, "/roles/2", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestRBACHandler_SyncAndDeleteRolePermission(t *testing.T) {
	t.Run("sync protected admin role returns 403", func(t *testing.T) {
		svc := &mockRBACService{
			syncRolePermissionsFn: func(ctx context.Context, roleID uint, permissionIDs []uint) ([]models.RolePermission, error) {
				return nil, services.ErrAdminRolePermissionsProtected
			},
		}
		router := setupRBACTestRouter(svc)
		body := []byte(`{"role_id":1,"permission_ids":[1,2]}`)
		req := httptest.NewRequest(http.MethodPut, "/role-permissions/sync", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("sync role permissions returns 200", func(t *testing.T) {
		svc := &mockRBACService{
			syncRolePermissionsFn: func(ctx context.Context, roleID uint, permissionIDs []uint) ([]models.RolePermission, error) {
				assert.Equal(t, uint(2), roleID)
				assert.Equal(t, []uint{1, 3}, permissionIDs)
				return []models.RolePermission{{RoleID: 2, PermissionID: 1}}, nil
			},
		}
		router := setupRBACTestRouter(svc)
		body := []byte(`{"role_id":2,"permission_ids":[1,3]}`)
		req := httptest.NewRequest(http.MethodPut, "/role-permissions/sync", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("delete role permission invalid param returns 400", func(t *testing.T) {
		router := setupRBACTestRouter(&mockRBACService{})
		req := httptest.NewRequest(http.MethodDelete, "/role-permissions/abc/1", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}
