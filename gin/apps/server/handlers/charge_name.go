package handlers

import (
	"errors"
	"net/http"
	"strings"

	"logistic_bgs/pkg/response"
	"logistic_bgs/apps/server/services"

	"github.com/gin-gonic/gin"
)

// ChargeNameHandler provides HTTP endpoint handlers for charge name dropdown lookups.
type ChargeNameHandler struct {
	service services.ChargeNameService
}

// NewChargeNameHandler creates a new ChargeNameHandler instance.
//
// Params:
//   - service: services.ChargeNameService business logic implementation.
//
// Returns:
//   - *ChargeNameHandler: initialized handler instance.
func NewChargeNameHandler(service services.ChargeNameService) *ChargeNameHandler {
	return &ChargeNameHandler{
		service: service,
	}
}

// List handles retrieving charge names for dropdown lookup with optional search query.
//
// Query Params:
//   - search: optional string filter matching charge name.
func (h *ChargeNameHandler) List(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	search := c.Query("search")
	chargeNames, err := h.service.List(ctx, search)
	if err != nil {
		if errors.Is(err, ctx.Err()) {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve charge names", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Charge names retrieved successfully", chargeNames)
}

// CreateRequest represents request payload to create a new charge name.
type CreateChargeNameRequest struct {
	Nama string `json:"nama" binding:"required"`
}

// Create handles creating a new charge name entry.
func (h *ChargeNameHandler) Create(c *gin.Context) {
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var req CreateChargeNameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	req.Nama = strings.TrimSpace(req.Nama)
	if req.Nama == "" {
		response.Error(c, http.StatusBadRequest, "Charge name cannot be empty", "")
		return
	}

	item, err := h.service.Create(ctx, req.Nama)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to create charge name", err.Error())
		return
	}

	response.Success(c, http.StatusCreated, "Charge name created successfully", item)
}
