package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/models"

	"gorm.io/gorm"
)

var (
	// ErrRoleNotFound indicates that the requested role ID was not found.
	ErrRoleNotFound = errors.New("role not found")
	// ErrPermissionNotFound indicates that the requested permission ID was not found.
	ErrPermissionNotFound = errors.New("permission not found")
	// ErrUserNotFound indicates that the requested user ID was not found.
	ErrUserNotFound = errors.New("user not found")
	// ErrRolePermissionExists indicates that the role permission link already exists.
	ErrRolePermissionExists = errors.New("role permission already exists")
	// ErrUserRoleExists indicates that the user role link already exists.
	ErrUserRoleExists = errors.New("user role already exists")
	// ErrRolePermissionNotFound indicates that the specific role permission was not found.
	ErrRolePermissionNotFound = errors.New("role permission not found")
	// ErrUserRoleNotFound indicates that the specific user role was not found.
	ErrUserRoleNotFound = errors.New("user role not found")
	// ErrAdminRoleProtected indicates that the Admin system role cannot be deleted or renamed.
	ErrAdminRoleProtected = errors.New("admin role is protected and cannot be deleted or renamed")
	// ErrAdminRolePermissionsProtected indicates that Admin role permissions cannot be altered.
	ErrAdminRolePermissionsProtected = errors.New("admin role permissions cannot be altered and must retain wildcard permission (*)")
	// ErrRoleNameExists indicates that a role with the given name already exists.
	ErrRoleNameExists = errors.New("role name already exists")
)

// RBACService defines operations for managing roles, permissions, role_permissions, and user_roles.
type RBACService interface {
	// Roles CRUD
	CreateRole(ctx context.Context, req *models.RoleRequest) (*models.Role, error)
	GetRole(ctx context.Context, roleID uint) (*models.Role, error)
	UpdateRole(ctx context.Context, roleID uint, req *models.RoleRequest) (*models.Role, error)
	DeleteRole(ctx context.Context, roleID uint) error

	// Role Permissions
	ListRolePermissions(ctx context.Context, roleID, permissionID uint) ([]models.RolePermission, error)
	AssignRolePermission(ctx context.Context, roleID, permissionID uint) (*models.RolePermission, error)
	SyncRolePermissions(ctx context.Context, roleID uint, permissionIDs []uint) ([]models.RolePermission, error)
	DeleteRolePermission(ctx context.Context, roleID, permissionID uint) error

	// User Roles
	ListUserRoles(ctx context.Context, userID, roleID uint) ([]models.UserRole, error)
	AssignUserRole(ctx context.Context, userID, roleID uint) (*models.UserRole, error)
	SyncUserRoles(ctx context.Context, userID uint, roleIDs []uint) ([]models.UserRole, error)
	DeleteUserRole(ctx context.Context, userID, roleID uint) error

	// Lookups
	ListRoles(ctx context.Context) ([]models.Role, error)
	ListPermissions(ctx context.Context) ([]models.Permission, error)
}

type rbacServiceImpl struct {
	dbInstance *database.DBInstance
}

// NewRBACService constructs a new RBACService instance.
//
// Params:
//   - dbInstance: *database.DBInstance encapsulating the active database handle.
//
// Returns:
//   - RBACService: initialized service instance.
func NewRBACService(dbInstance *database.DBInstance) RBACService {
	return &rbacServiceImpl{
		dbInstance: dbInstance,
	}
}

// ListRolePermissions retrieves role permissions matching optional filters.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - roleID: optional role ID filter (0 for all).
//   - permissionID: optional permission ID filter (0 for all).
//
// Returns:
//   - []models.RolePermission: slice of matched role permissions.
//   - error: query execution error if any.
func (s *rbacServiceImpl) ListRolePermissions(ctx context.Context, roleID, permissionID uint) ([]models.RolePermission, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	query := s.dbInstance.DB.WithContext(ctx).
		Preload("Role").
		Preload("Permission")

	if roleID > 0 {
		query = query.Where("role_id = ?", roleID)
	}
	if permissionID > 0 {
		query = query.Where("permission_id = ?", permissionID)
	}

	items := make([]models.RolePermission, 0, 32)
	if err := query.Order("role_id ASC, permission_id ASC").Find(&items).Error; err != nil {
		log.Printf("[ERROR] failed to query role permissions: %v", err)
		return nil, fmt.Errorf("failed to query role permissions: %w", err)
	}

	return items, nil
}

// AssignRolePermission creates a single role-to-permission relationship.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - roleID: unique identifier of the role.
//   - permissionID: unique identifier of the permission.
//
// Returns:
//   - *models.RolePermission: created association with preloaded entities.
//   - error: validation or database error.
func (s *rbacServiceImpl) AssignRolePermission(ctx context.Context, roleID, permissionID uint) (*models.RolePermission, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if roleID == 1 {
		return nil, ErrAdminRolePermissionsProtected
	}

	// Verify role exists
	var role models.Role
	if err := s.dbInstance.DB.WithContext(ctx).First(&role, roleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoleNotFound
		}
		return nil, err
	}

	if strings.EqualFold(role.Name, "Admin") {
		return nil, ErrAdminRolePermissionsProtected
	}

	// Verify permission exists
	var perm models.Permission
	if err := s.dbInstance.DB.WithContext(ctx).First(&perm, permissionID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPermissionNotFound
		}
		return nil, err
	}

	// Check if already assigned
	var existing models.RolePermission
	if err := s.dbInstance.DB.WithContext(ctx).
		Where("role_id = ? AND permission_id = ?", roleID, permissionID).
		First(&existing).Error; err == nil {
		return nil, ErrRolePermissionExists
	}

	rp := models.RolePermission{
		RoleID:       roleID,
		PermissionID: permissionID,
	}

	if err := s.dbInstance.DB.WithContext(ctx).Create(&rp).Error; err != nil {
		log.Printf("[ERROR] failed to create role permission: %v", err)
		return nil, fmt.Errorf("failed to create role permission: %w", err)
	}

	database.InvalidateUserPermissionCache(0)
	rp.Role = &role
	rp.Permission = &perm
	return &rp, nil
}

// SyncRolePermissions atomically synchronizes all permissions for a specific role.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - roleID: role ID to assign permissions for.
//   - permissionIDs: slice of permission IDs to be assigned.
//
// Returns:
//   - []models.RolePermission: refreshed slice of role permissions.
//   - error: transaction execution error.
func (s *rbacServiceImpl) SyncRolePermissions(ctx context.Context, roleID uint, permissionIDs []uint) ([]models.RolePermission, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if roleID == 1 {
		return nil, ErrAdminRolePermissionsProtected
	}

	var role models.Role
	if err := s.dbInstance.DB.WithContext(ctx).First(&role, roleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoleNotFound
		}
		return nil, err
	}

	if strings.EqualFold(role.Name, "Admin") {
		return nil, ErrAdminRolePermissionsProtected
	}

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. Delete existing associations
		if err := tx.Where("role_id = ?", roleID).Delete(&models.RolePermission{}).Error; err != nil {
			return err
		}

		// 2. Insert new associations if provided
		if len(permissionIDs) > 0 {
			newLinks := make([]models.RolePermission, 0, len(permissionIDs))
			for _, pid := range permissionIDs {
				newLinks = append(newLinks, models.RolePermission{
					RoleID:       roleID,
					PermissionID: pid,
				})
			}
			if err := tx.Create(&newLinks).Error; err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		log.Printf("[ERROR] failed to sync role permissions: %v", err)
		return nil, fmt.Errorf("failed to sync role permissions: %w", err)
	}

	database.InvalidateUserPermissionCache(0)
	return s.ListRolePermissions(ctx, roleID, 0)
}

// DeleteRolePermission removes an existing role-permission assignment.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - roleID: ID of role.
//   - permissionID: ID of permission.
//
// Returns:
//   - error: deletion error if record not found or database fails.
func (s *rbacServiceImpl) DeleteRolePermission(ctx context.Context, roleID, permissionID uint) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if roleID == 1 {
		return ErrAdminRolePermissionsProtected
	}

	var role models.Role
	if err := s.dbInstance.DB.WithContext(ctx).First(&role, roleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrRoleNotFound
		}
		return err
	}

	if strings.EqualFold(role.Name, "Admin") {
		return ErrAdminRolePermissionsProtected
	}

	result := s.dbInstance.DB.WithContext(ctx).
		Where("role_id = ? AND permission_id = ?", roleID, permissionID).
		Delete(&models.RolePermission{})

	if result.Error != nil {
		log.Printf("[ERROR] failed to delete role permission: %v", result.Error)
		return fmt.Errorf("failed to delete role permission: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrRolePermissionNotFound
	}

	database.InvalidateUserPermissionCache(0)
	return nil
}

// ListUserRoles retrieves user role assignments with optional filtering.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - userID: optional user ID filter (0 for all).
//   - roleID: optional role ID filter (0 for all).
//
// Returns:
//   - []models.UserRole: slice of matched user roles.
//   - error: query execution error.
func (s *rbacServiceImpl) ListUserRoles(ctx context.Context, userID, roleID uint) ([]models.UserRole, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	query := s.dbInstance.DB.WithContext(ctx).
		Preload("Role").
		Preload("User", func(db *gorm.DB) *gorm.DB {
			return db.Omit("password_hash")
		})

	if userID > 0 {
		query = query.Where("user_id = ?", userID)
	}
	if roleID > 0 {
		query = query.Where("role_id = ?", roleID)
	}

	items := make([]models.UserRole, 0, 32)
	if err := query.Order("user_id ASC, role_id ASC").Find(&items).Error; err != nil {
		log.Printf("[ERROR] failed to query user roles: %v", err)
		return nil, fmt.Errorf("failed to query user roles: %w", err)
	}

	return items, nil
}

// AssignUserRole links a user to a specific role.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - userID: target user ID.
//   - roleID: target role ID.
//
// Returns:
//   - *models.UserRole: created association with preloaded entities.
//   - error: validation or database error.
func (s *rbacServiceImpl) AssignUserRole(ctx context.Context, userID, roleID uint) (*models.UserRole, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	var user models.User
	if err := s.dbInstance.DB.WithContext(ctx).First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	var role models.Role
	if err := s.dbInstance.DB.WithContext(ctx).First(&role, roleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoleNotFound
		}
		return nil, err
	}

	var existing models.UserRole
	if err := s.dbInstance.DB.WithContext(ctx).
		Where("user_id = ? AND role_id = ?", userID, roleID).
		First(&existing).Error; err == nil {
		return nil, ErrUserRoleExists
	}

	ur := models.UserRole{
		UserID: userID,
		RoleID: roleID,
	}

	if err := s.dbInstance.DB.WithContext(ctx).Create(&ur).Error; err != nil {
		log.Printf("[ERROR] failed to create user role: %v", err)
		return nil, fmt.Errorf("failed to create user role: %w", err)
	}

	database.InvalidateUserPermissionCache(userID)
	ur.Role = &role
	user.PasswordHash = ""
	ur.User = &user
	return &ur, nil
}

// SyncUserRoles atomically synchronizes all roles for a given user.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - userID: target user ID.
//   - roleIDs: slice of role IDs to be assigned.
//
// Returns:
//   - []models.UserRole: refreshed slice of user roles.
//   - error: transaction execution error.
func (s *rbacServiceImpl) SyncUserRoles(ctx context.Context, userID uint, roleIDs []uint) ([]models.UserRole, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	var user models.User
	if err := s.dbInstance.DB.WithContext(ctx).First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. Delete existing associations
		if err := tx.Where("user_id = ?", userID).Delete(&models.UserRole{}).Error; err != nil {
			return err
		}

		// 2. Insert new associations if provided
		if len(roleIDs) > 0 {
			newLinks := make([]models.UserRole, 0, len(roleIDs))
			for _, rid := range roleIDs {
				newLinks = append(newLinks, models.UserRole{
					UserID: userID,
					RoleID: rid,
				})
			}
			if err := tx.Create(&newLinks).Error; err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		log.Printf("[ERROR] failed to sync user roles: %v", err)
		return nil, fmt.Errorf("failed to sync user roles: %w", err)
	}

	database.InvalidateUserPermissionCache(userID)
	return s.ListUserRoles(ctx, userID, 0)
}

// DeleteUserRole removes an existing user-role assignment.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - userID: target user ID.
//   - roleID: target role ID.
//
// Returns:
//   - error: deletion error if record not found or database fails.
func (s *rbacServiceImpl) DeleteUserRole(ctx context.Context, userID, roleID uint) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	result := s.dbInstance.DB.WithContext(ctx).
		Where("user_id = ? AND role_id = ?", userID, roleID).
		Delete(&models.UserRole{})

	if result.Error != nil {
		log.Printf("[ERROR] failed to delete user role: %v", result.Error)
		return fmt.Errorf("failed to delete user role: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrUserRoleNotFound
	}

	database.InvalidateUserPermissionCache(userID)
	return nil
}

// ListRoles retrieves all available roles with preloaded permissions.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//
// Returns:
//   - []models.Role: slice of roles with permissions preloaded.
//   - error: query execution error.
func (s *rbacServiceImpl) ListRoles(ctx context.Context) ([]models.Role, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	roles := make([]models.Role, 0, 16)
	if err := s.dbInstance.DB.WithContext(ctx).Preload("Permissions").Order("id ASC").Find(&roles).Error; err != nil {
		log.Printf("[ERROR] failed to list roles: %v", err)
		return nil, fmt.Errorf("failed to list roles: %w", err)
	}
	return roles, nil
}

// GetRole retrieves a single role by ID with preloaded permissions.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - roleID: role primary key ID.
//
// Returns:
//   - *models.Role: role record with permissions.
//   - error: ErrRoleNotFound or database query error.
func (s *rbacServiceImpl) GetRole(ctx context.Context, roleID uint) (*models.Role, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	var role models.Role
	if err := s.dbInstance.DB.WithContext(ctx).Preload("Permissions").First(&role, roleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoleNotFound
		}
		log.Printf("[ERROR] failed to get role: %v", err)
		return nil, fmt.Errorf("failed to get role: %w", err)
	}
	return &role, nil
}

// CreateRole creates a new role with optional initial permissions.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - req: CreateRoleRequest payload containing name, description, and optional permission IDs.
//
// Returns:
//   - *models.Role: created role with preloaded permissions.
//   - error: ErrRoleNameExists, validation error, or database error.
func (s *rbacServiceImpl) CreateRole(ctx context.Context, req *models.RoleRequest) (*models.Role, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	trimmedName := strings.TrimSpace(req.Name)
	var existing models.Role
	if err := s.dbInstance.DB.WithContext(ctx).
		Where("LOWER(name) = ?", strings.ToLower(trimmedName)).
		First(&existing).Error; err == nil {
		return nil, ErrRoleNameExists
	}

	role := models.Role{
		Name:        trimmedName,
		Description: strings.TrimSpace(req.Description),
	}

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&role).Error; err != nil {
			return err
		}

		if req.PermissionIDs != nil && len(*req.PermissionIDs) > 0 {
			rps := make([]models.RolePermission, 0, len(*req.PermissionIDs))
			for _, pid := range *req.PermissionIDs {
				rps = append(rps, models.RolePermission{
					RoleID:       role.ID,
					PermissionID: pid,
				})
			}
			if err := tx.Create(&rps).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("[ERROR] failed to create role: %v", err)
		return nil, fmt.Errorf("failed to create role: %w", err)
	}

	_ = s.dbInstance.DB.WithContext(ctx).Preload("Permissions").First(&role, role.ID).Error
	return &role, nil
}

// UpdateRole modifies the name and description of an existing non-admin role.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - roleID: role ID to update.
//   - req: UpdateRoleRequest payload.
//
// Returns:
//   - *models.Role: updated role record.
//   - error: ErrRoleNotFound, ErrAdminRoleProtected, ErrRoleNameExists, or database error.
func (s *rbacServiceImpl) UpdateRole(ctx context.Context, roleID uint, req *models.RoleRequest) (*models.Role, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	var role models.Role
	if err := s.dbInstance.DB.WithContext(ctx).First(&role, roleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoleNotFound
		}
		return nil, err
	}

	trimmedName := strings.TrimSpace(req.Name)
	if roleID == 1 || strings.EqualFold(role.Name, "Admin") {
		if !strings.EqualFold(trimmedName, "Admin") {
			return nil, ErrAdminRoleProtected
		}
	}

	var existing models.Role
	if err := s.dbInstance.DB.WithContext(ctx).
		Where("LOWER(name) = ? AND id != ?", strings.ToLower(trimmedName), roleID).
		First(&existing).Error; err == nil {
		return nil, ErrRoleNameExists
	}

	role.Name = trimmedName
	role.Description = strings.TrimSpace(req.Description)

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&role).Error; err != nil {
			return err
		}

		if req.PermissionIDs != nil {
			if roleID != 1 && !strings.EqualFold(role.Name, "Admin") {
				if err := tx.Where("role_id = ?", roleID).Delete(&models.RolePermission{}).Error; err != nil {
					return err
				}
				if len(*req.PermissionIDs) > 0 {
					rps := make([]models.RolePermission, 0, len(*req.PermissionIDs))
					for _, pid := range *req.PermissionIDs {
						rps = append(rps, models.RolePermission{
							RoleID:       roleID,
							PermissionID: pid,
						})
					}
					if err := tx.Create(&rps).Error; err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("[ERROR] failed to update role: %v", err)
		return nil, fmt.Errorf("failed to update role: %w", err)
	}

	_ = s.dbInstance.DB.WithContext(ctx).Preload("Permissions").First(&role, role.ID).Error
	return &role, nil
}

// DeleteRole removes an existing role and cascades deletion of role_permissions and user_roles.
// Admin role (ID 1) is protected and cannot be deleted.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - roleID: ID of role to delete.
//
// Returns:
//   - error: ErrRoleNotFound, ErrAdminRoleProtected, or database error.
func (s *rbacServiceImpl) DeleteRole(ctx context.Context, roleID uint) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if roleID == 1 {
		return ErrAdminRoleProtected
	}

	var role models.Role
	if err := s.dbInstance.DB.WithContext(ctx).First(&role, roleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrRoleNotFound
		}
		return err
	}

	if strings.EqualFold(role.Name, "Admin") {
		return ErrAdminRoleProtected
	}

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_id = ?", roleID).Delete(&models.RolePermission{}).Error; err != nil {
			return err
		}
		if err := tx.Where("role_id = ?", roleID).Delete(&models.UserRole{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&role).Error; err != nil {
			return err
		}
		return nil
	})
	if err == nil {
		database.InvalidateUserPermissionCache(0)
	}
	return err
}

// ListPermissions retrieves all available granular permissions.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//
// Returns:
//   - []models.Permission: slice of permissions.
//   - error: query execution error.
func (s *rbacServiceImpl) ListPermissions(ctx context.Context) ([]models.Permission, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	permissions := make([]models.Permission, 0, 32)
	if err := s.dbInstance.DB.WithContext(ctx).Order("resource ASC, action ASC").Find(&permissions).Error; err != nil {
		log.Printf("[ERROR] failed to list permissions: %v", err)
		return nil, fmt.Errorf("failed to list permissions: %w", err)
	}
	return permissions, nil
}
