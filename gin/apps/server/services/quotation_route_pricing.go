package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"logistic_bgs/apps/server/models"

	"gorm.io/gorm"
)

var (
	// ErrQuotationRouteNotFound indicates the requested route does not exist under the given quotation.
	ErrQuotationRouteNotFound = errors.New("quotation route not found")
	// ErrQuotationPricingNotFound indicates the requested pricing item does not exist under the given route.
	ErrQuotationPricingNotFound = errors.New("quotation pricing item not found")
)

func (s *quotationServiceImpl) getQuotationHeader(tx *gorm.DB, quotationID uint) (*models.Quotation, error) {
	var q models.Quotation
	if err := tx.Select("quotation_id", "status").First(&q, "quotation_id = ?", quotationID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrQuotationNotFound
		}
		return nil, fmt.Errorf("failed to fetch quotation: %w", err)
	}
	return &q, nil
}

func (s *quotationServiceImpl) ensureRouteBelongsToQuotation(tx *gorm.DB, quotationID, routeID uint) (*models.QuotationRoute, error) {
	var route models.QuotationRoute
	if err := tx.First(&route, "route_id = ? AND quotation_id = ?", routeID, quotationID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrQuotationRouteNotFound
		}
		return nil, fmt.Errorf("failed to fetch quotation route: %w", err)
	}
	return &route, nil
}

func touchQuotationAudit(tx *gorm.DB, quotationID uint, modifiedBy string) {
	updates := map[string]any{"updated_at": time.Now()}
	if modifiedBy != "" {
		updates["modified_by"] = modifiedBy
	}
	_ = tx.Model(&models.Quotation{}).Where("quotation_id = ?", quotationID).Updates(updates).Error
}

// ListRoutes returns all routes (with nested pricing items) belonging to a quotation.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - quotationID: uint parent quotation primary key.
//
// Returns:
//   - []models.QuotationRoute: ordered routes with pricing items.
//   - error: ErrQuotationNotFound or DB error.
func (s *quotationServiceImpl) ListRoutes(ctx context.Context, quotationID uint) ([]models.QuotationRoute, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	db := s.dbInstance.DB.WithContext(ctx)
	if _, err := s.getQuotationHeader(db, quotationID); err != nil {
		return nil, err
	}

	var routes []models.QuotationRoute
	if err := db.
		Where("quotation_id = ?", quotationID).
		Order("sort_order ASC, route_id ASC").
		Preload("PricingItems", func(tx *gorm.DB) *gorm.DB {
			return tx.Order("sort_order ASC, item_id ASC")
		}).
		Find(&routes).Error; err != nil {
		log.Printf("[ERROR] failed to list quotation routes: %v", err)
		return nil, fmt.Errorf("failed to list quotation routes: %w", err)
	}
	return routes, nil
}

// CreateRoute adds a new route (and optional nested pricing items) to a Draft quotation.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - quotationID: uint parent quotation primary key.
//   - route: *models.QuotationRoute payload to create.
//   - modifiedBy: string actor username.
//
// Returns:
//   - *models.QuotationRoute: persisted route with pricing items.
//   - error: ErrQuotationNotFound, ErrQuotationLocked, ErrInvalidQuotationData, or DB error.
func (s *quotationServiceImpl) CreateRoute(ctx context.Context, quotationID uint, route *models.QuotationRoute, modifiedBy string) (*models.QuotationRoute, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if route == nil {
		return nil, fmt.Errorf("%w: route payload is required", ErrInvalidQuotationData)
	}
	route.Normalize()
	if err := validateQuotationRoutesAndItems([]models.QuotationRoute{*route}); err != nil {
		return nil, err
	}

	var created models.QuotationRoute
	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, err := s.getQuotationHeader(tx, quotationID)
		if err != nil {
			return err
		}
		if models.IsLockedQuotationStatus(q.Status) {
			return fmt.Errorf("%w: cannot add routes when quotation status is '%s'", ErrQuotationLocked, q.Status)
		}
		if models.IsIssuedQuotationStatus(q.Status) {
			return fmt.Errorf("%w: cannot add new routes to an issued quotation (only editing existing routes is allowed)", ErrInvalidQuotationData)
		}

		route.RouteID = 0
		route.QuotationID = quotationID
		for i := range route.PricingItems {
			route.PricingItems[i].ItemID = 0
			route.PricingItems[i].RouteID = 0
		}
		if err := tx.Create(route).Error; err != nil {
			return fmt.Errorf("failed to create quotation route: %w", err)
		}
		touchQuotationAudit(tx, quotationID, modifiedBy)

		return tx.Preload("PricingItems", func(db *gorm.DB) *gorm.DB {
			return db.Order("sort_order ASC, item_id ASC")
		}).First(&created, "route_id = ?", route.RouteID).Error
	})
	if err != nil {
		return nil, err
	}
	return &created, nil
}

// UpdateRoute updates an existing route's header fields in-place under its owning quotation.
// Preserves route_id so existing invoice_details.quotation_route_id links stay intact.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - quotationID: uint parent quotation primary key.
//   - routeID: uint target route primary key.
//   - route: *models.QuotationRoute updated fields.
//   - modifiedBy: string actor username.
//
// Returns:
//   - *models.QuotationRoute: refreshed route with pricing items.
//   - error: ErrQuotationNotFound, ErrQuotationRouteNotFound, ErrQuotationLocked, ErrInvalidQuotationData, or DB error.
func (s *quotationServiceImpl) UpdateRoute(ctx context.Context, quotationID, routeID uint, route *models.QuotationRoute, modifiedBy string) (*models.QuotationRoute, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if route == nil {
		return nil, fmt.Errorf("%w: route payload is required", ErrInvalidQuotationData)
	}
	route.Normalize()

	var updated models.QuotationRoute
	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, err := s.getQuotationHeader(tx, quotationID)
		if err != nil {
			return err
		}
		if models.IsLockedQuotationStatus(q.Status) {
			return fmt.Errorf("%w: route is locked when quotation status is '%s'", ErrQuotationLocked, q.Status)
		}
		if _, err := s.ensureRouteBelongsToQuotation(tx, quotationID, routeID); err != nil {
			return err
		}

		updateMap := map[string]any{
			"route_name":       route.RouteName,
			"carrier_code":     route.CarrierCode,
			"route_type":       route.RouteType,
			"origin_name":      route.OriginName,
			"destination_name": route.DestinationName,
			"origin_post_code": route.OriginPostCode,
			"dest_post_code":   route.DestPostCode,
			"viseverse":        route.Viseverse,
			"sort_order":       route.SortOrder,
			"updated_at":       time.Now(),
		}
		if err := tx.Model(&models.QuotationRoute{}).
			Where("route_id = ? AND quotation_id = ?", routeID, quotationID).
			Updates(updateMap).Error; err != nil {
			return fmt.Errorf("failed to update quotation route: %w", err)
		}
		touchQuotationAudit(tx, quotationID, modifiedBy)

		return tx.Preload("PricingItems", func(db *gorm.DB) *gorm.DB {
			return db.Order("sort_order ASC, item_id ASC")
		}).First(&updated, "route_id = ?", routeID).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// DeleteRoute hard-deletes a route (and its pricing items) from a Draft quotation.
// If any non-deleted invoice_details row still references route_id, deletion is skipped
// and a non-blocking warning string is returned.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - quotationID: uint parent quotation primary key.
//   - routeID: uint target route primary key.
//   - modifiedBy: string actor username.
//
// Returns:
//   - string: non-empty warning message if deletion was skipped due to invoice references.
//   - error: ErrQuotationNotFound, ErrQuotationRouteNotFound, ErrQuotationLocked, ErrInvalidQuotationData, or DB error.
func (s *quotationServiceImpl) DeleteRoute(ctx context.Context, quotationID, routeID uint, modifiedBy string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	var warning string
	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, err := s.getQuotationHeader(tx, quotationID)
		if err != nil {
			return err
		}
		if models.IsLockedQuotationStatus(q.Status) {
			return fmt.Errorf("%w: cannot delete routes when quotation status is '%s'", ErrQuotationLocked, q.Status)
		}
		if models.IsIssuedQuotationStatus(q.Status) {
			return fmt.Errorf("%w: cannot delete routes from an issued quotation (only editing existing routes is allowed)", ErrInvalidQuotationData)
		}
		existingRoute, err := s.ensureRouteBelongsToQuotation(tx, quotationID, routeID)
		if err != nil {
			return err
		}

		var refCount int64
		if err := tx.Model(&models.InvoiceDetail{}).
			Where("quotation_route_id = ? AND deleted_at IS NULL", routeID).
			Count(&refCount).Error; err != nil {
			return fmt.Errorf("failed to check invoice references for route: %w", err)
		}
		if refCount > 0 {
			warning = fmt.Sprintf("Route '%s' (ID %d) could not be deleted because it is still referenced by %d invoice detail(s); kept intact.", existingRoute.RouteName, routeID, refCount)
			log.Printf("[WARN] %s", warning)
			return nil
		}

		if err := tx.Unscoped().Where("route_id = ?", routeID).Delete(&models.QuotationPricingItem{}).Error; err != nil {
			return fmt.Errorf("failed to delete route pricing items: %w", err)
		}
		if err := tx.Unscoped().Where("route_id = ? AND quotation_id = ?", routeID, quotationID).Delete(&models.QuotationRoute{}).Error; err != nil {
			return fmt.Errorf("failed to delete quotation route: %w", err)
		}
		touchQuotationAudit(tx, quotationID, modifiedBy)
		return nil
	})
	if err != nil {
		return "", err
	}
	return warning, nil
}

// ListPricings returns all pricing items belonging to a specific route under a quotation.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - quotationID: uint parent quotation primary key.
//   - routeID: uint owning route primary key.
//
// Returns:
//   - []models.QuotationPricingItem: ordered pricing items.
//   - error: ErrQuotationNotFound, ErrQuotationRouteNotFound, or DB error.
func (s *quotationServiceImpl) ListPricings(ctx context.Context, quotationID, routeID uint) ([]models.QuotationPricingItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	db := s.dbInstance.DB.WithContext(ctx)
	if _, err := s.getQuotationHeader(db, quotationID); err != nil {
		return nil, err
	}
	if _, err := s.ensureRouteBelongsToQuotation(db, quotationID, routeID); err != nil {
		return nil, err
	}

	var items []models.QuotationPricingItem
	if err := db.
		Where("route_id = ?", routeID).
		Order("sort_order ASC, item_id ASC").
		Find(&items).Error; err != nil {
		log.Printf("[ERROR] failed to list pricing items: %v", err)
		return nil, fmt.Errorf("failed to list pricing items: %w", err)
	}
	return items, nil
}

// CreatePricing adds a new pricing item to a route inside a Draft quotation.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - quotationID: uint parent quotation primary key.
//   - routeID: uint owning route primary key.
//   - item: *models.QuotationPricingItem payload to insert.
//   - modifiedBy: string actor username.
//
// Returns:
//   - *models.QuotationPricingItem: persisted pricing item.
//   - error: ErrQuotationNotFound, ErrQuotationRouteNotFound, ErrQuotationLocked, ErrInvalidQuotationData, or DB error.
func (s *quotationServiceImpl) CreatePricing(ctx context.Context, quotationID, routeID uint, item *models.QuotationPricingItem, modifiedBy string) (*models.QuotationPricingItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if item == nil {
		return nil, fmt.Errorf("%w: pricing item payload is required", ErrInvalidQuotationData)
	}

	var created models.QuotationPricingItem
	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, err := s.getQuotationHeader(tx, quotationID)
		if err != nil {
			return err
		}
		if models.IsLockedQuotationStatus(q.Status) {
			return fmt.Errorf("%w: cannot add pricing items when quotation status is '%s'", ErrQuotationLocked, q.Status)
		}
		if models.IsIssuedQuotationStatus(q.Status) {
			return fmt.Errorf("%w: cannot add new pricing items to an issued quotation (only editing existing items is allowed)", ErrInvalidQuotationData)
		}
		existingRoute, err := s.ensureRouteBelongsToQuotation(tx, quotationID, routeID)
		if err != nil {
			return err
		}

		checkRoute := *existingRoute
		checkRoute.PricingItems = []models.QuotationPricingItem{*item}
		if err := validateQuotationRoutesAndItems([]models.QuotationRoute{checkRoute}); err != nil {
			return err
		}

		item.ItemID = 0
		item.RouteID = routeID
		if err := tx.Create(item).Error; err != nil {
			return fmt.Errorf("failed to create pricing item: %w", err)
		}
		touchQuotationAudit(tx, quotationID, modifiedBy)
		return tx.First(&created, "item_id = ?", item.ItemID).Error
	})
	if err != nil {
		return nil, err
	}
	return &created, nil
}

// UpdatePricing updates an existing pricing item in-place under its owning route and quotation.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - quotationID: uint parent quotation primary key.
//   - routeID: uint owning route primary key.
//   - itemID: uint target pricing item primary key.
//   - item: *models.QuotationPricingItem updated fields.
//   - modifiedBy: string actor username.
//
// Returns:
//   - *models.QuotationPricingItem: refreshed pricing item.
//   - error: ErrQuotationNotFound, ErrQuotationRouteNotFound, ErrQuotationPricingNotFound, ErrQuotationLocked, ErrInvalidQuotationData, or DB error.
func (s *quotationServiceImpl) UpdatePricing(ctx context.Context, quotationID, routeID, itemID uint, item *models.QuotationPricingItem, modifiedBy string) (*models.QuotationPricingItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if item == nil {
		return nil, fmt.Errorf("%w: pricing item payload is required", ErrInvalidQuotationData)
	}

	var updated models.QuotationPricingItem
	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, err := s.getQuotationHeader(tx, quotationID)
		if err != nil {
			return err
		}
		if models.IsLockedQuotationStatus(q.Status) {
			return fmt.Errorf("%w: pricing item is locked when quotation status is '%s'", ErrQuotationLocked, q.Status)
		}
		existingRoute, err := s.ensureRouteBelongsToQuotation(tx, quotationID, routeID)
		if err != nil {
			return err
		}
		var existingItem models.QuotationPricingItem
		if err := tx.First(&existingItem, "item_id = ? AND route_id = ?", itemID, routeID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrQuotationPricingNotFound
			}
			return fmt.Errorf("failed to fetch pricing item: %w", err)
		}

		checkRoute := *existingRoute
		checkRoute.PricingItems = []models.QuotationPricingItem{*item}
		if err := validateQuotationRoutesAndItems([]models.QuotationRoute{checkRoute}); err != nil {
			return err
		}

		updateMap := map[string]any{
			"charge_name":    item.ChargeName,
			"min_value_tier": item.MinValueTier,
			"max_value_tier": item.MaxValueTier,
			"rate_amount":    item.RateAmount,
			"charge_denom":   item.ChargeDenom,
			"charge_matrix":  item.ChargeMatrix,
			"is_include_vat": item.IsIncludeVAT,
			"sort_order":     item.SortOrder,
			"updated_at":     time.Now(),
		}
		if err := tx.Model(&models.QuotationPricingItem{}).
			Where("item_id = ? AND route_id = ?", itemID, routeID).
			Updates(updateMap).Error; err != nil {
			return fmt.Errorf("failed to update pricing item: %w", err)
		}
		touchQuotationAudit(tx, quotationID, modifiedBy)
		return tx.First(&updated, "item_id = ?", itemID).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// DeletePricing hard-deletes a single pricing item from a route inside a Draft quotation.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - quotationID: uint parent quotation primary key.
//   - routeID: uint owning route primary key.
//   - itemID: uint target pricing item primary key.
//   - modifiedBy: string actor username.
//
// Returns:
//   - error: ErrQuotationNotFound, ErrQuotationRouteNotFound, ErrQuotationPricingNotFound, ErrQuotationLocked, ErrInvalidQuotationData, or DB error.
func (s *quotationServiceImpl) DeletePricing(ctx context.Context, quotationID, routeID, itemID uint, modifiedBy string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	return s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, err := s.getQuotationHeader(tx, quotationID)
		if err != nil {
			return err
		}
		if models.IsLockedQuotationStatus(q.Status) {
			return fmt.Errorf("%w: cannot delete pricing items when quotation status is '%s'", ErrQuotationLocked, q.Status)
		}
		if models.IsIssuedQuotationStatus(q.Status) {
			return fmt.Errorf("%w: cannot delete pricing items from an issued quotation (only editing existing items is allowed)", ErrInvalidQuotationData)
		}
		if _, err := s.ensureRouteBelongsToQuotation(tx, quotationID, routeID); err != nil {
			return err
		}
		var existingItem models.QuotationPricingItem
		if err := tx.First(&existingItem, "item_id = ? AND route_id = ?", itemID, routeID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrQuotationPricingNotFound
			}
			return fmt.Errorf("failed to fetch pricing item: %w", err)
		}

		if err := tx.Unscoped().Where("item_id = ? AND route_id = ?", itemID, routeID).Delete(&models.QuotationPricingItem{}).Error; err != nil {
			return fmt.Errorf("failed to delete pricing item: %w", err)
		}
		touchQuotationAudit(tx, quotationID, modifiedBy)
		return nil
	})
}
