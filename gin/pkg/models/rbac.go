package models

import (
	"strings"
	"time"
)

// Standard permission slug constants
const (
	PermClientRead       = "client:read"
	PermClientWrite      = "client:write"
	PermClientDelete     = "client:delete"
	PermClientAll        = "client:*"
	PermUserLoginRead    = "user_login:read"
	PermUserLoginWrite   = "user_login:write"
	PermUserLoginDelete  = "user_login:delete"
	PermUserLoginAll     = "user_login:*"
	PermReportRead       = "report:read"
	PermReportGenerate   = "report:generate"
	PermReportDelete     = "report:delete"
	PermReportAll        = "report:*"
	PermActivityRead     = "activity:read"
	PermActivityWrite    = "activity:write"
	PermActivityDelete   = "activity:delete"
	PermActivityAll      = "activity:*"
	PermQuotationRead    = "quotation:read"
	PermQuotationWrite   = "quotation:write"
	PermQuotationDelete  = "quotation:delete"
	PermQuotationImport  = "quotation:import"
	PermQuotationAll     = "quotation:*"
	PermProformaRead     = "proforma:read"
	PermProformaGenerate = "proforma:generate"
	PermProformaAll      = "proforma:*"
	PermInvoiceRead      = "invoice:read"
	PermInvoiceWrite     = "invoice:write"
	PermInvoiceDelete    = "invoice:delete"
	PermInvoiceAll       = "invoice:*"
	PermAll              = "*"
)

// MatchPermission checks if a granted permission pattern matches a target permission slug.
// Supports hierarchical wildcards and action mode dependencies:
// - "*" matches any target slug.
// - "quotation:*" matches "quotation:read", "quotation:write", etc.
// - "report:daily:*" matches "report:daily:view", etc.
// - Exact match matches target.
// - Mode dependencies:
//   - if can :generate, can :write (and can :read)
//   - if can :import, can :write (and can :read)
//   - if can :write, can :read
func MatchPermission(pattern, target string) bool {
	if pattern == "*" || pattern == target {
		return true
	}
	if strings.HasSuffix(pattern, ":*") {
		prefix := strings.TrimSuffix(pattern, "*")
		if strings.HasPrefix(target, prefix) {
			return true
		}
		return false
	}

	// Action mode dependencies:
	pLastIdx := strings.LastIndex(pattern, ":")
	tLastIdx := strings.LastIndex(target, ":")
	if pLastIdx != -1 && tLastIdx != -1 {
		pRes := pattern[:pLastIdx]
		pAct := pattern[pLastIdx+1:]
		tRes := target[:tLastIdx]
		tAct := target[tLastIdx+1:]

		// Match resource
		resMatch := pRes == tRes

		if resMatch {
			// if can :generate, can :write (and can :read)
			if pAct == "generate" && (tAct == "write" || tAct == "read") {
				return true
			}
			// if can :import, can :write (and can :read)
			if pAct == "import" && (tAct == "write" || tAct == "read") {
				return true
			}
			// if can :write, can :read
			if pAct == "write" && tAct == "read" {
				return true
			}
		}
	}

	return false
}

// GetHierarchicalPermissionCandidates produces all wildcard/hierarchical pattern slugs
// and action-dependency slugs that could grant access to the specified target slug.
// Supports:
// - Wildcards: "*" and "resource:*"
// - Action dependencies:
//   - if target is :read, candidates include :write, :generate, :import
//   - if target is :write, candidates include :generate, :import
func GetHierarchicalPermissionCandidates(slug string) []string {
	trimmed := strings.TrimSpace(slug)
	if trimmed == "" {
		return []string{"*"}
	}
	candidates := []string{"*", trimmed}
	parts := strings.Split(trimmed, ":")
	var prefix strings.Builder
	for i := 0; i < len(parts)-1; i++ {
		if i > 0 {
			prefix.WriteString(":")
		}
		prefix.WriteString(parts[i])
		candidates = append(candidates, prefix.String()+":*")
	}

	// Action dependencies:
	// if can :generate, can :write
	// if can :write, can :read
	// if can :import, can :write
	lastIdx := strings.LastIndex(trimmed, ":")
	if lastIdx != -1 {
		res := trimmed[:lastIdx]
		act := trimmed[lastIdx+1:]
		if act == "read" {
			// write, generate, and import can all read
			candidates = append(candidates, res+":write", res+":generate", res+":import")
		} else if act == "write" {
			// generate and import can write
			candidates = append(candidates, res+":generate", res+":import")
		}
	}

	// Deduplicate candidates while preserving order
	seen := make(map[string]bool, len(candidates))
	unique := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if !seen[c] {
			seen[c] = true
			unique = append(unique, c)
		}
	}

	return unique
}

// Role represents a role grouping in the RBAC hierarchy, corresponding to the "roles" table.
type Role struct {
	ID          uint         `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string       `gorm:"type:varchar(50);uniqueIndex;not null" json:"name"`
	Description string       `gorm:"type:text" json:"description"`
	CreatedAt   time.Time    `gorm:"default:CURRENT_TIMESTAMP" json:"created_at"`
	Permissions []Permission `gorm:"many2many:role_permissions;foreignKey:ID;joinForeignKey:RoleID;references:ID;joinReferences:PermissionID" json:"permissions,omitempty"`
}

// TableName explicitly specifies the database table name for Role.
func (Role) TableName() string {
	return "roles"
}

// Permission represents granular resource actions, corresponding to the "permissions" table.
type Permission struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Resource  string    `gorm:"type:varchar(50);not null;index:idx_permissions_resource" json:"resource"`
	Action    string    `gorm:"type:varchar(50);not null;index:idx_permissions_action" json:"action"`
	Slug      string    `gorm:"type:varchar(100);uniqueIndex;not null" json:"slug"`
	CreatedAt time.Time `gorm:"default:CURRENT_TIMESTAMP" json:"created_at,omitempty"`
}

// TableName explicitly specifies the database table name for Permission.
func (Permission) TableName() string {
	return "permissions"
}

// RolePermission represents the many-to-many join table between roles and permissions.
type RolePermission struct {
	RoleID       uint        `gorm:"primaryKey;column:role_id;index:idx_role_permissions_role_id" json:"role_id"`
	PermissionID uint        `gorm:"primaryKey;column:permission_id;index:idx_role_permissions_perm_id" json:"permission_id"`
	Role         *Role       `gorm:"foreignKey:RoleID" json:"role,omitempty"`
	Permission   *Permission `gorm:"foreignKey:PermissionID" json:"permission,omitempty"`
}

// TableName explicitly specifies the database table name for RolePermission.
func (RolePermission) TableName() string {
	return "role_permissions"
}

// UserRole represents the many-to-many join table between users and roles.
type UserRole struct {
	UserID uint  `gorm:"primaryKey;column:user_id;index:idx_user_roles_user_id" json:"user_id"`
	RoleID uint  `gorm:"primaryKey;column:role_id;index:idx_user_roles_role_id" json:"role_id"`
	User   *User `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Role   *Role `gorm:"foreignKey:RoleID" json:"role,omitempty"`
}

// TableName explicitly specifies the database table name for UserRole.
func (UserRole) TableName() string {
	return "user_roles"
}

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

// CreateRoleRequest defines the payload for creating a new role.
type CreateRoleRequest struct {
	Name          string `json:"name" validate:"required,min=2,max=50"`
	Description   string `json:"description" validate:"omitempty,max=255"`
	PermissionIDs []uint `json:"permission_ids" validate:"omitempty,dive,db_exists=permissions.id"`
}

// UpdateRoleRequest defines the payload for updating an existing role.
type UpdateRoleRequest struct {
	Name          string  `json:"name" validate:"omitempty,min=2,max=50"`
	Description   string  `json:"description" validate:"omitempty,max=255"`
	PermissionIDs *[]uint `json:"permission_ids" validate:"omitempty,dive,db_exists=permissions.id"`
}
