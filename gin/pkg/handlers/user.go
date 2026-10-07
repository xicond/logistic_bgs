package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"logistic_bgs/pkg/response"
	"logistic_bgs/pkg/services"
	"logistic_bgs/pkg/validator"

	"github.com/gin-gonic/gin"
)

// UserHandler provides HTTP handlers for managing users and role assignments.
type UserHandler struct {
	service services.UserService
}

// NewUserHandler constructs a new UserHandler instance.
//
// Params:
//   - service: services.UserService business logic implementation.
//
// Returns:
//   - *UserHandler: initialized handler instance.
func NewUserHandler(service services.UserService) *UserHandler {
	return &UserHandler{
		service: service,
	}
}

// CreateUserRequest defines payload validation for creating a new user account.
type CreateUserRequest struct {
	Username string `json:"username" validate:"required,min=3,max=64"`
	Password string `json:"password" validate:"required,min=6,max=72"`
	FullName string `json:"full_name" validate:"omitempty,max=128"`
	Role     string `json:"role" validate:"omitempty,max=32"`
	IsActive *bool  `json:"is_active" validate:"omitempty"`
	RoleIDs  []uint `json:"role_ids" validate:"omitempty,dive,db_exists=roles.id"`
}

// UpdateUserRequest defines payload validation for modifying an existing user account.
type UpdateUserRequest struct {
	FullName *string `json:"full_name" validate:"omitempty,max=128"`
	Password *string `json:"password" validate:"omitempty,min=6,max=72"`
	Role     *string `json:"role" validate:"omitempty,max=32"`
	IsActive *bool   `json:"is_active" validate:"omitempty"`
	RoleIDs  *[]uint `json:"role_ids" validate:"omitempty,dive,db_exists=roles.id"`
}

// AssignUserRolesRequest defines payload validation for synchronizing user roles.
type AssignUserRolesRequest struct {
	RoleIDs []uint `json:"role_ids" validate:"required,min=1,dive,db_exists=roles.id"`
}

// List handles querying users with search, role filtering, and pagination.
//
// Params:
//   - c: *gin.Context HTTP request context.
func (h *UserHandler) List(c *gin.Context) {
	ctx := c.Request.Context()

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	search := c.Query("search")
	role := c.Query("role")

	filter := services.UserFilter{
		Search: search,
		Role:   role,
		Page:   page,
		Limit:  limit,
	}

	pagination, err := h.service.List(ctx, filter)
	if err != nil {
		if errors.Is(err, ctx.Err()) {
			response.Error(c, http.StatusRequestTimeout, "Request cancelled by client", nil)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve users", map[string][]string{
			"database": {err.Error()},
		})
		return
	}

	response.Success(c, http.StatusOK, "Users retrieved successfully", pagination)
}

// Get handles retrieving a single user by ID.
//
// Params:
//   - c: *gin.Context HTTP request context.
func (h *UserHandler) Get(c *gin.Context) {
	ctx := c.Request.Context()

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid user ID", map[string][]string{
			"id": {"user ID must be a valid positive integer"},
		})
		return
	}

	user, err := h.service.GetByID(ctx, uint(id))
	if err != nil {
		if errors.Is(err, services.ErrUserNotFound) {
			response.Error(c, http.StatusNotFound, "User not found", nil)
			return
		}
		if errors.Is(err, ctx.Err()) {
			response.Error(c, http.StatusRequestTimeout, "Request cancelled by client", nil)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve user", map[string][]string{
			"database": {err.Error()},
		})
		return
	}

	response.Success(c, http.StatusOK, "User retrieved successfully", user)
}

// Create handles creating a new user account.
//
// Params:
//   - c: *gin.Context HTTP request context.
func (h *UserHandler) Create(c *gin.Context) {
	ctx := c.Request.Context()

	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request payload", map[string][]string{
			"body": {"failed to parse request body: " + err.Error()},
		})
		return
	}

	if valErrors := validator.ValidateStruct(ctx, &req); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	dto := services.CreateUserDTO{
		Username: req.Username,
		Password: req.Password,
		FullName: req.FullName,
		Role:     req.Role,
		IsActive: isActive,
		RoleIDs:  req.RoleIDs,
	}

	user, err := h.service.Create(ctx, dto)
	if err != nil {
		if errors.Is(err, services.ErrUsernameTaken) {
			response.Error(c, http.StatusBadRequest, "Username already taken", map[string][]string{
				"username": {"this username is already registered"},
			})
			return
		}
		if errors.Is(err, ctx.Err()) {
			response.Error(c, http.StatusRequestTimeout, "Request cancelled by client", nil)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to create user", map[string][]string{
			"database": {err.Error()},
		})
		return
	}

	response.Success(c, http.StatusCreated, "User created successfully", user)
}

// Update handles modifying an existing user account.
//
// Params:
//   - c: *gin.Context HTTP request context.
func (h *UserHandler) Update(c *gin.Context) {
	ctx := c.Request.Context()

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid user ID", map[string][]string{
			"id": {"user ID must be a valid positive integer"},
		})
		return
	}

	var req UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request payload", map[string][]string{
			"body": {"failed to parse request body: " + err.Error()},
		})
		return
	}

	if valErrors := validator.ValidateStruct(ctx, &req); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	dto := services.UpdateUserDTO{
		FullName: req.FullName,
		Password: req.Password,
		Role:     req.Role,
		IsActive: req.IsActive,
		RoleIDs:  req.RoleIDs,
	}

	user, err := h.service.Update(ctx, uint(id), dto)
	if err != nil {
		if errors.Is(err, services.ErrUserNotFound) {
			response.Error(c, http.StatusNotFound, "User not found", nil)
			return
		}
		if errors.Is(err, ctx.Err()) {
			response.Error(c, http.StatusRequestTimeout, "Request cancelled by client", nil)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to update user", map[string][]string{
			"database": {err.Error()},
		})
		return
	}

	response.Success(c, http.StatusOK, "User updated successfully", user)
}

// Delete handles soft-deleting a user account.
//
// Params:
//   - c: *gin.Context HTTP request context.
func (h *UserHandler) Delete(c *gin.Context) {
	ctx := c.Request.Context()

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid user ID", map[string][]string{
			"id": {"user ID must be a valid positive integer"},
		})
		return
	}

	err = h.service.Delete(ctx, uint(id))
	if err != nil {
		if errors.Is(err, services.ErrUserNotFound) {
			response.Error(c, http.StatusNotFound, "User not found", nil)
			return
		}
		if errors.Is(err, services.ErrCannotDeleteAdmin) {
			response.Error(c, http.StatusBadRequest, "Cannot delete default administrator", map[string][]string{
				"user": {"the default admin user cannot be deleted"},
			})
			return
		}
		if errors.Is(err, ctx.Err()) {
			response.Error(c, http.StatusRequestTimeout, "Request cancelled by client", nil)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to delete user", map[string][]string{
			"database": {err.Error()},
		})
		return
	}

	response.Success(c, http.StatusOK, "User deleted successfully", nil)
}

// AssignRoles handles synchronizing role associations for a user.
//
// Params:
//   - c: *gin.Context HTTP request context.
func (h *UserHandler) AssignRoles(c *gin.Context) {
	ctx := c.Request.Context()

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid user ID", map[string][]string{
			"id": {"user ID must be a valid positive integer"},
		})
		return
	}

	var req AssignUserRolesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request payload", map[string][]string{
			"body": {"failed to parse request body: " + err.Error()},
		})
		return
	}

	if valErrors := validator.ValidateStruct(ctx, &req); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	user, err := h.service.AssignRoles(ctx, uint(id), req.RoleIDs)
	if err != nil {
		if errors.Is(err, services.ErrUserNotFound) {
			response.Error(c, http.StatusNotFound, "User not found", nil)
			return
		}
		if errors.Is(err, ctx.Err()) {
			response.Error(c, http.StatusRequestTimeout, "Request cancelled by client", nil)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to assign roles to user", map[string][]string{
			"database": {err.Error()},
		})
		return
	}

	response.Success(c, http.StatusOK, "Roles assigned to user successfully", user)
}
