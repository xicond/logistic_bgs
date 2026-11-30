package handlers

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"logistic_bgs/pkg/middleware"
	"logistic_bgs/apps/server/dtos"
	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/response"
	"logistic_bgs/apps/server/services"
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
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	filter := dtos.ActivityFilter{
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

	response.SuccessWithPagination(c, http.StatusOK, "Activities retrieved successfully", res.Data, res.Page, res.Limit, res.Total)
}

// Get handles retrieving a single activity record by ID.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ActivityHandler) Get(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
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
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var req dtos.ActivityRequest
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
	c.Header("X-Accel-Buffering", "no")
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

	var req dtos.ActivityRequest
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
	c.Header("X-Accel-Buffering", "no")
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

// Import handles importing activities from uploaded Excel (.xlsx or .xls) files (max 3 files).
// Processes files sequentially and supports request context cancellation.
//
// Route: POST /api/v1/activities/import
func (h *ActivityHandler) Import(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	const (
		maxFileSize   = 20 << 20 // 20 MB limit per file
		maxFilesCount = 3
		maxUploadSize = 60 << 20 // 60 MB total limit for up to 3 files
	)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadSize)

	var fileHeaders []*multipart.FileHeader
	form, err := c.MultipartForm()
	if err == nil && form != nil {
		if fList, exists := form.File["files"]; exists {
			fileHeaders = append(fileHeaders, fList...)
		}
		if fList, exists := form.File["file"]; exists {
			for _, fh := range fList {
				alreadyExists := false
				for _, existing := range fileHeaders {
					if existing == fh {
						alreadyExists = true
						break
					}
				}
				if !alreadyExists {
					fileHeaders = append(fileHeaders, fh)
				}
			}
		}
	}

	// Fallback to single FormFile if MultipartForm didn't populate files
	if len(fileHeaders) == 0 {
		if fh, err := c.FormFile("files"); err == nil && fh != nil {
			fileHeaders = append(fileHeaders, fh)
		} else if fh, err := c.FormFile("file"); err == nil && fh != nil {
			fileHeaders = append(fileHeaders, fh)
		}
	}

	if len(fileHeaders) == 0 {
		response.ValidationError(c, http.StatusBadRequest, "No file provided", map[string][]string{
			"files": {"at least one Excel file is required (multipart field 'files' or 'file', max 3 files)"},
		})
		return
	}

	if len(fileHeaders) > maxFilesCount {
		response.ValidationError(c, http.StatusBadRequest, "Too many files", map[string][]string{
			"files": {"maximum 3 Excel files can be uploaded at once"},
		})
		return
	}

	// Validate format and size of every file before executing imports
	for _, fh := range fileHeaders {
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		if ext != ".xlsx" && ext != ".xls" {
			response.ValidationError(c, http.StatusBadRequest, "Invalid file format", map[string][]string{
				"files": {fmt.Sprintf("file '%s' has unsupported format; only .xlsx and .xls Excel files are supported", fh.Filename)},
			})
			return
		}
		if fh.Size > maxFileSize {
			response.ValidationError(c, http.StatusBadRequest, "File size exceeds limit", map[string][]string{
				"files": {fmt.Sprintf("file '%s' exceeds maximum allowed limit of 20MB", fh.Filename)},
			})
			return
		}
	}

	username, _ := c.Get(middleware.ContextKeyUsername)
	usernameStr, _ := username.(string)

	totalRows := 0
	totalImported := 0
	var allWarnings []models.ImportWarning

	for _, fh := range fileHeaders {
		select {
		case <-ctx.Done():
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		default:
		}

		fileHandle, err := fh.Open()
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "Failed to open uploaded file", fmt.Sprintf("failed to open '%s': %v", fh.Filename, err))
			return
		}

		res, err := h.service.ImportExcel(ctx, fileHandle, fh.Filename, usernameStr)
		fileHandle.Close()
		if err != nil {
			if isContextCanceled(err, ctx) {
				c.AbortWithStatus(http.StatusRequestTimeout)
				return
			}
			response.Error(c, http.StatusBadRequest, fmt.Sprintf("Failed to process Excel import for '%s'", fh.Filename), err.Error())
			return
		}

		if res != nil {
			totalRows += res.TotalRows
			totalImported += res.ImportedCount
			for _, w := range res.Warnings {
				if len(fileHeaders) > 1 {
					w.Warning = fmt.Sprintf("[%s] %s", fh.Filename, w.Warning)
				}
				allWarnings = append(allWarnings, w)
			}
		}
	}

	finalResult := models.ActivityImportResult{
		TotalRows:     totalRows,
		ImportedCount: totalImported,
		ErrorCount:    len(allWarnings),
		Warnings:      allWarnings,
	}

	msg := fmt.Sprintf("Import completed: %d imported across %d file(s), %d error/warning rows", totalImported, len(fileHeaders), len(allWarnings))
	response.Success(c, http.StatusOK, msg, finalResult)
}
