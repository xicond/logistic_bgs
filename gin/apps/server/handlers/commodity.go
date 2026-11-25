package handlers

import (
	"errors"
	"net/http"

	"logistic_bgs/pkg/response"
	"logistic_bgs/apps/server/services"

	"github.com/gin-gonic/gin"
)

// CommodityHandler provides HTTP endpoint handlers for commodity dropdown lookups.
type CommodityHandler struct {
	service services.CommodityService
}

// NewCommodityHandler creates a new CommodityHandler instance.
//
// Params:
//   - service: services.CommodityService business logic implementation.
//
// Returns:
//   - *CommodityHandler: initialized handler instance.
func NewCommodityHandler(service services.CommodityService) *CommodityHandler {
	return &CommodityHandler{
		service: service,
	}
}

// List handles retrieving commodities for dropdown lookup with optional search query.
//
// Query Params:
//   - search: optional string filter matching commodity name.
func (h *CommodityHandler) List(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	search := c.Query("search")
	commodities, err := h.service.List(ctx, search)
	if err != nil {
		if errors.Is(err, ctx.Err()) {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve commodities", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Commodities retrieved successfully", commodities)
}
