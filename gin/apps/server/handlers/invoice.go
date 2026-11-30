package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"logistic_bgs/apps/server/dtos"
	"logistic_bgs/apps/server/services"
	"logistic_bgs/pkg/middleware"
	"logistic_bgs/pkg/response"
	"logistic_bgs/pkg/validator"

	"github.com/gin-gonic/gin"
)

// InvoiceHandler provides HTTP endpoints for generating and managing frozen invoices.
type InvoiceHandler struct {
	service services.InvoiceService
}

// NewInvoiceHandler constructs a new InvoiceHandler instance.
//
// Params:
//   - service: services.InvoiceService business logic interface.
//
// Returns:
//   - *InvoiceHandler: initialized handler instance.
func NewInvoiceHandler(service services.InvoiceService) *InvoiceHandler {
	return &InvoiceHandler{
		service: service,
	}
}

// Create handles generating a frozen invoice from selected cargo activities and proforma pricing.
//
// Payload:
//   - invoice_number: string (required)
//   - period: string (required, e.g. "Juni 2026")
//   - client_id: uint (optional)
//   - client_name: string (optional)
//   - start_date: string YYYY-MM-DD (required)
//   - due_date: string YYYY-MM-DD (required)
//   - shipment: string (optional)
//   - exchange_rate: float64 (optional)
//   - activity_ids: []uint (required, min 1)
func (h *InvoiceHandler) Create(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()

	var req dtos.GenerateInvoiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", validator.FormatBindError(err))
		return
	}

	req.InvoiceNumber = strings.TrimSpace(req.InvoiceNumber)
	req.Period = strings.TrimSpace(req.Period)
	req.StartDate = strings.TrimSpace(req.StartDate)
	req.DueDate = strings.TrimSpace(req.DueDate)

	if valErrors := validator.ValidateStruct(ctx, &req); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	username, _ := c.Get(middleware.ContextKeyUsername)
	usernameStr, _ := username.(string)
	invoice, err := h.service.GenerateFromProforma(ctx, req, usernameStr)
	if err != nil {
		if errors.Is(err, services.ErrInvoiceNumberExists) {
			response.ValidationError(c, http.StatusBadRequest, "Validation failed", map[string][]string{
				"invoice_number": {"Invoice number already exists"},
			})
			return
		}
		if errors.Is(err, services.ErrInvoiceNoActivities) || errors.Is(err, services.ErrInvoiceNegativeGrandTotal) {
			response.Error(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to generate invoice: "+err.Error(), nil)
		return
	}

	response.Success(c, http.StatusCreated, "Invoice generated and frozen successfully", invoice)
}

// List handles paginated retrieval of invoices with search filters.
//
// Query parameters:
//   - page: int (default 1)
//   - limit: int (default 20)
//   - invoice_number: string
//   - client_name: string
//   - period: string
//   - start_date: string
//   - due_date: string
//   - sort_by: string
//   - sort_order: string
func (h *InvoiceHandler) List(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()

	var filter dtos.InvoiceFilter
	if err := c.ShouldBindQuery(&filter); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid query parameters", validator.FormatBindError(err))
		return
	}

	result, err := h.service.List(ctx, filter)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve invoices: "+err.Error(), nil)
		return
	}

	response.SuccessWithPagination(c, http.StatusOK, "Invoices retrieved successfully", result.Data, result.Page, result.Limit, result.Total)
}

// Get handles retrieving a single invoice by its primary key with itemized frozen details.
//
// Path parameters:
//   - id: uint invoice primary key.
func (h *InvoiceHandler) Get(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()

	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil || id == 0 {
		response.Error(c, http.StatusBadRequest, "Invalid invoice ID", nil)
		return
	}

	invoice, err := h.service.GetByID(ctx, uint(id))
	if err != nil {
		if errors.Is(err, services.ErrInvoiceNotFound) {
			response.Error(c, http.StatusNotFound, "Invoice not found", nil)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve invoice: "+err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Invoice retrieved successfully", invoice)
}

// Delete handles soft-deleting an invoice and its associated frozen details.
//
// Path parameters:
//   - id: uint invoice primary key.
func (h *InvoiceHandler) Delete(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()

	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil || id == 0 {
		response.Error(c, http.StatusBadRequest, "Invalid invoice ID", nil)
		return
	}

	username, _ := c.Get(middleware.ContextKeyUsername)
	usernameStr, _ := username.(string)
	if err := h.service.Delete(ctx, uint(id), usernameStr); err != nil {
		if errors.Is(err, services.ErrInvoiceNotFound) {
			response.Error(c, http.StatusNotFound, "Invoice not found", nil)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to delete invoice: "+err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Invoice deleted successfully", nil)
}
