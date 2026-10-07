package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/response"
	"logistic_bgs/pkg/services"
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
	ctx := c.Request.Context()

	var filter models.ProformaFilter

	// Check if JSON body is provided
	if c.Request.Method == http.MethodPost && c.ContentType() == "application/json" {
		if err := c.ShouldBindJSON(&filter); err != nil {
			response.Error(c, http.StatusBadRequest, "Invalid JSON payload: "+err.Error(), nil)
			return
		}
	} else {
		// Fallback to query parameters
		if clientIDStr := c.Query("client_id"); clientIDStr != "" {
			if id, err := strconv.ParseUint(clientIDStr, 10, 32); err == nil && id > 0 {
				uid := uint(id)
				filter.ClientID = &uid
			}
		}
		filter.ClientName = c.Query("client_name")
		filter.StartDate = c.Query("start_date")
		filter.DueDate = c.Query("due_date")
		if rateStr := c.Query("exchange_rate"); rateStr != "" {
			if rate, err := strconv.ParseFloat(rateStr, 64); err == nil && rate > 0 {
				filter.ExchangeRate = rate
			}
		}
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
		response.Error(c, http.StatusInternalServerError, "Failed to generate proforma: "+err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Proforma invoice generated successfully", result)
}
