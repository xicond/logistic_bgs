package services_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/services"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func floatPtr(f float64) *float64 {
	return &f
}

func stringPtr(s string) *string {
	return &s
}

func vatPtr(v models.VatType) *models.VatType {
	return &v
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
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    1,
					},
					{
						ChargeName:   "Airfreight",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						RateAmount:   floatPtr(10.55),
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    2,
					},
					{
						ChargeName:   "Vaulting Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerNight,
						RateAmount:   floatPtr(64.65),
						IsIncludeVAT: vatPtr(models.VatType11),
						SortOrder:    3,
					},
					{
						ChargeName:   "Insurance",
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPercentageBase,
						RateAmount:   floatPtr(0.01), // 0.01%
						IsIncludeVAT: vatPtr(models.VatType11),
						SortOrder:    4,
					},
					{
						ChargeName:   "Holiday Escort",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerHoliday,
						RateAmount:   floatPtr(250.0),
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    5,
					},
					{
						ChargeName:   "Storage Facility",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerMonth,
						RateAmount:   floatPtr(1200.0),
						IsIncludeVAT: vatPtr(models.VatType11),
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
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    1,
					},
					{
						ChargeName:   "Airfreight 500Kgs-2000Kgs",
						MinValueTier: floatPtr(500.0),
						MaxValueTier: floatPtr(2000.0),
						RateAmount:   floatPtr(5.50),
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    2,
					},
					{
						ChargeName:   "Airfreight 2000Kgs-3000Kgs",
						MinValueTier: floatPtr(2000.01),
						MaxValueTier: floatPtr(3000.0),
						RateAmount:   floatPtr(4.55),
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						IsIncludeVAT: vatPtr(models.VatType1_1),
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
		Shipment:  "Export",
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
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    1,
					},
					{
						ChargeName:   "Additional per kg",
						MinValueTier: floatPtr(15.0),
						RateAmount:   floatPtr(50.0),
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerAdditionalKg,
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    2,
					},
					{
						ChargeName:   "Holiday Charge",
						RateAmount:   floatPtr(35.0),
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerHolidayBase,
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    3,
					},
					{
						ChargeName:   "Insurance",
						RateAmount:   floatPtr(0.005),
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerValue,
						IsIncludeVAT: nil,
						SortOrder:    4,
					},
					{
						ChargeName:   "Vaulting",
						RateAmount:   floatPtr(0.0),
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerNight,
						IsIncludeVAT: nil,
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

func TestProformaService_GenerateExcel(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	// 1. Seed Client
	client := models.Client{
		Nama:       "PT Excel Export Test Corp",
		Kurs:       models.KursKMK,
		WeightType: models.WeightGross,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// 2. Seed Quotation with Domestic Route, mixed VAT charges (Exclude 1.1% & Include 11%), and trip matrix
	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-EXCEL-001",
		ShippingMethod: "Air Domestic",
		Commodity:      "Silver Bullion",
		Status:         "Issued",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta to Bali Escort",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Bali",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Handling Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerTrip,
						RateAmount:   floatPtr(150.0),
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    1,
					},
					{
						ChargeName:   "Freight Rate",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						RateAmount:   floatPtr(8.5),
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    2,
					},
					{
						ChargeName:   "Vaulting Storage",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerNight,
						RateAmount:   floatPtr(50.0),
						IsIncludeVAT: nil,
						SortOrder:    3,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	// 3. Seed Activities
	startDate := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	dueDate := time.Date(2026, 8, 3, 0, 0, 0, 0, time.UTC) // 2 nights
	act := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-EXCEL-001",
		ORNumber:      "OR-888999",
		Category:      "Valuable Cargo",
		FromLocation:  "Jakarta",
		ToLocation:    "Bali",
		Shipment:      "Domestic",
		StartDate:     &startDate,
		DueDate:       &dueDate,
		WeightGross:   100.0,
		WeightNetto:   95.0,
		ValueUSD:      50000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act).Error)

	// 4. Generate Excel
	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-08-01",
		DueDate:      "2026-08-10",
		ExchangeRate: 16500.0,
	}

	excelBytes, filename, err := svc.GenerateExcel(ctx, filter)
	require.NoError(t, err)
	assert.NotEmpty(t, excelBytes)
	assert.Contains(t, filename, "PT_Excel_Export_Test_Corp")
	assert.True(t, bytes.HasPrefix(excelBytes, []byte("PK")), "Valid zip/xlsx header")

	// 5. Open with excelize to verify contents and layout
	f, err := excelize.OpenReader(bytes.NewReader(excelBytes))
	require.NoError(t, err)
	defer func() {
		_ = f.Close()
	}()

	sheets := f.GetSheetList()
	assert.Contains(t, sheets, "Proforma Invoice")

	// Title in A1
	valA1, err := f.GetCellValue("Proforma Invoice", "A1")
	require.NoError(t, err)
	assert.Equal(t, "PROFORMA INVOICE", valA1)

	// Metadata in A2
	valA2, err := f.GetCellValue("Proforma Invoice", "A2")
	require.NoError(t, err)
	assert.Contains(t, valA2, "PT Excel Export Test Corp")
	assert.Contains(t, valA2, "16,500")

	// Super header CARGO ACTIVITY DETAILS in A4
	valA4, err := f.GetCellValue("Proforma Invoice", "A4")
	require.NoError(t, err)
	assert.Equal(t, "CARGO ACTIVITY DETAILS", valA4)

	// Instruction No in B5
	valB5, err := f.GetCellValue("Proforma Invoice", "B5")
	require.NoError(t, err)
	assert.Equal(t, "Instruction No.", valB5)

	// Commodity in D5
	valD5, err := f.GetCellValue("Proforma Invoice", "D5")
	require.NoError(t, err)
	assert.Equal(t, "Commodity", valD5)

	// Data row 1 instruction number in B7 (since super-header and trip columns expand headers to rows 4, 5, 6)
	valB7, err := f.GetCellValue("Proforma Invoice", "B7")
	require.NoError(t, err)
	assert.Equal(t, "CGO-EXCEL-001", valB7)

	// Data row 1 commodity in D7
	valD7, err := f.GetCellValue("Proforma Invoice", "D7")
	require.NoError(t, err)
	assert.Equal(t, "Valuable Cargo", valD7)

	// Verify merged cells exist
	mergedCells, err := f.GetMergeCells("Proforma Invoice")
	require.NoError(t, err)
	assert.NotEmpty(t, mergedCells)
}

func TestProformaService_VirtualGroupingAndSorting(t *testing.T) {
	dbInstance := setupTestDB(t)

	// 1. Create Client
	client := models.Client{
		Nama:       "PT Consolidated Mining Ltd",
		WeightType: models.WeightGross,
		Kurs:       models.KursKMK,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// 2. Create Quotation with tiered base charges and airfreight
	minTier1 := 0.0
	maxTier1 := 1000.0
	minTier2 := 1001.0
	maxTier2 := 3000.0
	baseRateTier1 := 2000.0
	baseRateTier2 := 3500.0
	airfreightRate := 10.0

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QUO-GROUP-001",
		ShippingMethod: "Air Domestic",
		Commodity:      "Gold",
		Status:         "Accepted",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Benete - Jakarta",
				RouteType:       models.RouteDomestic,
				OriginName:      "Benete",
				DestinationName: "Jakarta",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						MinValueTier: &minTier1,
						MaxValueTier: &maxTier1,
						RateAmount:   &baseRateTier1,
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    1,
					},
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						MinValueTier: &minTier2,
						MaxValueTier: &maxTier2,
						RateAmount:   &baseRateTier2,
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    1,
					},
					{
						ChargeName:   "Airfreight",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						RateAmount:   &airfreightRate,
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    2,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	// 3. Create Activities
	dateJune1 := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	dateJune2 := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)
	dateJune3 := time.Date(2026, 6, 3, 0, 0, 0, 0, time.UTC)

	// Act 1: June 2, grouped
	act1 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "INST-002",
		FromLocation:  "Benete",
		ToLocation:    "Jakarta",
		FromAddress:   "Warehouse A, Sumbawa",
		ToAddress:     "Vault 1, Jakarta",
		Shipment:      "Domestic",
		StartDate:     &dateJune2,
		DueDate:       &dateJune3,
		WeightNetto:   580.0,
		WeightGross:   600.0,
		ValueUSD:      500000.0,
	}

	// Act 2: June 2, grouped (same client, dates, address)
	act2 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "INST-001",
		FromLocation:  "Benete",
		ToLocation:    "Jakarta",
		FromAddress:   "Warehouse A, Sumbawa",
		ToAddress:     "Vault 1, Jakarta",
		Shipment:      "Domestic",
		StartDate:     &dateJune2,
		DueDate:       &dateJune3,
		WeightNetto:   680.0,
		WeightGross:   700.0,
		ValueUSD:      700000.0,
	}

	// Act 3: June 1, earlier date to verify StartDate sorting
	act3 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "INST-000",
		FromLocation:  "Benete",
		ToLocation:    "Jakarta",
		FromAddress:   "Warehouse A, Sumbawa",
		ToAddress:     "Vault 1, Jakarta",
		Shipment:      "Domestic",
		StartDate:     &dateJune1,
		DueDate:       &dateJune2,
		WeightNetto:   390.0,
		WeightGross:   400.0,
		ValueUSD:      300000.0,
	}

	// Act 4: June 2, but empty address -> should NOT be grouped!
	act4 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "INST-003",
		FromLocation:  "Benete",
		ToLocation:    "Jakarta",
		FromAddress:   "",
		ToAddress:     "",
		Shipment:      "Domestic",
		StartDate:     &dateJune2,
		DueDate:       &dateJune3,
		WeightNetto:   480.0,
		WeightGross:   500.0,
		ValueUSD:      400000.0,
	}

	require.NoError(t, dbInstance.DB.Create(&act1).Error)
	require.NoError(t, dbInstance.DB.Create(&act2).Error)
	require.NoError(t, dbInstance.DB.Create(&act3).Error)
	require.NoError(t, dbInstance.DB.Create(&act4).Error)

	svc := services.NewProformaService(dbInstance)
	res, err := svc.Generate(context.Background(), models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-06-01",
		DueDate:   "2026-06-05",
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Rows, 4)

	// Verify sorting by StartDate ASC, then InstructionNo ASC:
	// Row 0: INST-000 (June 1)
	assert.Equal(t, "INST-000", res.Rows[0].InstructionNo)
	// Row 1: INST-001 (June 2)
	assert.Equal(t, "INST-001", res.Rows[1].InstructionNo)
	// Row 2: INST-002 (June 2)
	assert.Equal(t, "INST-002", res.Rows[2].InstructionNo)
	// Row 3: INST-003 (June 2)
	assert.Equal(t, "INST-003", res.Rows[3].InstructionNo)

	// Row 0: INST-000 (400kg, single instruction -> Tier 1: $2,000)
	assert.Equal(t, 2000.0, res.Rows[0].Charges["Base Charge"])
	assert.Equal(t, 4000.0, res.Rows[0].Charges["Airfreight"]) // 400 * 10
	assert.Equal(t, 6000.0, res.Rows[0].Total)

	// Row 1 & 2: INST-001 and INST-002 (Combined weight = 600 + 700 = 1,300kg)
	// Matches Tier 2 (1001-3000kg) = $3,500.
	// Divided flat by 2 = $1,750 each!
	assert.Equal(t, 1750.0, res.Rows[1].Charges["Base Charge"])
	assert.Equal(t, 7000.0, res.Rows[1].Charges["Airfreight"]) // 700 * 10
	assert.Equal(t, 8750.0, res.Rows[1].Total)

	assert.Equal(t, 1750.0, res.Rows[2].Charges["Base Charge"])
	assert.Equal(t, 6000.0, res.Rows[2].Charges["Airfreight"]) // 600 * 10
	assert.Equal(t, 7750.0, res.Rows[2].Total)

	// Row 3: INST-003 (empty address, not grouped, 500kg -> Tier 1: $2,000)
	assert.Equal(t, 2000.0, res.Rows[3].Charges["Base Charge"])
	assert.Equal(t, 5000.0, res.Rows[3].Charges["Airfreight"]) // 500 * 10
	assert.Equal(t, 7000.0, res.Rows[3].Total)

	// Column total for Base Charge = 2000 + 1750 + 1750 + 2000 = 7500
	assert.Equal(t, 7500.0, res.Summary.ColumnTotals["Base Charge"])
}

func TestProformaService_PreserveChargesAndExcludeImport(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	// 1. Seed Client with ID 108 and Name "Bank CIMB Niaga, PT. Tbk"
	client108 := models.Client{
		ClientID:   108,
		Nama:       "Bank CIMB Niaga, PT. Tbk",
		NPWP:       "01.111.222.3-444.000",
		Kurs:       models.KursKMK,
		WeightType: models.WeightGross,
	}
	require.NoError(t, dbInstance.DB.Create(&client108).Error)

	// 2. Seed Quotation registered under ClientID = 2, but same ClientName = "Bank CIMB Niaga, PT. Tbk"
	var qClientID uint = 2
	quotation := models.Quotation{
		ClientID:       &qClientID,
		ClientName:     "Bank CIMB Niaga, PT. Tbk",
		QuotationNo:    "Q-CIMB-TEST-001",
		ShippingMethod: "Cargo Valas",
		Status:         "Accepted",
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
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    1,
					},
					{
						ChargeName:   "Additional per kg",
						MinValueTier: floatPtr(10.0),
						RateAmount:   floatPtr(100.0),
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerAdditionalKg,
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    2,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	// 3. Seed Activities:
	// Activity 1: Domestic (Jakarta -> Medan) -> MUST be included with all charges calculated
	d1 := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	actDomestic := models.Activity{
		ClientID:      &client108.ClientID,
		Client:        client108.Nama,
		InstructionNo: "CGO-DOMESTIC-001",
		Shipment:      "Domestic",
		FromLocation:  "Jakarta",
		ToLocation:    "Medan",
		StartDate:     &d1,
		DueDate:       &d1,
		WeightGross:   20.0,
		WeightNetto:   18.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actDomestic).Error)

	// Activity 2: Import (Singapore -> Jakarta, shipment = Import) -> MUST be excluded
	d2 := time.Date(2026, 7, 11, 0, 0, 0, 0, time.UTC)
	actImport := models.Activity{
		ClientID:      &client108.ClientID,
		Client:        client108.Nama,
		InstructionNo: "CGO-IMPORT-002",
		Shipment:      "Import",
		FromLocation:  "Singapore",
		ToLocation:    "Jakarta",
		StartDate:     &d2,
		DueDate:       &d2,
		WeightGross:   30.0,
		WeightNetto:   25.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actImport).Error)

	// 4. Generate Proforma using ClientID = 108
	filter := models.ProformaFilter{
		ClientID:  &client108.ClientID,
		StartDate: "2026-07-01",
		DueDate:   "2026-07-31",
	}
	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, res)

	// Verify only the domestic activity is returned (Import excluded)
	require.Len(t, res.Rows, 1)
	assert.Equal(t, "CGO-DOMESTIC-001", res.Rows[0].InstructionNo)

	// Verify charges are NOT missing (must contain more than just 'currency' and 'value')
	row := res.Rows[0]
	assert.Contains(t, row.Charges, "Base Charge")
	assert.Contains(t, row.Charges, "Additional per kg")
	assert.Equal(t, 3000.0, row.Charges["Base Charge"])
	assert.Equal(t, 1000.0, row.Charges["Additional per kg"]) // (20 - 10) * 100
	assert.Equal(t, 4000.0, row.Total)
	assert.Equal(t, 4000.0, res.Summary.GrandTotal)
}

func TestProformaService_NullTierNonTieringBaseCharge(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama:        "Bank CIMB Niaga, PT. Tbk",
		CarrierCode: stringPtr("GA"),
		WeightType:  models.WeightGross,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// Quotation where Base Charge has null tier (not tiering) and Additional per kg has threshold 15 kg
	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-CIMB-TIERLESS",
		ShippingMethod: "Udara",
		Commodity:      "Valas",
		Status:         "Issued",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Medan by Udara",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Medan",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						RateAmount:   floatPtr(4772250.0),
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						MinValueTier: nil, // null = not tiering
						MaxValueTier: nil, // null = not tiering
						SortOrder:    1,
					},
					{
						ChargeName:   "Additional per kg",
						RateAmount:   floatPtr(108000.0),
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerAdditionalKg,
						MinValueTier: floatPtr(15.0),
						MaxValueTier: nil,
						SortOrder:    2,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	// Heavy shipment: 28 kg (> 15 kg)
	d := time.Date(2026, 7, 6, 0, 0, 0, 0, time.UTC)
	act := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO01260706070",
		FromLocation:  "Jakarta",
		ToLocation:    "Medan",
		StartDate:     &d,
		DueDate:       &d,
		WeightGross:   28.0,
		WeightNetto:   0.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act).Error)

	res, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-07-01",
		DueDate:   "2026-07-31",
	})
	require.NoError(t, err)
	require.Len(t, res.Rows, 1)

	row := res.Rows[0]
	assert.Equal(t, "CGO01260706070", row.InstructionNo)
	// Base Charge must NOT be 0 when tiers are null (not tiering)
	assert.Equal(t, 4772250.0, row.Charges["Base Charge"])
	// Additional per kg: (28 - 15) * 108,000 = 1,404,000
	assert.Equal(t, 1404000.0, row.Charges["Additional per kg"])
	assert.Equal(t, 4772250.0+1404000.0, row.Total)
}

func TestProformaService_Generate_CNHandJPYConversion(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)

	client := models.Client{
		Nama:       "Bank Test Client",
		NPWP:       "01.000.111.2-333.000",
		Kurs:       models.KursKMK,
		WeightType: models.WeightGross,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	rateDate := time.Date(2026, 7, 3, 0, 0, 0, 0, time.UTC)
	// Seed USD, CNY (not CNH) and JPY with unscaled rate (> 1000)
	rates := []models.ExchangeRate{
		{KursType: models.KursKMK, DateValidity: rateDate, CurrencyCode: "USD", Rate: 16500.0},
		{KursType: models.KursKMK, DateValidity: rateDate, CurrencyCode: "CNY", Rate: 2300.0},
		{KursType: models.KursKMK, DateValidity: rateDate, CurrencyCode: "JPY", Rate: 11076.53},
	}
	for _, r := range rates {
		require.NoError(t, dbInstance.DB.Create(&r).Error)
	}

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QT-CNH-JPY-TEST",
		ShippingMethod: "Cargo Valas (Door to Door)",
		Commodity:      "Valas",
		Status:         "Issued",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Surabaya",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						RateAmount:   floatPtr(1000.0),
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						SortOrder:    1,
					},
					{
						ChargeName:   "Insurance",
						RateAmount:   floatPtr(0.005), // 0.005% = 0.00005
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerValue,
						SortOrder:    2,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	curAmountSample := "CNH             100,000\n" +
		"JPY          10,000,000"

	act := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-CNH-JPY-01",
		Category:      "Bank Notes",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &rateDate,
		DueDate:       &rateDate,
		WeightGross:   10.0,
		CurAmount:     curAmountSample,
	}
	require.NoError(t, dbInstance.DB.Create(&act).Error)

	res, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-07-01",
		DueDate:   "2026-07-31",
	})
	require.NoError(t, err)
	require.Len(t, res.Rows, 1)
	assert.Empty(t, res.Warnings) // CNH must resolve to CNY without warnings

	row := res.Rows[0]
	// CNH line: 100,000 * 2,300 = 230,000,000 IDR -> ins: ceil(230,000,000 * 0.00005) = 11,500
	// JPY line: 10,000,000 * (11076.53 / 100) = 1,107,653,000 IDR -> ins: ceil(1,107,653,000 * 0.00005) = 55,383
	// Total Insurance: 11,500 + 55,383 = 66,883
	assert.Equal(t, 66883.0, row.Charges["Insurance"])
	assert.Equal(t, 1000.0+66883.0, row.Total)
}

func TestProformaService_ViseverseRouteMatching(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama:       "PT Viseverse Test",
		Kurs:       models.KursKMK,
		WeightType: models.WeightGross,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-VISE-001",
		ShippingMethod: "Air Domestic",
		Commodity:      "Silver",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Benete - Bali/Jakarta",
				RouteType:       models.RouteDomestic,
				OriginName:      "Benete",
				DestinationName: "Jakarta",
				Viseverse:       true,
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(2500.0),
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	actDate := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	// Cargo activity direction is Jakarta -> Benete (reverse of route Origin=Benete, Dest=Jakarta)
	act := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-VISE-001",
		FromLocation:  "Jakarta",
		ToLocation:    "Benete",
		Shipment:      "Domestic",
		StartDate:     &actDate,
		DueDate:       &actDate,
		WeightGross:   50.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act).Error)

	res, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-08-01",
		DueDate:   "2026-08-31",
		Shipment:  "domestic",
	})
	require.NoError(t, err)
	require.Len(t, res.Rows, 1)
	assert.Equal(t, "Benete - Bali/Jakarta", res.Rows[0].MatchedRouteName)
	assert.Equal(t, 2500.0, res.Rows[0].Total)
}

func TestProformaService_ShipmentFilter(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama:       "PT Shipment Filter Test",
		Kurs:       models.KursKMK,
		WeightType: models.WeightGross,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-SHIP-001",
		ShippingMethod: "Air International",
		Commodity:      "Gold",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Singapore - Jakarta by SQ",
				RouteType:       models.RouteImport,
				OriginName:      "Singapore",
				DestinationName: "Jakarta",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(4000.0),
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	actDate := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	actImport := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-IMPORT-99",
		FromLocation:  "Singapore",
		ToLocation:    "Jakarta",
		Shipment:      "Import",
		StartDate:     &actDate,
		DueDate:       &actDate,
		WeightGross:   80.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actImport).Error)

	actDomestic := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-DOMESTIC-99",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &actDate,
		DueDate:       &actDate,
		WeightGross:   30.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actDomestic).Error)

	// Filter by 'import' should return ONLY actImport
	resImport, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-09-01",
		DueDate:   "2026-09-30",
		Shipment:  "import",
	})
	require.NoError(t, err)
	require.Len(t, resImport.Rows, 1)
	assert.Equal(t, "CGO-IMPORT-99", resImport.Rows[0].InstructionNo)
	assert.Equal(t, "Singapore - Jakarta by SQ", resImport.Rows[0].MatchedRouteName)

	// Default/empty shipment filter should return ONLY domestic activities
	resDomestic, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-09-01",
		DueDate:   "2026-09-30",
	})
	require.NoError(t, err)
	require.Len(t, resDomestic.Rows, 1)
	assert.Equal(t, "CGO-DOMESTIC-99", resDomestic.Rows[0].InstructionNo)
}

func TestMatchRoute_PostCodePrecedence(t *testing.T) {
	route1Names := models.QuotationRoute{
		RouteID:         1,
		RouteName:       "Route 1: Names (Jakarta - Surabaya)",
		RouteType:       models.RouteDomestic,
		OriginName:      "Jakarta",
		DestinationName: "Surabaya",
	}
	route2PostCodes := models.QuotationRoute{
		RouteID:         2,
		RouteName:       "Route 2: PostCodes (10110 - 60111)",
		RouteType:       models.RouteDomestic,
		OriginPostCode:  "10110",
		DestPostCode:    "60111",
	}
	route3OrigPostDestName := models.QuotationRoute{
		RouteID:         3,
		RouteName:       "Route 3: OriginPostCode - DestName (10110 - Surabaya)",
		RouteType:       models.RouteDomestic,
		OriginPostCode:  "10110",
		DestinationName: "Surabaya",
	}
	route4OrigNameDestPost := models.QuotationRoute{
		RouteID:         4,
		RouteName:       "Route 4: OriginName - DestPostCode (Jakarta - 60111)",
		RouteType:       models.RouteDomestic,
		OriginName:      "Jakarta",
		DestPostCode:    "60111",
	}

	fromPost := "10110"
	toPost := "60111"

	// Precedence 1: When all 4 match, Combo 1 (OriginName - DestinationName) wins
	allRoutes := []models.QuotationRoute{route4OrigNameDestPost, route3OrigPostDestName, route2PostCodes, route1Names}
	matched := services.MatchRoute(allRoutes, models.RouteDomestic, "Jakarta", "Surabaya", &fromPost, &toPost, nil)
	require.NotNil(t, matched)
	assert.Equal(t, uint(1), matched.RouteID)

	// Precedence 2: When Combo 1 does not match, Combo 2 (OriginPostCode - DestPostCode) wins
	routesWithout1 := []models.QuotationRoute{route4OrigNameDestPost, route3OrigPostDestName, route2PostCodes}
	matched = services.MatchRoute(routesWithout1, models.RouteDomestic, "Bandung", "Medan", &fromPost, &toPost, nil)
	require.NotNil(t, matched)
	assert.Equal(t, uint(2), matched.RouteID)

	// Precedence 3: When Combos 1 & 2 do not match, Combo 3 (OriginPostCode - DestinationName) wins
	routesWithout1And2 := []models.QuotationRoute{route4OrigNameDestPost, route3OrigPostDestName}
	matched = services.MatchRoute(routesWithout1And2, models.RouteDomestic, "Bandung", "Surabaya", &fromPost, &toPost, nil)
	require.NotNil(t, matched)
	assert.Equal(t, uint(3), matched.RouteID)

	// Precedence 4: Combo 4 (OriginName - DestPostCode) wins
	routes4Only := []models.QuotationRoute{route4OrigNameDestPost}
	matched = services.MatchRoute(routes4Only, models.RouteDomestic, "Jakarta", "Medan", nil, &toPost, nil)
	require.NotNil(t, matched)
	assert.Equal(t, uint(4), matched.RouteID)

	// Viseverse: route with Viseverse=true matches in reverse
	routeViseverse := models.QuotationRoute{
		RouteID:        5,
		RouteName:      "Route 5: Viseverse PostCodes",
		RouteType:      models.RouteDomestic,
		OriginPostCode: "10110",
		DestPostCode:   "60111",
		Viseverse:      true,
	}
	revFromPost := "60111"
	revToPost := "10110"
	matchedRev := services.MatchRoute([]models.QuotationRoute{routeViseverse}, models.RouteDomestic, "Surabaya", "Jakarta", &revFromPost, &revToPost, nil)
	require.NotNil(t, matchedRev)
	assert.Equal(t, uint(5), matchedRev.RouteID)
}

func TestQuotationRoute_ValidationRules(t *testing.T) {
	// 1. Both OriginName and DestinationName -> Valid
	validRoute1 := []models.QuotationRoute{{
		RouteName:       "R1",
		RouteType:       models.RouteDomestic,
		OriginName:      "Jakarta",
		DestinationName: "Surabaya",
	}}
	require.NoError(t, services.ValidateQuotationRoutesAndItems(validRoute1))

	// 2. OriginPostCode and DestPostCode -> Valid
	validRoute2 := []models.QuotationRoute{{
		RouteName:      "R2",
		RouteType:      models.RouteDomestic,
		OriginPostCode: "10110",
		DestPostCode:   "60111",
	}}
	require.NoError(t, services.ValidateQuotationRoutesAndItems(validRoute2))

	// 3. OriginName and DestPostCode -> Valid
	validRoute3 := []models.QuotationRoute{{
		RouteName:    "R3",
		RouteType:    models.RouteDomestic,
		OriginName:   "Jakarta",
		DestPostCode: "60111",
	}}
	require.NoError(t, services.ValidateQuotationRoutesAndItems(validRoute3))

	// 4. Missing OriginName AND OriginPostCode -> Error
	invalidOrigin := []models.QuotationRoute{{
		RouteName:       "R4",
		RouteType:       models.RouteDomestic,
		OriginName:      "",
		OriginPostCode:  "",
		DestinationName: "Surabaya",
	}}
	err := services.ValidateQuotationRoutesAndItems(invalidOrigin)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must have either OriginName or OriginPostCode")

	// 5. Missing DestinationName AND DestPostCode -> Error
	invalidDest := []models.QuotationRoute{{
		RouteName:       "R5",
		RouteType:       models.RouteDomestic,
		OriginName:      "Jakarta",
		DestinationName: "",
		DestPostCode:    "",
	}}
	err = services.ValidateQuotationRoutesAndItems(invalidDest)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must have either DestinationName or DestPostCode")
}





