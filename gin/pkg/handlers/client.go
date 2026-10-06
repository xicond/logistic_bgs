package handlers

import (
	"errors"
	"io"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"

	"logistic_bgs/pkg/middleware"
	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/response"
	"logistic_bgs/pkg/services"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

var clientValidator = func() *validator.Validate {
	v := validator.New()
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "-" {
			return ""
		}
		return name
	})
	return v
}()

// ClientHandler provides HTTP endpoint handlers for managing clients.
type ClientHandler struct {
	service services.ClientService
}

// NewClientHandler creates a new ClientHandler with the provided service.
//
// Params:
//   - service: services.ClientService business logic implementation.
//
// Returns:
//   - *ClientHandler: initialized handler instance.
func NewClientHandler(service services.ClientService) *ClientHandler {
	return &ClientHandler{
		service: service,
	}
}

// CreateClientRequest defines validation rules for client creation payload.
type CreateClientRequest struct {
	Nama        string            `json:"nama" validate:"required,min=2,max=255"`
	NPWP        string            `json:"npwp" validate:"omitempty,max=64"`
	Kurs        models.KursType   `json:"kurs" validate:"required,oneof=kmk jisdor bca ondemand"`
	Alamat      string            `json:"alamat" validate:"omitempty,max=1000"`
	CarrierCode *string           `json:"carrier_code" validate:"omitempty,max=32"`
	WeightType  models.WeightType `json:"weight_type" validate:"omitempty,oneof=net gross tryounce"`
}

// UpdateClientRequest defines validation rules for selective client modification.
type UpdateClientRequest struct {
	Nama        *string            `json:"nama" validate:"omitempty,min=2,max=255"`
	NPWP        *string            `json:"npwp" validate:"omitempty,max=64"`
	Kurs        *models.KursType   `json:"kurs" validate:"omitempty,oneof=kmk jisdor bca ondemand"`
	Alamat      *string            `json:"alamat" validate:"omitempty,max=1000"`
	CarrierCode *string            `json:"carrier_code" validate:"omitempty,max=32"`
	WeightType  *models.WeightType `json:"weight_type" validate:"omitempty,oneof=net gross tryounce"`
}

// formatClientValidationErrors groups validator.ValidationErrors into map[string][]string.
func formatClientValidationErrors(err error) map[string][]string {
	errMap := make(map[string][]string)
	var valErrors validator.ValidationErrors
	if errors.As(err, &valErrors) {
		for _, v := range valErrors {
			fieldName := v.Field()
			var msg string
			switch v.Tag() {
			case "required":
				msg = fieldName + " is required"
			case "min":
				msg = fieldName + " must be at least " + v.Param() + " characters"
			case "max":
				msg = fieldName + " must not exceed " + v.Param() + " characters"
			case "oneof":
				msg = fieldName + " must be one of: " + v.Param()
			default:
				msg = fieldName + " failed validation on " + v.Tag()
			}
			errMap[fieldName] = append(errMap[fieldName], msg)
		}
		return errMap
	}
	errMap["request"] = []string{err.Error()}
	return errMap
}

// List handles paginated retrieval of clients with optional search and kurs filtering.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ClientHandler) List(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	search := c.Query("search")
	kurs := c.Query("kurs")

	filter := services.ClientFilter{
		Search: search,
		Kurs:   kurs,
		Page:   page,
		Limit:  limit,
	}

	res, err := h.service.List(ctx, filter)
	if err != nil {
		if errors.Is(err, ctx.Err()) {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve clients", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Clients retrieved successfully", res)
}

// Get handles retrieving a single client record by client_id.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ClientHandler) Get(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid client ID", map[string][]string{
			"id": {"client ID must be a positive integer"},
		})
		return
	}

	client, err := h.service.GetByID(ctx, uint(id))
	if err != nil {
		if errors.Is(err, services.ErrClientNotFound) {
			response.Error(c, http.StatusNotFound, "Client not found", "No client found with ID "+idParam)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve client", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Client retrieved successfully", client)
}

// Create validates payload data and creates a new client entity.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ClientHandler) Create(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var req CreateClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", map[string][]string{
			"body": {"Failed to parse JSON body: " + err.Error()},
		})
		return
	}

	if err := clientValidator.StructCtx(ctx, &req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", formatClientValidationErrors(err))
		return
	}

	modifiedBy := c.GetString(middleware.ContextKeyUsername)
	if modifiedBy == "" {
		modifiedBy = "system"
	}

	weightType := req.WeightType
	if weightType == "" {
		weightType = models.WeightNet
	}

	client := models.Client{
		Nama:        req.Nama,
		NPWP:        req.NPWP,
		Kurs:        req.Kurs,
		Alamat:      req.Alamat,
		CarrierCode: req.CarrierCode,
		WeightType:  weightType,
		ModifiedBy:  modifiedBy,
	}

	if err := h.service.Create(ctx, &client); err != nil {
		if errors.Is(err, services.ErrInvalidClientData) {
			response.ValidationError(c, http.StatusBadRequest, "Invalid client data", map[string][]string{
				"client": {err.Error()},
			})
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to create client", err.Error())
		return
	}

	response.Success(c, http.StatusCreated, "Client created successfully", client)
}

// Update validates selective update fields and updates the corresponding client record.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ClientHandler) Update(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid client ID", map[string][]string{
			"id": {"client ID must be a positive integer"},
		})
		return
	}

	var req UpdateClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", map[string][]string{
			"body": {"Failed to parse JSON body: " + err.Error()},
		})
		return
	}

	if err := clientValidator.StructCtx(ctx, &req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", formatClientValidationErrors(err))
		return
	}

	updates := make(map[string]any)
	if req.Nama != nil {
		updates["nama"] = *req.Nama
	}
	if req.NPWP != nil {
		updates["npwp"] = *req.NPWP
	}
	if req.Kurs != nil {
		updates["kurs"] = *req.Kurs
	}
	if req.Alamat != nil {
		updates["alamat"] = *req.Alamat
	}
	if req.CarrierCode != nil {
		updates["carrier_code"] = req.CarrierCode
	}
	if req.WeightType != nil {
		updates["weight_type"] = *req.WeightType
	}

	if len(updates) == 0 {
		response.ValidationError(c, http.StatusBadRequest, "No fields provided to update", map[string][]string{
			"fields": {"At least one update field must be supplied"},
		})
		return
	}

	modifiedBy := c.GetString(middleware.ContextKeyUsername)
	if modifiedBy == "" {
		modifiedBy = "system"
	}

	updatedClient, err := h.service.Update(ctx, uint(id), updates, modifiedBy)
	if err != nil {
		if errors.Is(err, services.ErrClientNotFound) {
			response.Error(c, http.StatusNotFound, "Client not found", "No client found with ID "+idParam)
			return
		}
		if errors.Is(err, services.ErrInvalidClientData) {
			response.ValidationError(c, http.StatusBadRequest, "Invalid client data", map[string][]string{
				"client": {err.Error()},
			})
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to update client", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Client updated successfully", updatedClient)
}

// Delete handles soft-deleting an existing client record.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ClientHandler) Delete(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid client ID", map[string][]string{
			"id": {"client ID must be a positive integer"},
		})
		return
	}

	deletedBy := c.GetString(middleware.ContextKeyUsername)
	if deletedBy == "" {
		deletedBy = "system"
	}

	if err := h.service.Delete(ctx, uint(id), deletedBy); err != nil {
		if errors.Is(err, services.ErrClientNotFound) {
			response.Error(c, http.StatusNotFound, "Client not found", "No client found with ID "+idParam)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to delete client", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Client deleted successfully", gin.H{"client_id": id})
}

// SeedFromExcel seeds clients extracted from an uploaded Excel file or fallback default file.
func (h *ClientHandler) SeedFromExcel(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	usernameStr := c.GetString(middleware.ContextKeyUsername)
	if usernameStr == "" {
		usernameStr = "admin"
	}

	var fileBytes []byte
	file, err := c.FormFile("file")
	if err == nil && file != nil {
		f, openErr := file.Open()
		if openErr != nil {
			response.Error(c, http.StatusBadRequest, "Failed to open uploaded file", openErr.Error())
			return
		}
		defer f.Close()
		fileBytes, err = io.ReadAll(f)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "Failed to read uploaded file", err.Error())
			return
		}
	} else {
		// Fallback paths for default Excel file
		paths := []string{
			"/workspace/testdata/Cargo Activity (Ops) 7_2026 (8).xls",
			"testdata/Cargo Activity (Ops) 7_2026 (8).xls",
			"../testdata/Cargo Activity (Ops) 7_2026 (8).xls",
			"../../testdata/Cargo Activity (Ops) 7_2026 (8).xls",
		}
		for _, p := range paths {
			if b, readErr := os.ReadFile(p); readErr == nil {
				fileBytes = b
				break
			}
		}
		if len(fileBytes) == 0 {
			response.Error(c, http.StatusBadRequest, "No file uploaded and default Excel dataset not found", "file is required")
			return
		}
	}

	seededCount, err := h.service.SeedClientsFromExcel(ctx, fileBytes, usernameStr)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to seed clients from Excel", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Clients seeded successfully from Excel", gin.H{
		"seeded_count": seededCount,
	})
}

