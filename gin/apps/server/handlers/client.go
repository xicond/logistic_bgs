package handlers

import (
	"errors"
	"io"
	"net/http"
	"os"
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

// mapClientShipmentRequests converts DTO shipment payloads into ClientShipment models.
func mapClientShipmentRequests(reqs []dtos.ClientShipmentRequest) []models.ClientShipment {
	if len(reqs) == 0 {
		return nil
	}
	out := make([]models.ClientShipment, 0, len(reqs))
	for _, r := range reqs {
		wt := models.WeightNet
		if r.WeightType != nil && *r.WeightType != "" {
			wt = *r.WeightType
		}
		var tr *float64
		if r.TroyounceRate != nil {
			v := *r.TroyounceRate
			tr = &v
		} else if wt == models.WeightTroyounce {
			defRate := 32.151
			tr = &defRate
		}
		var ic *models.InstCombineType
		if r.InstCombine != nil && *r.InstCombine != "" {
			v := *r.InstCombine
			ic = &v
		}
		out = append(out, models.ClientShipment{
			Shipment:      r.Shipment,
			WeightType:    wt,
			TroyounceRate: tr,
			InstCombine:   ic,
		})
	}
	return out
}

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

// ListReference handles lightweight retrieval of clients for dropdowns and autocompletes,
// returning only client_id, nama, and kurs, with optional client_id and like nama filters.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ClientHandler) ListReference(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var filter dtos.ClientReferenceFilter
	_ = c.ShouldBindQuery(&filter)

	// Support fallback query parameter names: search, q, name
	if strings.TrimSpace(filter.Nama) == "" {
		if search := strings.TrimSpace(c.Query("search")); search != "" {
			filter.Nama = search
		} else if q := strings.TrimSpace(c.Query("q")); q != "" {
			filter.Nama = q
		} else if name := strings.TrimSpace(c.Query("name")); name != "" {
			filter.Nama = name
		}
	}

	if filter.ClientID == nil {
		if cidStr := strings.TrimSpace(c.Query("client_id")); cidStr != "" {
			if cid, err := strconv.ParseUint(cidStr, 10, 32); err == nil && cid > 0 {
				u := uint(cid)
				filter.ClientID = &u
			}
		}
	}

	if filter.Page < 1 {
		if pageStr := strings.TrimSpace(c.Query("page")); pageStr != "" {
			if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
				filter.Page = p
			}
		}
	}
	if filter.Limit < 1 {
		if limitStr := strings.TrimSpace(c.Query("limit")); limitStr != "" {
			if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
				filter.Limit = l
			}
		}
	}

	result, err := h.service.ListReference(ctx, filter)
	if err != nil {
		if errors.Is(err, ctx.Err()) {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve client reference list", err.Error())
		return
	}

	response.SuccessWithPagination(c, http.StatusOK, "Client reference list retrieved successfully", result.Items, result.Page, result.Limit, result.Total)
}

// List handles paginated retrieval of clients with optional search and kurs filtering.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ClientHandler) List(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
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

	response.SuccessWithPagination(c, http.StatusOK, "Clients retrieved successfully", res.Data, res.Page, res.Limit, res.Total)
}

// Get handles retrieving a single client record by client_id.
//
// Params:
//   - c: *gin.Context representing HTTP request context and response writer.
func (h *ClientHandler) Get(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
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
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var req dtos.ClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", validator.FormatBindError(err))
		return
	}

	valErrors := validator.ValidateStruct(ctx, &req)
	if valErrors == nil {
		valErrors = make(map[string][]string)
	}
	namaVal := ""
	if req.Nama != nil {
		namaVal = strings.TrimSpace(*req.Nama)
	}
	billToNameVal := ""
	if req.BillToName != nil {
		billToNameVal = strings.TrimSpace(*req.BillToName)
	}
	if namaVal == "" && billToNameVal != "" {
		namaVal = billToNameVal
	}
	if billToNameVal == "" && namaVal != "" {
		billToNameVal = namaVal
	}
	if _, exists := valErrors["nama"]; !exists && namaVal == "" {
		valErrors["nama"] = append(valErrors["nama"], "nama or bill_to_name is required")
	}
	if _, exists := valErrors["kurs"]; !exists && (req.Kurs == nil || *req.Kurs == "") {
		valErrors["kurs"] = append(valErrors["kurs"], "kurs is required")
	}
	if len(valErrors) > 0 {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	modifiedBy := c.GetString(middleware.ContextKeyUsername)
	if modifiedBy == "" {
		modifiedBy = "system"
	}

	npwp := ""
	if req.NPWP != nil {
		npwp = *req.NPWP
	}

	alamat := ""
	if req.Alamat != nil {
		alamat = *req.Alamat
	}

	shipments := mapClientShipmentRequests(req.Shipments)

	client := models.Client{
		Nama:        namaVal,
		BillToName:  billToNameVal,
		NPWP:        npwp,
		Kurs:        *req.Kurs,
		Alamat:      alamat,
		CarrierCode: req.CarrierCode,
		Shipments:   shipments,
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
	c.Header("X-Accel-Buffering", "no")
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

	var req dtos.ClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", validator.FormatBindError(err))
		return
	}

	if valErrors := validator.ValidateStruct(ctx, &req); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	updates := make(map[string]any)
	if req.Nama != nil {
		updates["nama"] = strings.TrimSpace(*req.Nama)
	}
	if req.BillToName != nil {
		updates["bill_to_name"] = strings.TrimSpace(*req.BillToName)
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
	if req.Shipments != nil {
		updates["shipments"] = mapClientShipmentRequests(req.Shipments)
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
	c.Header("X-Accel-Buffering", "no")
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
	c.Header("X-Accel-Buffering", "no")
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
	const maxUploadSize = 20 << 20 // 20 MB limit
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadSize)

	file, err := c.FormFile("file")
	if err == nil && file != nil {
		if file.Size > maxUploadSize {
			response.ValidationError(c, http.StatusBadRequest, "File size exceeds limit", map[string][]string{
				"file": {"file size exceeds maximum allowed limit of 20MB"},
			})
			return
		}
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
