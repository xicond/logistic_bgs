package services_test

import (
	"context"
	"testing"
	"time"

	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/services"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func floatPtr(f float64) *float64 {
	return &f
}

func stringPtr(s string) *string {
	return &s
}

func TestProformaService_Generate_DomesticAndTiers(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	// 1. Seed Client
	client := models.Client{
		Nama:       "PT Agincourt Resources",
		Kurs:       models.KursKMK,
		WeightType: models.WeightGross,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// 2. Seed Quotation with Domestic Route and Charges matching user scenario
	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "449/COM-DOM/III2025/AR",
		ShippingMethod: "Air Domestic",
		Commodity:      "Gold Granules",
		Status:         "Issued",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Domestic Cargo Transport",
				RouteType:       models.RouteDomestic,
				OriginName:      "",
				DestinationName: "",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(3000.0),
						IsIncludeVAT: false,
						SortOrder:    1,
					},
					{
						ChargeName:   "Airfreight",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						RateAmount:   floatPtr(10.55),
						IsIncludeVAT: false,
						SortOrder:    2,
					},
					{
						ChargeName:   "Vaulting Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerNight,
						RateAmount:   floatPtr(64.65),
						IsIncludeVAT: true,
						SortOrder:    3,
					},
					{
						ChargeName:   "Insurance",
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPercentageBase,
						RateAmount:   floatPtr(0.01), // 0.01%
						IsIncludeVAT: true,
						SortOrder:    4,
					},
					{
						ChargeName:   "Holiday Escort",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerHoliday,
						RateAmount:   floatPtr(250.0),
						IsIncludeVAT: false,
						SortOrder:    5,
					},
					{
						ChargeName:   "Storage Facility",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerMonth,
						RateAmount:   floatPtr(1200.0),
						IsIncludeVAT: true,
						SortOrder:    6,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	// 3. Seed Cargo Activity
	// Weekend date span: Friday 2026-05-01 to Monday 2026-05-04 (includes Saturday & Sunday)
	startDate := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	dueDate := time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC)

	activity := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO01250501001",
		ORNumber:      "106679880353",
		FromLocation:  "Benete",
		ToLocation:    "Jakarta",
		Shipment:      "Domestic",
		StartDate:     &startDate,
		DueDate:       &dueDate,
		WeightNetto:   700.0,
		WeightGross:   714.8, // Chargeable because WeightType = gross
		ValueUSD:      1669000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&activity).Error)

	// Seed ExchangeRate for deterministic unit test
	exRate := models.ExchangeRate{
		KursType:     models.KursKMK,
		DateValidity: startDate,
		Rate:         17717.0,
		CurrencyCode: "USD",
	}
	require.NoError(t, dbInstance.DB.Create(&exRate).Error)

	// 4. Execute Proforma Generation
	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-05-01",
		DueDate:      "2026-05-31",
		ExchangeRate: 17717.0,
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, res)

	// 5. Assertions
	assert.Equal(t, client.Nama, res.ClientName)
	assert.Equal(t, 1, len(res.Rows))

	row := res.Rows[0]
	assert.Equal(t, "CGO01250501001", row.InstructionNo)
	assert.Equal(t, 714.8, row.ChargeableWeight)
	assert.Equal(t, "USD", row.Currency)
	assert.Equal(t, "USD", row.Charges["currency"])
	assert.Equal(t, 1669000.0, row.Charges["value"])

	// Base Charge: 3000.0
	assert.Equal(t, 3000.0, row.Charges["Base Charge"])

	// Airfreight: 714.8 * 10.55 = 7541.14
	assert.Equal(t, 7541.14, row.Charges["Airfreight"])

	// Vaulting: 3 nights * 64.65 = 193.95
	assert.Equal(t, 193.95, row.Charges["Vaulting Charge"])

	// Insurance: 1,669,000 * 0.01% = 166.90
	assert.Equal(t, 166.90, row.Charges["Insurance"])

	// Holiday Escort: 2 weekend days (Sat, Sun) * 250 = 500.0
	assert.Equal(t, 500.0, row.Charges["Holiday Escort"])

	// Storage Facility: 1 month minimum * 1200 = 1200.0
	assert.Equal(t, 1200.0, row.Charges["Storage Facility"])

	// Exclude VAT Subtotal = Base (3000) + Airfreight (7541.14) + Holiday (500) = 11041.14
	assert.Equal(t, 11041.14, row.SubtotalExcludeVAT)

	// Include VAT Subtotal = Vaulting (193.95) + Insurance (166.90) + Storage (1200) = 1560.85
	assert.Equal(t, 1560.85, row.SubtotalIncludeVAT)

	// Row Total USD = 11041.14 + 1560.85 = 12601.99
	assert.Equal(t, 12601.99, row.Total)

	// Verify IDR exchange rate conversion
	assert.Equal(t, row.SubtotalExcludeVATIDR+row.SubtotalIncludeVATIDR, row.TotalIDR)

	// Verify Summary
	assert.Equal(t, "USD", res.Summary.Currency)
	assert.Equal(t, 11041.14, res.Summary.TotalExcludeVAT)
	assert.Equal(t, 1560.85, res.Summary.TotalIncludeVAT)
	assert.Equal(t, 12601.99, res.Summary.GrandTotal)
}

func TestProformaService_Generate_ExportAndCarrierMatching(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama:        "PT Amman Mineral",
		CarrierCode: stringPtr("SQ"),
		WeightType:  models.WeightNet,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "447/COM-EX/III2025/AMNT",
		ShippingMethod: "Air International",
		Commodity:      "Silver",
		Status:         "Issued",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Hongkong by SQ",
				RouteType:       models.RouteExport,
				CarrierCode:     "SQ",
				OriginName:      "Jakarta",
				DestinationName: "Hongkong",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Handling Charge",
						RateAmount:   floatPtr(2805.0),
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						IsIncludeVAT: false,
						SortOrder:    1,
					},
					{
						ChargeName:   "Airfreight 500Kgs-2000Kgs",
						MinValueTier: floatPtr(500.0),
						MaxValueTier: floatPtr(2000.0),
						RateAmount:   floatPtr(5.50),
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						IsIncludeVAT: false,
						SortOrder:    2,
					},
					{
						ChargeName:   "Airfreight 2000Kgs-3000Kgs",
						MinValueTier: floatPtr(2000.01),
						MaxValueTier: floatPtr(3000.0),
						RateAmount:   floatPtr(4.55),
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						IsIncludeVAT: false,
						SortOrder:    3,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	startDate := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	dueDate := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)

	activity := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO01250601002",
		FromLocation:  "Jakarta",
		ToLocation:    "Hongkong",
		Shipment:      "Export",
		StartDate:     &startDate,
		DueDate:       &dueDate,
		WeightNetto:   2145.8, // Falls into 2000.01 - 3000.0 bracket
		WeightGross:   2200.0,
		ValueUSD:      500000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&activity).Error)

	filter := models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-06-01",
		DueDate:   "2026-06-30",
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Equal(t, 1, len(res.Rows))

	row := res.Rows[0]
	assert.Equal(t, 2145.8, row.ChargeableWeight)
	assert.Equal(t, 2805.0, row.Charges["Handling Charge"])
	assert.Equal(t, 0.0, row.Charges["Airfreight 500Kgs-2000Kgs"])
	// Airfreight 2000Kgs-3000Kgs: 2145.8 * 4.55 = 9763.39 -> math.Ceil(9763.39) = 9763.39
	assert.Equal(t, 9763.39, row.Charges["Airfreight 2000Kgs-3000Kgs"])
}

func TestProformaService_Generate_BankNotesCategory(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)

	// 1. Seed Client
	client := models.Client{
		Nama:       "Bank CIMB Niaga, PT. Tbk",
		NPWP:       "01.000.111.2-333.000",
		Kurs:       models.KursKMK,
		WeightType: models.WeightGross,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// 2. Seed Exchange Rates for KMK on 2026-07-03
	rateDate := time.Date(2026, 7, 3, 0, 0, 0, 0, time.UTC)
	rates := []models.ExchangeRate{
		{KursType: models.KursKMK, DateValidity: rateDate, CurrencyCode: "AUD", Rate: 10500.0},
		{KursType: models.KursKMK, DateValidity: rateDate, CurrencyCode: "CNY", Rate: 2300.0},
		{KursType: models.KursKMK, DateValidity: rateDate, CurrencyCode: "EUR", Rate: 18200.0},
		{KursType: models.KursKMK, DateValidity: rateDate, CurrencyCode: "JPY", Rate: 108.5},
		{KursType: models.KursKMK, DateValidity: rateDate, CurrencyCode: "SGD", Rate: 12800.0},
		{KursType: models.KursKMK, DateValidity: rateDate, CurrencyCode: "THB", Rate: 470.0},
		{KursType: models.KursKMK, DateValidity: rateDate, CurrencyCode: "USD", Rate: 17717.0},
	}
	for _, r := range rates {
		require.NoError(t, dbInstance.DB.Create(&r).Error)
	}

	// 3. Seed Quotation with Bank Notes pricing structure
	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "1178/NR/CIMB_SL/XII/2024",
		ShippingMethod: "Cargo Valas (Door to Door)",
		Commodity:      "Valas",
		Status:         "Issued",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Medan by Darat",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Medan",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						RateAmount:   floatPtr(3000.0),
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						IsIncludeVAT: false,
						SortOrder:    1,
					},
					{
						ChargeName:   "Additional per kg",
						MinValueTier: floatPtr(15.0),
						RateAmount:   floatPtr(50.0),
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerAdditionalKg,
						IsIncludeVAT: false,
						SortOrder:    2,
					},
					{
						ChargeName:   "Holiday Charge",
						RateAmount:   floatPtr(35.0),
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerHolidayBase,
						IsIncludeVAT: false,
						SortOrder:    3,
					},
					{
						ChargeName:   "Insurance",
						RateAmount:   floatPtr(0.005),
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerValue,
						IsIncludeVAT: true,
						SortOrder:    4,
					},
					{
						ChargeName:   "Vaulting",
						RateAmount:   floatPtr(0.0),
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerNight,
						IsIncludeVAT: true,
						SortOrder:    5,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	// 4. Seed Bank Notes Activity spanning a weekend
	startDate := time.Date(2026, 7, 3, 0, 0, 0, 0, time.UTC) // Friday
	dueDate := time.Date(2026, 7, 6, 0, 0, 0, 0, time.UTC)   // Monday (Sat 4th + Sun 5th = 2 holidays)
	curAmountSample := "AUD             260,000\n" +
		"CNY             395,000\n" +
		"EUR              19,000\n" +
		"JPY          12,000,000\n" +
		"SGD             860,000\n" +
		"THB              46,000\n" +
		"USD             650,000"

	act := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO01260706070",
		Category:      "Bank Notes",
		FromLocation:  "Jakarta",
		ToLocation:    "Medan",
		Shipment:      "Domestic",
		StartDate:     &startDate,
		DueDate:       &dueDate,
		WeightGross:   25.0,
		WeightNetto:   20.0,
		CurAmount:     curAmountSample,
	}
	require.NoError(t, dbInstance.DB.Create(&act).Error)

	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-07-01",
		DueDate:      "2026-07-31",
		ExchangeRate: 17717.0,
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Equal(t, 1, len(res.Rows))

	row := res.Rows[0]
	assert.Equal(t, "IDR", row.Currency)
	assert.Equal(t, "IDR", row.Charges["currency"])

	// Base Charge IDR: 3000
	assert.Equal(t, 3000.00, row.Charges["Base Charge"])

	// Additional per kg IDR: (25.0 - 15.0) * 50.0 = 500
	assert.Equal(t, 500.00, row.Charges["Additional per kg"])

	// Holiday Charge IDR: 35% of 3000.0 * 2 = 2100
	assert.Equal(t, 2100.00, row.Charges["Holiday Charge"])

	// Insurance IDR:
	// Total IDR = 27,831,970,000
	// Insurance IDR: Rate is 0.005%, factor is 0.005/100 = 0.00005
	// Sum of ceil(lineIDR * 0.00005) = 1,391,599
	assert.Equal(t, 1391599.00, row.Charges["Insurance"])

	// Vaulting IDR: 0
	assert.Equal(t, 0.00, row.Charges["Vaulting"])

	// Total IDR per instruction: 3000 + 500 + 2100 + 1391599 = 1,397,199
	assert.Equal(t, 1397199.00, row.Total)
	assert.Equal(t, 1397199.00, res.Summary.GrandTotal)

	// Assert row contains CurAmount
	assert.Equal(t, curAmountSample, row.CurAmount)
	// Assert no missing exchange rate warnings for full coverage
	assert.Empty(t, res.Warnings)

	// 5. Verify missing exchange rate emits warning properly
	actWithMissingCurr := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO01260706071",
		Category:      "Bank Notes",
		FromLocation:  "Jakarta",
		ToLocation:    "Medan",
		Shipment:      "Domestic",
		StartDate:     &startDate,
		DueDate:       &dueDate,
		WeightGross:   15.0,
		WeightNetto:   15.0,
		CurAmount:     "CHF             50,000",
	}
	require.NoError(t, dbInstance.DB.Create(&actWithMissingCurr).Error)

	resWithWarning, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, resWithWarning)
	assert.NotEmpty(t, resWithWarning.Warnings)
	assert.Contains(t, resWithWarning.Warnings[0], "CHF")
}

func TestProformaService_HolidayTableIntegration(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	// Invalidate global holiday cache prior to test
	services.InvalidateHolidayCache()
	defer services.InvalidateHolidayCache()

	client := models.Client{
		Nama:       "PT Holiday Test Corp",
		Kurs:       models.KursKMK,
		WeightType: models.WeightGross,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	rateBase := 2000.0
	rateHolidayBase := 50.0 // 50%
	rateHolidayFixed := 100.0

	quo := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-HOLIDAY-TEST",
		ShippingMethod: "Air Domestic",
		Commodity:      "General Cargo",
		Status:         "Accepted",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Denpasar",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Denpasar",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						RateAmount:   &rateBase,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						SortOrder:    1,
					},
					{
						ChargeName:   "Weekend Holiday Surcharge",
						RateAmount:   &rateHolidayBase,
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerHolidayBase,
						SortOrder:    2,
					},
					{
						ChargeName:   "Holiday Flat Escort",
						RateAmount:   &rateHolidayFixed,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerHoliday,
						SortOrder:    3,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quo).Error)

	// Interval: Friday 2026-07-03 to Monday 2026-07-06
	startDate := time.Date(2026, 7, 3, 0, 0, 0, 0, time.UTC) // Friday
	dueDate := time.Date(2026, 7, 6, 0, 0, 0, 0, time.UTC)   // Monday
	act := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-HOLIDAY-001",
		Category:      "General Cargo",
		FromLocation:  "Jakarta",
		ToLocation:    "Denpasar",
		Shipment:      "Domestic",
		StartDate:     &startDate,
		DueDate:       &dueDate,
		WeightGross:   10.0,
		WeightNetto:   10.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act).Error)

	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-07-01",
		DueDate:      "2026-07-31",
		ExchangeRate: 16000.0,
	}

	// 1. Without registered holidays in table: only Saturday and Sunday (2 holidays)
	res1, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.Equal(t, 1, len(res1.Rows))
	// Weekend Holiday Surcharge: 2 holidays * 50% * 2000.0 = 2000.0
	assert.Equal(t, 2000.0, res1.Rows[0].Charges["Weekend Holiday Surcharge"])
	// Holiday Flat Escort: 2 holidays * 100.0 = 200.0
	assert.Equal(t, 200.0, res1.Rows[0].Charges["Holiday Flat Escort"])

	// 2. Register Friday 2026-07-03 as a national holiday in database
	hFriday := models.Holiday{
		Date:        startDate,
		Description: "National Public Holiday",
	}
	require.NoError(t, dbInstance.DB.Create(&hFriday).Error)
	services.InvalidateHolidayCache()

	res2, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.Equal(t, 1, len(res2.Rows))
	// Now: Friday + Saturday + Sunday = 3 holidays!
	// Weekend Holiday Surcharge: 3 holidays * 50% * 2000.0 = 3000.0
	assert.Equal(t, 3000.0, res2.Rows[0].Charges["Weekend Holiday Surcharge"])
	// Holiday Flat Escort: 3 holidays * 100.0 = 300.0
	assert.Equal(t, 300.0, res2.Rows[0].Charges["Holiday Flat Escort"])

	// 3. Soft-delete the Friday holiday
	require.NoError(t, dbInstance.DB.Delete(&hFriday).Error)
	services.InvalidateHolidayCache()

	res3, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.Equal(t, 1, len(res3.Rows))
	// Reverts back to 2 weekend holidays
	assert.Equal(t, 2000.0, res3.Rows[0].Charges["Weekend Holiday Surcharge"])
	assert.Equal(t, 200.0, res3.Rows[0].Charges["Holiday Flat Escort"])
}

func TestProformaService_Generate_GramUoMDivision(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)

	svc := services.NewProformaService(dbInstance)

	// Seed Client
	client := models.Client{
		Nama:       "PT Gold Logistics",
		Kurs:       models.KursKMK,
		WeightType: models.WeightGross,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// Seed Quotation
	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QT-TEST-GRAM-01",
		Status:         "Issued",
		ShippingMethod: "Air Domestic",
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	// Route
	route := models.QuotationRoute{
		QuotationID: quotation.QuotationID,
		RouteName:   "Jakarta - Surabaya",
		RouteType:   models.RouteDomestic,
	}
	require.NoError(t, dbInstance.DB.Create(&route).Error)

	// Pricing: Per Kg tier (0 to 10 kg, $10/kg)
	minVal := 0.0
	maxVal := 10.0
	pricingItem := models.QuotationPricingItem{
		RouteID:      route.RouteID,
		ChargeName:   "Freight Charge",
		ChargeMatrix: models.ChargeMatrixPerKg,
		ChargeDenom:  models.ChargeDenomUSD,
		RateAmount:   floatPtr(10.0),
		MinValueTier: &minVal,
		MaxValueTier: &maxVal,
	}
	require.NoError(t, dbInstance.DB.Create(&pricingItem).Error)

	// Seed Activity with Gram UoM (5000 Gram = 5.0 Kg)
	uomGram := models.ActivityUoMGram
	startDate := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	dueDate := time.Date(2026, 7, 12, 0, 0, 0, 0, time.UTC)
	actGram := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-GRAM-001",
		Category:      "Valuable Cargo",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &startDate,
		DueDate:       &dueDate,
		WeightGross:   5000.0, // 5000 Grams
		WeightNetto:   4800.0, // 4800 Grams
		UoM:           &uomGram,
	}
	require.NoError(t, dbInstance.DB.Create(&actGram).Error)

	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-07-01",
		DueDate:      "2026-07-31",
		ExchangeRate: 16000.0,
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.Equal(t, 1, len(res.Rows))

	row := res.Rows[0]
	// 5000 Grams divided by 1000 = 5.0 Kg
	assert.Equal(t, 5.0, row.WeightGross)
	assert.Equal(t, 4.8, row.WeightNetto)
	assert.Equal(t, 5.0, row.ChargeableWeight)
	// 5.0 kg * $10/kg = $50.0
	assert.Equal(t, 50.0, row.Charges["Freight Charge"])
}


