package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"logistic_bgs/apps/auth/dtos"
	"logistic_bgs/apps/auth/services"
	"logistic_bgs/pkg/response"
	"logistic_bgs/pkg/validator"

	"github.com/gin-gonic/gin"
)

// UserHandler provides HTTP handlers for managing users and role assignments.
type UserHandler struct {
	service services.UserService
}

// NewUserHandler constructs a new UserHandler instance.
func NewUserHandler(service services.UserService) *UserHandler {
	return &UserHandler{
		service: service,
	}
}

// List handles querying users with search, role filtering, and pagination.
func (h *UserHandler) List(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	search := c.Query("search")
	role := c.Query("role")

	filter := dtos.UserFilter{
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

	response.SuccessWithPagination(c, http.StatusOK, "Users retrieved successfully", pagination.Items, pagination.Page, pagination.Limit, pagination.Total)
}

// Get handles retrieving a single user by ID.
func (h *UserHandler) Get(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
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
func (h *UserHandler) Create(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()

	var req dtos.UserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", validator.FormatBindError(err))
		return
	}

	valErrors := validator.ValidateStruct(ctx, &req)
	if valErrors == nil {
		valErrors = make(map[string][]string)
	}
	if req.Username == nil || strings.TrimSpace(*req.Username) == "" {
		valErrors["username"] = append(valErrors["username"], "username is required")
	}
	if req.Password == nil || *req.Password == "" {
		valErrors["password"] = append(valErrors["password"], "password is required")
	}
	if len(valErrors) > 0 {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	var fullName, role string
	if req.FullName != nil {
		fullName = *req.FullName
	}
	if req.Role != nil {
		role = *req.Role
	}
	var roleIDs []uint
	if req.RoleIDs != nil {
		roleIDs = *req.RoleIDs
	}

	dto := dtos.CreateUserDTO{
		Username: strings.TrimSpace(*req.Username),
		Password: *req.Password,
		FullName: fullName,
		Role:     role,
		IsActive: isActive,
		RoleIDs:  roleIDs,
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
func (h *UserHandler) Update(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid user ID", map[string][]string{
			"id": {"user ID must be a valid positive integer"},
		})
		return
	}

	var req dtos.UserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", validator.FormatBindError(err))
		return
	}

	if valErrors := validator.ValidateStruct(ctx, &req); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	dto := dtos.UpdateUserDTO{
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
func (h *UserHandler) Delete(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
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
func (h *UserHandler) AssignRoles(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid user ID", map[string][]string{
			"id": {"user ID must be a valid positive integer"},
		})
		return
	}

	var req dtos.AssignUserRolesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", validator.FormatBindError(err))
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
