package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/models"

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

// UserFilter defines search, role filtering, and pagination options for user queries.
type UserFilter struct {
	Search string
	Role   string
	Page   int
	Limit  int
}

// UserResponse represents a sanitized public user object with roles.
type UserResponse struct {
	ID        uint          `json:"id"`
	Username  string        `json:"username"`
	FullName  string        `json:"full_name"`
	Role      string        `json:"role"`
	IsActive  bool          `json:"is_active"`
	Roles     []models.Role `json:"roles"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

// UserPagination wraps paginated user list results with metadata.
type UserPagination struct {
	Total int64          `json:"total"`
	Page  int            `json:"page"`
	Limit int            `json:"limit"`
	Items []UserResponse `json:"items"`
}

// CreateUserDTO defines payload attributes for creating a user account.
type CreateUserDTO struct {
	Username string
	Password string
	FullName string
	Role     string
	IsActive bool
	RoleIDs  []uint
}

// UpdateUserDTO defines payload attributes for updating a user account.
type UpdateUserDTO struct {
	FullName *string
	Password *string
	Role     *string
	IsActive *bool
	RoleIDs  *[]uint
}

// UserService defines business logic operations for managing user accounts and roles.
type UserService interface {
	List(ctx context.Context, filter UserFilter) (*UserPagination, error)
	GetByID(ctx context.Context, id uint) (*UserResponse, error)
	Create(ctx context.Context, dto CreateUserDTO) (*UserResponse, error)
	Update(ctx context.Context, id uint, dto UpdateUserDTO) (*UserResponse, error)
	Delete(ctx context.Context, id uint) error
	AssignRoles(ctx context.Context, id uint, roleIDs []uint) (*UserResponse, error)
}

// userServiceImpl implements UserService using GORM with connection pooling and context cancellation.
type userServiceImpl struct {
	dbInstance *database.DBInstance
}

// NewUserService constructs a new UserService instance.
//
// Params:
//   - dbInstance: *database.DBInstance encapsulating the active database handle.
//
// Returns:
//   - UserService: initialized service instance.
func NewUserService(dbInstance *database.DBInstance) UserService {
	return &userServiceImpl{
		dbInstance: dbInstance,
	}
}

// toUserResponse maps a models.User into a sanitized UserResponse with preloaded Roles.
func toUserResponse(u *models.User) UserResponse {
	roles := u.Roles
	if roles == nil {
		roles = make([]models.Role, 0)
	}
	return UserResponse{
		ID:        u.ID,
		Username:  u.Username,
		FullName:  u.FullName,
		Role:      u.Role,
		IsActive:  u.IsActive,
		Roles:     roles,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
}

// List queries users with optional keyword search, role filtering, and pagination.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - filter: UserFilter containing search term, role string, page, and limit.
//
// Returns:
//   - *UserPagination: paginated user records and count metadata.
//   - error: database query error if any.
func (s *userServiceImpl) List(ctx context.Context, filter UserFilter) (*UserPagination, error) {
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
			q = q.Where("LOWER(username) LIKE ? OR LOWER(full_name) LIKE ?", searchTerm, searchTerm)
		}
		if filter.Role != "" {
			q = q.Where("role = ?", strings.TrimSpace(filter.Role))
		}
		return q
	}

	var (
		wg       sync.WaitGroup
		total    int64
		countErr error
		users    = make([]models.User, 0, limit)
		findErr  error
	)

	wg.Add(2)
	// Concurrent count query
	go func() {
		defer wg.Done()
		countQuery := buildQuery(s.dbInstance.DB.WithContext(ctx))
		if err := countQuery.Count(&total).Error; err != nil {
			countErr = fmt.Errorf("failed to count users: %w", err)
		}
	}()

	// Concurrent find query
	go func() {
		defer wg.Done()
		findQuery := buildQuery(s.dbInstance.DB.WithContext(ctx))
		if err := findQuery.Preload("Roles").Order("id ASC").Limit(limit).Offset(offset).Find(&users).Error; err != nil {
			findErr = fmt.Errorf("failed to find users: %w", err)
		}
	}()

	wg.Wait()

	if countErr != nil {
		return nil, countErr
	}
	if findErr != nil {
		return nil, findErr
	}

	items := make([]UserResponse, 0, len(users))
	for i := range users {
		items = append(items, toUserResponse(&users[i]))
	}

	return &UserPagination{
		Total: total,
		Page:  page,
		Limit: limit,
		Items: items,
	}, nil
}

// GetByID retrieves a single user record by its primary key with preloaded roles.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - id: uint primary key of the user.
//
// Returns:
//   - *UserResponse: sanitized user details.
//   - error: ErrUserNotFound if nonexistent, or database query error.
func (s *userServiceImpl) GetByID(ctx context.Context, id uint) (*UserResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var user models.User
	if err := s.dbInstance.DB.WithContext(ctx).Preload("Roles").First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	res := toUserResponse(&user)
	return &res, nil
}

// Create inserts a new user record with hashed credentials and optional role assignments.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - dto: CreateUserDTO payload containing username, password, full name, role, and role IDs.
//
// Returns:
//   - *UserResponse: sanitized created user details.
//   - error: ErrUsernameTaken if username exists, or database error.
func (s *userServiceImpl) Create(ctx context.Context, dto CreateUserDTO) (*UserResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	trimmedUsername := strings.TrimSpace(dto.Username)
	if trimmedUsername == "" {
		return nil, ErrInvalidUserData
	}

	// Check username collision
	var existing models.User
	if err := s.dbInstance.DB.WithContext(ctx).Where("LOWER(username) = ?", strings.ToLower(trimmedUsername)).First(&existing).Error; err == nil {
		return nil, ErrUsernameTaken
	}

	user := models.User{
		Username: trimmedUsername,
		FullName: strings.TrimSpace(dto.FullName),
		Role:     dto.Role,
		IsActive: dto.IsActive,
	}
	if user.Role == "" {
		user.Role = "user"
	}

	if err := user.SetPassword(dto.Password); err != nil {
		return nil, err
	}

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}

		if len(dto.RoleIDs) > 0 {
			userRoles := make([]models.UserRole, 0, len(dto.RoleIDs))
			for _, roleID := range dto.RoleIDs {
				userRoles = append(userRoles, models.UserRole{
					UserID: user.ID,
					RoleID: roleID,
				})
			}
			if err := tx.Create(&userRoles).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	database.InvalidateUserPermissionCache(user.ID)

	return s.GetByID(ctx, user.ID)
}

// Update modifies an existing user record and synchronizes associated roles.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - id: uint primary key of the target user.
//   - dto: UpdateUserDTO payload with selective field pointers.
//
// Returns:
//   - *UserResponse: updated user record.
//   - error: ErrUserNotFound if missing, or database error.
func (s *userServiceImpl) Update(ctx context.Context, id uint, dto UpdateUserDTO) (*UserResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var user models.User
	if err := s.dbInstance.DB.WithContext(ctx).First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		updates := make(map[string]any)

		if dto.FullName != nil {
			updates["full_name"] = strings.TrimSpace(*dto.FullName)
		}
		if dto.Role != nil && *dto.Role != "" {
			updates["role"] = strings.TrimSpace(*dto.Role)
		}
		if dto.IsActive != nil {
			updates["is_active"] = *dto.IsActive
		}
		if dto.Password != nil && *dto.Password != "" {
			if err := user.SetPassword(*dto.Password); err != nil {
				return err
			}
			updates["password_hash"] = user.PasswordHash
		}

		if len(updates) > 0 {
			if err := tx.Model(&user).Updates(updates).Error; err != nil {
				return err
			}
		}

		if dto.RoleIDs != nil {
			if err := tx.Where("user_id = ?", user.ID).Delete(&models.UserRole{}).Error; err != nil {
				return err
			}
			if len(*dto.RoleIDs) > 0 {
				newRoles := make([]models.UserRole, 0, len(*dto.RoleIDs))
				for _, rID := range *dto.RoleIDs {
					newRoles = append(newRoles, models.UserRole{
						UserID: user.ID,
						RoleID: rID,
					})
				}
				if err := tx.Create(&newRoles).Error; err != nil {
					return err
				}
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	database.InvalidateUserPermissionCache(user.ID)

	return s.GetByID(ctx, user.ID)
}

// Delete soft-deletes a user record from the database. Prohibits deleting the 'admin' user.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - id: uint primary key of the target user.
//
// Returns:
//   - error: ErrUserNotFound, ErrCannotDeleteAdmin, or database error.
func (s *userServiceImpl) Delete(ctx context.Context, id uint) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	var user models.User
	if err := s.dbInstance.DB.WithContext(ctx).First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		return err
	}

	if strings.ToLower(user.Username) == "admin" {
		return ErrCannotDeleteAdmin
	}

	return s.dbInstance.DB.WithContext(ctx).Delete(&user).Error
}

// AssignRoles synchronizes the roles assigned to a user in an atomic transaction.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - id: uint primary key of the user.
//   - roleIDs: []uint slice of role IDs to associate.
//
// Returns:
//   - *UserResponse: updated user record with loaded roles.
//   - error: database or validation error if any.
func (s *userServiceImpl) AssignRoles(ctx context.Context, id uint, roleIDs []uint) (*UserResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var user models.User
	if err := s.dbInstance.DB.WithContext(ctx).First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", user.ID).Delete(&models.UserRole{}).Error; err != nil {
			return err
		}

		if len(roleIDs) > 0 {
			userRoles := make([]models.UserRole, 0, len(roleIDs))
			for _, rID := range roleIDs {
				userRoles = append(userRoles, models.UserRole{
					UserID: user.ID,
					RoleID: rID,
				})
			}
			if err := tx.Create(&userRoles).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	database.InvalidateUserPermissionCache(user.ID)

	return s.GetByID(ctx, user.ID)
}
