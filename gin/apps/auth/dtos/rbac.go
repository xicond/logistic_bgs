package dtos

// CreateRolePermissionRequest defines the payload for assigning a permission to a role.
type CreateRolePermissionRequest struct {
	RoleID       uint `json:"role_id" validate:"required,gt=0,db_exists=roles.id"`
	PermissionID uint `json:"permission_id" validate:"required,gt=0,db_exists=permissions.id"`
}

// SyncRolePermissionsRequest defines the payload for replacing all permissions of a role.
type SyncRolePermissionsRequest struct {
	RoleID        uint   `json:"role_id" validate:"required,gt=0,db_exists=roles.id"`
	PermissionIDs []uint `json:"permission_ids" validate:"required,dive,db_exists=permissions.id"`
}

// CreateUserRoleRequest defines the payload for assigning a role to a user.
type CreateUserRoleRequest struct {
	UserID uint `json:"user_id" validate:"required,gt=0,db_exists=users.id"`
	RoleID uint `json:"role_id" validate:"required,gt=0,db_exists=roles.id"`
}

// SyncUserRolesRequest defines the payload for replacing all roles of a user.
type SyncUserRolesRequest struct {
	UserID  uint   `json:"user_id" validate:"required,gt=0,db_exists=users.id"`
	RoleIDs []uint `json:"role_ids" validate:"required,dive,db_exists=roles.id"`
}

// RoleRequest defines the payload for creating or updating a role.
type RoleRequest struct {
	Name          string  `json:"name" validate:"omitempty,min=2,max=50"`
	Description   string  `json:"description" validate:"omitempty,max=255"`
	PermissionIDs *[]uint `json:"permission_ids" validate:"omitempty,dive,db_exists=permissions.id"`
}

// CreateRoleRequest is an alias for RoleRequest for backwards compatibility.
type CreateRoleRequest = RoleRequest

// UpdateRoleRequest is an alias for RoleRequest for backwards compatibility.
type UpdateRoleRequest = RoleRequest
