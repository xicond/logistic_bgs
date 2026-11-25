package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"logistic_bgs/apps/auth/dtos"
	"logistic_bgs/apps/auth/models"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/redis"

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
	CreateRole(ctx context.Context, req *dtos.RoleRequest) (*models.Role, error)
	GetRole(ctx context.Context, roleID uint) (*models.Role, error)
	UpdateRole(ctx context.Context, roleID uint, req *dtos.RoleRequest) (*models.Role, error)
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
func NewRBACService(dbInstance *database.DBInstance) RBACService {
	return &rbacServiceImpl{
		dbInstance: dbInstance,
	}
}

// CreateRole provisions a new role entity and optional initial permission bindings.
func (s *rbacServiceImpl) CreateRole(ctx context.Context, req *dtos.RoleRequest) (*models.Role, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	trimmedName := strings.TrimSpace(req.Name)
	if trimmedName == "" {
		return nil, errors.New("role name cannot be empty")
	}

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
	_ = redis.InvalidateRolePermissions(ctx, role.Name)
	return &role, nil
}

// GetRole retrieves an active role by its unique ID.
func (s *rbacServiceImpl) GetRole(ctx context.Context, roleID uint) (*models.Role, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	var role models.Role
	if err := s.dbInstance.DB.WithContext(ctx).
		Preload("Permissions").
		First(&role, roleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoleNotFound
		}
		log.Printf("[ERROR] failed to get role: %v", err)
		return nil, fmt.Errorf("failed to get role: %w", err)
	}
	return &role, nil
}

// UpdateRole updates role name, description, and synchronizes permissions.
func (s *rbacServiceImpl) UpdateRole(ctx context.Context, roleID uint, req *dtos.RoleRequest) (*models.Role, error) {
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

	oldRoleName := role.Name
	role.Name = trimmedName
	role.Description = strings.TrimSpace(req.Description)

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&role).Error; err != nil {
			return err
		}

		if !strings.EqualFold(oldRoleName, trimmedName) {
			_ = tx.Model(&models.User{}).Where("LOWER(role) = ?", strings.ToLower(oldRoleName)).Update("role", trimmedName).Error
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
	_ = redis.InvalidateRolePermissions(ctx, oldRoleName, role.Name)
	return &role, nil
}

// DeleteRole removes an existing role and cascades deletion of role_permissions and user_roles.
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

	var affectedUserIDs []uint
	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.UserRole{}).Where("role_id = ?", roleID).Pluck("user_id", &affectedUserIDs).Error; err != nil {
			return err
		}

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
		_ = redis.InvalidateRolePermissions(ctx, role.Name)
		for _, uid := range affectedUserIDs {
			_ = redis.InvalidateUserJWT(ctx, uid)
		}
	}
	return err
}

// ListPermissions retrieves all available granular permissions.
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

// ListRolePermissions retrieves role_permissions entries matching optional filters.
func (s *rbacServiceImpl) ListRolePermissions(ctx context.Context, roleID, permissionID uint) ([]models.RolePermission, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	q := s.dbInstance.DB.WithContext(ctx).Model(&models.RolePermission{})
	if roleID > 0 {
		q = q.Where("role_id = ?", roleID)
	}
	if permissionID > 0 {
		q = q.Where("permission_id = ?", permissionID)
	}

	var items []models.RolePermission
	if err := q.Preload("Role").Preload("Permission").Find(&items).Error; err != nil {
		log.Printf("[ERROR] failed to list role permissions: %v", err)
		return nil, fmt.Errorf("failed to list role permissions: %w", err)
	}
	return items, nil
}

// AssignRolePermission creates a binding between a role and a permission.
func (s *rbacServiceImpl) AssignRolePermission(ctx context.Context, roleID, permissionID uint) (*models.RolePermission, error) {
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

	if roleID == 1 || strings.EqualFold(role.Name, "Admin") {
		return nil, ErrAdminRolePermissionsProtected
	}

	var perm models.Permission
	if err := s.dbInstance.DB.WithContext(ctx).First(&perm, permissionID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPermissionNotFound
		}
		return nil, err
	}

	var existing models.RolePermission
	if err := s.dbInstance.DB.WithContext(ctx).
		Where("role_id = ? AND permission_id = ?", roleID, permissionID).
		First(&existing).Error; err == nil {
		return nil, ErrRolePermissionExists
	}

	item := models.RolePermission{
		RoleID:       roleID,
		PermissionID: permissionID,
	}
	if err := s.dbInstance.DB.WithContext(ctx).Create(&item).Error; err != nil {
		log.Printf("[ERROR] failed to assign role permission: %v", err)
		return nil, fmt.Errorf("failed to assign role permission: %w", err)
	}

	_ = s.dbInstance.DB.WithContext(ctx).Preload("Role").Preload("Permission").
		Where("role_id = ? AND permission_id = ?", roleID, permissionID).First(&item).Error

	_ = redis.InvalidateRolePermissions(ctx, role.Name)
	return &item, nil
}

// SyncRolePermissions replaces all permissions for a role in a single atomic transaction.
func (s *rbacServiceImpl) SyncRolePermissions(ctx context.Context, roleID uint, permissionIDs []uint) ([]models.RolePermission, error) {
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

	if roleID == 1 || strings.EqualFold(role.Name, "Admin") {
		return nil, ErrAdminRolePermissionsProtected
	}

	if len(permissionIDs) > 0 {
		var validCount int64
		if err := s.dbInstance.DB.WithContext(ctx).Model(&models.Permission{}).
			Where("id IN ?", permissionIDs).Count(&validCount).Error; err != nil {
			return nil, err
		}
		if int(validCount) != len(permissionIDs) {
			return nil, errors.New("one or more permission_ids do not exist")
		}
	}

	items := make([]models.RolePermission, 0, len(permissionIDs))
	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_id = ?", roleID).Delete(&models.RolePermission{}).Error; err != nil {
			return err
		}

		if len(permissionIDs) > 0 {
			for _, pid := range permissionIDs {
				items = append(items, models.RolePermission{
					RoleID:       roleID,
					PermissionID: pid,
				})
			}
			if err := tx.Create(&items).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("[ERROR] failed to sync role permissions: %v", err)
		return nil, fmt.Errorf("failed to sync role permissions: %w", err)
	}

	_ = redis.InvalidateRolePermissions(ctx, role.Name)
	return items, nil
}

// DeleteRolePermission removes a single permission binding from a role.
func (s *rbacServiceImpl) DeleteRolePermission(ctx context.Context, roleID, permissionID uint) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	var role models.Role
	if err := s.dbInstance.DB.WithContext(ctx).First(&role, roleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrRoleNotFound
		}
		return err
	}

	if roleID == 1 || strings.EqualFold(role.Name, "Admin") {
		return ErrAdminRolePermissionsProtected
	}

	res := s.dbInstance.DB.WithContext(ctx).
		Where("role_id = ? AND permission_id = ?", roleID, permissionID).
		Delete(&models.RolePermission{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrRolePermissionNotFound
	}

	_ = redis.InvalidateRolePermissions(ctx, role.Name)
	return nil
}

// ListUserRoles retrieves user_roles entries matching optional filters.
func (s *rbacServiceImpl) ListUserRoles(ctx context.Context, userID, roleID uint) ([]models.UserRole, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	q := s.dbInstance.DB.WithContext(ctx).Model(&models.UserRole{})
	if userID > 0 {
		q = q.Where("user_id = ?", userID)
	}
	if roleID > 0 {
		q = q.Where("role_id = ?", roleID)
	}

	var items []models.UserRole
	if err := q.Preload("Role").Find(&items).Error; err != nil {
		log.Printf("[ERROR] failed to list user roles: %v", err)
		return nil, fmt.Errorf("failed to list user roles: %w", err)
	}
	return items, nil
}

// AssignUserRole assigns a role to a user.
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

	item := models.UserRole{
		UserID: userID,
		RoleID: roleID,
	}
	if err := s.dbInstance.DB.WithContext(ctx).Create(&item).Error; err != nil {
		log.Printf("[ERROR] failed to assign user role: %v", err)
		return nil, fmt.Errorf("failed to assign user role: %w", err)
	}

	_ = s.dbInstance.DB.WithContext(ctx).Preload("Role").
		Where("user_id = ? AND role_id = ?", userID, roleID).First(&item).Error

	_ = redis.InvalidateUserJWT(ctx, userID)
	return &item, nil
}

// SyncUserRoles replaces all roles assigned to a user in a single atomic transaction.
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

	if userID == 1 || strings.EqualFold(user.Username, "admin") {
		var adminRole models.Role
		if err := s.dbInstance.DB.WithContext(ctx).Where("name = ? OR id = ?", "Admin", 1).First(&adminRole).Error; err == nil {
			hasAdmin := false
			for _, rid := range roleIDs {
				if rid == adminRole.ID {
					hasAdmin = true
					break
				}
			}
			if !hasAdmin {
				return nil, errors.New("admin role is protected and cannot be revoked from default administrator")
			}
		}
	}

	if len(roleIDs) > 0 {
		var validCount int64
		if err := s.dbInstance.DB.WithContext(ctx).Model(&models.Role{}).
			Where("id IN ? AND deleted_at IS NULL", roleIDs).Count(&validCount).Error; err != nil {
			return nil, err
		}
		if int(validCount) != len(roleIDs) {
			return nil, errors.New("one or more role_ids do not exist")
		}
	}

	items := make([]models.UserRole, 0, len(roleIDs))
	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&models.UserRole{}).Error; err != nil {
			return err
		}

		if len(roleIDs) > 0 {
			for _, rid := range roleIDs {
				items = append(items, models.UserRole{
					UserID: userID,
					RoleID: rid,
				})
			}
			if err := tx.Create(&items).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("[ERROR] failed to sync user roles: %v", err)
		return nil, fmt.Errorf("failed to sync user roles: %w", err)
	}

	_ = redis.InvalidateUserJWT(ctx, userID)
	return items, nil
}

// DeleteUserRole removes a specific role assignment from a user.
func (s *rbacServiceImpl) DeleteUserRole(ctx context.Context, userID, roleID uint) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	var user models.User
	if err := s.dbInstance.DB.WithContext(ctx).First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		return err
	}

	if userID == 1 || strings.EqualFold(user.Username, "admin") {
		var role models.Role
		if err := s.dbInstance.DB.WithContext(ctx).First(&role, roleID).Error; err == nil && strings.EqualFold(role.Name, "Admin") {
			return errors.New("cannot remove Admin role from primary administrator account")
		}
	}

	res := s.dbInstance.DB.WithContext(ctx).
		Where("user_id = ? AND role_id = ?", userID, roleID).
		Delete(&models.UserRole{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrUserRoleNotFound
	}

	_ = redis.InvalidateUserJWT(ctx, userID)
	return nil
}

// ListRoles retrieves all non-deleted roles.
func (s *rbacServiceImpl) ListRoles(ctx context.Context) ([]models.Role, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	roles := make([]models.Role, 0, 8)
	if err := s.dbInstance.DB.WithContext(ctx).
		Where("deleted_at IS NULL").
		Order("id ASC").
		Find(&roles).Error; err != nil {
		log.Printf("[ERROR] failed to list roles: %v", err)
		return nil, fmt.Errorf("failed to list roles: %w", err)
	}
	return roles, nil
}
