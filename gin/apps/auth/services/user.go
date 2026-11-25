package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"logistic_bgs/apps/auth/dtos"
	"logistic_bgs/apps/auth/models"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/redis"

	"gorm.io/gorm"
)

var (
	// ErrUsernameTaken indicates the chosen username is already taken by another account.
	ErrUsernameTaken = errors.New("username is already taken")
	// ErrInvalidUserData indicates invalid payload or parameters for user operations.
	ErrInvalidUserData = errors.New("invalid user data")
	// ErrCannotDeleteAdmin prohibits deleting the primary system administrator account.
	ErrCannotDeleteAdmin = errors.New("cannot delete default administrator account")
)

// UserService defines business logic operations for managing user accounts and roles.
type UserService interface {
	List(ctx context.Context, filter dtos.UserFilter) (*dtos.UserPagination, error)
	GetByID(ctx context.Context, id uint) (*dtos.UserResponse, error)
	Create(ctx context.Context, dto dtos.CreateUserDTO) (*dtos.UserResponse, error)
	Update(ctx context.Context, id uint, dto dtos.UpdateUserDTO) (*dtos.UserResponse, error)
	Delete(ctx context.Context, id uint) error
	AssignRoles(ctx context.Context, id uint, roleIDs []uint) (*dtos.UserResponse, error)
}

// userServiceImpl implements UserService using GORM with connection pooling and context cancellation.
type userServiceImpl struct {
	dbInstance *database.DBInstance
}

// NewUserService constructs a new UserService instance.
func NewUserService(dbInstance *database.DBInstance) UserService {
	return &userServiceImpl{
		dbInstance: dbInstance,
	}
}

// toUserResponse maps a models.User into a sanitized UserResponse with preloaded active Roles.
func toUserResponse(u *models.User) dtos.UserResponse {
	activeRoles := make([]models.Role, 0, len(u.Roles))
	for _, r := range u.Roles {
		if !r.DeletedAt.Valid {
			activeRoles = append(activeRoles, r)
		}
	}

	primaryRole := u.Role
	if len(activeRoles) > 0 {
		hasPrimary := false
		for _, r := range activeRoles {
			if strings.EqualFold(r.Name, primaryRole) {
				hasPrimary = true
				break
			}
		}
		if !hasPrimary {
			primaryRole = activeRoles[0].Name
		}
	} else if strings.ToLower(u.Username) != "admin" {
		primaryRole = ""
	}

	return dtos.UserResponse{
		ID:        u.ID,
		Username:  u.Username,
		FullName:  u.FullName,
		Role:      primaryRole,
		IsActive:  u.IsActive,
		Roles:     activeRoles,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
}

// List queries users with optional keyword search, role filtering, and pagination.
func (s *userServiceImpl) List(ctx context.Context, filter dtos.UserFilter) (*dtos.UserPagination, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 {
		limit = 10
	} else if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit

	buildQuery := func(db *gorm.DB) *gorm.DB {
		q := db.Model(&models.User{})
		if filter.Search != "" {
			searchTerm := "%" + strings.ToLower(strings.TrimSpace(filter.Search)) + "%"
			q = q.Where("LOWER(users.username) LIKE ? OR LOWER(users.full_name) LIKE ?", searchTerm, searchTerm)
		}
		if filter.Role != "" {
			targetRole := strings.TrimSpace(filter.Role)
			q = q.Where(
				"LOWER(users.role) = LOWER(?) OR EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = users.id AND r.deleted_at IS NULL AND LOWER(r.name) = LOWER(?))",
				targetRole, targetRole,
			)
		}
		return q
	}

	var total int64
	var users []models.User
	var countErr, findErr error

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		countErr = buildQuery(s.dbInstance.DB.WithContext(ctx)).Count(&total).Error
	}()

	go func() {
		defer wg.Done()
		findErr = buildQuery(s.dbInstance.DB.WithContext(ctx)).
			Preload("Roles", func(db *gorm.DB) *gorm.DB {
				return db.Where("deleted_at IS NULL").Order("id ASC")
			}).
			Order("users.id ASC").
			Limit(limit).
			Offset(offset).
			Find(&users).Error
	}()

	wg.Wait()

	if countErr != nil {
		return nil, fmt.Errorf("failed to count users: %w", countErr)
	}
	if findErr != nil {
		return nil, fmt.Errorf("failed to fetch users: %w", findErr)
	}

	responses := make([]dtos.UserResponse, len(users))
	for i := range users {
		responses[i] = toUserResponse(&users[i])
	}

	return &dtos.UserPagination{
		Total: total,
		Page:  page,
		Limit: limit,
		Items: responses,
	}, nil
}

// GetByID fetches a single user along with assigned roles.
func (s *userServiceImpl) GetByID(ctx context.Context, id uint) (*dtos.UserResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var user models.User
	err := s.dbInstance.DB.WithContext(ctx).
		Preload("Roles", func(db *gorm.DB) *gorm.DB {
			return db.Where("deleted_at IS NULL").Order("id ASC")
		}).
		First(&user, id).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("user not found")
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	resp := toUserResponse(&user)
	return &resp, nil
}

// Create provisions a new user account with hashed password and associated roles.
func (s *userServiceImpl) Create(ctx context.Context, dto dtos.CreateUserDTO) (*dtos.UserResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	username := strings.TrimSpace(dto.Username)
	if username == "" {
		return nil, ErrInvalidUserData
	}

	var count int64
	if err := s.dbInstance.DB.WithContext(ctx).Model(&models.User{}).
		Where("LOWER(username) = LOWER(?)", username).Count(&count).Error; err != nil {
		return nil, fmt.Errorf("failed to verify username uniqueness: %w", err)
	}
	if count > 0 {
		return nil, ErrUsernameTaken
	}

	user := models.User{
		Username: username,
		FullName: strings.TrimSpace(dto.FullName),
		Role:     strings.TrimSpace(dto.Role),
		IsActive: dto.IsActive,
	}

	if err := user.SetPassword(dto.Password); err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}

		if len(dto.RoleIDs) > 0 {
			var validRoleCount int64
			if err := tx.Model(&models.Role{}).Where("id IN ? AND deleted_at IS NULL", dto.RoleIDs).Count(&validRoleCount).Error; err != nil {
				return err
			}
			if int(validRoleCount) != len(dto.RoleIDs) {
				return errors.New("one or more assigned roles do not exist")
			}

			userRoles := make([]models.UserRole, 0, len(dto.RoleIDs))
			for _, rid := range dto.RoleIDs {
				userRoles = append(userRoles, models.UserRole{
					UserID: user.ID,
					RoleID: rid,
				})
			}
			if err := tx.Create(&userRoles).Error; err != nil {
				return err
			}
		}
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	return s.GetByID(ctx, user.ID)
}

// Update mutates an existing user's attributes and password.
func (s *userServiceImpl) Update(ctx context.Context, id uint, dto dtos.UpdateUserDTO) (*dtos.UserResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var user models.User
	if err := s.dbInstance.DB.WithContext(ctx).First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("user not found")
		}
		return nil, fmt.Errorf("failed to find user: %w", err)
	}

	if dto.FullName != nil {
		user.FullName = strings.TrimSpace(*dto.FullName)
	}
	if dto.IsActive != nil {
		if id == 1 && !*dto.IsActive {
			return nil, errors.New("cannot deactivate default administrator account")
		}
		user.IsActive = *dto.IsActive
	}
	if dto.Role != nil {
		user.Role = strings.TrimSpace(*dto.Role)
	}
	if dto.Password != nil && strings.TrimSpace(*dto.Password) != "" {
		if err := user.SetPassword(*dto.Password); err != nil {
			return nil, fmt.Errorf("failed to hash password: %w", err)
		}
	}

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&user).Error; err != nil {
			return err
		}

		if dto.RoleIDs != nil {
			if id == 1 {
				var adminRole models.Role
				if err := tx.Where("name = ? OR id = ?", "Admin", 1).First(&adminRole).Error; err == nil {
					hasAdmin := false
					for _, rID := range *dto.RoleIDs {
						if rID == adminRole.ID {
							hasAdmin = true
							break
						}
					}
					if !hasAdmin {
						return errors.New("admin role is protected and cannot be revoked from default administrator")
					}
				}
			}

			if err := tx.Where("user_id = ?", id).Delete(&models.UserRole{}).Error; err != nil {
				return err
			}

			if len(*dto.RoleIDs) > 0 {
				var validRoleCount int64
				if err := tx.Model(&models.Role{}).Where("id IN ? AND deleted_at IS NULL", *dto.RoleIDs).Count(&validRoleCount).Error; err != nil {
					return err
				}
				if int(validRoleCount) != len(*dto.RoleIDs) {
					return errors.New("one or more assigned roles do not exist")
				}

				userRoles := make([]models.UserRole, 0, len(*dto.RoleIDs))
				for _, rid := range *dto.RoleIDs {
					userRoles = append(userRoles, models.UserRole{
						UserID: id,
						RoleID: rid,
					})
				}
				if err := tx.Create(&userRoles).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to update user: %w", err)
	}

	_ = redis.InvalidateUserJWT(ctx, id)
	return s.GetByID(ctx, id)
}

// Delete removes an existing user account and revokes active tokens.
func (s *userServiceImpl) Delete(ctx context.Context, id uint) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if id == 1 {
		return ErrCannotDeleteAdmin
	}

	var user models.User
	if err := s.dbInstance.DB.WithContext(ctx).First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("user not found")
		}
		return fmt.Errorf("failed to find user: %w", err)
	}

	if strings.ToLower(user.Username) == "admin" {
		return ErrCannotDeleteAdmin
	}

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", id).Delete(&models.UserRole{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&models.RefreshToken{}).Error; err != nil {
			return err
		}
		return tx.Delete(&user).Error
	})

	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}

	_ = redis.InvalidateUserJWT(ctx, id)
	return nil
}

// AssignRoles synchronizes the complete set of roles for a target user.
func (s *userServiceImpl) AssignRoles(ctx context.Context, id uint, roleIDs []uint) (*dtos.UserResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var user models.User
	if err := s.dbInstance.DB.WithContext(ctx).First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("user not found")
		}
		return nil, fmt.Errorf("failed to find user: %w", err)
	}

	if id == 1 || strings.ToLower(user.Username) == "admin" {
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

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", id).Delete(&models.UserRole{}).Error; err != nil {
			return err
		}

		if len(roleIDs) > 0 {
			var validRoleCount int64
			if err := tx.Model(&models.Role{}).Where("id IN ? AND deleted_at IS NULL", roleIDs).Count(&validRoleCount).Error; err != nil {
				return err
			}
			if int(validRoleCount) != len(roleIDs) {
				return errors.New("one or more assigned roles do not exist")
			}

			userRoles := make([]models.UserRole, 0, len(roleIDs))
			for _, rid := range roleIDs {
				userRoles = append(userRoles, models.UserRole{
					UserID: id,
					RoleID: rid,
				})
			}
			if err := tx.Create(&userRoles).Error; err != nil {
				return err
			}
		}
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to assign roles: %w", err)
	}

	_ = redis.InvalidateUserJWT(ctx, id)
	return s.GetByID(ctx, id)
}
