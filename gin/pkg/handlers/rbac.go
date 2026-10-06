package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/response"
	"logistic_bgs/pkg/services"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

var rbacValidate = validator.New()

// RBACHandler provides HTTP handlers for managing role_permissions and user_roles.
type RBACHandler struct {
	service services.RBACService
}

// NewRBACHandler creates a new RBACHandler with the given RBACService.
//
// Params:
//   - service: services.RBACService business logic implementation.
//
// Returns:
//   - *RBACHandler: initialized handler instance.
func NewRBACHandler(service services.RBACService) *RBACHandler {
	return &RBACHandler{
		service: service,
	}
}

// formatRBACValidationErrors groups validator.ValidationErrors into map[string][]string.
func formatRBACValidationErrors(err error) map[string][]string {
	errMap := make(map[string][]string)
	var valErrors validator.ValidationErrors
	if errors.As(err, &valErrors) {
		for _, v := range valErrors {
			fieldName := v.Field()
			var msg string
			switch v.Tag() {
			case "required":
				msg = fieldName + " is required"
			case "gt":
				msg = fieldName + " must be greater than " + v.Param()
			default:
				msg = fieldName + " is invalid (" + v.Tag() + ")"
			}
			errMap[fieldName] = append(errMap[fieldName], msg)
		}
		return errMap
	}
	return map[string][]string{"body": {err.Error()}}
}

// ListRolePermissions handles listing all role-permission associations with optional filters.
//
// Query Params:
//   - role_id: optional filter by role ID
//   - permission_id: optional filter by permission ID
func (h *RBACHandler) ListRolePermissions(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var roleID uint
	if rIDStr := c.Query("role_id"); rIDStr != "" {
		if parsed, err := strconv.ParseUint(rIDStr, 10, 32); err == nil {
			roleID = uint(parsed)
		}
	}

	var permID uint
	if pIDStr := c.Query("permission_id"); pIDStr != "" {
		if parsed, err := strconv.ParseUint(pIDStr, 10, 32); err == nil {
			permID = uint(parsed)
		}
	}

	items, err := h.service.ListRolePermissions(ctx, roleID, permID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve role permissions", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Role permissions retrieved successfully", items)
}

// AssignRolePermission handles creating a single role-to-permission assignment.
func (h *RBACHandler) AssignRolePermission(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var req models.CreateRolePermissionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", formatRBACValidationErrors(err))
		return
	}

	if err := rbacValidate.Struct(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", formatRBACValidationErrors(err))
		return
	}

	item, err := h.service.AssignRolePermission(ctx, req.RoleID, req.PermissionID)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrAdminRolePermissionsProtected):
			response.ValidationError(c, http.StatusForbidden, "Role permissions protected", map[string][]string{"role": {"Admin role permissions cannot be altered and must retain wildcard (*)"}})
		case errors.Is(err, services.ErrRoleNotFound):
			response.ValidationError(c, http.StatusNotFound, "Role not found", map[string][]string{"role_id": {"specified role ID does not exist"}})
		case errors.Is(err, services.ErrPermissionNotFound):
			response.ValidationError(c, http.StatusNotFound, "Permission not found", map[string][]string{"permission_id": {"specified permission ID does not exist"}})
		case errors.Is(err, services.ErrRolePermissionExists):
			response.ValidationError(c, http.StatusConflict, "Duplicate assignment", map[string][]string{"role_id": {"permission already assigned to role"}})
		default:
			response.Error(c, http.StatusInternalServerError, "Failed to assign role permission", err.Error())
		}
		return
	}

	response.Success(c, http.StatusCreated, "Role permission assigned successfully", item)
}

// SyncRolePermissions replaces all permissions of a role with the given permission IDs.
func (h *RBACHandler) SyncRolePermissions(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var req models.SyncRolePermissionsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", formatRBACValidationErrors(err))
		return
	}

	if err := rbacValidate.Struct(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", formatRBACValidationErrors(err))
		return
	}

	items, err := h.service.SyncRolePermissions(ctx, req.RoleID, req.PermissionIDs)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrAdminRolePermissionsProtected):
			response.ValidationError(c, http.StatusForbidden, "Role permissions protected", map[string][]string{"role": {"Admin role permissions cannot be altered and must retain wildcard (*)"}})
		case errors.Is(err, services.ErrRoleNotFound):
			response.ValidationError(c, http.StatusNotFound, "Role not found", map[string][]string{"role_id": {"specified role ID does not exist"}})
		default:
			response.Error(c, http.StatusInternalServerError, "Failed to sync role permissions", err.Error())
		}
		return
	}

	response.Success(c, http.StatusOK, "Role permissions synced successfully", items)
}

// DeleteRolePermission deletes a specific role-permission relationship.
func (h *RBACHandler) DeleteRolePermission(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	roleID, err := strconv.ParseUint(c.Param("role_id"), 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid role ID", map[string][]string{"role_id": {"must be a positive integer"}})
		return
	}

	permID, err := strconv.ParseUint(c.Param("permission_id"), 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid permission ID", map[string][]string{"permission_id": {"must be a positive integer"}})
		return
	}

	if err := h.service.DeleteRolePermission(ctx, uint(roleID), uint(permID)); err != nil {
		switch {
		case errors.Is(err, services.ErrAdminRolePermissionsProtected):
			response.ValidationError(c, http.StatusForbidden, "Role permissions protected", map[string][]string{"role": {"Admin role permissions cannot be altered and must retain wildcard (*)"}})
		case errors.Is(err, services.ErrRolePermissionNotFound):
			response.ValidationError(c, http.StatusNotFound, "Assignment not found", map[string][]string{"assignment": {"role permission link does not exist"}})
		default:
			response.Error(c, http.StatusInternalServerError, "Failed to delete role permission", err.Error())
		}
		return
	}

	response.Success(c, http.StatusOK, "Role permission removed successfully", nil)
}

// ListUserRoles handles listing user role assignments with optional filters.
func (h *RBACHandler) ListUserRoles(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var userID uint
	if uIDStr := c.Query("user_id"); uIDStr != "" {
		if parsed, err := strconv.ParseUint(uIDStr, 10, 32); err == nil {
			userID = uint(parsed)
		}
	}

	var roleID uint
	if rIDStr := c.Query("role_id"); rIDStr != "" {
		if parsed, err := strconv.ParseUint(rIDStr, 10, 32); err == nil {
			roleID = uint(parsed)
		}
	}

	items, err := h.service.ListUserRoles(ctx, userID, roleID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve user roles", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "User roles retrieved successfully", items)
}

// AssignUserRole handles linking a user to a specific role.
func (h *RBACHandler) AssignUserRole(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var req models.CreateUserRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", formatRBACValidationErrors(err))
		return
	}

	if err := rbacValidate.Struct(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", formatRBACValidationErrors(err))
		return
	}

	item, err := h.service.AssignUserRole(ctx, req.UserID, req.RoleID)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrUserNotFound):
			response.ValidationError(c, http.StatusNotFound, "User not found", map[string][]string{"user_id": {"specified user ID does not exist"}})
		case errors.Is(err, services.ErrRoleNotFound):
			response.ValidationError(c, http.StatusNotFound, "Role not found", map[string][]string{"role_id": {"specified role ID does not exist"}})
		case errors.Is(err, services.ErrUserRoleExists):
			response.ValidationError(c, http.StatusConflict, "Duplicate assignment", map[string][]string{"role_id": {"role already assigned to user"}})
		default:
			response.Error(c, http.StatusInternalServerError, "Failed to assign user role", err.Error())
		}
		return
	}

	response.Success(c, http.StatusCreated, "User role assigned successfully", item)
}

// SyncUserRoles replaces all roles of a user with the given role IDs.
func (h *RBACHandler) SyncUserRoles(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var req models.SyncUserRolesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", formatRBACValidationErrors(err))
		return
	}

	if err := rbacValidate.Struct(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", formatRBACValidationErrors(err))
		return
	}

	items, err := h.service.SyncUserRoles(ctx, req.UserID, req.RoleIDs)
	if err != nil {
		if errors.Is(err, services.ErrUserNotFound) {
			response.ValidationError(c, http.StatusNotFound, "User not found", map[string][]string{"user_id": {"specified user ID does not exist"}})
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to sync user roles", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "User roles synced successfully", items)
}

// DeleteUserRole removes a specific user-role assignment.
func (h *RBACHandler) DeleteUserRole(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	userID, err := strconv.ParseUint(c.Param("user_id"), 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid user ID", map[string][]string{"user_id": {"must be a positive integer"}})
		return
	}

	roleID, err := strconv.ParseUint(c.Param("role_id"), 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid role ID", map[string][]string{"role_id": {"must be a positive integer"}})
		return
	}

	if err := h.service.DeleteUserRole(ctx, uint(userID), uint(roleID)); err != nil {
		if errors.Is(err, services.ErrUserRoleNotFound) {
			response.ValidationError(c, http.StatusNotFound, "Assignment not found", map[string][]string{"assignment": {"user role link does not exist"}})
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to delete user role", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "User role removed successfully", nil)
}

// ListRoles retrieves all roles for select dropdowns.
func (h *RBACHandler) ListRoles(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	roles, err := h.service.ListRoles(ctx)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve roles", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Roles retrieved successfully", roles)
}

// CreateRole handles creating a new role.
func (h *RBACHandler) CreateRole(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var req models.CreateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", formatRBACValidationErrors(err))
		return
	}

	if err := rbacValidate.Struct(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", formatRBACValidationErrors(err))
		return
	}

	role, err := h.service.CreateRole(ctx, &req)
	if err != nil {
		if errors.Is(err, services.ErrRoleNameExists) {
			response.ValidationError(c, http.StatusConflict, "Role name taken", map[string][]string{
				"name": {"role with this name already exists"},
			})
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to create role", err.Error())
		return
	}

	response.Success(c, http.StatusCreated, "Role created successfully", role)
}

// UpdateRole handles updating an existing role's name and description.
func (h *RBACHandler) UpdateRole(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid role ID", map[string][]string{
			"id": {"must be a positive integer"},
		})
		return
	}

	var req models.UpdateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", formatRBACValidationErrors(err))
		return
	}

	if err := rbacValidate.Struct(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", formatRBACValidationErrors(err))
		return
	}

	role, err := h.service.UpdateRole(ctx, uint(id), &req)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrRoleNotFound):
			response.ValidationError(c, http.StatusNotFound, "Role not found", map[string][]string{
				"id": {"role does not exist"},
			})
		case errors.Is(err, services.ErrAdminRoleProtected):
			response.ValidationError(c, http.StatusForbidden, "Role protected", map[string][]string{
				"role": {"system Admin role name cannot be modified"},
			})
		case errors.Is(err, services.ErrRoleNameExists):
			response.ValidationError(c, http.StatusConflict, "Role name taken", map[string][]string{
				"name": {"role with this name already exists"},
			})
		default:
			response.Error(c, http.StatusInternalServerError, "Failed to update role", err.Error())
		}
		return
	}

	response.Success(c, http.StatusOK, "Role updated successfully", role)
}

// DeleteRole handles deleting a role and cascading associations.
func (h *RBACHandler) DeleteRole(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid role ID", map[string][]string{
			"id": {"must be a positive integer"},
		})
		return
	}

	if err := h.service.DeleteRole(ctx, uint(id)); err != nil {
		switch {
		case errors.Is(err, services.ErrRoleNotFound):
			response.ValidationError(c, http.StatusNotFound, "Role not found", map[string][]string{
				"id": {"role does not exist"},
			})
		case errors.Is(err, services.ErrAdminRoleProtected):
			response.ValidationError(c, http.StatusForbidden, "Role protected", map[string][]string{
				"role": {"system Admin role cannot be deleted"},
			})
		default:
			response.Error(c, http.StatusInternalServerError, "Failed to delete role", err.Error())
		}
		return
	}

	response.Success(c, http.StatusOK, "Role deleted successfully", nil)
}

// ListPermissions retrieves all permissions for select dropdowns.
func (h *RBACHandler) ListPermissions(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	permissions, err := h.service.ListPermissions(ctx)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve permissions", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Permissions retrieved successfully", permissions)
}
