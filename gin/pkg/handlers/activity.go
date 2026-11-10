package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"logistic_bgs/pkg/middleware"
	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/response"
	"logistic_bgs/pkg/services"
	"logistic_bgs/pkg/validator"

	"github.com/gin-gonic/gin"
)

// ActivityHandler provides HTTP endpoint handlers for managing cargo activities and Excel imports.
type ActivityHandler struct {
	service services.ActivityService
}

// isContextCanceled determines whether an error was triggered by HTTP client disconnection or context timeout.
func isContextCanceled(err error, ctx context.Context) bool {
	if ctx != nil && ctx.Err() != nil {
		return true
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	if err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "context canceled") || strings.Contains(lower, "context deadline exceeded") {
			return true
		}
	}
	return false
}
//
// Params:
//   - service: services.ActivityService business logic implementation.
//
// Returns:
//   - *ActivityHandler: initialized handler instance.
func NewActivityHandler(service services.ActivityService) *ActivityHandler {
	return &ActivityHandler{
		service: service,
	}
}

// List handles paginated retrieval of activities with filtering for client, Instruction No., OR Number, Start, Due, From, To.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ActivityHandler) List(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	filter := models.ActivityFilter{
		Page:          page,
		Limit:         limit,
		Client:        c.Query("client"),
		InstructionNo: c.Query("instruction_no"),
		ORNumber:      c.Query("or_number"),
		Start:         c.Query("start"),
		Due:           c.Query("due"),
		From:          c.Query("from"),
		To:            c.Query("to"),
		SortBy:        c.DefaultQuery("sort_by", "id"),
		SortOrder:     c.DefaultQuery("sort_order", "desc"),
	}

	res, err := h.service.List(ctx, filter)
	if err != nil {
		if isContextCanceled(err, ctx) {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve activities", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Activities retrieved successfully", res)
}

// Get handles retrieving a single activity record by ID.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ActivityHandler) Get(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid activity ID", map[string][]string{
			"id": {"activity ID must be a positive integer"},
		})
		return
	}

	act, err := h.service.GetByID(ctx, uint(id))
	if err != nil {
		if errors.Is(err, services.ErrActivityNotFound) {
			response.Error(c, http.StatusNotFound, "Activity not found", "No activity exists with the provided ID")
			return
		}
		if isContextCanceled(err, ctx) {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve activity", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Activity retrieved successfully", act)
}

// Create handles creating a new activity record with client matching.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ActivityHandler) Create(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var req models.ActivityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", validator.FormatBindError(err))
		return
	}

	valErrors := validator.ValidateStruct(ctx, &req)
	if valErrors == nil {
		valErrors = make(map[string][]string)
	}
	if req.Client == nil || strings.TrimSpace(*req.Client) == "" {
		valErrors["client"] = append(valErrors["client"], "client is required")
	}
	if req.InstructionNo == nil || strings.TrimSpace(*req.InstructionNo) == "" {
		valErrors["instruction_no"] = append(valErrors["instruction_no"], "instruction_no is required")
	}
	if len(valErrors) > 0 {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	username, _ := c.Get(middleware.ContextKeyUsername)
	usernameStr, _ := username.(string)

	act, err := h.service.Create(ctx, &req, usernameStr)
	if err != nil {
		if isContextCanceled(err, ctx) {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}
		if errors.Is(err, services.ErrInstructionNoTaken) {
			response.ValidationError(c, http.StatusBadRequest, "Validation failed", map[string][]string{
				"instruction_no": {"instruction_no already exists"},
			})
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to create activity", err.Error())
		return
	}

	response.Success(c, http.StatusCreated, "Activity created successfully", act)
}

// Update handles updating an existing activity record.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ActivityHandler) Update(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid activity ID", map[string][]string{
			"id": {"activity ID must be a positive integer"},
		})
		return
	}

	var req models.ActivityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", validator.FormatBindError(err))
		return
	}

	if valErrors := validator.ValidateStruct(ctx, &req); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	username, _ := c.Get(middleware.ContextKeyUsername)
	usernameStr, _ := username.(string)

	act, err := h.service.Update(ctx, uint(id), &req, usernameStr)
	if err != nil {
		if errors.Is(err, services.ErrActivityNotFound) {
			response.Error(c, http.StatusNotFound, "Activity not found", "No activity exists with the provided ID")
			return
		}
		if errors.Is(err, services.ErrInstructionNoTaken) {
			response.ValidationError(c, http.StatusBadRequest, "Validation failed", map[string][]string{
				"instruction_no": {"instruction_no already exists"},
			})
			return
		}
		if isContextCanceled(err, ctx) {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to update activity", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Activity updated successfully", act)
}

// Delete handles soft deleting an activity record.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ActivityHandler) Delete(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid activity ID", map[string][]string{
			"id": {"activity ID must be a positive integer"},
		})
		return
	}

	username, _ := c.Get(middleware.ContextKeyUsername)
	usernameStr, _ := username.(string)

	if err := h.service.Delete(ctx, uint(id), usernameStr); err != nil {
		if errors.Is(err, services.ErrActivityNotFound) {
			response.Error(c, http.StatusNotFound, "Activity not found", "No activity exists with the provided ID")
			return
		}
		if isContextCanceled(err, ctx) {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to delete activity", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Activity deleted successfully", gin.H{"id": id})
}

// Import handles importing activities from an uploaded Excel (.xlsx or .xls) file using Excelize.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ActivityHandler) Import(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	const maxUploadSize = 20 << 20 // 20 MB limit
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadSize)

	file, err := c.FormFile("file")
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Missing file parameter or file exceeds size limit (20MB)", map[string][]string{
			"file": {"excel file is required (multipart field 'file', max 20MB)"},
		})
		return
	}

	if file.Size > maxUploadSize {
		response.ValidationError(c, http.StatusBadRequest, "File size exceeds limit", map[string][]string{
			"file": {"file size exceeds maximum allowed limit of 20MB"},
		})
		return
	}

	// Validate extension
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if ext != ".xlsx" && ext != ".xls" {
		response.ValidationError(c, http.StatusBadRequest, "Invalid file format", map[string][]string{
			"file": {"only .xlsx and .xls Excel files are supported"},
		})
		return
	}

	fileHandle, err := file.Open()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to open uploaded file", err.Error())
		return
	}
	defer fileHandle.Close()

	username, _ := c.Get(middleware.ContextKeyUsername)
	usernameStr, _ := username.(string)

	res, err := h.service.ImportExcel(ctx, fileHandle, file.Filename, usernameStr)
	if err != nil {
		if isContextCanceled(err, ctx) {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}
		response.Error(c, http.StatusBadRequest, "Failed to process Excel import", err.Error())
		return
	}

	msg := fmt.Sprintf("Import completed: %d imported, %d error/warning rows", res.ImportedCount, res.ErrorCount)
	response.Success(c, http.StatusOK, msg, res)
}
