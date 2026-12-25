package services_test

import (
	"context"
	"errors"
	"testing"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/apps/server/services"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuotationSubResource_RoutesAndPricingsCRUD(t *testing.T) {
	ctx := context.Background()
	dbInst := setupTestDB(t)
	svc := services.NewQuotationService(dbInst)

	q := &models.Quotation{
		ClientName:     "PT Test Client",
		QuotationNo:    "QT-SUB-001",
		ShippingMethod: "Air Domestic",
		Status:         models.QuotationStatusDraft,
	}
	require.NoError(t, svc.Create(ctx, q))

	rate1 := 1000000.0
	route, err := svc.CreateRoute(ctx, q.QuotationID, &models.QuotationRoute{
		RouteName:       "Jakarta - Surabaya",
		RouteType:       models.RouteDomestic,
		OriginName:      "Jakarta",
		DestinationName: "Surabaya",
		PricingItems: []models.QuotationPricingItem{
			{ChargeName: "Base Charge", ChargeDenom: models.ChargeDenomIDR, ChargeMatrix: models.ChargeMatrixPerShipment, RateAmount: &rate1},
		},
	}, "tester")
	require.NoError(t, err)
	assert.NotZero(t, route.RouteID)
	require.Len(t, route.PricingItems, 1)

	// List routes
	routes, err := svc.ListRoutes(ctx, q.QuotationID)
	require.NoError(t, err)
	require.Len(t, routes, 1)

	// Update route in-place preserves route_id
	updatedRoute, err := svc.UpdateRoute(ctx, q.QuotationID, route.RouteID, &models.QuotationRoute{
		RouteName:       "Jakarta - Surabaya Express",
		RouteType:       models.RouteDomestic,
		OriginName:      "Jakarta",
		DestinationName: "Surabaya",
		CarrierCode:     "GA",
	}, "tester2")
	require.NoError(t, err)
	assert.Equal(t, route.RouteID, updatedRoute.RouteID)
	assert.Equal(t, "Jakarta - Surabaya Express", updatedRoute.RouteName)
	assert.Equal(t, "GA", updatedRoute.CarrierCode)

	// Create pricing item
	rate2 := 5000.0
	item, err := svc.CreatePricing(ctx, q.QuotationID, route.RouteID, &models.QuotationPricingItem{
		ChargeName:   "Vaulting",
		ChargeDenom:  models.ChargeDenomIDR,
		ChargeMatrix: models.ChargeMatrixPerDay,
		RateAmount:   &rate2,
	}, "tester")
	require.NoError(t, err)
	assert.NotZero(t, item.ItemID)

	// List pricings
	items, err := svc.ListPricings(ctx, q.QuotationID, route.RouteID)
	require.NoError(t, err)
	assert.Len(t, items, 2)

	// Update pricing item in-place preserves item_id
	rate2Updated := 7500.0
	updatedItem, err := svc.UpdatePricing(ctx, q.QuotationID, route.RouteID, item.ItemID, &models.QuotationPricingItem{
		ChargeName:   "Vaulting Overnight",
		ChargeDenom:  models.ChargeDenomIDR,
		ChargeMatrix: models.ChargeMatrixPerDay,
		RateAmount:   &rate2Updated,
	}, "tester2")
	require.NoError(t, err)
	assert.Equal(t, item.ItemID, updatedItem.ItemID)
	assert.Equal(t, "Vaulting Overnight", updatedItem.ChargeName)

	// Delete pricing item
	require.NoError(t, svc.DeletePricing(ctx, q.QuotationID, route.RouteID, item.ItemID, "tester"))
	items, err = svc.ListPricings(ctx, q.QuotationID, route.RouteID)
	require.NoError(t, err)
	assert.Len(t, items, 1)

	// Guard DeleteRoute when referenced by invoice_details (non-blocking warning)
	inv := models.Invoice{InvoiceNumber: "INV-001", Period: "Des 2026", BillTo: "PT Test", Charges: []byte("{}")}
	require.NoError(t, dbInst.DB.Create(&inv).Error)
	rid := route.RouteID
	detail := models.InvoiceDetail{InvoiceID: inv.ID, InstructionNo: "INS-1", QuotationRouteID: &rid, Charges: []byte("{}")}
	require.NoError(t, dbInst.DB.Create(&detail).Error)

	warn, err := svc.DeleteRoute(ctx, q.QuotationID, route.RouteID, "tester")
	require.NoError(t, err)
	assert.Contains(t, warn, "still referenced")

	// Route must still exist
	routes, err = svc.ListRoutes(ctx, q.QuotationID)
	require.NoError(t, err)
	assert.Len(t, routes, 1)

	// Remove invoice_detail reference and delete route succeeds
	require.NoError(t, dbInst.DB.Unscoped().Delete(&detail).Error)
	warn, err = svc.DeleteRoute(ctx, q.QuotationID, route.RouteID, "tester")
	require.NoError(t, err)
	assert.Empty(t, warn)

	routes, err = svc.ListRoutes(ctx, q.QuotationID)
	require.NoError(t, err)
	assert.Empty(t, routes)

	// Locked quotation rejects sub-resource mutations
	require.NoError(t, dbInst.DB.Model(&models.Quotation{}).Where("quotation_id = ?", q.QuotationID).Update("status", models.QuotationStatusAccepted).Error)
	_, err = svc.CreateRoute(ctx, q.QuotationID, &models.QuotationRoute{
		RouteName:       "Blocked",
		RouteType:       models.RouteDomestic,
		OriginName:      "Jakarta",
		DestinationName: "Bali",
	}, "tester")
	assert.True(t, errors.Is(err, services.ErrQuotationLocked))
}
