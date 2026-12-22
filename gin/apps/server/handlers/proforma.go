package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/response"
	"logistic_bgs/apps/server/services"
	"logistic_bgs/pkg/validator"

	"github.com/gin-gonic/gin"
)

// ProformaHandler provides HTTP endpoints for generating proforma invoices from cargo activities.
type ProformaHandler struct {
	service services.ProformaService
}

// NewProformaHandler constructs a new ProformaHandler instance.
//
// Params:
//   - service: services.ProformaService business logic implementation.
//
// Returns:
//   - *ProformaHandler: initialized handler instance.
func NewProformaHandler(service services.ProformaService) *ProformaHandler {
	return &ProformaHandler{
		service: service,
	}
}

// parseProformaQueryFilter populates a ProformaFilter from URL query parameters.
func parseProformaQueryFilter(c *gin.Context, filter *models.ProformaFilter) {
	if clientIDStr := c.Query("client_id"); clientIDStr != "" {
		if id, err := strconv.ParseUint(clientIDStr, 10, 32); err == nil && id > 0 {
			uid := uint(id)
			filter.ClientID = &uid
		}
	}
	filter.ClientName = c.Query("client_name")
	filter.BillTo1 = strings.TrimSpace(c.Query("bill_to_1"))
	if filter.BillTo1 == "" {
		filter.BillTo1 = strings.TrimSpace(c.Query("bill_to1"))
	}
	filter.StartDate = strings.TrimSpace(c.Query("start_date"))
	filter.DueDate = strings.TrimSpace(c.Query("due_date"))
	if filter.DueDate == "" {
		filter.DueDate = strings.TrimSpace(c.Query("end_date"))
	}
	filter.Shipment = strings.TrimSpace(c.Query("shipment"))
	var commodities []string
	for _, raw := range c.QueryArray("commodity") {
		for _, part := range strings.Split(raw, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				commodities = append(commodities, trimmed)
			}
		}
	}
	if len(commodities) > 0 {
		filter.Commodity = commodities
	}
	filter.ViewMode = strings.TrimSpace(c.Query("view_mode"))
	if filter.ViewMode == "" {
		filter.ViewMode = strings.TrimSpace(c.Query("view"))
	}
	filter.InvoiceStatus = strings.TrimSpace(c.Query("invoice_status"))
	if rateStr := c.Query("exchange_rate"); rateStr != "" {
		if rate, err := strconv.ParseFloat(rateStr, 64); err == nil && rate > 0 {
			filter.ExchangeRate = rate
		}
	}
}

// Generate handles generation of proforma invoices.
// Accepts filter parameters from either query string or JSON payload.
//
// Query / Body parameters:
//   - client_id: uint (optional)
//   - client_name: string (optional)
//   - start_date: string YYYY-MM-DD (required)
//   - due_date: string YYYY-MM-DD (required)
//   - exchange_rate: float64 (optional)
func (h *ProformaHandler) Generate(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()

	var filter models.ProformaFilter

	// Check if JSON body is provided
	if c.Request.Method == http.MethodPost && c.ContentType() == "application/json" {
		if err := c.ShouldBindJSON(&filter); err != nil {
			response.ValidationError(c, http.StatusBadRequest, "Invalid request payload", validator.FormatBindError(err))
			return
		}
	} else {
		// Fallback to query parameters
		parseProformaQueryFilter(c, &filter)
	}

	filter.StartDate = strings.TrimSpace(filter.StartDate)
	filter.DueDate = strings.TrimSpace(filter.DueDate)

	if valErrors := validator.ValidateStruct(ctx, &filter); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	result, err := h.service.Generate(ctx, filter)
	if err != nil {
		if errors.Is(err, services.ErrProformaNoActivities) {
			response.Error(c, http.StatusNotFound, "No cargo activities found matching the specified client and date range", nil)
			return
		}
		if errors.Is(err, services.ErrProformaDateRequired) {
			response.Error(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		if errors.Is(err, services.ErrProformaDateRangeExceeded) {
			response.ValidationError(c, http.StatusBadRequest, "Validation failed", map[string][]string{
				"due_date": {"due_date range from start_date cannot exceed 31 days"},
			})
			return
		}
		if errors.Is(err, context.DeadlineExceeded) {
			response.Error(c, http.StatusGatewayTimeout, "Failed to generate proforma: "+err.Error(), nil)
			return
		}
		if errors.Is(err, context.Canceled) {
			response.Error(c, http.StatusRequestTimeout, "Failed to generate proforma: "+err.Error(), nil)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to generate proforma: "+err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Proforma invoice generated successfully", result)
}

// Report handles downloading generated proforma invoices as formatted Excel (.xlsx) workbooks.
//
// Query parameters:
//   - client_id: uint (optional)
//   - client_name: string (optional)
//   - start_date: string YYYY-MM-DD (required)
//   - due_date: string YYYY-MM-DD (required)
//   - exchange_rate: float64 (optional)
//
// Params:
//   - c: *gin.Context containing request and response context.
func (h *ProformaHandler) Report(c *gin.Context) {
	ctx := c.Request.Context()

	var filter models.ProformaFilter
	parseProformaQueryFilter(c, &filter)

	if valErrors := validator.ValidateStruct(ctx, &filter); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	excelBytes, filename, err := h.service.GenerateExcel(ctx, filter)
	if err != nil {
		if errors.Is(err, services.ErrProformaNoActivities) {
			response.Error(c, http.StatusNotFound, "No cargo activities found matching the specified client and date range", nil)
			return
		}
		if errors.Is(err, services.ErrProformaDateRequired) {
			response.Error(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		if errors.Is(err, services.ErrProformaDateRangeExceeded) {
			response.ValidationError(c, http.StatusBadRequest, "Validation failed", map[string][]string{
				"due_date": {"due_date range from start_date cannot exceed 31 days"},
			})
			return
		}
		if errors.Is(err, context.DeadlineExceeded) {
			response.Error(c, http.StatusGatewayTimeout, "Failed to generate proforma excel report: "+err.Error(), nil)
			return
		}
		if errors.Is(err, context.Canceled) {
			response.Error(c, http.StatusRequestTimeout, "Failed to generate proforma excel report: "+err.Error(), nil)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to generate proforma excel report: "+err.Error(), nil)
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", excelBytes)
}

// FilterBillTo returns distinct non-empty bill_to1 values from activities within an optional date range.
//
// Query parameters:
//   - start_date: string YYYY-MM-DD (optional)
//   - end_date: string YYYY-MM-DD (optional, also accepts due_date)
//
// Params:
//   - c: *gin.Context containing request and response context.
func (h *ProformaHandler) FilterBillTo(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()

	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	if endDate == "" {
		endDate = strings.TrimSpace(c.Query("due_date"))
	}

	items, err := h.service.FilterBillTo(ctx, startDate, endDate)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve bill_to1 filter options: "+err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Distinct bill_to1 options retrieved successfully", items)
}

// FilterClients returns distinct active clients (client_id, nama) linked to activities matching bill_to_1 within an optional date range.
//
// Query parameters:
//   - bill_to_1: string (required)
//   - start_date: string YYYY-MM-DD (optional)
//   - end_date: string YYYY-MM-DD (optional, also accepts due_date)
//
// Params:
//   - c: *gin.Context containing request and response context.
func (h *ProformaHandler) FilterClients(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()

	billTo1 := strings.TrimSpace(c.Query("bill_to_1"))
	if billTo1 == "" {
		billTo1 = strings.TrimSpace(c.Query("bill_to1"))
	}
	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	if endDate == "" {
		endDate = strings.TrimSpace(c.Query("due_date"))
	}

	items, err := h.service.FilterClientsByBillTo(ctx, billTo1, startDate, endDate)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve client filter options: "+err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Distinct client options retrieved successfully", items)
}
