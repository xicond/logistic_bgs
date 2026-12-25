package handlers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/apps/server/services"
	"logistic_bgs/pkg/middleware"
	pkgRedis "logistic_bgs/pkg/redis"
	"logistic_bgs/pkg/response"
	"logistic_bgs/pkg/validator"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// FlexFloat handles unmarshaling numbers, null, and empty string ("") gracefully into *float64.
type FlexFloat = models.FlexFloat

// QuotationPricingItemRequest defines payload for a single pricing line breakdown.
type QuotationPricingItemRequest struct {
	ItemID       *uint               `json:"item_id"`
	ChargeName   string              `json:"charge_name" validate:"required,min=1,max=255"`
	MinValueTier *FlexFloat          `json:"min_value_tier" validate:"omitempty,gte=0"`
	MaxValueTier *FlexFloat          `json:"max_value_tier" validate:"omitempty,gte=0"`
	RateAmount   *float64            `json:"rate_amount" validate:"omitempty,gte=0"`
	ChargeDenom  models.ChargeDenom  `json:"charge_denom" validate:"required,oneof=USD IDR Percent"`
	ChargeMatrix models.ChargeMatrix `json:"charge_matrix" validate:"required,oneof=per_shipment per_kg per_additional_kg progressive_val_per_base per_base per_vaulting per_value per_day per_holiday per_holiday_base per_night per_night_d2 per_trip per_month per_othour per_day_per_delivery per_excess_weight"`
	IsIncludeVAT *models.VatType     `json:"is_include_vat" validate:"omitempty,oneof=1_1 11"`
	SortOrder    int                 `json:"sort_order"`
}

// quotationPricingItemValidation enforces that MinValueTier <= MaxValueTier when both tiers are provided (non-null).
func quotationPricingItemValidation(sl validator.StructLevel) {
	var req QuotationPricingItemRequest
	switch val := sl.Current().Interface().(type) {
	case QuotationPricingItemRequest:
		req = val
	case *QuotationPricingItemRequest:
		if val == nil {
			return
		}
		req = *val
	default:
		return
	}

	// For progressive_val_per_base, min_value_tier is base threshold and max_value_tier is block interval,
	// so min_value_tier can validly be greater than max_value_tier.
	if req.ChargeMatrix == models.ChargeMatrixProgressiveValPerBase {
		return
	}

	// Validasi hanya dijalankan jika KEDUA field terisi (tidak nil)
	var minPtr, maxPtr *float64
	if req.MinValueTier != nil {
		minPtr = req.MinValueTier.FloatPtr()
	}
	if req.MaxValueTier != nil {
		maxPtr = req.MaxValueTier.FloatPtr()
	}
	if minPtr != nil && maxPtr != nil {
		minVal := *minPtr
		maxVal := *maxPtr

		if maxVal < minVal {
			sl.ReportError(
				req.MaxValueTier,
				"MaxValueTier",
				"max_value_tier",
				"gtefield",
				"min_value_tier",
			)
		}
	}
}

// RegisterCustomValidators registers struct-level validation for quotation requests.
func RegisterCustomValidators(v *validator.Validate) {
	v.RegisterStructValidation(quotationPricingItemValidation, QuotationPricingItemRequest{})
}

func init() {
	RegisterCustomValidators(validator.GetValidator())
}

// QuotationRouteRequest defines payload for a single flight/transit route on quotation.
type QuotationRouteRequest struct {
	RouteID         *uint                         `json:"route_id"`
	RouteName       string                        `json:"route_name" validate:"required,min=1,max=255"`
	CarrierCode     string                        `json:"carrier_code" validate:"omitempty,max=32"`
	RouteType       models.RouteType              `json:"route_type" validate:"omitempty,oneof=domestic export import vaulting"`
	OriginName      string                        `json:"origin_name" validate:"omitempty,max=64"`
	DestinationName string                        `json:"destination_name" validate:"omitempty,max=64"`
	OriginPostCode  string                        `json:"origin_post_code" validate:"omitempty,max=32"`
	DestPostCode    string                        `json:"dest_post_code" validate:"omitempty,max=32"`
	Viseverse       bool                          `json:"viseverse"`
	SortOrder       int                           `json:"sort_order"`
	PricingItems    []QuotationPricingItemRequest `json:"pricing_items" validate:"omitempty,dive"`
}

// QuotationRequest defines payload and validation rules for quotation creation and update requests.
type QuotationRequest struct {
	ClientID          *uint                   `json:"client_id" validate:"omitempty,db_exists=clients.client_id"`
	ClientName        *string                 `json:"client_name" validate:"omitempty,min=2,max=255"`
	QuotationNo       *string                 `json:"quotation_no" validate:"omitempty,min=2,max=128"`
	ShippingMethod    *string                 `json:"shipping_method" validate:"omitempty,max=64"`
	Shipment          *models.ShipmentType    `json:"shipment" validate:"omitempty,oneof=export import domestic"`
	Commodity         models.StringArray      `json:"commodity" validate:"omitempty,dive,min=1,max=128"`
	QuotationValidity *string                 `json:"quotation_validity" validate:"omitempty,max=64"`
	ValidityDate      *models.DateOnly        `json:"validity_date" validate:"omitempty"`
	AcceptedDate      *time.Time              `json:"accepted_date" validate:"omitempty"`
	Remark            *string                 `json:"remark"`
	Status            *string                 `json:"status" validate:"omitempty,oneof=Draft Issued Accepted Rejected Expired Archived Archieved"`
	Routes            []QuotationRouteRequest `json:"routes" validate:"omitempty,dive"`
}

// UpdateQuotationRequest is an alias for QuotationRequest for backwards compatibility.
type UpdateQuotationRequest = QuotationRequest

// parseQuotationRoutes converts QuotationRouteRequest slices to models.QuotationRoute domain models
// while validating pricing item matrix, tiering, and percentage constraints.
func parseQuotationRoutes(reqRoutes []QuotationRouteRequest) ([]models.QuotationRoute, map[string][]string) {
	if reqRoutes == nil {
		return nil, nil
	}
	routes := make([]models.QuotationRoute, 0, len(reqRoutes))
	for _, r := range reqRoutes {
		rType := r.RouteType
		if rType == "" {
			rType = models.RouteDomestic
		}
		items := make([]models.QuotationPricingItem, 0, len(r.PricingItems))
		for _, pi := range r.PricingItems {
			if pi.ChargeDenom == models.ChargeDenomPercent {
				if pi.RateAmount == nil || *pi.RateAmount <= 0 || *pi.RateAmount > 100 {
					return nil, map[string][]string{
						"rate_amount": {"RateAmount must be greater than 0 and less than or equal to 100 when charge_denom is Percent"},
					}
				}
			}
			cDenom := pi.ChargeDenom
			if cDenom == "" {
				cDenom = models.ChargeDenomUSD
			}
			cMatrix := pi.ChargeMatrix
			if cMatrix == "" {
				cMatrix = models.ChargeMatrixPerShipment
			}
			var minTier, maxTier *float64
			if pi.MinValueTier != nil {
				minTier = pi.MinValueTier.FloatPtr()
			}
			if pi.MaxValueTier != nil {
				maxTier = pi.MaxValueTier.FloatPtr()
			}
			if !cMatrix.SupportsTiering() && !cMatrix.SupportsProgressiveTier() {
				if minTier != nil && *minTier <= 0 {
					minTier = nil
				}
				if maxTier != nil && *maxTier <= 0 {
					maxTier = nil
				}
			}
			if cMatrix == models.ChargeMatrixPercentageBase || cMatrix == models.ChargeMatrixPerVaulting || cMatrix == models.ChargeMatrixPerHolidayBase || cMatrix == models.ChargeMatrixProgressiveValPerBase {
				if cDenom != models.ChargeDenomPercent {
					return nil, map[string][]string{
						"charge_denom": {fmt.Sprintf("Charge matrix '%s' requires charge_denom to be 'Percent'", cMatrix)},
					}
				}
			}
			if cMatrix == models.ChargeMatrixPerExcessWeight {
				if cDenom != models.ChargeDenomUSD && cDenom != models.ChargeDenomIDR {
					return nil, map[string][]string{
						"charge_denom": {fmt.Sprintf("Charge matrix '%s' requires charge_denom to be 'USD' or 'IDR'", cMatrix)},
					}
				}
			}
			if cMatrix == models.ChargeMatrixPerAdditionalKg {
				if maxTier != nil && *maxTier <= 0 {
					maxTier = nil
				}
				if maxTier != nil {
					return nil, map[string][]string{
						"max_value_tier": {"Charge matrix 'per_additional_kg' only supports progressive min_value_tier, max_value_tier is not allowed"},
					}
				}
			} else if !cMatrix.SupportsTiering() {
				if minTier != nil || maxTier != nil {
					return nil, map[string][]string{
						"charge_matrix": {fmt.Sprintf("Tiering (min_value_tier/max_value_tier) is only allowed for charge matrix 'per_kg' and 'per_value', got '%s'", cMatrix)},
					}
				}
			} else if cMatrix == models.ChargeMatrixProgressiveValPerBase {
				// progressive_val_per_base: min_value_tier is base limit threshold and max_value_tier is block interval / tolerance,
				// so min_value_tier can validly be greater than max_value_tier.
			} else if minTier != nil && maxTier != nil && *maxTier > 0 && *minTier > *maxTier {
				return nil, map[string][]string{
					"max_value_tier": {"max_value_tier must be greater than or equal to min_value_tier"},
					"min_value_tier": {"MinValueTier cannot be greater than MaxValueTier"},
				}
			}
			var vatType = pi.IsIncludeVAT
			if vatType != nil && *vatType == "" {
				vatType = nil
			}
			var itemID uint
			if pi.ItemID != nil {
				itemID = *pi.ItemID
			}
			items = append(items, models.QuotationPricingItem{
				ItemID:       itemID,
				ChargeName:   pi.ChargeName,
				MinValueTier: minTier,
				MaxValueTier: maxTier,
				RateAmount:   pi.RateAmount,
				ChargeDenom:  cDenom,
				ChargeMatrix: cMatrix,
				IsIncludeVAT: vatType,
				SortOrder:    pi.SortOrder,
			})
		}

		var routeID uint
		if r.RouteID != nil {
			routeID = *r.RouteID
		}
		routes = append(routes, models.QuotationRoute{
			RouteID:         routeID,
			RouteName:       r.RouteName,
			CarrierCode:     r.CarrierCode,
			RouteType:       rType,
			OriginName:      r.OriginName,
			DestinationName: r.DestinationName,
			OriginPostCode:  r.OriginPostCode,
			DestPostCode:    r.DestPostCode,
			Viseverse:       r.Viseverse,
			SortOrder:       r.SortOrder,
			PricingItems:    items,
		})
	}
	return routes, nil
}

// QuotationHandler provides HTTP endpoint handlers for managing quotation pricing entities.
type QuotationHandler struct {
	service services.QuotationService
}

// NewQuotationHandler creates a new QuotationHandler with the provided service.
//
// Params:
//   - service: services.QuotationService business logic implementation.
//
// Returns:
//   - *QuotationHandler: initialized handler instance.
func NewQuotationHandler(service services.QuotationService) *QuotationHandler {
	return &QuotationHandler{
		service: service,
	}
}

// List handles paginated retrieval of quotations with multiple search/filter parameters.
//
// Params:
//   - c: *gin.Context HTTP context.
//
// parseStatusQuery extracts quotation status filters from repeated or comma-separated query parameters.
// Returns an empty slice when no non-empty statuses are provided (meaning no status filter / all statuses).
func parseStatusQuery(c *gin.Context) []string {
	rawValues := append(c.QueryArray("status"), c.QueryArray("status[]")...)
	if len(rawValues) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(rawValues))
	statuses := make([]string, 0, len(rawValues))
	for _, raw := range rawValues {
		for _, part := range strings.Split(raw, ",") {
			trimmed := strings.TrimSpace(part)
			if trimmed == "" {
				continue
			}
			key := strings.ToLower(trimmed)
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			statuses = append(statuses, trimmed)
		}
	}
	return statuses
}

func (h *QuotationHandler) List(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	search := c.Query("search")
	shippingMethod := c.Query("shipping_method")
	shipment := c.Query("shipment")
	commodity := c.Query("commodity")
	statuses := parseStatusQuery(c)
	originName := c.Query("origin_name")
	destinationName := c.Query("destination_name")
	carrierCode := c.Query("carrier_code")
	sortBy := c.DefaultQuery("sort_by", "quotation_id")
	sortOrder := c.DefaultQuery("sort_order", "desc")

	var clientID uint
	if cidStr := c.Query("client_id"); cidStr != "" {
		if cid, err := strconv.ParseUint(cidStr, 10, 32); err == nil {
			clientID = uint(cid)
		}
	}

	filter := models.QuotationFilter{
		Search:          search,
		ClientID:        clientID,
		ShippingMethod:  shippingMethod,
		Shipment:        shipment,
		Commodity:       commodity,
		Status:          statuses,
		OriginName:      originName,
		DestinationName: destinationName,
		CarrierCode:     carrierCode,
		Page:            page,
		Limit:           limit,
		SortBy:          sortBy,
		SortOrder:       sortOrder,
	}

	res, err := h.service.List(ctx, filter)
	if err != nil {
		if errors.Is(err, ctx.Err()) {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve quotations", err.Error())
		return
	}

	response.SuccessWithPagination(c, http.StatusOK, "Quotations retrieved successfully", res.Data, res.Page, res.Limit, res.Total)
}

// Get handles retrieving a single quotation record by quotation_id.
//
// Params:
//   - c: *gin.Context HTTP context.
func (h *QuotationHandler) Get(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid quotation ID", map[string][]string{
			"id": {"quotation ID must be a positive integer"},
		})
		return
	}

	q, err := h.service.GetByID(ctx, uint(id))
	if err != nil {
		if errors.Is(err, services.ErrQuotationNotFound) {
			response.Error(c, http.StatusNotFound, "Quotation not found", "No quotation found with ID "+idParam)
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve quotation", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Quotation retrieved successfully", q)
}

// Create validates payload data and creates a new quotation record.
//
// Params:
//   - c: *gin.Context HTTP context.
func (h *QuotationHandler) Create(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	var req QuotationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", validator.FormatBindError(err))
		return
	}

	valErrors := validator.ValidateStruct(ctx, &req)
	if valErrors == nil {
		valErrors = make(map[string][]string)
	}
	if req.ShippingMethod == nil || strings.TrimSpace(*req.ShippingMethod) == "" {
		valErrors["shipping_method"] = append(valErrors["shipping_method"], "shipping_method is required")
	}
	commodities := models.NormalizeStringArray(req.Commodity)
	if len(commodities) == 0 {
		valErrors["commodity"] = append(valErrors["commodity"], "commodity is required")
	}
	if req.ClientName == nil || strings.TrimSpace(*req.ClientName) == "" {
		valErrors["client_name"] = append(valErrors["client_name"], "client_name is required")
	}
	if len(valErrors) > 0 {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	createdBy := c.GetString(middleware.ContextKeyUsername)
	if createdBy == "" {
		createdBy = "system"
	}

	routes, routeErrors := parseQuotationRoutes(req.Routes)
	if routeErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", routeErrors)
		return
	}

	var quotationNo, shippingMethod, quotationValidity, remark string
	if req.QuotationNo != nil {
		quotationNo = strings.TrimSpace(*req.QuotationNo)
	}
	if req.ShippingMethod != nil {
		shippingMethod = strings.TrimSpace(*req.ShippingMethod)
	}
	if req.QuotationValidity != nil {
		quotationValidity = strings.TrimSpace(*req.QuotationValidity)
	}
	if req.Remark != nil {
		remark = strings.TrimSpace(*req.Remark)
	}
	clientName := strings.TrimSpace(*req.ClientName)

	status := "Draft"
	if req.Status != nil && strings.TrimSpace(*req.Status) != "" {
		status = strings.TrimSpace(*req.Status)
		if strings.EqualFold(status, "archieved") {
			status = models.QuotationStatusArchived
		}
	}

	var validityDate *models.DateOnly
	if req.ValidityDate != nil && !req.ValidityDate.IsZero() {
		validityDate = req.ValidityDate
	}

	acceptedDate := req.AcceptedDate
	if strings.EqualFold(status, models.QuotationStatusAccepted) && acceptedDate == nil {
		now := time.Now()
		acceptedDate = &now
	}

	shipment := models.InferQuotationShipment(shippingMethod, quotationNo)
	if req.Shipment != nil && models.IsValidShipmentType(*req.Shipment) {
		shipment = *req.Shipment
	}

	quotation := models.Quotation{
		ClientID:          req.ClientID,
		ClientName:        clientName,
		QuotationNo:       quotationNo,
		ShippingMethod:    shippingMethod,
		Shipment:          shipment,
		Commodity:         commodities,
		QuotationValidity: quotationValidity,
		ValidityDate:      validityDate,
		AcceptedDate:      acceptedDate,
		Remark:            remark,
		Status:            status,
		CreatedBy:         createdBy,
		ModifiedBy:        createdBy,
		Routes:            routes,
	}

	if err := h.service.Create(ctx, &quotation); err != nil {
		if errors.Is(err, services.ErrQuotationNoTaken) {
			response.ValidationError(c, http.StatusBadRequest, "Duplicate quotation number", map[string][]string{
				"quotation_no": {"Quotation number " + quotationNo + " is already in use"},
			})
			return
		}
		if errors.Is(err, services.ErrInvalidQuotationData) {
			response.ValidationError(c, http.StatusBadRequest, "Invalid quotation data", map[string][]string{
				"quotation": {err.Error()},
			})
			return
		}
		if errors.Is(err, services.ErrQuotationStatusTransition) {
			response.ValidationError(c, http.StatusBadRequest, "Invalid status transition", map[string][]string{
				"status": {err.Error()},
			})
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to create quotation", err.Error())
		return
	}

	response.Success(c, http.StatusCreated, "Quotation created successfully", quotation)
}

// Update handles updating an existing quotation and synchronizing its routes.
//
// Params:
//   - c: *gin.Context HTTP context.
func (h *QuotationHandler) Update(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid quotation ID", map[string][]string{
			"id": {"quotation ID must be a positive integer"},
		})
		return
	}

	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", map[string][]string{
			"body": {"failed to read request body"},
		})
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

	var rawMap map[string]json.RawMessage
	_ = json.Unmarshal(bodyBytes, &rawMap)

	var req QuotationRequest
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid request body", validator.FormatBindError(err))
		return
	}

	if valErrors := validator.ValidateStruct(ctx, &req); valErrors != nil {
		response.ValidationError(c, http.StatusBadRequest, "Validation failed", valErrors)
		return
	}

	modifiedBy := c.GetString(middleware.ContextKeyUsername)
	if modifiedBy == "" {
		modifiedBy = "system"
	}

	var quotation models.Quotation
	quotation.ClientID = req.ClientID
	if req.ClientName != nil {
		quotation.ClientName = *req.ClientName
	}
	if req.QuotationNo != nil {
		quotation.QuotationNo = *req.QuotationNo
	}
	if req.ShippingMethod != nil {
		quotation.ShippingMethod = *req.ShippingMethod
	}
	if req.Shipment != nil && models.IsValidShipmentType(*req.Shipment) {
		quotation.Shipment = *req.Shipment
	}
	if req.Commodity != nil {
		commodities := models.NormalizeStringArray(req.Commodity)
		if len(commodities) == 0 {
			response.ValidationError(c, http.StatusBadRequest, "Validation failed", map[string][]string{
				"commodity": {"commodity cannot be empty"},
			})
			return
		}
		quotation.Commodity = commodities
	}

	if _, ok := rawMap["quotation_validity"]; ok {
		if req.QuotationValidity == nil || strings.TrimSpace(*req.QuotationValidity) == "" {
			quotation.QuotationValidity = ""
			quotation.ClearValidityText = true
		} else {
			quotation.QuotationValidity = strings.TrimSpace(*req.QuotationValidity)
		}
	} else if req.QuotationValidity != nil {
		quotation.QuotationValidity = strings.TrimSpace(*req.QuotationValidity)
	}

	if _, ok := rawMap["validity_date"]; ok {
		if req.ValidityDate == nil || req.ValidityDate.IsZero() {
			quotation.ValidityDate = nil
			quotation.ClearValidityDate = true
		} else {
			quotation.ValidityDate = req.ValidityDate
		}
	} else if req.ValidityDate != nil {
		if req.ValidityDate.IsZero() {
			quotation.ValidityDate = nil
			quotation.ClearValidityDate = true
		} else {
			quotation.ValidityDate = req.ValidityDate
		}
	}

	if req.AcceptedDate != nil {
		quotation.AcceptedDate = req.AcceptedDate
	}

	if _, ok := rawMap["remark"]; ok {
		if req.Remark == nil || strings.TrimSpace(*req.Remark) == "" {
			quotation.Remark = ""
			quotation.ClearRemark = true
		} else {
			quotation.Remark = strings.TrimSpace(*req.Remark)
		}
	} else if req.Remark != nil {
		quotation.Remark = strings.TrimSpace(*req.Remark)
	}
	if req.Status != nil {
		st := strings.TrimSpace(*req.Status)
		if strings.EqualFold(st, "archieved") {
			st = models.QuotationStatusArchived
		}
		quotation.Status = st
		if strings.EqualFold(st, models.QuotationStatusAccepted) && req.AcceptedDate == nil {
			now := time.Now()
			quotation.AcceptedDate = &now
		}
	}

	if req.Routes != nil {
		routes, routeErrors := parseQuotationRoutes(req.Routes)
		if routeErrors != nil {
			response.ValidationError(c, http.StatusBadRequest, "Validation failed", routeErrors)
			return
		}
		quotation.Routes = routes
	}

	if h.isQuotationAdmin(c) {
		ctx = services.WithQuotationAdmin(ctx, true)
	}

	updated, err := h.service.Update(ctx, uint(id), &quotation, modifiedBy)
	if err != nil {
		if errors.Is(err, services.ErrQuotationNotFound) {
			response.Error(c, http.StatusNotFound, "Quotation not found", "No quotation found with ID "+idParam)
			return
		}
		if errors.Is(err, services.ErrQuotationLocked) {
			response.ValidationError(c, http.StatusBadRequest, "Quotation is locked", map[string][]string{
				"status": {err.Error()},
			})
			return
		}
		if errors.Is(err, services.ErrQuotationNoTaken) {
			response.ValidationError(c, http.StatusBadRequest, "Duplicate quotation number", map[string][]string{
				"quotation_no": {"Quotation number is already in use by another quotation"},
			})
			return
		}
		if errors.Is(err, services.ErrInvalidQuotationData) {
			response.ValidationError(c, http.StatusBadRequest, "Invalid quotation data", map[string][]string{
				"quotation": {err.Error()},
			})
			return
		}
		if errors.Is(err, services.ErrQuotationStatusTransition) {
			response.ValidationError(c, http.StatusBadRequest, "Invalid status transition", map[string][]string{
				"status": {err.Error()},
			})
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to update quotation", err.Error())
		return
	}

	msg := "Quotation updated successfully"
	if len(updated.Warnings) > 0 {
		msg = "Quotation updated with warnings: " + strings.Join(updated.Warnings, " ")
	}
	response.Success(c, http.StatusOK, msg, updated)
}

// Delete handles soft-deleting a quotation record.
//
// Params:
//   - c: *gin.Context HTTP context.
func (h *QuotationHandler) Delete(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid quotation ID", map[string][]string{
			"id": {"quotation ID must be a positive integer"},
		})
		return
	}

	deletedBy := c.GetString(middleware.ContextKeyUsername)
	if deletedBy == "" {
		deletedBy = "system"
	}

	if h.isQuotationAdmin(c) {
		ctx = services.WithQuotationAdmin(ctx, true)
	}

	if err := h.service.Delete(ctx, uint(id), deletedBy); err != nil {
		if errors.Is(err, services.ErrQuotationNotFound) {
			response.Error(c, http.StatusNotFound, "Quotation not found", "No quotation found with ID "+idParam)
			return
		}
		if errors.Is(err, services.ErrQuotationLocked) {
			response.ValidationError(c, http.StatusBadRequest, "Quotation is locked", map[string][]string{
				"status": {err.Error()},
			})
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to delete quotation", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Quotation deleted successfully", map[string]any{
		"quotation_id": uint(id),
	})
}

// ListByClient handles retrieving all quotations for a specific client (1 to Many per client).
//
// Params:
//   - c: *gin.Context HTTP context.
func (h *QuotationHandler) ListByClient(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	clientIDParam := c.Param("clientId")
	clientID, err := strconv.ParseUint(clientIDParam, 10, 32)
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "Invalid client ID", map[string][]string{
			"clientId": {"client ID must be a positive integer"},
		})
		return
	}

	items, err := h.service.ListByClient(ctx, uint(clientID))
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to retrieve client quotations", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Client quotations retrieved successfully", items)
}

// ProgressEvent defines the SSE and Redis state payload for background PDF extraction.
type ProgressEvent struct {
	JobID       string      `json:"job_id"`
	Status      string      `json:"status"`   // QUEUED, PROCESSING, COMPLETED, FAILED
	Progress    int         `json:"progress"` // 0 - 100
	Step        string      `json:"step"`     // Deskripsi step aktif
	Error       string      `json:"error,omitempty"`
	QuotationID *uint       `json:"quotation_id,omitempty"`
	Data        interface{} `json:"data,omitempty"`
	Filename    string      `json:"filename,omitempty"`
	CreatedAt   string      `json:"created_at,omitempty"`
}

// ImportPDF handles multipart PDF file upload, initiates background processing, and returns 201 with Location header.
//
// Route: POST /api/v1/quotations/import-pdf
func (h *QuotationHandler) ImportPDF(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	if ctx.Err() != nil {
		c.AbortWithStatus(http.StatusRequestTimeout)
		return
	}

	const maxPDFSize = 20 << 20 // 20 MB limit
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPDFSize)

	file, err := c.FormFile("file")
	if err != nil {
		response.ValidationError(c, http.StatusBadRequest, "File upload failed or exceeds maximum size (20MB)", map[string][]string{
			"file": {"File PDF wajib diunggah (multipart form field 'file', max 20MB)"},
		})
		return
	}

	if file.Size > maxPDFSize {
		response.ValidationError(c, http.StatusBadRequest, "File size exceeds limit", map[string][]string{
			"file": {"file size exceeds maximum allowed limit of 20MB"},
		})
		return
	}

	if !strings.HasSuffix(strings.ToLower(file.Filename), ".pdf") {
		response.ValidationError(c, http.StatusBadRequest, "Invalid file format", map[string][]string{
			"file": {"Uploaded file must be a PDF (.pdf)"},
		})
		return
	}

	var clientID *uint
	if cidStr := c.PostForm("client_id"); cidStr != "" {
		if cid, err := strconv.ParseUint(cidStr, 10, 32); err == nil && cid > 0 {
			uCid := uint(cid)
			clientID = &uCid
		}
	}

	jobID := uuid.New().String()
	tempDir := os.TempDir()
	tempPath := filepath.Join(tempDir, fmt.Sprintf("%s_%s", jobID, filepath.Base(validator.SanitizeUTF8(file.Filename))))

	src, err := file.Open()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Gagal membaca file upload", err.Error())
		return
	}
	defer src.Close()

	out, err := os.Create(tempPath)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Gagal membuat file temporary", err.Error())
		return
	}
	defer out.Close()

	if _, err := io.Copy(out, src); err != nil {
		response.Error(c, http.StatusInternalServerError, "Gagal menyimpan file temporary", err.Error())
		return
	}

	createdBy := c.GetString(middleware.ContextKeyUsername)
	if createdBy == "" {
		createdBy = "admin"
	}

	nowStr := time.Now().Format(time.RFC3339)
	rdb := pkgRedis.GetClient()
	initialEvent := ProgressEvent{
		JobID:     jobID,
		Status:    "QUEUED",
		Progress:  5,
		Step:      "File uploaded, queuing extraction job",
		Filename:  file.Filename,
		CreatedAt: nowStr,
	}
	eventJSON, _ := json.Marshal(initialEvent)
	if rdb != nil {
		rdb.Set(ctx, "job:"+jobID+":status", eventJSON, 2*time.Hour)
		rdb.SAdd(ctx, "jobs:active", jobID)
		rdb.Publish(ctx, "jobs:updates", eventJSON)
	}

	// Jalankan parsing asynchronous di background goroutine terpisah
	go h.runPythonExtractorAsync(jobID, tempPath, clientID, createdBy, file.Filename)

	prefix := strings.TrimSuffix(c.Request.URL.Path, "/import-pdf")
	sseURL := fmt.Sprintf("%s/import-progress/%s", prefix, jobID)
	c.Header("Location", sseURL)

	// Return 201 Created sesuai RESTful specification
	c.JSON(http.StatusCreated, gin.H{
		"status":  true,
		"message": "Import job started",
		"data": gin.H{
			"job_id":  jobID,
			"sse_url": sseURL,
		},
	})
}

// StreamProgress handles SSE stream to frontend for real-time progress bar.
//
// Route: GET /api/v1/quotations/import-progress/:jobId
func (h *QuotationHandler) StreamProgress(c *gin.Context) {
	jobID := c.Param("jobId")
	if jobID == "" {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}

	// Set Header SSE
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no") // Nonaktifkan buffering NGINX/Proxy
	c.Writer.Flush()

	rdb := pkgRedis.GetClient()
	if rdb == nil {
		c.SSEvent("error", "Redis service unavailable")
		c.Writer.Flush()
		return
	}

	ctx := c.Request.Context()

	// 1. Kirim state terakhir jika job sudah selesai sebelum client sempat connect
	lastStatus, err := rdb.Get(ctx, "job:"+jobID+":status").Result()
	if err == nil && lastStatus != "" {
		var pe ProgressEvent
		if json.Unmarshal([]byte(lastStatus), &pe) == nil {
			// Auto-fail stale job if reconnecting to a dead worker
			if (pe.Status == "PROCESSING" || pe.Status == "QUEUED") && pe.CreatedAt != "" {
				if t, parseErr := time.Parse(time.RFC3339, pe.CreatedAt); parseErr == nil && time.Since(t) > 5*time.Minute {
					pe.Status = "FAILED"
					pe.Step = "Proses ekstraksi terhenti (timeout atau server restart)"
					pe.Error = "Worker process terminated unexpectedly or exceeded 5-minute timeout"
					b, _ := json.Marshal(pe)
					_ = rdb.Set(ctx, "job:"+jobID+":status", b, 2*time.Hour).Err()
					lastStatus = string(b)
				}
			}

			if pe.Status == "COMPLETED" {
				c.SSEvent("complete", lastStatus)
				c.Writer.Flush()
				return
			} else if pe.Status == "FAILED" {
				c.SSEvent("error", lastStatus)
				c.Writer.Flush()
				return
			}
		}
		c.SSEvent("progress", lastStatus)
		c.Writer.Flush()
	}

	// 2. Subscribe ke Redis Channel
	pubsub := rdb.Subscribe(ctx, "job:progress:"+jobID)
	defer pubsub.Close()

	ch := pubsub.Channel()

	for {
		select {
		case <-ctx.Done():
			// Client disconnect: goroutine keluar dengan bersih (cegah memory leak)
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}

			var event ProgressEvent
			if err := json.Unmarshal([]byte(msg.Payload), &event); err == nil {
				if event.Status == "COMPLETED" {
					c.SSEvent("complete", msg.Payload)
					c.Writer.Flush()
					return
				} else if event.Status == "FAILED" {
					c.SSEvent("error", msg.Payload)
					c.Writer.Flush()
					return
				} else {
					c.SSEvent("progress", msg.Payload)
					c.Writer.Flush()
				}
			}
		}
	}
}

// runPythonExtractorAsync memanggil python script dan membaca stream stdout
func (h *QuotationHandler) runPythonExtractorAsync(jobID, pdfPath string, clientID *uint, createdBy string, originalFilename string) {
	defer os.Remove(pdfPath) // Clean up file temp

	rdb := pkgRedis.GetClient()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	nowStr := time.Now().Format(time.RFC3339)
	publishProgress := func(prog int, step, status string, qID *uint, errStr string) {
		ev := ProgressEvent{
			JobID:       jobID,
			Status:      status,
			Progress:    prog,
			Step:        step,
			QuotationID: qID,
			Error:       errStr,
			Filename:    originalFilename,
			CreatedAt:   nowStr,
		}
		b, _ := json.Marshal(ev)
		if rdb != nil {
			rdb.Publish(ctx, "job:progress:"+jobID, b)
			rdb.Publish(ctx, "jobs:updates", b)
			rdb.Set(ctx, "job:"+jobID+":status", b, 2*time.Hour)
		}
	}

	publishProgress(15, "Menjalankan ekstraksi OCR dan struktur tabel...", "PROCESSING", nil, "")

	// Eksekusi script python
	pythonBin := services.FindPythonInterpreter()
	scriptPath := services.FindParserScript()
	outputPath := filepath.Join(os.TempDir(), fmt.Sprintf("%s_out.json", jobID))
	// defer os.Remove(outputPath)

	log.Printf("[Warning] %s %s %s %s --stream-progress ", pythonBin, scriptPath, pdfPath, outputPath)

	cmd := exec.CommandContext(ctx, pythonBin, scriptPath, pdfPath, outputPath, "--stream-progress")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		publishProgress(0, "Gagal membuat pipe process", "FAILED", nil, err.Error())
		return
	}

	if err := cmd.Start(); err != nil {
		publishProgress(0, "Gagal menjalankan engine python", "FAILED", nil, err.Error())
		return
	}

	// Baca stdout python per baris untuk progres real-time
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := scanner.Text()
		var pData struct {
			Progress int    `json:"progress"`
			Step     string `json:"step"`
		}
		if json.Unmarshal([]byte(line), &pData) == nil && pData.Progress > 0 {
			publishProgress(pData.Progress, pData.Step, "PROCESSING", nil, "")
		}
	}

	if err := cmd.Wait(); err != nil {
		publishProgress(0, "Proses OCR Python terhenti", "FAILED", nil, err.Error())
		return
	}

	publishProgress(85, "Menyimpan data quotation ke database...", "PROCESSING", nil, "")

	// Baca output.json hasil python
	outBytes, err := os.ReadFile(outputPath)
	if err != nil {
		publishProgress(0, "Gagal membaca hasil JSON ekstraksi", "FAILED", nil, err.Error())
		return
	}

	// Simpan ke PostgreSQL menggunakan QuotationService
	savedQuotation, err := h.service.SaveQuotationFromRawJSON(ctx, outBytes, clientID, createdBy)
	if err != nil {
		publishProgress(0, "Gagal menyimpan ke database: "+err.Error(), "FAILED", nil, err.Error())
		return
	}

	// Kirim sinyal complete 100%
	publishProgress(100, "Import quotation berhasil selesai!", "COMPLETED", &savedQuotation.QuotationID, "")
}

// ListImportJobs retrieves active and pending PDF import jobs from Redis or streams them via SSE.
//
// Route: GET /api/v1/quotations/import-jobs
func (h *QuotationHandler) ListImportJobs(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	ctx := c.Request.Context()
	rdb := pkgRedis.GetClient()

	fetchActiveJobs := func() []ProgressEvent {
		if rdb == nil {
			return []ProgressEvent{}
		}
		jobIDs, err := rdb.SMembers(ctx, "jobs:active").Result()
		if err != nil {
			return []ProgressEvent{}
		}
		jobs := make([]ProgressEvent, 0, len(jobIDs))
		for _, id := range jobIDs {
			statusJSON, err := rdb.Get(ctx, "job:"+id+":status").Result()
			if err != nil || statusJSON == "" {
				rdb.SRem(ctx, "jobs:active", id)
				continue
			}
			var ev ProgressEvent
			if err := json.Unmarshal([]byte(statusJSON), &ev); err == nil {
				// Auto-fail stale jobs stuck in PROCESSING or QUEUED for > 5 minutes
				if (ev.Status == "PROCESSING" || ev.Status == "QUEUED") && ev.CreatedAt != "" {
					if t, parseErr := time.Parse(time.RFC3339, ev.CreatedAt); parseErr == nil {
						if time.Since(t) > 5*time.Minute {
							ev.Status = "FAILED"
							ev.Step = "Proses ekstraksi terhenti (timeout atau server restart)"
							ev.Error = "Worker process terminated unexpectedly or exceeded 5-minute timeout"
							if b, marshalErr := json.Marshal(ev); marshalErr == nil {
								_ = rdb.Set(ctx, "job:"+id+":status", b, 2*time.Hour).Err()
							}
						}
					}
				}
				jobs = append(jobs, ev)
			}
		}
		return jobs
	}

	isSSE := strings.Contains(c.GetHeader("Accept"), "text/event-stream") || c.Query("stream") == "true"
	if !isSSE {
		jobs := fetchActiveJobs()
		response.Success(c, http.StatusOK, "Active import jobs retrieved", jobs)
		return
	}

	// Set Header SSE
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.Flush()

	// Initial event push
	initialJobs := fetchActiveJobs()
	if b, err := json.Marshal(initialJobs); err == nil {
		c.SSEvent("jobs", string(b))
		c.Writer.Flush()
	}

	if rdb == nil {
		return
	}

	pubsub := rdb.Subscribe(ctx, "jobs:updates")
	defer pubsub.Close()

	ch := pubsub.Channel()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			// Client disconnected cleanly
			return
		case _, ok := <-ch:
			if !ok {
				return
			}
			jobs := fetchActiveJobs()
			if b, err := json.Marshal(jobs); err == nil {
				c.SSEvent("jobs", string(b))
				c.Writer.Flush()
			}
		case <-ticker.C:
			jobs := fetchActiveJobs()
			if b, err := json.Marshal(jobs); err == nil {
				c.SSEvent("jobs", string(b))
				c.Writer.Flush()
			}
		}
	}
}

// DeleteImportJob removes a job from the active jobs list in Redis.
//
// Route: DELETE /api/v1/quotations/import-jobs/:jobId
func (h *QuotationHandler) DeleteImportJob(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	jobID := c.Param("jobId")
	if jobID == "" {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}

	rdb := pkgRedis.GetClient()
	if rdb != nil {
		ctx := c.Request.Context()
		_ = rdb.SRem(ctx, "jobs:active", jobID).Err()
		_ = rdb.Del(ctx, "job:"+jobID+":status").Err()
		_ = rdb.Publish(ctx, "jobs:updates", `{"deleted":"`+jobID+`"}`).Err()
	}

	response.Success(c, http.StatusOK, "Job removed successfully", gin.H{"job_id": jobID})
}

// ExportTemplate generates and downloads the standard Quotation Excel template pre-filled with default sample values.
//
// Route: GET /v1/quotations/xls-template
func (h *QuotationHandler) ExportTemplate(c *gin.Context) {
	data, filename, err := h.service.GenerateExcelTemplate()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to generate Excel template", err.Error())
		return
	}

	c.Header("Content-Description", "File Transfer")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Transfer-Encoding", "binary")
	c.Header("Expires", "0")
	c.Header("Cache-Control", "must-revalidate")
	c.Header("Pragma", "public")
	c.Header("Content-Length", strconv.Itoa(len(data)))

	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}

// ExportExcel exports an existing quotation along with its routes and pricing items into an Excel workbook.
//
// Route: GET /v1/quotations/:id/xlxs (and /v1/quotations/:id/xlsx)
func (h *QuotationHandler) ExportExcel(c *gin.Context) {
	ctx := c.Request.Context()
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 32)
	if err != nil || id == 0 {
		response.ValidationError(c, http.StatusBadRequest, "Invalid quotation ID", map[string][]string{
			"id": {"quotation ID must be a positive integer"},
		})
		return
	}

	data, filename, err := h.service.ExportExcel(ctx, uint(id))
	if err != nil {
		if errors.Is(err, services.ErrQuotationNotFound) {
			response.Error(c, http.StatusNotFound, "Quotation not found", "No quotation exists with provided ID")
			return
		}
		response.Error(c, http.StatusInternalServerError, "Failed to export quotation to Excel", err.Error())
		return
	}

	c.Header("Content-Description", "File Transfer")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Transfer-Encoding", "binary")
	c.Header("Expires", "0")
	c.Header("Cache-Control", "must-revalidate")
	c.Header("Pragma", "public")
	c.Header("Content-Length", strconv.Itoa(len(data)))

	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}

// ImportExcel handles importing quotations from uploaded Excel (.xlsx or .xls) files (max 3 files).
// Processes files sequentially and supports request context cancellation.
//
// Route: PUT /v1/quotations/xls (and POST /v1/quotations/xls)
func (h *QuotationHandler) ImportExcel(c *gin.Context) {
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

	totalImported := 0
	var allWarnings []models.QuotationImportWarning

	// Process files sequentially, honoring context cancellation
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
			if errors.Is(err, ctx.Err()) || errors.Is(ctx.Err(), context.Canceled) {
				c.AbortWithStatus(http.StatusRequestTimeout)
				return
			}
			response.Error(c, http.StatusBadRequest, fmt.Sprintf("Failed to process quotation Excel import for '%s'", fh.Filename), err.Error())
			return
		}

		if res != nil {
			totalImported += res.ImportedCount
			allWarnings = append(allWarnings, res.Warnings...)
		}
	}

	finalResult := models.QuotationImportResult{
		ImportedCount: totalImported,
		ErrorCount:    len(allWarnings),
		Warnings:      allWarnings,
	}

	msg := fmt.Sprintf("Quotation import completed: %d imported/updated across %d file(s), %d warnings", totalImported, len(fileHeaders), len(allWarnings))
	response.Success(c, http.StatusOK, msg, finalResult)
}

// isQuotationAdmin checks if caller possesses quotation:admin permission or admin role.
func (h *QuotationHandler) isQuotationAdmin(c *gin.Context) bool {
	if roleVal, ok := c.Get(middleware.ContextKeyRole); ok {
		if r, ok := roleVal.(string); ok && strings.EqualFold(r, "admin") {
			return true
		}
	}
	if roleHeader := c.GetHeader("X-User-Role"); strings.EqualFold(roleHeader, "admin") {
		return true
	}
	if permsVal, ok := c.Get(middleware.ContextKeyPermissions); ok {
		if perms, ok := permsVal.([]string); ok {
			for _, p := range perms {
				if p == "*" || p == "quotation:*" || p == "quotation:admin" {
					return true
				}
			}
		}
	}
	if permHeader := c.GetHeader("X-User-Permissions"); permHeader != "" {
		for _, p := range strings.Split(permHeader, ",") {
			p = strings.TrimSpace(p)
			if p == "*" || p == "quotation:*" || p == "quotation:admin" {
				return true
			}
		}
	}
	if uidVal, ok := c.Get(middleware.ContextKeyUserID); ok {
		if uid, ok := uidVal.(uint); ok && uid > 0 && h.service != nil {
			if h.service.UserHasQuotationAdmin(c.Request.Context(), uid) {
				return true
			}
		}
	}
	return false
}
