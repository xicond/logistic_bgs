package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"logistic_bgs/apps/server/services"
	"logistic_bgs/pkg/middleware"
	"logistic_bgs/pkg/response"
	"logistic_bgs/pkg/validator"

	"github.com/gin-gonic/gin"
)

func parsePositiveUintParam(c *gin.Context, paramName, label string) (uint, bool) {
	raw := c.Param(paramName)
	val, err := strconv.ParseUint(raw, 10, 32)
	if err != nil || val == 0 {
		response.ValidationError(c, http.StatusBadRequest, "Invalid "+label, map[string][]string{
			paramName: {label + " must be a positive integer"},
		})
		return 0, false
	}
	return uint(val), true
}

func handleQuotationSubResourceError(c *gin.Context, err error, fallbackMsg string) {
	switch {
	case errors.Is(err, services.ErrQuotationNotFound):
		response.Error(c, http.StatusNotFound, "Quotation not found", err.Error())
	case errors.Is(err, services.ErrQuotationRouteNotFound):
		response.Error(c, http.StatusNotFound, "Quotation route not found", err.Error())
	case errors.Is(err, services.ErrQuotationPricingNotFound):
		response.Error(c, http.StatusNotFound, "Quotation pricing item not found", err.Error())
	case errors.Is(err, services.ErrQuotationLocked):
		response.ValidationError(c, http.StatusBadRequest, "Quotation is locked", map[string][]string{
			"status": {err.Error()},
		})
	case errors.Is(err, services.ErrInvalidQuotationData):
		response.ValidationError(c, http.StatusBadRequest, "Invalid quotation data", map[string][]string{
			"quotation": {err.Error()},
		})
	default:
		response.Error(c, http.StatusInternalServerError, fallbackMsg, err.Error())
	}
}

func getModifierUsername(c *gin.Context) string {
	if u := c.GetString(middleware.ContextKeyUsername); u != "" {
		return u
	}
	return "system"
}

// ListRoutes handles GET /api/v1/quotations/:id/routes.
func (h *QuotationHandler) ListRoutes(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	quotationID, ok := parsePositiveUintParam(c, "id", "quotation ID")
	if !ok {
		return
	}

	routes, err := h.service.ListRoutes(ctx, quotationID)
	if err != nil {
		handleQuotationSubResourceError(c, err, "Failed to list quotation routes")
		return
	}
	response.Success(c, http.StatusOK, "Quotation routes retrieved successfully", routes)
}

// CreateRoute handles POST /api/v1/quotations/:id/routes.
func (h *QuotationHandler) CreateRoute(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	quotationID, ok := parsePositiveUintParam(c, "id", "quotation ID")
	if !ok {
		return
	}

	var req QuotationRouteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", validator.FormatBindError(err))
		return
	}
	if valErrors := validator.ValidateStruct(ctx, &req); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}
	routes, routeErrors := parseQuotationRoutes([]QuotationRouteRequest{req})
	if routeErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", routeErrors)
		return
	}

	created, err := h.service.CreateRoute(ctx, quotationID, &routes[0], getModifierUsername(c))
	if err != nil {
		handleQuotationSubResourceError(c, err, "Failed to create quotation route")
		return
	}
	response.Success(c, http.StatusCreated, "Quotation route created successfully", created)
}

// UpdateRoute handles PATCH/PUT /api/v1/quotations/:id/routes/:route_id.
func (h *QuotationHandler) UpdateRoute(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	quotationID, ok := parsePositiveUintParam(c, "id", "quotation ID")
	if !ok {
		return
	}
	routeID, ok := parsePositiveUintParam(c, "route_id", "route ID")
	if !ok {
		return
	}

	var req QuotationRouteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", validator.FormatBindError(err))
		return
	}
	if valErrors := validator.ValidateStruct(ctx, &req); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}
	// Only update route header fields on this endpoint; pricing items have dedicated endpoints.
	req.PricingItems = nil
	routes, routeErrors := parseQuotationRoutes([]QuotationRouteRequest{req})
	if routeErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", routeErrors)
		return
	}

	updated, err := h.service.UpdateRoute(ctx, quotationID, routeID, &routes[0], getModifierUsername(c))
	if err != nil {
		handleQuotationSubResourceError(c, err, "Failed to update quotation route")
		return
	}
	response.Success(c, http.StatusOK, "Quotation route updated successfully", updated)
}

// DeleteRoute handles DELETE /api/v1/quotations/:id/routes/:route_id.
func (h *QuotationHandler) DeleteRoute(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	quotationID, ok := parsePositiveUintParam(c, "id", "quotation ID")
	if !ok {
		return
	}
	routeID, ok := parsePositiveUintParam(c, "route_id", "route ID")
	if !ok {
		return
	}

	warning, err := h.service.DeleteRoute(ctx, quotationID, routeID, getModifierUsername(c))
	if err != nil {
		handleQuotationSubResourceError(c, err, "Failed to delete quotation route")
		return
	}
	if warning != "" {
		response.Success(c, http.StatusOK, warning, gin.H{
			"quotation_id": quotationID,
			"route_id":     routeID,
			"deleted":      false,
			"warning":      warning,
		})
		return
	}
	response.Success(c, http.StatusOK, "Quotation route deleted successfully", gin.H{
		"quotation_id": quotationID,
		"route_id":     routeID,
		"deleted":      true,
	})
}

// ListPricings handles GET /api/v1/quotations/:id/routes/:route_id/pricings.
func (h *QuotationHandler) ListPricings(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	quotationID, ok := parsePositiveUintParam(c, "id", "quotation ID")
	if !ok {
		return
	}
	routeID, ok := parsePositiveUintParam(c, "route_id", "route ID")
	if !ok {
		return
	}

	items, err := h.service.ListPricings(ctx, quotationID, routeID)
	if err != nil {
		handleQuotationSubResourceError(c, err, "Failed to list quotation pricing items")
		return
	}
	response.Success(c, http.StatusOK, "Quotation pricing items retrieved successfully", items)
}

// CreatePricing handles POST /api/v1/quotations/:id/routes/:route_id/pricings.
func (h *QuotationHandler) CreatePricing(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	quotationID, ok := parsePositiveUintParam(c, "id", "quotation ID")
	if !ok {
		return
	}
	routeID, ok := parsePositiveUintParam(c, "route_id", "route ID")
	if !ok {
		return
	}

	var req QuotationPricingItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", validator.FormatBindError(err))
		return
	}
	if valErrors := validator.ValidateStruct(ctx, &req); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}
	routes, itemErrors := parseQuotationRoutes([]QuotationRouteRequest{{
		RouteName:    "route",
		PricingItems: []QuotationPricingItemRequest{req},
	}})
	if itemErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", itemErrors)
		return
	}

	created, err := h.service.CreatePricing(ctx, quotationID, routeID, &routes[0].PricingItems[0], getModifierUsername(c))
	if err != nil {
		handleQuotationSubResourceError(c, err, "Failed to create quotation pricing item")
		return
	}
	response.Success(c, http.StatusCreated, "Quotation pricing item created successfully", created)
}

// UpdatePricing handles PATCH/PUT /api/v1/quotations/:id/routes/:route_id/pricings/:item_id.
func (h *QuotationHandler) UpdatePricing(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	quotationID, ok := parsePositiveUintParam(c, "id", "quotation ID")
	if !ok {
		return
	}
	routeID, ok := parsePositiveUintParam(c, "route_id", "route ID")
	if !ok {
		return
	}
	itemID, ok := parsePositiveUintParam(c, "item_id", "pricing item ID")
	if !ok {
		return
	}

	var req QuotationPricingItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", validator.FormatBindError(err))
		return
	}
	if valErrors := validator.ValidateStruct(ctx, &req); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}
	routes, itemErrors := parseQuotationRoutes([]QuotationRouteRequest{{
		RouteName:    "route",
		PricingItems: []QuotationPricingItemRequest{req},
	}})
	if itemErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", itemErrors)
		return
	}

	updated, err := h.service.UpdatePricing(ctx, quotationID, routeID, itemID, &routes[0].PricingItems[0], getModifierUsername(c))
	if err != nil {
		handleQuotationSubResourceError(c, err, "Failed to update quotation pricing item")
		return
	}
	response.Success(c, http.StatusOK, "Quotation pricing item updated successfully", updated)
}

// DeletePricing handles DELETE /api/v1/quotations/:id/routes/:route_id/pricings/:item_id.
func (h *QuotationHandler) DeletePricing(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	quotationID, ok := parsePositiveUintParam(c, "id", "quotation ID")
	if !ok {
		return
	}
	routeID, ok := parsePositiveUintParam(c, "route_id", "route ID")
	if !ok {
		return
	}
	itemID, ok := parsePositiveUintParam(c, "item_id", "pricing item ID")
	if !ok {
		return
	}

	if err := h.service.DeletePricing(ctx, quotationID, routeID, itemID, getModifierUsername(c)); err != nil {
		handleQuotationSubResourceError(c, err, "Failed to delete quotation pricing item")
		return
	}
	response.Success(c, http.StatusOK, "Quotation pricing item deleted successfully", gin.H{
		"quotation_id": quotationID,
		"route_id":     routeID,
		"item_id":      itemID,
		"deleted":      true,
	})
}
