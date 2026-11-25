package handlers

import (
	"context"
	"encoding/json"
	"testing"

	"logistic_bgs/pkg/validator"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuotationPricingItemValidation_MinMaxTiers(t *testing.T) {
	ctx := context.Background()

	// 1. MinValueTier <= MaxValueTier -> Valid
	validJSON := `{
		"charge_name": "Air Freight",
		"min_value_tier": 10.0,
		"max_value_tier": 50.0,
		"charge_denom": "USD",
		"charge_matrix": "per_kg"
	}`
	var validItem QuotationPricingItemRequest
	err := json.Unmarshal([]byte(validJSON), &validItem)
	require.NoError(t, err)
	errs := validator.ValidateStruct(ctx, &validItem)
	assert.Nil(t, errs, "Expected no validation errors when min_value_tier <= max_value_tier")

	// 2. MinValueTier > MaxValueTier -> Invalid, reports error on max_value_tier / MaxValueTier
	invalidJSON := `{
		"charge_name": "Air Freight",
		"min_value_tier": 100.0,
		"max_value_tier": 20.0,
		"charge_denom": "USD",
		"charge_matrix": "per_kg"
	}`
	var invalidItem QuotationPricingItemRequest
	err = json.Unmarshal([]byte(invalidJSON), &invalidItem)
	require.NoError(t, err)
	errs = validator.ValidateStruct(ctx, &invalidItem)
	require.NotNil(t, errs, "Expected validation error when min_value_tier > max_value_tier")
	assert.True(t, len(errs["max_value_tier"]) > 0 || len(errs["MaxValueTier"]) > 0, "Expected error on max_value_tier or MaxValueTier")

	// 3. MinValueTier == MaxValueTier -> Valid
	equalJSON := `{
		"charge_name": "Air Freight",
		"min_value_tier": 50.0,
		"max_value_tier": 50.0,
		"charge_denom": "USD",
		"charge_matrix": "per_kg"
	}`
	var equalItem QuotationPricingItemRequest
	err = json.Unmarshal([]byte(equalJSON), &equalItem)
	require.NoError(t, err)
	errs = validator.ValidateStruct(ctx, &equalItem)
	assert.Nil(t, errs, "Expected no validation errors when min_value_tier == max_value_tier")

	// 4. MinValueTier present, MaxValueTier null -> Valid (only validated if BOTH are present)
	minOnlyJSON := `{
		"charge_name": "Air Freight",
		"min_value_tier": 50.0,
		"max_value_tier": null,
		"charge_denom": "USD",
		"charge_matrix": "per_additional_kg"
	}`
	var minOnlyItem QuotationPricingItemRequest
	err = json.Unmarshal([]byte(minOnlyJSON), &minOnlyItem)
	require.NoError(t, err)
	errs = validator.ValidateStruct(ctx, &minOnlyItem)
	assert.Nil(t, errs, "Expected no validation errors when max_value_tier is null")

	// 5. MaxValueTier present, MinValueTier null -> Valid
	maxOnlyJSON := `{
		"charge_name": "Air Freight",
		"min_value_tier": null,
		"max_value_tier": 100.0,
		"charge_denom": "USD",
		"charge_matrix": "per_kg"
	}`
	var maxOnlyItem QuotationPricingItemRequest
	err = json.Unmarshal([]byte(maxOnlyJSON), &maxOnlyItem)
	require.NoError(t, err)
	errs = validator.ValidateStruct(ctx, &maxOnlyItem)
	assert.Nil(t, errs, "Expected no validation errors when min_value_tier is null")

	// 6. Both null -> Valid
	bothNullJSON := `{
		"charge_name": "Handling",
		"min_value_tier": null,
		"max_value_tier": null,
		"charge_denom": "USD",
		"charge_matrix": "per_shipment"
	}`
	var bothNullItem QuotationPricingItemRequest
	err = json.Unmarshal([]byte(bothNullJSON), &bothNullItem)
	require.NoError(t, err)
	errs = validator.ValidateStruct(ctx, &bothNullItem)
	assert.Nil(t, errs, "Expected no validation errors when both are null")

	// 7. Progressive val per base allows MinValueTier > MaxValueTier
	progressiveJSON := `{
		"charge_name": "Progressive Val",
		"min_value_tier": 100000.0,
		"max_value_tier": 10000.0,
		"charge_denom": "Percent",
		"charge_matrix": "progressive_val_per_base"
	}`
	var progItem QuotationPricingItemRequest
	err = json.Unmarshal([]byte(progressiveJSON), &progItem)
	require.NoError(t, err)
	errs = validator.ValidateStruct(ctx, &progItem)
	assert.Nil(t, errs, "Expected progressive_val_per_base to allow min_value_tier > max_value_tier")
}

func TestQuotationPricingItemValidation_FullQuotationRequest(t *testing.T) {
	ctx := context.Background()

	// Nested inside routes[0].pricing_items[0]
	invalidReqJSON := `{
		"quotation_no": "Q-2026-TEST",
		"routes": [
			{
				"route_name": "CGK - DPS",
				"pricing_items": [
					{
						"charge_name": "Air Freight",
						"min_value_tier": 100.0,
						"max_value_tier": 20.0,
						"charge_denom": "USD",
						"charge_matrix": "per_kg"
					}
				]
			}
		]
	}`

	var req QuotationRequest
	err := json.Unmarshal([]byte(invalidReqJSON), &req)
	require.NoError(t, err)
	errs := validator.ValidateStruct(ctx, &req)
	require.NotNil(t, errs, "Expected validation errors on nested QuotationRequest")
}

func TestParseQuotationRoutes_NilTiers(t *testing.T) {
	reqJSON := `{
		"routes": [
			{
				"route_name": "Denpasar",
				"origin_name": "CGK",
				"destination_name": "Denpasar",
				"pricing_items": [
					{
						"charge_name": "Handling Fee",
						"charge_denom": "USD",
						"charge_matrix": "per_shipment",
						"min_value_tier": null,
						"max_value_tier": null
					}
				]
			}
		]
	}`

	var req QuotationRequest
	err := json.Unmarshal([]byte(reqJSON), &req)
	require.NoError(t, err)

	routes, valErrs := parseQuotationRoutes(req.Routes)
	assert.Nil(t, valErrs)
	require.Len(t, routes, 1)
	require.Len(t, routes[0].PricingItems, 1)
	assert.Nil(t, routes[0].PricingItems[0].MinValueTier)
	assert.Nil(t, routes[0].PricingItems[0].MaxValueTier)
}


