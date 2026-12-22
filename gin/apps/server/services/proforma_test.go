package services_test

import (
	"logistic_bgs/apps/server/services"
	"bytes"
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"logistic_bgs/apps/server/dtos"
	"logistic_bgs/apps/server/models"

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
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// 2. Seed Quotation with Domestic Route and Charges matching user scenario
	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "449/COM-DOM/III2025/AR",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold Granules"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Domestic Cargo Transport",
				RouteType:       models.RouteDomestic,
				OriginName:      "Benete",
				DestinationName: "Jakarta",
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
		Category:      "Gold Granules",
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
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "447/COM-EX/III2025/AMNT",
		ShippingMethod: "Air International",
		Commodity:      models.StringArray{"Silver"},
		Status:         models.QuotationStatusAccepted,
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
		Category:      "Silver",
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
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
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
		Commodity:      models.StringArray{"Valas"},
		Status:         models.QuotationStatusAccepted,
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
		CurAmount:     "XYZ             50,000",
	}
	require.NoError(t, dbInstance.DB.Create(&actWithMissingCurr).Error)

	resWithWarning, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, resWithWarning)
	assert.NotEmpty(t, resWithWarning.Warnings)
	assert.Contains(t, resWithWarning.Warnings[0], "XYZ")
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
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	rateBase := 2000.0
	rateHolidayBase := 50.0 // 50%
	rateHolidayFixed := 100.0

	quo := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-HOLIDAY-TEST",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"General Cargo"},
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
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// Seed Quotation
	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QT-TEST-GRAM-01",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusAccepted,
		ShippingMethod: "Air Domestic",
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	// Route
	route := models.QuotationRoute{
		QuotationID:     quotation.QuotationID,
		RouteName:       "Jakarta - Surabaya",
		RouteType:       models.RouteDomestic,
		OriginName:      "Jakarta",
		DestinationName: "Surabaya",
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
		Category:      "Gold",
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
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// 2. Seed Quotation with Domestic Route, mixed VAT charges (Exclude 1.1% & Include 11%), and trip matrix
	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-EXCEL-001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Silver Bullion"},
		Status:         models.QuotationStatusAccepted,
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
		Category:      "Silver Bullion",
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
	assert.Contains(t, valA2, "Kurs: Rp")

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
	assert.Equal(t, "Silver Bullion", valD7)

	// Verify merged cells exist
	mergedCells, err := f.GetMergeCells("Proforma Invoice")
	require.NoError(t, err)
	assert.NotEmpty(t, mergedCells)

	// Verify Excel formulas in data row 7 and footer rows 8..13
	// Columns: I=Vaulting Storage (NoVAT), J=Handling Collect (VAT1.1), K=Handling Delivery (VAT1.1), L=Freight Rate (VAT1.1), M=TOTAL
	rowTotFormula, err := f.GetCellFormula("Proforma Invoice", "M7")
	require.NoError(t, err)
	assert.Equal(t, "ROUND(SUM(I7:L7),2)", rowTotFormula)

	subUSDFormula, err := f.GetCellFormula("Proforma Invoice", "M8")
	require.NoError(t, err)
	assert.Equal(t, "ROUND(SUM(I8:L8),2)", subUSDFormula)

	vatUSDFormula, err := f.GetCellFormula("Proforma Invoice", "J9")
	require.NoError(t, err)
	assert.Equal(t, "ROUND(J8*0.011,2)", vatUSDFormula)

	totUSDFormula, err := f.GetCellFormula("Proforma Invoice", "M10")
	require.NoError(t, err)
	assert.Equal(t, "ROUND(M8+M9,2)", totUSDFormula)

	// Verify Exchange Rate reference cell on SubTotal (IDR) row 11
	kursLabel, err := f.GetCellValue("Proforma Invoice", "F11")
	require.NoError(t, err)
	assert.Equal(t, "Kurs (IDR)", kursLabel)
	kursVal, err := f.GetCellValue("Proforma Invoice", "G11")
	require.NoError(t, err)
	assert.NotEmpty(t, kursVal)
	assert.Contains(t, valA2, "Kurs: Rp "+kursVal)

	subIDRFormula, err := f.GetCellFormula("Proforma Invoice", "M11")
	require.NoError(t, err)
	assert.Equal(t, "ROUND(M8*$G$11,0)", subIDRFormula)

	vatIDRFormula, err := f.GetCellFormula("Proforma Invoice", "J12")
	require.NoError(t, err)
	assert.Equal(t, "CEILING(J11*0.011,1)", vatIDRFormula)

	totIDRFormula, err := f.GetCellFormula("Proforma Invoice", "M13")
	require.NoError(t, err)
	assert.Equal(t, "M11+M12", totIDRFormula)

	// Verify CalcCellValue evaluates formulas accurately
	// Row 7: Vaulting=100, Handling Collect=150, Handling Delivery=150, Freight=850 -> Total=1250
	calcRowTot, err := f.CalcCellValue("Proforma Invoice", "M7")
	require.NoError(t, err)
	assert.Equal(t, "1,250.00", calcRowTot)

	calcSubIDR, err := f.CalcCellValue("Proforma Invoice", "M11")
	require.NoError(t, err)
	assert.NotEmpty(t, calcSubIDR)
	assert.NotEqual(t, "-", calcSubIDR)

	calcVatIDR, err := f.CalcCellValue("Proforma Invoice", "J12")
	require.NoError(t, err)
	assert.NotEmpty(t, calcVatIDR)
	assert.NotEqual(t, "-", calcVatIDR)

	calcTotIDR, err := f.CalcCellValue("Proforma Invoice", "M13")
	require.NoError(t, err)
	assert.NotEmpty(t, calcTotIDR)
	assert.NotEqual(t, "-", calcTotIDR)
}

func TestProformaService_VirtualGroupingAndSorting(t *testing.T) {
	dbInstance := setupTestDB(t)

	// 1. Create Client with InstCombine = split_flat
	sf := models.InstCombineSplitFlat
	client := models.Client{
		Nama:      "PT Consolidated Mining Ltd",
		Kurs:      models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross, InstCombine: &sf}},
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
		Commodity:      models.StringArray{"Gold"},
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
	dateJune4 := time.Date(2026, 6, 4, 0, 0, 0, 0, time.UTC)
	dateJune5 := time.Date(2026, 6, 5, 0, 0, 0, 0, time.UTC)

	// Act 1: June 2, grouped
	act1 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "INST-002",
		Category:      "Gold",
		FromLocation:  "Benete",
		ToLocation:    "Jakarta",
		FromAddress:   "Warehouse A, Sumbawa",
		ToAddress:     "Vault 1, Jakarta",
		Shipment:      "Domestic",
		StartDate:     &dateJune2,
		DueDate:       &dateJune3,
		WeightNetto:   580.0,
		WeightGross:   600.0,
		ValueUSD:      50000000.0,
	}

	// Act 2: June 2, grouped (same client, dates, from-to location)
	act2 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "INST-001",
		Category:      "Gold",
		FromLocation:  "Benete",
		ToLocation:    "Jakarta",
		FromAddress:   "Warehouse A, Sumbawa",
		ToAddress:     "Vault 1, Jakarta",
		Shipment:      "Domestic",
		StartDate:     &dateJune2,
		DueDate:       &dateJune3,
		WeightNetto:   680.0,
		WeightGross:   700.0,
		ValueUSD:      70000000.0,
	}

	// Act 3: June 1, earlier date to verify StartDate sorting
	act3 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "INST-000",
		Category:      "Gold",
		FromLocation:  "Benete",
		ToLocation:    "Jakarta",
		FromAddress:   "Warehouse A, Sumbawa",
		ToAddress:     "Vault 1, Jakarta",
		Shipment:      "Domestic",
		StartDate:     &dateJune1,
		DueDate:       &dateJune2,
		WeightNetto:   390.0,
		WeightGross:   400.0,
		ValueUSD:      30000000.0,
	}

	// Act 4: June 4, different date range -> should NOT be grouped!
	act4 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "INST-003",
		Category:      "Gold",
		FromLocation:  "Benete",
		ToLocation:    "Jakarta",
		Shipment:      "Domestic",
		StartDate:     &dateJune4,
		DueDate:       &dateJune5,
		WeightNetto:   480.0,
		WeightGross:   500.0,
		ValueUSD:      40000000.0,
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
	// Row 3: INST-003 (June 4)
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

	// Row 3: INST-003 (June 4, not grouped, 500kg -> Tier 1: $2,000)
	assert.Equal(t, 2000.0, res.Rows[3].Charges["Base Charge"])
	assert.Equal(t, 5000.0, res.Rows[3].Charges["Airfreight"]) // 500 * 10
	assert.Equal(t, 7000.0, res.Rows[3].Total)

	// Column total for Base Charge = 2000 + 1750 + 1750 + 2000 = 7500
	assert.Equal(t, 7500.0, res.Summary.ColumnTotals["Base Charge"])
}

func TestProformaService_InstCombineBaseAdditional(t *testing.T) {
	dbInstance := setupTestDB(t)
	ctx := context.Background()

	// 1. Client with InstCombine = base_additional
	ba := models.InstCombineBaseAdditional
	client := models.Client{
		Nama:      "PT Tambang Emas Sejahtera",
		Kurs:      models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross, InstCombine: &ba}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// 2. Quotation with Base Charge (per shipment) and Additional per kg
	baseRate := 5000000.0
	minAdditionalTier := 1000.0
	additionalRate := 10000.0
	airfreightRate := 2000.0

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QUO-BA-001",
		ShippingMethod: "Land Express",
		Commodity:      models.StringArray{"General"},
		Status:         "Accepted",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Surabaya",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   &baseRate,
						SortOrder:    1,
					},
					{
						ChargeName:   "Additional per kg",
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerAdditionalKg,
						MinValueTier: &minAdditionalTier,
						RateAmount:   &additionalRate,
						SortOrder:    2,
					},
					{
						ChargeName:   "Airfreight",
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerKg,
						RateAmount:   &airfreightRate,
						SortOrder:    3,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	// 3. Create activities:
	// Group A (2026-08-01): INST-001 (600kg) and INST-002 (700kg). Combined = 1,300kg.
	// Base Tier = 1,000kg.
	// INST-001 (earliest ASC) gets Base Charge = 5,000,000. Absorbs 600kg base quota. Remaining quota = 400kg. Additional kg = 0.
	// INST-002 gets Base Charge = 0. Absorbs 400kg base quota. Excess = 700 - 400 = 300kg -> Additional = 300 * 10,000 = 3,000,000.
	d1 := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC)

	act1 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "INST-002",
		Category:      "General",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &d1,
		DueDate:       &d2,
		WeightGross:   700.0,
		WeightNetto:   680.0,
	}

	act2 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "INST-001",
		Category:      "General",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &d1,
		DueDate:       &d2,
		WeightGross:   600.0,
		WeightNetto:   580.0,
	}

	// Group B (2026-08-05): Standalone instruction INST-003 (1,200kg)
	d3 := time.Date(2026, 8, 5, 0, 0, 0, 0, time.UTC)
	d4 := time.Date(2026, 8, 6, 0, 0, 0, 0, time.UTC)

	act3 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "INST-003",
		Category:      "General",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &d3,
		DueDate:       &d4,
		WeightGross:   1200.0,
		WeightNetto:   1150.0,
	}

	require.NoError(t, dbInstance.DB.Create(&act1).Error)
	require.NoError(t, dbInstance.DB.Create(&act2).Error)
	require.NoError(t, dbInstance.DB.Create(&act3).Error)

	svc := services.NewProformaService(dbInstance)
	res, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-08-01",
		DueDate:   "2026-08-10",
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Rows, 3)

	// Verify order: INST-001 (Aug 1), INST-002 (Aug 1), INST-003 (Aug 5)
	assert.Equal(t, "INST-001", res.Rows[0].InstructionNo)
	assert.Equal(t, "INST-002", res.Rows[1].InstructionNo)
	assert.Equal(t, "INST-003", res.Rows[2].InstructionNo)

	// INST-001:
	// Base Charge: 5,000,000
	// Additional per kg: 0
	// Airfreight: 600 * 2,000 = 1,200,000
	// Total: 6,200,000
	assert.Equal(t, 5000000.0, res.Rows[0].Charges["Base Charge"])
	assert.Equal(t, 0.0, res.Rows[0].Charges["Additional per kg"])
	assert.Equal(t, 1200000.0, res.Rows[0].Charges["Airfreight"])
	assert.Equal(t, 6200000.0, res.Rows[0].Total)

	// INST-002:
	// Base Charge: 0
	// Additional per kg: 300kg * 10,000 = 3,000,000
	// Airfreight: 700 * 2,000 = 1,400,000
	// Total: 4,400,000
	assert.Equal(t, 0.0, res.Rows[1].Charges["Base Charge"])
	assert.Equal(t, 3000000.0, res.Rows[1].Charges["Additional per kg"])
	assert.Equal(t, 1400000.0, res.Rows[1].Charges["Airfreight"])
	assert.Equal(t, 4400000.0, res.Rows[1].Total)

	// INST-003 (standalone):
	// Base Charge: 5,000,000
	// Additional per kg: (1200 - 1000) * 10,000 = 2,000,000
	// Airfreight: 1200 * 2,000 = 2,400,000
	// Total: 9,400,000
	assert.Equal(t, 5000000.0, res.Rows[2].Charges["Base Charge"])
	assert.Equal(t, 2000000.0, res.Rows[2].Charges["Additional per kg"])
	assert.Equal(t, 2400000.0, res.Rows[2].Charges["Airfreight"])
	assert.Equal(t, 9400000.0, res.Rows[2].Total)

	// Column Totals
	assert.Equal(t, 10000000.0, res.Summary.ColumnTotals["Base Charge"])
	assert.Equal(t, 5000000.0, res.Summary.ColumnTotals["Additional per kg"])
	assert.Equal(t, 5000000.0, res.Summary.ColumnTotals["Airfreight"])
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
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client108).Error)

	// 2. Seed Quotation registered under ClientID = 2, but same ClientName = "Bank CIMB Niaga, PT. Tbk"
	var qClientID uint = 2
	quotation := models.Quotation{
		ClientID:       &qClientID,
		ClientName:     "Bank CIMB Niaga, PT. Tbk",
		QuotationNo:    "Q-CIMB-TEST-001",
		ShippingMethod: "Cargo Valas",
		Commodity:      models.StringArray{"Valas"},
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
		Category:      "Bank Notes",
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
		Category:      "Bank Notes",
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
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// Quotation where Base Charge has null tier (not tiering) and Additional per kg has threshold 15 kg
	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-CIMB-TIERLESS",
		ShippingMethod: "Udara",
		Commodity:      models.StringArray{"Valas"},
		Status:         models.QuotationStatusAccepted,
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
		Category:      "Bank Notes",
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
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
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
		Commodity:      models.StringArray{"Valas"},
		Status:         models.QuotationStatusAccepted,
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
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-VISE-001",
		Status:         models.QuotationStatusAccepted,
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Silver"},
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
		Category:      "Silver",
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
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-SHIP-001",
		Status:         models.QuotationStatusAccepted,
		ShippingMethod: "Air International",
		Commodity:      models.StringArray{"Gold"},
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
		Category:      "Gold",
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
		Category:      "Gold",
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

// testPredefinedRegionCities defines regional aliases solely for testing the matching algorithm in isolation.
var testPredefinedRegionCities = map[string]map[string]struct{}{
	"jabodetabek": {
		"jakarta": {}, "dki jakarta": {}, "bogor": {}, "depok": {}, "tangerang": {},
		"tangerang selatan": {}, "tangsel": {}, "bekasi": {}, "jabodetabek": {},
	},
	"jadetabek": {
		"jakarta": {}, "dki jakarta": {}, "depok": {}, "tangerang": {},
		"tangerang selatan": {}, "tangsel": {}, "bekasi": {}, "jadetabek": {},
	},
	"jabotabek": {
		"jakarta": {}, "dki jakarta": {}, "bogor": {}, "tangerang": {},
		"tangerang selatan": {}, "tangsel": {}, "bekasi": {}, "jabotabek": {},
	},
	"bandung raya": {
		"bandung": {}, "kota bandung": {}, "kabupaten bandung": {}, "bandung barat": {},
		"cimahi": {}, "bandung raya": {},
	},
	"surabaya raya": {
		"surabaya": {}, "sidoarjo": {}, "gresik": {}, "surabaya raya": {},
	},
	"solo raya": {
		"solo": {}, "surakarta": {}, "sukoharjo": {}, "karanganyar": {}, "klaten": {},
		"boyolali": {}, "sragen": {}, "solo raya": {},
	},
}

func testIsCityMatch(city1, city2 string) bool {
	c1 := strings.ToLower(strings.TrimSpace(city1))
	c2 := strings.ToLower(strings.TrimSpace(city2))
	if c1 == "" || c2 == "" {
		return false
	}
	if c1 == c2 {
		return true
	}
	if members, ok := testPredefinedRegionCities[c1]; ok {
		if _, found := members[c2]; found {
			return true
		}
	}
	if members, ok := testPredefinedRegionCities[c2]; ok {
		if _, found := members[c1]; found {
			return true
		}
	}
	return false
}

func testMatchRoute(routes []models.QuotationRoute, rType models.RouteType, from, to string, fromPostCode, toPostCode *string, client *models.Client) *models.QuotationRoute {
	trimmedFrom := strings.TrimSpace(from)
	trimmedTo := strings.TrimSpace(to)
	var trimmedFromPost string
	if fromPostCode != nil {
		trimmedFromPost = strings.TrimSpace(*fromPostCode)
	}
	var trimmedToPost string
	if toPostCode != nil {
		trimmedToPost = strings.TrimSpace(*toPostCode)
	}

	isEligible := func(r *models.QuotationRoute) bool {
		if r.RouteType != rType {
			return false
		}
		if rType == models.RouteExport && client != nil && client.CarrierCode != nil && *client.CarrierCode != "" {
			if !strings.EqualFold(strings.TrimSpace(r.CarrierCode), strings.TrimSpace(*client.CarrierCode)) {
				return false
			}
		}
		return true
	}

	type matchComboChecker func(r *models.QuotationRoute, reverse bool) bool

	combos := []matchComboChecker{
		// 1. OriginPostCode - DestPostCode
		func(r *models.QuotationRoute, reverse bool) bool {
			rOrigPost := strings.TrimSpace(r.OriginPostCode)
			rDestPost := strings.TrimSpace(r.DestPostCode)
			if rOrigPost == "" || rDestPost == "" {
				return false
			}
			if !reverse {
				return trimmedFromPost != "" && trimmedToPost != "" &&
					strings.EqualFold(rOrigPost, trimmedFromPost) && strings.EqualFold(rDestPost, trimmedToPost)
			}
			return trimmedToPost != "" && trimmedFromPost != "" &&
				strings.EqualFold(rOrigPost, trimmedToPost) && strings.EqualFold(rDestPost, trimmedFromPost)
		},
		// 2. OriginPostCode - DestinationName
		func(r *models.QuotationRoute, reverse bool) bool {
			rOrigPost := strings.TrimSpace(r.OriginPostCode)
			rDest := strings.TrimSpace(r.DestinationName)
			if rOrigPost == "" || rDest == "" {
				return false
			}
			if !reverse {
				return trimmedFromPost != "" && trimmedTo != "" &&
					strings.EqualFold(rOrigPost, trimmedFromPost) && testIsCityMatch(rDest, trimmedTo)
			}
			return trimmedToPost != "" && trimmedFrom != "" &&
				strings.EqualFold(rOrigPost, trimmedToPost) && testIsCityMatch(rDest, trimmedFrom)
		},
		// 3. OriginName - DestPostCode
		func(r *models.QuotationRoute, reverse bool) bool {
			rOrig := strings.TrimSpace(r.OriginName)
			rDestPost := strings.TrimSpace(r.DestPostCode)
			if rOrig == "" || rDestPost == "" {
				return false
			}
			if !reverse {
				return trimmedFrom != "" && trimmedToPost != "" &&
					testIsCityMatch(rOrig, trimmedFrom) && strings.EqualFold(rDestPost, trimmedToPost)
			}
			return trimmedTo != "" && trimmedFromPost != "" &&
				testIsCityMatch(rOrig, trimmedTo) && strings.EqualFold(rDestPost, trimmedFromPost)
		},
		// 4. OriginName - DestinationName
		func(r *models.QuotationRoute, reverse bool) bool {
			rOrig := strings.TrimSpace(r.OriginName)
			rDest := strings.TrimSpace(r.DestinationName)
			if rOrig == "" || rDest == "" {
				return false
			}
			if !reverse {
				return trimmedFrom != "" && trimmedTo != "" &&
					testIsCityMatch(rOrig, trimmedFrom) && testIsCityMatch(rDest, trimmedTo)
			}
			return trimmedTo != "" && trimmedFrom != "" &&
				testIsCityMatch(rOrig, trimmedTo) && testIsCityMatch(rDest, trimmedFrom)
		},
	}

	for _, check := range combos {
		for i := range routes {
			r := &routes[i]
			if isEligible(r) && check(r, false) {
				return r
			}
		}
		for i := range routes {
			r := &routes[i]
			if isEligible(r) && r.Viseverse && check(r, true) {
				return r
			}
		}
	}

	if rType == models.RouteDomestic {
		for i := range routes {
			r := &routes[i]
			if r.RouteType == models.RouteDomestic {
				if strings.TrimSpace(r.OriginName) == "" && strings.TrimSpace(r.DestinationName) == "" &&
					strings.TrimSpace(r.OriginPostCode) == "" && strings.TrimSpace(r.DestPostCode) == "" {
					return r
				}
			}
		}
	}

	return nil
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
		RouteID:        2,
		RouteName:      "Route 2: PostCodes (10110 - 60111)",
		RouteType:      models.RouteDomestic,
		OriginPostCode: "10110",
		DestPostCode:   "60111",
	}
	route3OrigPostDestName := models.QuotationRoute{
		RouteID:         3,
		RouteName:       "Route 3: OriginPostCode - DestName (10110 - Surabaya)",
		RouteType:       models.RouteDomestic,
		OriginPostCode:  "10110",
		DestinationName: "Surabaya",
	}
	route4OrigNameDestPost := models.QuotationRoute{
		RouteID:      4,
		RouteName:    "Route 4: OriginName - DestPostCode (Jakarta - 60111)",
		RouteType:    models.RouteDomestic,
		OriginName:   "Jakarta",
		DestPostCode: "60111",
	}

	fromPost := "10110"
	toPost := "60111"

	// Precedence 1: When all 4 match, Combo 1 (OriginPostCode - DestPostCode) wins
	allRoutes := []models.QuotationRoute{route1Names, route4OrigNameDestPost, route3OrigPostDestName, route2PostCodes}
	matched := testMatchRoute(allRoutes, models.RouteDomestic, "Jakarta", "Surabaya", &fromPost, &toPost, nil)
	require.NotNil(t, matched)
	assert.Equal(t, uint(2), matched.RouteID)

	// Precedence 2: When Combo 1 does not match, Combo 2 (OriginPostCode - DestinationName) wins
	routesWithout1 := []models.QuotationRoute{route1Names, route4OrigNameDestPost, route3OrigPostDestName}
	matched = testMatchRoute(routesWithout1, models.RouteDomestic, "Jakarta", "Surabaya", &fromPost, &toPost, nil)
	require.NotNil(t, matched)
	assert.Equal(t, uint(3), matched.RouteID)

	// Precedence 3: When Combos 1 & 2 do not match, Combo 3 (OriginName - DestPostCode) wins
	routesWithout1And2 := []models.QuotationRoute{route1Names, route4OrigNameDestPost}
	matched = testMatchRoute(routesWithout1And2, models.RouteDomestic, "Jakarta", "Surabaya", &fromPost, &toPost, nil)
	require.NotNil(t, matched)
	assert.Equal(t, uint(4), matched.RouteID)

	// Precedence 4: When Combos 1, 2, and 3 do not match, Combo 4 (OriginName - DestinationName) wins
	routes4Only := []models.QuotationRoute{route1Names}
	matched = testMatchRoute(routes4Only, models.RouteDomestic, "Jakarta", "Surabaya", nil, nil, nil)
	require.NotNil(t, matched)
	assert.Equal(t, uint(1), matched.RouteID)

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
	matchedRev := testMatchRoute([]models.QuotationRoute{routeViseverse}, models.RouteDomestic, "Surabaya", "Jakarta", &revFromPost, &revToPost, nil)
	require.NotNil(t, matchedRev)
	assert.Equal(t, uint(5), matchedRev.RouteID)

	// Regional Aliases: Route with OriginName='Jabodetabek' matches Activity with From='Bogor' or 'Bekasi'
	routeJabodetabek := models.QuotationRoute{
		RouteID:         6,
		RouteName:       "Route 6: Jabodetabek - Surabaya",
		RouteType:       models.RouteDomestic,
		OriginName:      "Jabodetabek",
		DestinationName: "Surabaya",
	}
	matchedJabo := testMatchRoute([]models.QuotationRoute{routeJabodetabek}, models.RouteDomestic, "Bogor", "Surabaya", nil, nil, nil)
	require.NotNil(t, matchedJabo)
	assert.Equal(t, uint(6), matchedJabo.RouteID)

	matchedJabo2 := testMatchRoute([]models.QuotationRoute{routeJabodetabek}, models.RouteDomestic, "Bekasi", "Surabaya", nil, nil, nil)
	require.NotNil(t, matchedJabo2)
	assert.Equal(t, uint(6), matchedJabo2.RouteID)

	// Regional Aliases: Route with DestinationName='Jabotabek' matches 'Tangerang', but does NOT match 'Depok'
	routeJabotabek := models.QuotationRoute{
		RouteID:         7,
		RouteName:       "Route 7: Surabaya - Jabotabek",
		RouteType:       models.RouteDomestic,
		OriginName:      "Surabaya",
		DestinationName: "Jabotabek",
	}
	matchedTang := testMatchRoute([]models.QuotationRoute{routeJabotabek}, models.RouteDomestic, "Surabaya", "Tangerang", nil, nil, nil)
	require.NotNil(t, matchedTang)
	assert.Equal(t, uint(7), matchedTang.RouteID)

	matchedDepok := testMatchRoute([]models.QuotationRoute{routeJabotabek}, models.RouteDomestic, "Surabaya", "Depok", nil, nil, nil)
	assert.Nil(t, matchedDepok, "Jabotabek must not match Depok")
}

func TestIsCityMatch_RegionalAliases(t *testing.T) {
	// Exact matches
	assert.True(t, testIsCityMatch("Jakarta", "Jakarta"))
	assert.True(t, testIsCityMatch("surabaya", "SURABAYA"))
	assert.False(t, testIsCityMatch("Jakarta", "Surabaya"))

	// Jabodetabek matches (bi-directional)
	assert.True(t, testIsCityMatch("Jabodetabek", "Jakarta"))
	assert.True(t, testIsCityMatch("Bogor", "Jabodetabek"))
	assert.True(t, testIsCityMatch("Depok", "jabodetabek"))
	assert.True(t, testIsCityMatch("tangerang", "Jabodetabek"))
	assert.True(t, testIsCityMatch("tangerang selatan", "Jabodetabek"))
	assert.True(t, testIsCityMatch("tangsel", "Jabodetabek"))
	assert.True(t, testIsCityMatch("bekasi", "Jabodetabek"))
	assert.False(t, testIsCityMatch("Jabodetabek", "Bandung"))

	// Jabotabek matches (excludes Depok)
	assert.True(t, testIsCityMatch("Jabotabek", "Jakarta"))
	assert.True(t, testIsCityMatch("Bogor", "Jabotabek"))
	assert.True(t, testIsCityMatch("Tangerang", "Jabotabek"))
	assert.True(t, testIsCityMatch("Bekasi", "Jabotabek"))
	assert.False(t, testIsCityMatch("Jabotabek", "Depok"))

	// Bandung Raya matches
	assert.True(t, testIsCityMatch("Bandung Raya", "Cimahi"))
	assert.True(t, testIsCityMatch("Bandung Barat", "Bandung Raya"))
	assert.False(t, testIsCityMatch("Bandung Raya", "Jakarta"))

	// Empty strings
	assert.False(t, testIsCityMatch("", "Jakarta"))
	assert.False(t, testIsCityMatch("Jakarta", ""))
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

func TestCalculateProgressiveValTiers(t *testing.T) {
	testCases := []struct {
		name     string
		valueUSD float64
		limit    float64
		expQ     int
		expS     int
	}{
		{"Below limit", 24055.25, 500000.0, 0, 0},
		{"Exactly at limit", 500000.0, 500000.0, 0, 0},
		{"Excess < 50% (Row 62: Cat 3)", 349376.93, 250000.0, 0, 1},
		{"Excess exactly 50%", 375000.0, 250000.0, 0, 1},
		{"Excess 78% (50%-100% tier)", 890031.26, 500000.0, 1, 0},
		{"Excess 100% (Row 5: Cat 3)", 500000.0, 250000.0, 1, 0},
		{"Excess 100.7% (Row 8: Cat 2, gives 1x 50% and 1x 10%)", 1003493.06, 500000.0, 1, 1},
		{"Excess 154.9% (Row 8 Semarang: 2x 50%)", 1274712.29, 500000.0, 2, 0},
		{"Excess 164.2% (Row 6 Malang: 2x 50%)", 1321122.02, 500000.0, 2, 0},
		{"Excess 199.5% (Row 10 Medan: 2x 50%)", 1497259.12, 500000.0, 2, 0},
		{"Large excess Cat 1 (Row 3 Kuta)", 16654946.49, 1000000.0, 16, 0},
		{"Large excess Cat 2 (Row 12 Nunukan)", 11856215.34, 500000.0, 23, 0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			q, s := services.CalculateProgressiveValTiers(tc.valueUSD, tc.limit)
			assert.Equal(t, tc.expQ, q, "Q mismatch for %s", tc.name)
			assert.Equal(t, tc.expS, s, "S mismatch for %s", tc.name)
		})
	}
}

func TestCalculateProgressiveItemMultiplier(t *testing.T) {
	limit500 := 500000.0
	interval500 := 500000.0
	interval250 := 250000.0
	rate50 := 50.0
	rate10 := 10.0

	item50 := &models.QuotationPricingItem{
		ChargeName:   "Additional Charge 50%",
		ChargeMatrix: models.ChargeMatrixProgressiveValPerBase,
		MinValueTier: &limit500,
		MaxValueTier: &interval500,
		RateAmount:   &rate50,
	}
	item10 := &models.QuotationPricingItem{
		ChargeName:   "Additional Charge 10%",
		ChargeMatrix: models.ChargeMatrixProgressiveValPerBase,
		MinValueTier: &limit500,
		MaxValueTier: &interval250,
		RateAmount:   &rate10,
	}

	pairGroup := []*models.QuotationPricingItem{item50, item10}

	t.Run("Multi-tier (BRI pairs 50% & 10%)", func(t *testing.T) {
		// Value USD 750k (excess 250k = 50% limit) -> 50% gets 0, 10% gets 1
		assert.Equal(t, 0.0, services.CalculateProgressiveItemMultiplier(750000, limit500, item50, pairGroup))
		assert.Equal(t, 1.0, services.CalculateProgressiveItemMultiplier(750000, limit500, item10, pairGroup))

		// Value USD 1.5M (excess 1.0M = 2x limit) -> 50% gets 2, 10% gets 0
		assert.Equal(t, 2.0, services.CalculateProgressiveItemMultiplier(1500000, limit500, item50, pairGroup))
		assert.Equal(t, 0.0, services.CalculateProgressiveItemMultiplier(1500000, limit500, item10, pairGroup))

		// Value USD 1.2M (excess 700k = 1x limit + 200k remainder <= 250k) -> 50% gets 1, 10% gets 1
		assert.Equal(t, 1.0, services.CalculateProgressiveItemMultiplier(1200000, limit500, item50, pairGroup))
		assert.Equal(t, 1.0, services.CalculateProgressiveItemMultiplier(1200000, limit500, item10, pairGroup))
	})

	t.Run("Single-tier only (Only 50% defined)", func(t *testing.T) {
		singleGroup := []*models.QuotationPricingItem{item50}

		// Value USD 750k -> excess 250k, interval 500k -> ceil(250k/500k) = 1 block
		assert.Equal(t, 1.0, services.CalculateProgressiveItemMultiplier(750000, limit500, item50, singleGroup))

		// Value USD 1.5M -> excess 1.0M, interval 500k -> 2 blocks
		assert.Equal(t, 2.0, services.CalculateProgressiveItemMultiplier(1500000, limit500, item50, singleGroup))

		// Value USD 500k -> excess 0 -> 0 blocks
		assert.Equal(t, 0.0, services.CalculateProgressiveItemMultiplier(500000, limit500, item50, singleGroup))
	})
}

func TestProformaService_ProgressiveValPerBase(t *testing.T) {
	dbInstance := setupTestDB(t)

	svc := services.NewProformaService(dbInstance)

	client := models.Client{
		Nama:       "PT Bank Rakyat Indonesia (Persero) Tbk",
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	baseRateSemarang := 3306678.0
	limitCat2 := 500000.0
	intervalCat2_50 := 500000.0
	intervalCat2_10 := 250000.0

	baseRateJogja := 2227400.0
	limitCat3 := 250000.0
	intervalCat3_50 := 250000.0
	intervalCat3_10 := 125000.0

	rate50 := 50.0
	rate10 := 10.0
	zeroEscort := 0.0
	insRate := 0.0115

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QUO-BRI-VALAS-2026",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Bank Notes"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Semarang Pandanaran",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Semarang Pandanaran",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   &baseRateSemarang,
						SortOrder:    0,
					},
					{
						ChargeName:   "Additional Charge 50%",
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixProgressiveValPerBase,
						MinValueTier: &limitCat2,
						MaxValueTier: &intervalCat2_50,
						RateAmount:   &rate50,
						SortOrder:    1,
					},
					{
						ChargeName:   "Additional Charge 10%",
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixProgressiveValPerBase,
						MinValueTier: &limitCat2,
						MaxValueTier: &intervalCat2_10,
						RateAmount:   &rate10,
						SortOrder:    2,
					},
					{
						ChargeName:   "Additional Police Escort",
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   &zeroEscort,
						SortOrder:    3,
					},
					{
						ChargeName:   "Insurance 0.0115%",
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerValue,
						RateAmount:   &insRate,
						SortOrder:    4,
					},
				},
			},
			{
				RouteName:       "Jakarta - Yogyakarta Katamso",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Yogyakarta Katamso",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   &baseRateJogja,
						SortOrder:    0,
					},
					{
						ChargeName:   "Additional Charge 50%",
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixProgressiveValPerBase,
						MinValueTier: &limitCat3,
						MaxValueTier: &intervalCat3_50,
						RateAmount:   &rate50,
						SortOrder:    1,
					},
					{
						ChargeName:   "Additional Charge 10%",
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixProgressiveValPerBase,
						MinValueTier: &limitCat3,
						MaxValueTier: &intervalCat3_10,
						RateAmount:   &rate10,
						SortOrder:    2,
					},
					{
						ChargeName:   "Additional Police Escort",
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   &zeroEscort,
						SortOrder:    3,
					},
					{
						ChargeName:   "Insurance 0.0115%",
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerValue,
						RateAmount:   &insRate,
						SortOrder:    4,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	d8 := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)
	// Row 8: ValueUSD = 1,003,493.06 (Cat 2, Limit 500k)
	// Excess = 503,493.06 -> Q = 1 (50%), S = 1 (10%)
	act8 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO01260602052",
		Category:      "Bank Notes",
		FromLocation:  "Jakarta",
		ToLocation:    "Semarang Pandanaran",
		WeightGross:   47.0,
		ValueUSD:      1003493.06,
		StartDate:     &d8,
		DueDate:       &d8,
	}
	require.NoError(t, dbInstance.DB.Create(&act8).Error)

	d62 := time.Date(2026, 6, 18, 0, 0, 0, 0, time.UTC)
	// Row 62: ValueUSD = 349,376.93 (Cat 3, Limit 250k)
	// Excess = 99,376.93 (39.75% of limit < 50%) -> Q = 0 (50%), S = 1 (10%)
	act62 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO01260618009",
		Category:      "Bank Notes",
		FromLocation:  "Jakarta",
		ToLocation:    "Yogyakarta Katamso",
		WeightGross:   30.0,
		ValueUSD:      349376.93,
		StartDate:     &d62,
		DueDate:       &d62,
	}
	require.NoError(t, dbInstance.DB.Create(&act62).Error)

	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-06-01",
		DueDate:      "2026-06-30",
		ExchangeRate: 17883.0,
	}

	res, err := svc.Generate(context.Background(), filter)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Rows, 2)

	// Check Row 8 (Semarang)
	rowSemarang := res.Rows[0]
	if rowSemarang.InstructionNo != "CGO01260602052" {
		rowSemarang = res.Rows[1]
	}
	assert.Equal(t, 3306678.0, rowSemarang.Charges["Base Charge"])
	assert.Equal(t, 1653339.0, rowSemarang.Charges["Additional Charge 50%"])
	assert.Equal(t, 330668.0, rowSemarang.Charges["Additional Charge 10%"])
	assert.Equal(t, 0.0, rowSemarang.Charges["Additional Police Escort"])

	// Check Row 62 (Yogyakarta Katamso)
	rowJogja := res.Rows[1]
	if rowJogja.InstructionNo != "CGO01260618009" {
		rowJogja = res.Rows[0]
	}
	assert.Equal(t, 2227400.0, rowJogja.Charges["Base Charge"])
	assert.Equal(t, 0.0, rowJogja.Charges["Additional Charge 50%"], "R62 must be 0 because excess < 50%")
	assert.Equal(t, 222740.0, rowJogja.Charges["Additional Charge 10%"], "T62 must be 1x 10% of base charge")
	assert.Equal(t, 0.0, rowJogja.Charges["Additional Police Escort"])
}

func TestProformaService_Generate_TroyounceConversion(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	actDate := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)
	exRate := models.ExchangeRate{
		KursType:     models.KursKMK,
		DateValidity: actDate,
		Rate:         16000.0,
		CurrencyCode: "USD",
	}
	require.NoError(t, dbInstance.DB.Create(&exRate).Error)

	// 1. Client with WeightTroyounce and default rate 32.151
	rate32_151 := 32.151
	client := models.Client{
		Nama:          "PT Troy Ounce Client",
		Kurs:          models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightTroyounce, TroyounceRate: &rate32_151}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	ratePerKg := 2.0
	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QUO-TROY-001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Surabaya",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Handling Per Troy Ounce",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						RateAmount:   &ratePerKg,
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	act := models.Activity{
		InstructionNo: "CGO-TROY-01",
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		StartDate:     &actDate,
		DueDate:       &actDate,
		Category:      "Gold",
		Shipment:      "Domestic",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		WeightNetto:   10.0, // 10 kg -> 321.51 troy ounces
		WeightGross:   12.0,
		ValueUSD:      1000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act).Error)

	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-06-01",
		DueDate:      "2026-06-30",
		ExchangeRate: 16000.0,
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Rows, 1)

	row := res.Rows[0]
	// Chargeable weight must be converted from weightNet using TroyounceRate (10.0 * 32.151 = 321.51)
	assert.InDelta(t, 321.51, row.ChargeableWeight, 0.001)
	// Charge amount = 321.51 * 2.0 = 643.02 USD
	assert.InDelta(t, 643.02, row.Charges["Handling Per Troy Ounce"], 0.01)

	// Verify Excel generation sets header to "Weight (Tr.Oz)" for Troy Ounce client
	excelBytes, _, err := svc.GenerateExcel(ctx, filter)
	require.NoError(t, err)
	f, err := excelize.OpenReader(bytes.NewReader(excelBytes))
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	// For single header or activity header row, check column 7
	valG4, _ := f.GetCellValue("Proforma Invoice", "G4")
	valG5, _ := f.GetCellValue("Proforma Invoice", "G5")
	assert.True(t, valG4 == "Weight (Tr.Oz)" || valG5 == "Weight (Tr.Oz)", "Expected Weight (Tr.Oz) in header")

	// 2. Client with WeightTroyounce and custom rate (e.g. 32.0)
	rate32_0 := 32.0
	clientLegacy := models.Client{
		Nama:          "PT Custom Troyounce Client",
		Kurs:          models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightTroyounce, TroyounceRate: &rate32_0}},
	}
	require.NoError(t, dbInstance.DB.Create(&clientLegacy).Error)

	quotationLegacy := models.Quotation{
		ClientID:       &clientLegacy.ClientID,
		ClientName:     clientLegacy.Nama,
		QuotationNo:    "QUO-TROY-002",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Surabaya",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Handling Per Troy Ounce",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						RateAmount:   &ratePerKg,
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotationLegacy).Error)

	actLegacy := models.Activity{
		InstructionNo: "CGO-TROY-02",
		ClientID:      &clientLegacy.ClientID,
		Client:        clientLegacy.Nama,
		StartDate:     &actDate,
		DueDate:       &actDate,
		Category:      "Gold",
		Shipment:      "Domestic",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		WeightNetto:   5.0, // 5 kg * 32.0 = 160.0 troy ounces
		WeightGross:   8.0,
		ValueUSD:      500.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actLegacy).Error)

	filterLegacy := models.ProformaFilter{
		ClientID:     &clientLegacy.ClientID,
		StartDate:    "2026-06-01",
		DueDate:      "2026-06-30",
		ExchangeRate: 16000.0,
	}

	resLegacy, err := svc.Generate(ctx, filterLegacy)
	require.NoError(t, err)
	require.NotNil(t, resLegacy)
	require.Len(t, resLegacy.Rows, 1)

	rowLegacy := resLegacy.Rows[0]
	assert.InDelta(t, 160.0, rowLegacy.ChargeableWeight, 0.001)
	assert.InDelta(t, 320.0, rowLegacy.Charges["Handling Per Troy Ounce"], 0.01)
}

func TestProformaService_WeightCeilDecimals_TroyounceAndKg(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	actDate := time.Date(2026, 6, 5, 0, 0, 0, 0, time.UTC)
	exRate := models.ExchangeRate{
		KursType:     models.KursKMK,
		DateValidity: actDate,
		Rate:         16000.0,
		CurrencyCode: "USD",
	}
	require.NoError(t, dbInstance.DB.Create(&exRate).Error)

	rateRate := 10.0

	// 1. Client TroyOunce: should round up to 2 decimals behind comma
	rate32_151 := 32.151
	clientTroy := models.Client{
		Nama:          "PT Troy Ounce Precision",
		Kurs:          models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightTroyounce, TroyounceRate: &rate32_151}},
	}
	require.NoError(t, dbInstance.DB.Create(&clientTroy).Error)

	quoTroy := models.Quotation{
		ClientID:       &clientTroy.ClientID,
		ClientName:     clientTroy.Nama,
		QuotationNo:    "QUO-TROY-PRECISION",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Bali",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Bali",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Handling",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						RateAmount:   &rateRate,
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quoTroy).Error)

	// 10.0001 kg * 32.151 = 321.5132151 -> Ceil to 2 decimals = 321.52 Troy Ounce
	actTroy := models.Activity{
		InstructionNo: "CGO-TROY-CEIL-01",
		ClientID:      &clientTroy.ClientID,
		StartDate:     &actDate,
		DueDate:       &actDate,
		Category:      "Gold",
		Shipment:      "Domestic",
		FromLocation:  "Jakarta",
		ToLocation:    "Bali",
		WeightNetto:   10.0001,
		WeightGross:   12.0,
		ValueUSD:      100.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actTroy).Error)

	resTroy, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:     &clientTroy.ClientID,
		StartDate:    "2026-06-01",
		DueDate:      "2026-06-30",
		ExchangeRate: 16000.0,
	})
	require.NoError(t, err)
	require.Len(t, resTroy.Rows, 1)
	assert.Equal(t, 321.52, resTroy.Rows[0].ChargeableWeight)
	// Price = 321.52 * $10.0 = $3215.20 (no lingering decimals from 321.5132151 * 10 = 3215.132...)
	assert.Equal(t, 3215.2, resTroy.Rows[0].Charges["Handling"])

	// 2. Client Kg (Net): should round up to 3 decimals behind comma
	clientKg := models.Client{
		Nama:       "PT Kg Precision",
		Kurs:       models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet}},
	}
	require.NoError(t, dbInstance.DB.Create(&clientKg).Error)

	quoKg := models.Quotation{
		ClientID:       &clientKg.ClientID,
		ClientName:     clientKg.Nama,
		QuotationNo:    "QUO-KG-PRECISION",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Bali",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Bali",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Handling",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						RateAmount:   &rateRate,
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quoKg).Error)

	// 10.0001 kg -> Ceil to 3 decimals = 10.001 kg
	actKg := models.Activity{
		InstructionNo: "CGO-KG-CEIL-01",
		ClientID:      &clientKg.ClientID,
		StartDate:     &actDate,
		DueDate:       &actDate,
		Category:      "Gold",
		Shipment:      "Domestic",
		FromLocation:  "Jakarta",
		ToLocation:    "Bali",
		WeightNetto:   10.0001,
		WeightGross:   12.0,
		ValueUSD:      100.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actKg).Error)

	resKg, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:     &clientKg.ClientID,
		StartDate:    "2026-06-01",
		DueDate:      "2026-06-30",
		ExchangeRate: 16000.0,
	})
	require.NoError(t, err)
	require.Len(t, resKg.Rows, 1)
	assert.Equal(t, 10.001, resKg.Rows[0].ChargeableWeight)
	// Price = 10.001 * $10.0 = $100.01 (no lingering decimals from 10.0001 * 10 = 100.001)
	assert.Equal(t, 100.01, resKg.Rows[0].Charges["Handling"])
}

func TestProformaService_PerKg_WeightTiersAndMinimum(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama:       "PT Antam Logistik",
		Kurs:       models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	min25 := 25.0
	max50 := 50.0
	min50 := 50.0
	max75 := 75.0
	rate500k := 500000.0
	rate475k := 475000.0

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QUO-PERKG-001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Surabaya",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base price",
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerKg,
						MinValueTier: &min25,
						MaxValueTier: &max50,
						RateAmount:   &rate500k,
						SortOrder:    1,
					},
					{
						ChargeName:   "Base price",
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerKg,
						MinValueTier: &min50,
						MaxValueTier: &max75,
						RateAmount:   &rate475k,
						SortOrder:    2,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	actDate := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)

	// Act 1: 10 kg -> Minimum 25 kg applies, matches 25-50 tier @ 500k -> 25 * 500k = 12,500,000
	act1 := models.Activity{
		InstructionNo: "CGO-TIER-01",
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		StartDate:     &actDate,
		DueDate:       &actDate,
		Category:      "Gold",
		Shipment:      "Domestic",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		WeightNetto:   10.0,
		WeightGross:   12.0,
		ValueUSD:      1000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act1).Error)

	// Act 2: 25 kg -> Exactly at minimum boundary, matches 25-50 tier @ 500k -> 25 * 500k = 12,500,000
	act2 := models.Activity{
		InstructionNo: "CGO-TIER-02",
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		StartDate:     &actDate,
		DueDate:       &actDate,
		Category:      "Gold",
		Shipment:      "Domestic",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		WeightNetto:   25.0,
		WeightGross:   27.0,
		ValueUSD:      2000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act2).Error)

	// Act 3: 40 kg -> Within 25-50 tier @ 500k -> 40 * 500k = 20,000,000
	act3 := models.Activity{
		InstructionNo: "CGO-TIER-03",
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		StartDate:     &actDate,
		DueDate:       &actDate,
		Category:      "Gold",
		Shipment:      "Domestic",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		WeightNetto:   40.0,
		WeightGross:   42.0,
		ValueUSD:      3000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act3).Error)

	// Act 4: 50 kg -> At tier boundary: 25-50 is "sebelum 50", so 50 falls into 50-75 tier @ 475k -> 50 * 475k = 23,750,000
	act4 := models.Activity{
		InstructionNo: "CGO-TIER-04",
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		StartDate:     &actDate,
		DueDate:       &actDate,
		Category:      "Gold",
		Shipment:      "Domestic",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		WeightNetto:   50.0,
		WeightGross:   52.0,
		ValueUSD:      4000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act4).Error)

	// Act 5: 60 kg -> Within 50-75 tier @ 475k -> 60 * 475k = 28,500,000
	act5 := models.Activity{
		InstructionNo: "CGO-TIER-05",
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		StartDate:     &actDate,
		DueDate:       &actDate,
		Category:      "Gold",
		Shipment:      "Domestic",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		WeightNetto:   60.0,
		WeightGross:   62.0,
		ValueUSD:      5000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act5).Error)

	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-06-01",
		DueDate:      "2026-06-30",
		ExchangeRate: 16000.0,
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Rows, 5)

	rowMap := make(map[string]models.ProformaActivityRow)
	for _, r := range res.Rows {
		rowMap[r.InstructionNo] = r
	}

	require.NotNil(t, rowMap["CGO-TIER-01"].QuotationID)
	assert.Equal(t, quotation.QuotationID, *rowMap["CGO-TIER-01"].QuotationID)
	require.NotNil(t, rowMap["CGO-TIER-01"].QuotationRouteID)
	assert.Equal(t, quotation.Routes[0].RouteID, *rowMap["CGO-TIER-01"].QuotationRouteID)

	// 10 kg -> 25 kg minimum applied: 25 * 500,000 = 12,500,000
	assert.Equal(t, 12500000.0, rowMap["CGO-TIER-01"].Charges["Base price"])

	// 25 kg -> 25-50 tier: 25 * 500,000 = 12,500,000
	assert.Equal(t, 12500000.0, rowMap["CGO-TIER-02"].Charges["Base price"])

	// 40 kg -> 25-50 tier: 40 * 500,000 = 20,000,000
	assert.Equal(t, 20000000.0, rowMap["CGO-TIER-03"].Charges["Base price"])

	// 50 kg -> 50-75 tier (50 ~ sebelum 75): 50 * 475,000 = 23,750,000
	assert.Equal(t, 23750000.0, rowMap["CGO-TIER-04"].Charges["Base price"])

	// 60 kg -> 50-75 tier: 60 * 475,000 = 28,500,000
	assert.Equal(t, 28500000.0, rowMap["CGO-TIER-05"].Charges["Base price"])
}

func TestProformaService_PerVaulting(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	// 1. Create client
	client := models.Client{
		Nama:       "PT Vaulting Client",
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
		Kurs:       models.KursKMK,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// 2. Create Quotation with Vaulting (per_night) and Vaulting Surcharge (per_vaulting, 10% Percent)
	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QUO-VAULTING-01",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta to Surabaya",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				SortOrder:       1,
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base price",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(1000.0),
						SortOrder:    1,
					},
					{
						ChargeName:   "Vaulting Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerNight,
						RateAmount:   floatPtr(50.0), // $50/night
						SortOrder:    2,
					},
					{
						ChargeName:   "Vaulting Handling",
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerVaulting,
						RateAmount:   floatPtr(10.0), // 10% of vaulting
						SortOrder:    3,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	// Activity 1: 3 nights (2026-05-01 to 2026-05-04)
	// Vaulting = 3 nights * $50 = $150
	// Vaulting Handling = 10% * $150 = $15
	start1 := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	due1 := time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC)
	act1 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-VAULT-01",
		Category:      "Gold",
		StartDate:     &start1,
		DueDate:       &due1,
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		WeightGross:   50.0,
		ValueUSD:      10000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act1).Error)

	// Activity 2: 0 nights (same day: 2026-05-01 to 2026-05-01)
	// Vaulting = 0 nights * $50 = $0
	// Vaulting Handling = 10% * $0 = $0
	start2 := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	act2 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-VAULT-02",
		Category:      "Gold",
		StartDate:     &start2,
		DueDate:       &start2,
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		WeightGross:   30.0,
		ValueUSD:      5000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act2).Error)

	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-05-01",
		DueDate:      "2026-05-31",
		ExchangeRate: 16000.0,
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Rows, 2)

	rowMap := make(map[string]models.ProformaActivityRow)
	for _, r := range res.Rows {
		rowMap[r.InstructionNo] = r
	}

	// Verify Activity 1 (3 nights)
	r1 := rowMap["CGO-VAULT-01"]
	assert.Equal(t, 150.0, r1.Charges["Vaulting Charge"])
	assert.Equal(t, 1000.0, r1.Charges["Vaulting Handling"]) // 10% of ValueUSD $10,000 = $1,000

	// Verify Activity 2 (0 nights)
	r2 := rowMap["CGO-VAULT-02"]
	assert.Equal(t, 0.0, r2.Charges["Vaulting Charge"])
	assert.Equal(t, 0.0, r2.Charges["Vaulting Handling"])

	// Test IDR Invoice with Bank Notes: CurAmount -> USD -> percentage -> IDR
	t.Run("IDR_BankNotes_PerVaulting", func(t *testing.T) {
		clientBN := models.Client{
			Nama:       "PT Bank Central IDR",
			Kurs:       models.KursKMK,
			Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
		}
		require.NoError(t, dbInstance.DB.Create(&clientBN).Error)

		quotationIDR := models.Quotation{
			ClientID:       &clientBN.ClientID,
			ClientName:     clientBN.Nama,
			QuotationNo:    "QUO-BN-01",
			Commodity:      models.StringArray{"Bank Notes"},
			ShippingMethod: "Air Domestic",
			Status:         models.QuotationStatusAccepted,
			Routes: []models.QuotationRoute{
				{
					RouteName:       "Jakarta to Bandung",
					RouteType:       models.RouteDomestic,
					OriginName:      "Jakarta",
					DestinationName: "Bandung",
					SortOrder:       1,
					PricingItems: []models.QuotationPricingItem{
						{
							ChargeName:   "Base Charge",
							ChargeDenom:  models.ChargeDenomIDR,
							ChargeMatrix: models.ChargeMatrixPerShipment,
							RateAmount:   floatPtr(5000000.0),
							SortOrder:    1,
						},
						{
							ChargeName:   "Vaulting Charge",
							ChargeDenom:  models.ChargeDenomIDR,
							ChargeMatrix: models.ChargeMatrixPerNight,
							RateAmount:   floatPtr(500000.0),
							SortOrder:    2,
						},
						{
							ChargeName:   "Vaulting Handling",
							ChargeDenom:  models.ChargeDenomPercent,
							ChargeMatrix: models.ChargeMatrixPerVaulting,
							RateAmount:   floatPtr(2.0), // 2% of ValueUSD converted to IDR
							SortOrder:    3,
						},
					},
				},
			},
		}
		require.NoError(t, dbInstance.DB.Create(&quotationIDR).Error)

		// Activity with 1 night stay (2026-05-10 to 2026-05-11), Bank Notes CurAmount IDR: 80,000,000
		startBN := time.Date(2026, 5, 10, 8, 0, 0, 0, time.UTC)
		dueBN := time.Date(2026, 5, 11, 10, 0, 0, 0, time.UTC)
		actBN := models.Activity{
			ClientID:      &clientBN.ClientID,
			Client:        clientBN.Nama,
			InstructionNo: "CGO-BN-VAULT-01",
			Category:      "Bank Notes",
			CurAmount:     "IDR: 80000000",
			StartDate:     &startBN,
			DueDate:       &dueBN,
			FromLocation:  "Jakarta",
			ToLocation:    "Bandung",
			WeightGross:   20.0,
		}
		require.NoError(t, dbInstance.DB.Create(&actBN).Error)

		resBN, err := svc.Generate(ctx, models.ProformaFilter{
			ClientID:     &clientBN.ClientID,
			StartDate:    "2026-05-01",
			DueDate:      "2026-05-31",
			ExchangeRate: 16000.0,
		})
		require.NoError(t, err)
		require.NotNil(t, resBN)
		require.Len(t, resBN.Rows, 1)

		rowBN := resBN.Rows[0]
		// Vaulting: 1 night * 500,000 = 500,000 IDR
		assert.Equal(t, 500000.0, rowBN.Charges["Vaulting Charge"])
		// CurAmount 80,000,000 IDR / 16,000 = 5,000 USD
		// 2% of 5,000 USD = 100 USD
		// 100 USD * 16,000 = 1,600,000 IDR
		assert.Equal(t, 1600000.0, rowBN.Charges["Vaulting Handling"])
	})
}

func TestProformaService_CommodityRouteMatching(t *testing.T) {
	dbInstance := setupTestDB(t)

	// 1. Seed Client
	client := models.Client{
		Nama:       "PT Multi Commodity Mining",
		Kurs:       models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// 2. Seed Gold Quotation: Base Charge = 3000 USD
	qGold := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QUO-GOLD-001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold Bars"},
		Status:         "Accepted",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Benete - Jakarta (Gold)",
				RouteType:       models.RouteDomestic,
				OriginName:      "Benete",
				DestinationName: "Jakarta",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(3000.0),
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&qGold).Error)

	// 3. Seed Silver Quotation: Base Charge = 1500 USD
	qSilver := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QUO-SILVER-001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Silver Granules"},
		Status:         "Accepted",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Benete - Jakarta (Silver)",
				RouteType:       models.RouteDomestic,
				OriginName:      "Benete",
				DestinationName: "Jakarta",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(1500.0),
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&qSilver).Error)

	// 4. Seed Activities on the same route but with distinct commodities
	actDate := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	actGold := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "ACT-GOLD-01",
		Category:      "Gold Bars",
		FromLocation:  "Benete",
		ToLocation:    "Jakarta",
		Shipment:      "Domestic",
		StartDate:     &actDate,
		DueDate:       &actDate,
		WeightGross:   50.0,
		ValueUSD:      100000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actGold).Error)

	actSilver := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "ACT-SILVER-01",
		Category:      "Silver Granules",
		FromLocation:  "Benete",
		ToLocation:    "Jakarta",
		Shipment:      "Domestic",
		StartDate:     &actDate,
		DueDate:       &actDate,
		WeightGross:   100.0,
		ValueUSD:      20000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actSilver).Error)

	// 5. Generate Proforma
	ctx := context.Background()
	svc := services.NewProformaService(dbInstance)
	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-08-01",
		DueDate:      "2026-08-02",
		ExchangeRate: 16000.0,
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Rows, 2)

	rowMap := make(map[string]models.ProformaActivityRow)
	for _, r := range res.Rows {
		rowMap[r.InstructionNo] = r
	}

	// Gold activity should match Gold quotation route ($3000)
	goldRow := rowMap["ACT-GOLD-01"]
	assert.Equal(t, "Benete - Jakarta (Gold)", goldRow.MatchedRouteName)
	assert.Equal(t, 3000.0, goldRow.Charges["Base Charge"])

	// Silver activity should match Silver quotation route ($1500)
	silverRow := rowMap["ACT-SILVER-01"]
	assert.Equal(t, "Benete - Jakarta (Silver)", silverRow.MatchedRouteName)
	assert.Equal(t, 1500.0, silverRow.Charges["Base Charge"])
}

func TestProformaService_MultipleQuotationsLatestAcceptedDate(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama:       "PT Multi Quote Test",
		Kurs:       models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	accDateOld := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	validDateOld, _ := models.ParseDateOnly("2026-10-31")
	qOld := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "BGS/QUO/2026/10/0001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusAccepted,
		AcceptedDate:   &accDateOld,
		ValidityDate:   validDateOld,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Surabaya (Old Quote)",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(1000.0),
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&qOld).Error)

	accDateNew := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	validDateNew, _ := models.ParseDateOnly("2026-10-31")
	qNew := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "BGS/QUO/2026/10/0002",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusAccepted,
		AcceptedDate:   &accDateNew,
		ValidityDate:   validDateNew,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Surabaya (New Quote)",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(2500.0),
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&qNew).Error)

	// Activity on 2026-10-20 (within both quotations) -> MUST pick qNew because accepted_date is later!
	actDate := time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC)
	act := models.Activity{
		ClientID:      &client.ClientID,
		InstructionNo: "ACT-MULTI-01",
		Client:        client.Nama,
		Category:      "Gold",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &actDate,
		DueDate:       &actDate,
		WeightGross:   50.0,
		ValueUSD:      10000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act).Error)

	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-10-01",
		DueDate:      "2026-10-31",
		ExchangeRate: 16000.0,
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Rows, 1)

	// Must pick qNew with rate 2500.0
	assert.Equal(t, "Jakarta - Surabaya (New Quote)", res.Rows[0].MatchedRouteName)
	assert.Equal(t, 2500.0, res.Rows[0].Charges["Base Charge"])
}

func TestProformaService_MultipleQuotationsDateRangeFiltering(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama:       "PT Date Range Test",
		Kurs:       models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	accDateOld := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	validDateOld, _ := models.ParseDateOnly("2026-10-31")
	qOld := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "BGS/QUO/2026/10/0010",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusAccepted,
		AcceptedDate:   &accDateOld,
		ValidityDate:   validDateOld,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Route Early",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(1000.0),
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&qOld).Error)

	accDateNew := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	validDateNew, _ := models.ParseDateOnly("2026-10-31")
	qNew := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "BGS/QUO/2026/10/0011",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusAccepted,
		AcceptedDate:   &accDateNew,
		ValidityDate:   validDateNew,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Route Later",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(2500.0),
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&qNew).Error)

	// Activity on 2026-10-05 (BEFORE qNew accepted_date) -> MUST match qOld because qNew is outside range!
	actDateEarly := time.Date(2026, 10, 5, 10, 0, 0, 0, time.UTC)
	actEarly := models.Activity{
		ClientID:      &client.ClientID,
		InstructionNo: "ACT-EARLY",
		Client:        client.Nama,
		Category:      "Gold",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &actDateEarly,
		DueDate:       &actDateEarly,
		WeightGross:   50.0,
		ValueUSD:      10000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actEarly).Error)

	// Activity on 2026-10-20 (AFTER qNew accepted_date) -> MUST match qNew (latest accepted_date)!
	actDateLate := time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC)
	actLate := models.Activity{
		ClientID:      &client.ClientID,
		InstructionNo: "ACT-LATE",
		Client:        client.Nama,
		Category:      "Gold",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &actDateLate,
		DueDate:       &actDateLate,
		WeightGross:   50.0,
		ValueUSD:      10000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actLate).Error)

	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-10-01",
		DueDate:      "2026-10-31",
		ExchangeRate: 16000.0,
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Rows, 2)

	rowMap := make(map[string]models.ProformaActivityRow)
	for _, r := range res.Rows {
		rowMap[r.InstructionNo] = r
	}

	// Early activity must match Route Early ($1000)
	assert.Equal(t, "Route Early", rowMap["ACT-EARLY"].MatchedRouteName)
	assert.Equal(t, 1000.0, rowMap["ACT-EARLY"].Charges["Base Charge"])

	// Later activity must match Route Later ($2500)
	assert.Equal(t, "Route Later", rowMap["ACT-LATE"].MatchedRouteName)
	assert.Equal(t, 2500.0, rowMap["ACT-LATE"].Charges["Base Charge"])
}

func TestProformaService_NoClientID_TwoColumnsOnly(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama:       "No Client Test " + time.Now().Format("150405"),
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
		Kurs:       models.KursKMK,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	accDate := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	validDate, _ := models.ParseDateOnly("2026-10-31")
	quot := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "BGS/QUO/2026/10/NOCLIENT",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"General"},
		Status:         models.QuotationStatusAccepted,
		AcceptedDate:   &accDate,
		ValidityDate:   validDate,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta -> Surabaya",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(1200.0),
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    1,
					},
					{
						ChargeName:   "Marine Insurance",
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerValue,
						RateAmount:   floatPtr(1.0), // 1%
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    2,
					},
					{
						ChargeName:   "Handling",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(300.0),
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    3,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quot).Error)

	actDate := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	act := models.Activity{
		ClientID:      &client.ClientID,
		InstructionNo: "ACT-NOCLIENT",
		Client:        client.Nama,
		Category:      "General",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &actDate,
		DueDate:       &actDate,
		WeightGross:   100.0,
		ValueUSD:      10000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act).Error)

	// Filter with ClientID = nil
	filter := models.ProformaFilter{
		ClientID:     nil,
		StartDate:    "2026-10-01",
		DueDate:      "2026-10-31",
		ExchangeRate: 16000.0,
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Rows, 1)

	// Exactly 2 columns: "Base Charge" and "Insurance"
	require.Len(t, res.ChargeColumns, 2)
	assert.Equal(t, "Base Charge", res.ChargeColumns[0].ChargeName)
	assert.Equal(t, "Insurance", res.ChargeColumns[1].ChargeName)

	// Row charges must only contain "Base Charge" and "Insurance"
	row := res.Rows[0]
	assert.Len(t, row.Charges, 2)
	assert.Equal(t, 1200.0, row.Charges["Base Charge"])
	assert.Equal(t, 100.0, row.Charges["Insurance"]) // 1% of 10000 = 100
	// Handling ($300) should NOT be in row charges because it is neither base nor insurance
	assert.Nil(t, row.Charges["Handling"])

	// Row Total = 1200 + 100 = 1300
	assert.Equal(t, 1300.0, row.Total)

	// Excel generation check
	excelBytes, filename, err := svc.GenerateExcel(ctx, filter)
	require.NoError(t, err)
	assert.NotEmpty(t, excelBytes)
	assert.Contains(t, filename, ".xlsx")
}

func TestProformaService_DateRangeExceeded(t *testing.T) {
	db := setupTestDB(t)
	svc := services.NewProformaService(db)
	ctx := context.Background()

	filter := models.ProformaFilter{
		StartDate: "2026-05-01",
		DueDate:   "2026-06-02", // 32 days
	}

	_, err := svc.Generate(ctx, filter)
	assert.ErrorIs(t, err, services.ErrProformaDateRangeExceeded)

	_, _, err = svc.GenerateExcel(ctx, filter)
	assert.ErrorIs(t, err, services.ErrProformaDateRangeExceeded)
}

func TestProformaService_BankNotes_InsuranceForceIDR(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)

	client := models.Client{
		Nama:       "Test Bank Notes Bank",
		Kurs:       models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	startDate := time.Date(2026, 7, 3, 0, 0, 0, 0, time.UTC)
	dueDate := time.Date(2026, 7, 5, 0, 0, 0, 0, time.UTC)

	// Case A: Bank Notes with NO insurance charge (only USD Base Charge) -> currency stays USD
	quotationUSD := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-BN-USD/2026",
		ShippingMethod: "Air Cargo",
		Commodity:      models.StringArray{"Bank Notes"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "CGK - DPS",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Denpasar",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						RateAmount:   floatPtr(500.0),
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotationUSD).Error)

	actNoInsurance := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-BN-001",
		Category:      "Bank Notes",
		FromLocation:  "Jakarta",
		ToLocation:    "Denpasar",
		Shipment:      "Domestic",
		StartDate:     &startDate,
		DueDate:       &dueDate,
		WeightGross:   10.0,
		WeightNetto:   10.0,
		ValueUSD:      50000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actNoInsurance).Error)

	filterUSD := models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-07-01",
		DueDate:   "2026-07-10",
	}

	resUSD, err := svc.Generate(ctx, filterUSD)
	require.NoError(t, err)
	assert.Equal(t, "USD", resUSD.Currency, "Bank Notes without insurance charge should remain in USD")

	// Case B: Now add another route with an Insurance charge -> proforma must be forced to IDR
	quotationIns := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-BN-INS/2026",
		ShippingMethod: "Air Cargo",
		Commodity:      models.StringArray{"Bank Notes"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "CGK - SUB",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						RateAmount:   floatPtr(400.0),
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						SortOrder:    1,
					},
					{
						ChargeName:   "Transit Insurance",
						RateAmount:   floatPtr(0.005),
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerValue,
						SortOrder:    2,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotationIns).Error)

	actWithInsurance := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-BN-002",
		Category:      "Bank Notes",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &startDate,
		DueDate:       &dueDate,
		WeightGross:   10.0,
		WeightNetto:   10.0,
		CurAmount:     "USD 100,000",
		ValueUSD:      100000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&actWithInsurance).Error)

	filterIns := models.ProformaFilter{
		ClientID:    &client.ClientID,
		StartDate:   "2026-07-01",
		DueDate:     "2026-07-10",
		ActivityIDs: []uint{actWithInsurance.ID},
	}

	resIns, err := svc.Generate(ctx, filterIns)
	require.NoError(t, err)
	assert.Equal(t, "IDR", resIns.Currency, "Bank Notes with insurance charge must be forced to IDR")
}

func TestProformaService_ClientKMK_ForcesExchangeRateFromTable(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)

	client := models.Client{
		Nama:       "PT KMK Client",
		Kurs:       models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// Seed rate on 2026-07-05 for KMK USD = 16850.0
	rateDate := time.Date(2026, 7, 5, 0, 0, 0, 0, time.UTC)
	rateKMK := models.ExchangeRate{
		KursType:     models.KursKMK,
		CurrencyCode: "USD",
		Rate:         16850.0,
		DateValidity: rateDate,
	}
	require.NoError(t, dbInstance.DB.Create(&rateKMK).Error)

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-KMK-RATE/2026",
		ShippingMethod: "Air Cargo",
		Commodity:      models.StringArray{"General Cargo"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "CGK - DPS",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Denpasar",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						RateAmount:   floatPtr(100.0),
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	startDate := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	dueDate := time.Date(2026, 7, 5, 0, 0, 0, 0, time.UTC)
	act := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-KMK-001",
		Category:      "General Cargo",
		FromLocation:  "Jakarta",
		ToLocation:    "Denpasar",
		Shipment:      "Domestic",
		StartDate:     &startDate,
		DueDate:       &dueDate,
		WeightGross:   10.0,
		WeightNetto:   10.0,
		ValueUSD:      1000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act).Error)

	// User sends ExchangeRate = 0 (or omitted because hidden in UI)
	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-07-01",
		DueDate:      "2026-07-05",
		ExchangeRate: 0,
		ViewMode:     "usd",
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	assert.Equal(t, "USD", res.Currency)
	// Must force fetch the KMK rate (16850.0) from table, NOT hardcoded fallback 16500.0
	assert.Equal(t, 16850.0, res.ExchangeRate)
	assert.Equal(t, 16850.0, res.CurrencyRate)
	assert.Equal(t, 100.0*16850.0, res.Summary.GrandTotalIDR)
}

func TestProforma_ExpiredQuotationRouteWarningAndBlockInvoice(t *testing.T) {
	dbInstance := setupTestDB(t)
	proformaSvc := services.NewProformaService(dbInstance)
	invoiceSvc := services.NewInvoiceService(dbInstance, proformaSvc)
	ctx := context.Background()

	client := models.Client{
		Nama: "PT Expired Route Test Client",
		Kurs: models.KursKMK,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// Create an Expired quotation whose validity_date has passed
	pastValidity := time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)
	acceptedDate := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	rateVal := 500.0
	expiredQuo := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "BGS/QUO/EXPIRED/001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusExpired,
		AcceptedDate:   &acceptedDate,
		ValidityDate:   models.DateOnlyPtr(pastValidity),
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta to Surabaya",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   &rateVal,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&expiredQuo).Error)

	// Create an activity starting in 2026 (strictly AFTER quotation validity_date)
	actStart := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	actDue := time.Date(2026, 6, 5, 0, 0, 0, 0, time.UTC)
	act := models.Activity{
		InstructionNo: "INS-EXPIRED-TEST-001",
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		Category:      "Gold",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &actStart,
		DueDate:       &actDue,
		WeightGross:   20.0,
		WeightNetto:   20.0,
		ValueUSD:      5000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act).Error)

	// Generate proforma
	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-06-01",
		DueDate:      "2026-06-05",
		ExchangeRate: 16000.0,
		ViewMode:     "usd",
	}
	res, err := proformaSvc.Generate(ctx, filter)
	require.NoError(t, err)
	require.Len(t, res.Rows, 1)

	row := res.Rows[0]
	// Verify that the route matched the expired quotation
	assert.True(t, row.IsExpiredRoute, "Row must be flagged as an expired route")
	assert.NotEmpty(t, row.ExpiredWarning)
	assert.Contains(t, row.ExpiredWarning, "expired")
	assert.True(t, len(res.Warnings) > 0, "Proforma result must contain warnings for expired route")

	// Attempting to create an invoice with this activity must fail
	invoiceReq := dtos.GenerateInvoiceRequest{
		InvoiceNumber: "INV-EXPIRED-TEST-001",
		Period:        "Juni 2026",
		ClientID:      &client.ClientID,
		ClientName:    &client.Nama,
		StartDate:     "2026-06-01",
		DueDate:       "2026-06-05",
		ExchangeRate:  16000.0,
		ActivityIDs:   []uint{act.ID},
	}
	_, err = invoiceSvc.GenerateFromProforma(ctx, invoiceReq, "admin")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be invoiced because its quotation route is expired")
}

func TestProformaService_AcceptedWithoutValidityDate_MatchesAnyActivityDate(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	proformaSvc := services.NewProformaService(dbInstance)

	client := models.Client{
		Nama:       "PT Accepted No Validity Test",
		Kurs:       models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// Create an Accepted quotation with NULL ValidityDate and AcceptedDate = 2026-06-10
	acceptedDate := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-ACCEPTED-NO-VALIDITY",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusAccepted,
		AcceptedDate:   &acceptedDate,
		ValidityDate:   nil, // NULL validity date
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Bali",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Bali",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(500000.0),
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	// Activity has StartDate = 2026-06-01 (BEFORE AcceptedDate 2026-06-10)
	actStart := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	actDue := time.Date(2026, 6, 5, 0, 0, 0, 0, time.UTC)
	act := models.Activity{
		InstructionNo: "INS-NO-VALIDITY-001",
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		Category:      "Gold",
		FromLocation:  "Jakarta",
		ToLocation:    "Bali",
		Shipment:      "Domestic",
		StartDate:     &actStart,
		DueDate:       &actDue,
		WeightGross:   10.0,
		WeightNetto:   10.0,
		ValueUSD:      1000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act).Error)

	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-06-01",
		DueDate:      "2026-06-05",
		ExchangeRate: 16000.0,
		ViewMode:     "idr",
	}

	res, err := proformaSvc.Generate(ctx, filter)
	require.NoError(t, err)
	require.Len(t, res.Rows, 1)

	row := res.Rows[0]
	// Must match the accepted quotation route even though start date is before accepted_date
	assert.Equal(t, "Jakarta - Bali", row.MatchedRouteName)
	assert.False(t, row.IsExpiredRoute, "Must NOT be marked as expired route")
	assert.Empty(t, row.ExpiredWarning)
	assert.Equal(t, 500000.0, row.Total)
}

func TestProformaService_MultiCommodityRouteMatching(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)

	client := models.Client{
		Nama:       "PT Multi Commodity Split Test",
		Kurs:       models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	accDate := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	// Multi-select comma separated quotation commodity
	q := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-MULTI-COMM-001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold Jewellery", "Gold Bars", "Gold Granules"},
		Status:         models.QuotationStatusAccepted,
		AcceptedDate:   &accDate,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Surabaya Multi",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						RateAmount:   floatPtr(750000.0),
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&q).Error)

	// Act 1: "Gold Bars" -> matches
	actDate := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	act1 := models.Activity{
		InstructionNo: "INS-COMM-001",
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		Category:      "Gold Bars",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &actDate,
		DueDate:       &actDate,
		WeightGross:   10.0,
		ValueUSD:      1000.0,
	}
	// Act 2: "Gold Jewellery" -> matches
	act2 := models.Activity{
		InstructionNo: "INS-COMM-002",
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		Category:      "Gold Jewellery",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &actDate,
		DueDate:       &actDate,
		WeightGross:   5.0,
		ValueUSD:      500.0,
	}
	// Act 3: "Silver" -> does NOT match (different commodity)
	act3 := models.Activity{
		InstructionNo: "INS-COMM-003",
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		Category:      "Silver",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "Domestic",
		StartDate:     &actDate,
		DueDate:       &actDate,
		WeightGross:   20.0,
		ValueUSD:      200.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act1).Error)
	require.NoError(t, dbInstance.DB.Create(&act2).Error)
	require.NoError(t, dbInstance.DB.Create(&act3).Error)

	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-07-01",
		DueDate:      "2026-07-15",
		ExchangeRate: 16000.0,
		ViewMode:     "idr",
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.Len(t, res.Rows, 3)

	rowMap := make(map[string]models.ProformaActivityRow)
	for _, r := range res.Rows {
		rowMap[r.InstructionNo] = r
	}

	// Act 1 matches
	r1 := rowMap["INS-COMM-001"]
	assert.Equal(t, "Jakarta - Surabaya Multi", r1.MatchedRouteName)
	assert.Equal(t, 750000.0, r1.Total)

	// Act 2 matches
	r2 := rowMap["INS-COMM-002"]
	assert.Equal(t, "Jakarta - Surabaya Multi", r2.MatchedRouteName)
	assert.Equal(t, 750000.0, r2.Total)

	// Act 3 does NOT match route
	r3 := rowMap["INS-COMM-003"]
	assert.Empty(t, r3.MatchedRouteName, "Silver activity must not match Gold multi-commodity quotation")
}

func TestProformaService_FilterBillTo(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	d1 := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	d3 := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)

	acts := []models.Activity{
		{InstructionNo: "FB-1", Client: "C1", BillTo1: "PT Beta Billing", DueDate: &d1},
		{InstructionNo: "FB-2", Client: "C2", BillTo1: "PT Alpha Billing", DueDate: &d2},
		{InstructionNo: "FB-3", Client: "C3", BillTo1: "PT Alpha Billing", DueDate: &d2},
		{InstructionNo: "FB-4", Client: "C4", BillTo1: "PT Gamma Billing", DueDate: &d3},
		{InstructionNo: "FB-5", Client: "C5", BillTo1: "   ", DueDate: &d1},
	}
	for i := range acts {
		require.NoError(t, dbInstance.DB.Create(&acts[i]).Error)
	}

	// Empty dates -> returns all distinct non-empty bill_to1 sorted
	allBillTo, err := svc.FilterBillTo(ctx, "", "")
	require.NoError(t, err)
	assert.Equal(t, []string{"PT Alpha Billing", "PT Beta Billing", "PT Gamma Billing"}, allBillTo)

	// Date range -> returns only October distinct non-empty bill_to1
	octBillTo, err := svc.FilterBillTo(ctx, "2026-10-01", "2026-10-31")
	require.NoError(t, err)
	assert.Equal(t, []string{"PT Alpha Billing", "PT Beta Billing"}, octBillTo)
}

func TestProformaService_FilterClientsByBillTo(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	c1 := models.Client{Nama: "Bank of America", BillToName: "Bank of America", Kurs: models.KursKMK, Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}}}
	c2 := models.Client{Nama: "Bank Rakyat Indonesia", BillToName: "Bank Rakyat Indonesia", Kurs: models.KursKMK, Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}}}
	require.NoError(t, dbInstance.DB.Create(&c1).Error)
	require.NoError(t, dbInstance.DB.Create(&c2).Error)

	d1 := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	acts := []models.Activity{
		{InstructionNo: "FC-1", Client: c1.Nama, QuotationClientID: &c1.ClientID, BillTo1: "Brink's Global Services - CH", DueDate: &d1},
		{InstructionNo: "FC-2", Client: c2.Nama, QuotationClientID: &c2.ClientID, BillTo1: "Brink's Global Services - CH", DueDate: &d2},
	}
	for i := range acts {
		require.NoError(t, dbInstance.DB.Create(&acts[i]).Error)
	}

	optsAll, err := svc.FilterClientsByBillTo(ctx, "Brink's Global Services - CH", "", "")
	require.NoError(t, err)
	assert.Equal(t, []models.BillToClientOption{
		{ClientID: c1.ClientID, Nama: "Bank of America"},
		{ClientID: c2.ClientID, Nama: "Bank Rakyat Indonesia"},
	}, optsAll)

	optsJune, err := svc.FilterClientsByBillTo(ctx, "Brink's Global Services - CH", "2026-06-01", "2026-06-30")
	require.NoError(t, err)
	assert.Equal(t, []models.BillToClientOption{
		{ClientID: c1.ClientID, Nama: "Bank of America"},
	}, optsJune)
}

func TestProformaService_VaultingPercentagePerDay(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama:       "PT Emas Antam Indonesia",
		BillToName: "PT Emas Antam Indonesia",
		Kurs:       models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	rate0 := 0.0
	rateVault := 0.0065
	quo := models.Quotation{
		QuotationNo: "QUO-VAULT-001",
		Commodity:   models.StringArray{"Gold"},
		ClientID:    &client.ClientID,
		Status:      models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Semarang Local",
				RouteType:       models.RouteDomestic,
				OriginName:      "Semarang",
				DestinationName: "Semarang",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeMatrix: models.ChargeMatrixPerShipment,
						ChargeDenom:  models.ChargeDenomIDR,
						RateAmount:   &rate0,
						SortOrder:    1,
					},
					{
						ChargeName:   "Vaulting",
						ChargeMatrix: models.ChargeMatrixPerDay,
						ChargeDenom:  models.ChargeDenomPercent,
						RateAmount:   &rateVault,
						SortOrder:    2,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quo).Error)

	dStart := time.Date(2026, 8, 21, 0, 0, 0, 0, time.UTC)
	dDue19 := time.Date(2026, 9, 9, 0, 0, 0, 0, time.UTC)
	dDue0 := time.Date(2026, 8, 21, 0, 0, 0, 0, time.UTC)

	// Act 1: 19 days difference, cur_amount formatted with spaces
	act1 := models.Activity{
		InstructionNo:     "VAULT-19DAYS",
		Client:            client.Nama,
		ClientID:          &client.ClientID,
		QuotationClientID: &client.ClientID,
		FromLocation:      "Semarang",
		ToLocation:        "Semarang",
		Category:          "Gold",
		Shipment:          "Domestic",
		CurAmount:         "IDR       4,340,443,050",
		StartDate:         &dStart,
		DueDate:           &dDue19,
	}
	// Act 2: same day (0 days difference)
	act2 := models.Activity{
		InstructionNo:     "VAULT-0DAYS",
		Client:            client.Nama,
		ClientID:          &client.ClientID,
		QuotationClientID: &client.ClientID,
		FromLocation:      "Semarang",
		ToLocation:        "Semarang",
		Category:          "Gold",
		Shipment:          "Domestic",
		CurAmount:         "IDR       4,340,443,050",
		StartDate:         &dStart,
		DueDate:           &dDue0,
	}
	require.NoError(t, dbInstance.DB.Create(&act1).Error)
	require.NoError(t, dbInstance.DB.Create(&act2).Error)

	filter := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-08-20",
		DueDate:      "2026-09-10",
		ExchangeRate: 18000.0,
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.Len(t, res.Rows, 2)

	rowMap := make(map[string]models.ProformaActivityRow)
	for _, r := range res.Rows {
		rowMap[r.InstructionNo] = r
	}

	// 19 days vaulting: 19 * 4340443050 * 0.000065 = 5360447.16675 -> 5360447 IDR
	r1 := rowMap["VAULT-19DAYS"]
	vaultVal1, ok := r1.Charges["Vaulting"].(float64)
	require.True(t, ok)
	assert.Equal(t, 5360447.0, vaultVal1)
	// Verify charges["value"] is set to the exact IDR multiplier parsed from cur_amount
	valIDR, okVal := r1.Charges["value"].(float64)
	require.True(t, okVal)
	assert.Equal(t, 4340443050.0, valIDR)

	// Explicit view_mode=IDR test
	filterIDR := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-08-20",
		DueDate:      "2026-09-10",
		ExchangeRate: 18000.0,
		ViewMode:     "idr",
	}
	resIDR, errIDR := svc.Generate(ctx, filterIDR)
	require.NoError(t, errIDR)
	for _, r := range resIDR.Rows {
		if r.InstructionNo == "VAULT-19DAYS" {
			assert.Equal(t, 4340443050.0, r.Charges["value"])
		}
	}

	// 0 days vaulting: same day -> 0 IDR
	r2 := rowMap["VAULT-0DAYS"]
	vaultVal2, ok := r2.Charges["Vaulting"].(float64)
	require.True(t, ok)
	assert.Equal(t, 0.0, vaultVal2)

	// USD view mode test: converted from IDR using client's Kurs (KMK)
	// KMK USD rate on 2026-08-21 is ~17,868.15 -> 4,340,443,050 / 17,868.15 = 242,915 USD
	// 19 * 242,915 * 0.000065 = 300.00 USD
	filterUSD := models.ProformaFilter{
		ClientID:     &client.ClientID,
		StartDate:    "2026-08-20",
		DueDate:      "2026-09-10",
		ExchangeRate: 18000.0,
		ViewMode:     "usd",
	}
	resUSD, errUSD := svc.Generate(ctx, filterUSD)
	require.NoError(t, errUSD)
	r1USD := resUSD.Rows[0]
	if r1USD.InstructionNo != "VAULT-19DAYS" {
		r1USD = resUSD.Rows[1]
	}
	vaultValUSD, ok := r1USD.Charges["Vaulting"].(float64)
	require.True(t, ok)
	assert.InDelta(t, 300.00, vaultValUSD, 0.05)
}

func TestProformaService_UniqueTripHandCarried(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	uniqueTripCombine := models.InstCombineUniqueTripCommodityPrecedence
	client := models.Client{
		Nama:        "PT Emas Antam Indonesia Unique Trip",
		BillToName:  "PT Emas Antam Indonesia Unique Trip",
		Kurs:        models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross, InstCombine: &uniqueTripCombine}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	rate0 := 0.0
	rate186k := 186000.0
	rateIns := 0.0093
	vat1_1 := models.VatType1_1
	vat11 := models.VatType11

	quo := models.Quotation{
		QuotationNo: "QUO-UNIQUE-001",
		Commodity:   models.StringArray{"Cargo"},
		ClientID:    &client.ClientID,
		Status:      models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Semarang Local (Hand Carried)",
				RouteType:       models.RouteDomestic,
				CarrierCode:     "Hand Carried",
				OriginName:      "Semarang",
				DestinationName: "Semarang",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeMatrix: models.ChargeMatrixPerShipment,
						ChargeDenom:  models.ChargeDenomIDR,
						RateAmount:   &rate0,
						IsIncludeVAT: &vat1_1,
						SortOrder:    1,
					},
					{
						ChargeName:   "Opening Charge",
						ChargeMatrix: models.ChargeMatrixPerShipment,
						ChargeDenom:  models.ChargeDenomIDR,
						RateAmount:   &rate186k,
						IsIncludeVAT: &vat1_1,
						SortOrder:    2,
					},
					{
						ChargeName:   "Closing Charge",
						ChargeMatrix: models.ChargeMatrixPerShipment,
						ChargeDenom:  models.ChargeDenomIDR,
						RateAmount:   &rate186k,
						IsIncludeVAT: &vat1_1,
						SortOrder:    3,
					},
					{
						ChargeName:   "Insurance Opening",
						ChargeMatrix: models.ChargeMatrixPerValue,
						ChargeDenom:  models.ChargeDenomPercent,
						RateAmount:   &rateIns,
						IsIncludeVAT: &vat11,
						SortOrder:    4,
					},
					{
						ChargeName:   "Insurance Closing",
						ChargeMatrix: models.ChargeMatrixPerValue,
						ChargeDenom:  models.ChargeDenomPercent,
						RateAmount:   &rateIns,
						IsIncludeVAT: &vat11,
						SortOrder:    5,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quo).Error)

	// Seed Prior Period Activity (August): Completed on 2026-08-25, started on 2026-08-21
	dAugStart := time.Date(2026, 8, 21, 0, 0, 0, 0, time.UTC)
	dAugDue := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	actPrior := models.Activity{
		InstructionNo:     "PRIOR-AUG-01",
		Client:            client.Nama,
		ClientID:          &client.ClientID,
		QuotationClientID: &client.ClientID,
		FromLocation:      "Semarang",
		ToLocation:        "Semarang",
		Method:            "Hand Carried",
		MetalType:         "Gold",
		StartDate:         &dAugStart,
		DueDate:           &dAugDue,
		ValueUSD:          100.0,
		CurAmount:         "IDR 100,000,000",
		Category:          "Cargo",
	}
	require.NoError(t, dbInstance.DB.Create(&actPrior).Error)

	// Seed September Activities:
	// Act 1: Started 2026-08-21 (cross-month! started on same date as prior activity), Due 2026-09-09
	dSepDue9 := time.Date(2026, 9, 9, 0, 0, 0, 0, time.UTC)
	actCrossMonth := models.Activity{
		InstructionNo:     "SEP-CROSS-01",
		Client:            client.Nama,
		ClientID:          &client.ClientID,
		QuotationClientID: &client.ClientID,
		FromLocation:      "Semarang",
		ToLocation:        "Semarang",
		Method:            "Hand Carried",
		MetalType:         "Gold",
		StartDate:         &dAugStart,
		DueDate:           &dSepDue9,
		ValueUSD:          100.0,
		CurAmount:         "IDR 100,000,000",
		Category:          "Cargo",
	}
	require.NoError(t, dbInstance.DB.Create(&actCrossMonth).Error)

	// Act 2: Started 2026-09-08, Due 2026-09-09
	dSepStart8 := time.Date(2026, 9, 8, 0, 0, 0, 0, time.UTC)
	actSep1 := models.Activity{
		InstructionNo:     "SEP-ACT-01",
		Client:            client.Nama,
		ClientID:          &client.ClientID,
		QuotationClientID: &client.ClientID,
		FromLocation:      "Semarang",
		ToLocation:        "Semarang",
		Method:            "Hand Carried",
		MetalType:         "Gold",
		StartDate:         &dSepStart8,
		DueDate:           &dSepDue9,
		ValueUSD:          200.0,
		CurAmount:         "IDR 200,000,000",
		Category:          "Cargo",
	}
	require.NoError(t, dbInstance.DB.Create(&actSep1).Error)

	// Act 3: Started 2026-09-08 (same start date as Act 2), Due 2026-09-09 (same due date as Act 2 and Act 1)
	actSep2 := models.Activity{
		InstructionNo:     "SEP-ACT-02",
		Client:            client.Nama,
		ClientID:          &client.ClientID,
		QuotationClientID: &client.ClientID,
		FromLocation:      "Semarang",
		ToLocation:        "Semarang",
		Method:            "Hand Carried",
		MetalType:         "Gold",
		StartDate:         &dSepStart8,
		DueDate:           &dSepDue9,
		ValueUSD:          300.0,
		CurAmount:         "IDR 300,000,000",
		Category:          "Cargo",
	}
	require.NoError(t, dbInstance.DB.Create(&actSep2).Error)

	// Act 4: Started 2026-09-08 (same start date), Due 2026-09-10 (different due date)
	dSepDue10 := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	actSep3 := models.Activity{
		InstructionNo:     "SEP-ACT-03",
		Client:            client.Nama,
		ClientID:          &client.ClientID,
		QuotationClientID: &client.ClientID,
		FromLocation:      "Semarang",
		ToLocation:        "Semarang",
		Method:            "Hand Carried",
		MetalType:         "Gold",
		StartDate:         &dSepStart8,
		DueDate:           &dSepDue10,
		ValueUSD:          400.0,
		CurAmount:         "IDR 400,000,000",
		Category:          "Cargo",
	}
	require.NoError(t, dbInstance.DB.Create(&actSep3).Error)

	// Generate Proforma for September (2026-09-01 to 2026-09-30)
	filterSep := models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-09-01",
		DueDate:   "2026-09-30",
		ViewMode:  "idr",
	}
	resSep, errSep := svc.Generate(ctx, filterSep)
	require.NoError(t, errSep)
	require.Len(t, resSep.Rows, 4)

	rowMap := make(map[string]models.ProformaActivityRow)
	for _, r := range resSep.Rows {
		rowMap[r.InstructionNo] = r
	}

	// 1. Cross-month check: SEP-CROSS-01 started on 2026-08-21 which had a prior trip in August
	// Opening Charge must be 0!
	// Closing Charge: It is the first activity closing on 2026-09-09 at Semarang, so it gets 186,000!
	rCross := rowMap["SEP-CROSS-01"]
	assert.Equal(t, 0.0, rCross.Charges["Opening Charge"])
	assert.Equal(t, 186000.0, rCross.Charges["Closing Charge"])
	assert.Equal(t, 9300.0, rCross.Charges["Insurance Opening"]) // 100,000,000 * 0.0093% = 9,300 IDR
	assert.Equal(t, 9300.0, rCross.Charges["Insurance Closing"])

	// 2. SEP-ACT-01 started on 2026-09-08 (first activity starting on 2026-09-08) -> Opening Charge = 186,000!
	// DueDate 2026-09-09 -> Already closed by SEP-CROSS-01 on 2026-09-09 -> Closing Charge = 0!
	rAct1 := rowMap["SEP-ACT-01"]
	assert.Equal(t, 186000.0, rAct1.Charges["Opening Charge"])
	assert.Equal(t, 0.0, rAct1.Charges["Closing Charge"])
	assert.Equal(t, 18600.0, rAct1.Charges["Insurance Opening"]) // 200,000,000 * 0.0093% = 18,600 IDR
	assert.Equal(t, 18600.0, rAct1.Charges["Insurance Closing"])

	// 3. SEP-ACT-02 started on 2026-09-08 (second activity on 09-08) -> Opening Charge = 0!
	// DueDate 2026-09-09 -> Closing Charge = 0!
	// Insurance remains individual and fully calculated: 300,000,000 * 0.0093% = 27,900 IDR
	rAct2 := rowMap["SEP-ACT-02"]
	assert.Equal(t, 0.0, rAct2.Charges["Opening Charge"])
	assert.Equal(t, 0.0, rAct2.Charges["Closing Charge"])
	assert.Equal(t, 27900.0, rAct2.Charges["Insurance Opening"])
	assert.Equal(t, 27900.0, rAct2.Charges["Insurance Closing"])

	// 4. SEP-ACT-03 started on 2026-09-08 (third activity on 09-08) -> Opening Charge = 0!
	// DueDate 2026-09-10 (first activity closing on 2026-09-10) -> Closing Charge = 186,000!
	// Insurance: 400,000,000 * 0.0093% = 37,200 IDR
	rAct3 := rowMap["SEP-ACT-03"]
	assert.Equal(t, 0.0, rAct3.Charges["Opening Charge"])
	assert.Equal(t, 186000.0, rAct3.Charges["Closing Charge"])
	assert.Equal(t, 37200.0, rAct3.Charges["Insurance Opening"])
	assert.Equal(t, 37200.0, rAct3.Charges["Insurance Closing"])

	// Total column checks for September proforma:
	// Opening Charge column total: 186,000 (only SEP-ACT-01)
	// Closing Charge column total: 372,000 (SEP-CROSS-01 + SEP-ACT-03)
	assert.Equal(t, 186000.0, resSep.Summary.ColumnTotals["Opening Charge"])
	assert.Equal(t, 372000.0, resSep.Summary.ColumnTotals["Closing Charge"])
}

func TestProformaService_SingleLineUSD_IgnoredForGoldSilverInIDRView(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)

	svc := services.NewProformaService(dbInstance)

	// 1. Client PT EAI (Gold, IDR)
	client := models.Client{
		ClientID: 888,
		Nama:     "PT Emas Testing Indonesia",
		Kurs:     models.KursKMK,
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// 2. Quotation with Base Charge, Insurance (Percentage), and Vaulting (PerDay Percentage)
	floatPtr := func(f float64) *float64 { return &f }
	vat1_1 := models.VatType1_1
	vat11 := models.VatType11

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-USD-TEST/2026",
		ShippingMethod: "Air Cargo",
		Commodity:      models.StringArray{"Gold Coin"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "CGK - SRG",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Semarang",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						RateAmount:   floatPtr(1000000.0),
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						IsIncludeVAT: &vat1_1,
						SortOrder:    1,
					},
					{
						ChargeName:   "Insurance Base",
						RateAmount:   floatPtr(0.01), // 0.01%
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerValue,
						IsIncludeVAT: &vat11,
						SortOrder:    2,
					},
					{
						ChargeName:   "Vaulting",
						RateAmount:   floatPtr(0.005), // 0.005% per day
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerDay,
						IsIncludeVAT: &vat11,
						SortOrder:    3,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	startDate := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	dueDate := time.Date(2026, 9, 12, 0, 0, 0, 0, time.UTC) // 2 days stay

	// Activity 1: Gold Coin with single-line USD (typo data entry where nominal is IDR 4,340,443,050)
	act1 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-USD-TEST-01",
		Category:      "Gold Coin",
		FromLocation:  "Jakarta",
		ToLocation:    "Semarang",
		Shipment:      "Domestic",
		StartDate:     &startDate,
		DueDate:       &dueDate,
		WeightGross:   5.0,
		WeightNetto:   5.0,
		CurAmount:     "USD       4,340,443,050",
		ValueUSD:      250000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act1).Error)

	// Activity 2: Silver with multiline cur_amount (multiple currencies -> DO NOT ignore currency)
	act2 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-USD-TEST-02",
		Category:      "Silver",
		FromLocation:  "Jakarta",
		ToLocation:    "Semarang",
		Shipment:      "Domestic",
		StartDate:     &startDate,
		DueDate:       &dueDate,
		WeightGross:   5.0,
		WeightNetto:   5.0,
		CurAmount:     "USD             100,000\nSGD              50,000",
		ValueUSD:      130000.0,
	}
	require.NoError(t, dbInstance.DB.Create(&act2).Error)

	// Generate Proforma in view_mode = "idr"
	filter := models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-09-01",
		DueDate:   "2026-09-30",
		ViewMode:  "idr",
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.Len(t, res.Rows, 2)

	rowMap := make(map[string]models.ProformaActivityRow)
	for _, r := range res.Rows {
		rowMap[r.InstructionNo] = r
	}

	// Verify Activity 1 (Gold Coin, single-line USD):
	// Currency "USD" ignored -> treated as IDR 4,340,443,050!
	r1 := rowMap["CGO-USD-TEST-01"]
	// 1. JSON charges["value"] must be 4,340,443,050
	assert.Equal(t, 4340443050.0, r1.Charges["value"])

	// 2. Vaulting charge = 2 days * 4,340,443,050 * (0.005 / 100) = 434,044.305 -> 434,044 IDR
	expectedVaulting := math.Round(2 * 4340443050.0 * 0.00005)
	assert.Equal(t, expectedVaulting, r1.Charges["Vaulting"])

	// 3. Insurance Base = 4,340,443,050 * (0.01 / 100) = 434,044.305 -> 434,044 IDR
	expectedInsurance := math.Round(4340443050.0 * 0.0001)
	assert.Equal(t, expectedInsurance, r1.Charges["Insurance Base"])

	// Verify Activity 2 (Silver, multiline currencies):
	// More than 1 currency line -> do NOT ignore currencies
	r2 := rowMap["CGO-USD-TEST-02"]
	// charges["value"] should NOT be set to single raw amount
	assert.NotEqual(t, 100000.0, r2.Charges["value"])
}

func TestProformaService_AirCargoCommodityPrecedence(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)

	combineMode := models.InstCombineUniqueTripCommodityPrecedence
	client := models.Client{
		ClientID:    777,
		Nama:        "PT Emas Antam Precedence Test",
		BillToName:  "PT Emas Antam Precedence Test",
		Kurs:        models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross, InstCombine: &combineMode}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	floatPtr := func(f float64) *float64 { return &f }
	vat1_1 := models.VatType1_1
	vat11 := models.VatType11

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-AIR-PRECEDENCE/2026",
		ShippingMethod: "Air Cargo",
		Commodity:      models.StringArray{"Gold", "Gold Coin", "Silver"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "CGK - DPS (Air Cargo)",
				RouteType:       models.RouteDomestic,
				CarrierCode:     "Air Cargo",
				OriginName:      "Jakarta",
				DestinationName: "Denpasar",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						RateAmount:   floatPtr(2212005.0),
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						IsIncludeVAT: &vat1_1,
						SortOrder:    1,
					},
					{
						ChargeName:   "Insurance Base",
						RateAmount:   floatPtr(0.0093),
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerValue,
						IsIncludeVAT: &vat11,
						SortOrder:    2,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	sDate := time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
	dDate := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)

	// Act 1: Gold Coin on Flight 1 (First Gold)
	act1 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "AIR-01-GOLD1",
		Category:      "Gold Coin", // rank 15
		Method:        "Air Cargo",
		FromLocation:  "Jakarta",
		ToLocation:    "Denpasar",
		StartDate:     &sDate,
		DueDate:       &dDate,
		CurAmount:     "IDR 1,000,000,000",
	}
	require.NoError(t, dbInstance.DB.Create(&act1).Error)

	// Act 2: Gold Coin on Flight 1 (Second Gold)
	act2 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "AIR-02-GOLD2",
		Category:      "Gold Coin", // rank 15
		Method:        "Air Cargo",
		FromLocation:  "Jakarta",
		ToLocation:    "Denpasar",
		StartDate:     &sDate,
		DueDate:       &dDate,
		CurAmount:     "IDR 2,000,000,000",
	}
	require.NoError(t, dbInstance.DB.Create(&act2).Error)

	// Act 3: Silver on Flight 1 (Lower precedence)
	act3 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "AIR-03-SILVER",
		Category:      "Silver", // rank 32
		Method:        "Air Cargo",
		FromLocation:  "Jakarta",
		ToLocation:    "Denpasar",
		StartDate:     &sDate,
		DueDate:       &dDate,
		CurAmount:     "IDR 500,000,000",
	}
	require.NoError(t, dbInstance.DB.Create(&act3).Error)

	// Act 4: Silver flying alone on Flight 2 (different dates -> retains Base Charge)
	sDate2 := time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC)
	dDate2 := time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC)
	act4 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "AIR-04-SILVER-SOLO",
		Category:      "Silver",
		Method:        "Air Cargo",
		FromLocation:  "Jakarta",
		ToLocation:    "Denpasar",
		StartDate:     &sDate2,
		DueDate:       &dDate2,
		CurAmount:     "IDR 300,000,000",
	}
	require.NoError(t, dbInstance.DB.Create(&act4).Error)

	filter := models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-09-01",
		DueDate:   "2026-09-30",
		ViewMode:  "idr",
	}

	res, err := svc.Generate(ctx, filter)
	require.NoError(t, err)
	require.Len(t, res.Rows, 4)

	rowMap := make(map[string]models.ProformaActivityRow)
	for _, r := range res.Rows {
		rowMap[r.InstructionNo] = r
	}

	// Flight 1 Verification:
	// Act 1 (earliest Gold): Base Charge = 2,212,005! Insurance = 1,000,000,000 * 0.0093% = 93,000
	r1 := rowMap["AIR-01-GOLD1"]
	assert.Equal(t, 2212005.0, r1.Charges["Base Charge"])
	assert.Equal(t, 93000.0, r1.Charges["Insurance Base"])

	// Act 2 (second Gold): Base Charge = 0! Insurance = 2,000,000,000 * 0.0093% = 186,000
	r2 := rowMap["AIR-02-GOLD2"]
	assert.Equal(t, 0.0, r2.Charges["Base Charge"])
	assert.Equal(t, 186000.0, r2.Charges["Insurance Base"])

	// Act 3 (Silver): Base Charge = 0! Insurance = 500,000,000 * 0.0093% = 46,500
	r3 := rowMap["AIR-03-SILVER"]
	assert.Equal(t, 0.0, r3.Charges["Base Charge"])
	assert.Equal(t, 46500.0, r3.Charges["Insurance Base"])

	// Flight 2 Verification:
	// Act 4 (Silver flying alone): Base Charge = 2,212,005! Insurance = 300,000,000 * 0.0093% = 27,900
	r4 := rowMap["AIR-04-SILVER-SOLO"]
	assert.Equal(t, 2212005.0, r4.Charges["Base Charge"])
	assert.Equal(t, 27900.0, r4.Charges["Insurance Base"])
}

func TestProformaService_InvoicedActivities_LoadFromInvoiceDetails(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama:       "PT Invoiced Test Client",
		Kurs:       models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	quotation := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QUO/INV/TEST/2026",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold Bars"},
		Status:         models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "CGK -> SUB",
				RouteType:       models.RouteDomestic,
				OriginName:      "CGK",
				DestinationName: "SUB",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						ChargeMatrix: models.ChargeMatrixPerShipment,
						ChargeDenom:  models.ChargeDenomIDR,
						RateAmount:   floatPtr(1000000.0),
						IsIncludeVAT: vatPtr(models.VatType1_1),
						SortOrder:    1,
					},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&quotation).Error)

	startDate1 := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	dueDate1 := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)
	act1 := models.Activity{
		InstructionNo:     "INS-INV-001",
		ClientID:          &client.ClientID,
		QuotationClientID: &client.ClientID,
		Client:            client.Nama,
		FromLocation:      "CGK",
		ToLocation:        "SUB",
		Shipment:          "Domestic",
		StartDate:         &startDate1,
		DueDate:           &dueDate1,
		WeightGross:       10,
		Category:          "Gold Bars",
	}
	require.NoError(t, dbInstance.DB.Create(&act1).Error)

	startDate2 := time.Date(2026, 6, 3, 0, 0, 0, 0, time.UTC)
	dueDate2 := time.Date(2026, 6, 4, 0, 0, 0, 0, time.UTC)
	act2 := models.Activity{
		InstructionNo:     "INS-INV-002",
		ClientID:          &client.ClientID,
		QuotationClientID: &client.ClientID,
		Client:            client.Nama,
		FromLocation:      "CGK",
		ToLocation:        "SUB",
		Shipment:          "Domestic",
		StartDate:         &startDate2,
		DueDate:           &dueDate2,
		WeightGross:       15,
		Category:          "Gold Bars",
	}
	require.NoError(t, dbInstance.DB.Create(&act2).Error)

	// Create an active invoice + invoice_details for act1 with distinct frozen values
	invoice := models.Invoice{
		InvoiceNumber:   "INV/2026/06/999",
		Period:          "Juni 2026",
		ClientID:        &client.ClientID,
		ClientName:      &client.Nama,
		Currency:        "IDR",
		ExchangeRate:    16500,
		Charges:         []byte("{}"),
		SubtotalNoVAT:   0,
		SubtotalVAT1_1:  888888,
		TotalVAT:        math.Ceil(888888 * 0.011),
		GrandTotal:      888888 + math.Ceil(888888*0.011),
		TotalActivities: 1,
	}
	require.NoError(t, dbInstance.DB.Create(&invoice).Error)

	invDetail := models.InvoiceDetail{
		InvoiceID:        invoice.ID,
		ActivityID:       &act1.ID,
		InstructionNo:    act1.InstructionNo,
		Client:           act1.Client,
		FromLocation:     act1.FromLocation,
		ToLocation:       act1.ToLocation,
		Charges:          []byte(`{"Base Charge": 888888, "currency": "IDR", "value": 0}`),
		VATType:          "vat_1_1",
		Currency:         "IDR",
		SubtotalVAT1_1:   888888,
		Total:            888888,
		TotalIDR:         888888,
		ChargeableWeight: 10,
	}
	require.NoError(t, dbInstance.DB.Create(&invDetail).Error)

	// Test 1: Fetch with InvoiceStatus == "all"
	resAll, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:      &client.ClientID,
		StartDate:     "2026-06-01",
		DueDate:       "2026-06-30",
		InvoiceStatus: "all",
	})
	require.NoError(t, err)
	assert.True(t, resAll.HasInvoiced)
	assert.Equal(t, 1, resAll.InvoicedCount)
	assert.Equal(t, 1, resAll.UninvoicedCount)
	require.Len(t, resAll.Rows, 2)

	rowMap := make(map[string]models.ProformaActivityRow)
	for _, r := range resAll.Rows {
		rowMap[r.InstructionNo] = r
	}

	// Invoiced row: must have frozen charge 888888, IsInvoiced == true, and InvoiceNumber == "INV/2026/06/999"
	invRow := rowMap["INS-INV-001"]
	assert.True(t, invRow.IsInvoiced)
	assert.Equal(t, "INV/2026/06/999", invRow.InvoiceNumber)
	assert.Equal(t, 888888.0, invRow.Charges["Base Charge"])
	assert.Equal(t, 888888.0, invRow.Total)

	// Uninvoiced row: must have dynamic quotation calculation 1000000, IsInvoiced == false
	uninvRow := rowMap["INS-INV-002"]
	assert.False(t, uninvRow.IsInvoiced)
	assert.Equal(t, "", uninvRow.InvoiceNumber)
	assert.Equal(t, 1000000.0, uninvRow.Charges["Base Charge"])

	// Test 2: Fetch with InvoiceStatus == "uninvoiced"
	resUninv, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:      &client.ClientID,
		StartDate:     "2026-06-01",
		DueDate:       "2026-06-30",
		InvoiceStatus: "uninvoiced",
	})
	require.NoError(t, err)
	assert.True(t, resUninv.HasInvoiced)
	assert.Equal(t, 1, resUninv.InvoicedCount)
	assert.Equal(t, 1, resUninv.UninvoicedCount)
	require.Len(t, resUninv.Rows, 1)
	assert.Equal(t, "INS-INV-002", resUninv.Rows[0].InstructionNo)

	// Test 3: Fetch with InvoiceStatus == "invoiced"
	resInvOnly, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:      &client.ClientID,
		StartDate:     "2026-06-01",
		DueDate:       "2026-06-30",
		InvoiceStatus: "invoiced",
	})
	require.NoError(t, err)
	assert.True(t, resInvOnly.HasInvoiced)
	assert.Equal(t, 1, resInvOnly.InvoicedCount)
	assert.Equal(t, 1, resInvOnly.UninvoicedCount)
	require.Len(t, resInvOnly.Rows, 1)
	assert.Equal(t, "INS-INV-001", resInvOnly.Rows[0].InstructionNo)
	assert.Equal(t, 888888.0, resInvOnly.Rows[0].Charges["Base Charge"])

	// Test 4: Export Excel with InvoiceStatus == "all"
	excelBytes, filename, err := svc.GenerateExcel(ctx, models.ProformaFilter{
		ClientID:      &client.ClientID,
		StartDate:     "2026-06-01",
		DueDate:       "2026-06-30",
		InvoiceStatus: "all",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, excelBytes)
	assert.NotEmpty(t, filename)

	f, err := excelize.OpenReader(bytes.NewReader(excelBytes))
	require.NoError(t, err)
	defer f.Close()

	excelRows, err := f.GetRows("Proforma Invoice")
	require.NoError(t, err)
	var foundInv1, foundInv2 bool
	for _, row := range excelRows {
		for _, cell := range row {
			if strings.Contains(cell, "INS-INV-001") {
				foundInv1 = true
			}
			if strings.Contains(cell, "INS-INV-002") {
				foundInv2 = true
			}
		}
	}
	assert.True(t, foundInv1, "Invoiced instruction INS-INV-001 should appear in Excel")
	assert.True(t, foundInv2, "Uninvoiced instruction INS-INV-002 should appear in Excel")

	// Test 5: Export Excel with InvoiceStatus == "uninvoiced"
	excelBytesUninv, _, err := svc.GenerateExcel(ctx, models.ProformaFilter{
		ClientID:      &client.ClientID,
		StartDate:     "2026-06-01",
		DueDate:       "2026-06-30",
		InvoiceStatus: "uninvoiced",
	})
	require.NoError(t, err)
	fUninv, err := excelize.OpenReader(bytes.NewReader(excelBytesUninv))
	require.NoError(t, err)
	defer fUninv.Close()

	excelRowsUninv, err := fUninv.GetRows("Proforma Invoice")
	require.NoError(t, err)
	var foundInUninv1, foundInUninv2 bool
	for _, row := range excelRowsUninv {
		for _, cell := range row {
			if strings.Contains(cell, "INS-INV-001") {
				foundInUninv1 = true
			}
			if strings.Contains(cell, "INS-INV-002") {
				foundInUninv2 = true
			}
		}
	}
	assert.False(t, foundInUninv1, "Invoiced instruction INS-INV-001 must NOT appear in Uninvoiced Excel")
	assert.True(t, foundInUninv2, "Uninvoiced instruction INS-INV-002 must appear in Uninvoiced Excel")

	// Test 6: Export Excel with InvoiceStatus == "invoiced"
	excelBytesInv, _, err := svc.GenerateExcel(ctx, models.ProformaFilter{
		ClientID:      &client.ClientID,
		StartDate:     "2026-06-01",
		DueDate:       "2026-06-30",
		InvoiceStatus: "invoiced",
	})
	require.NoError(t, err)
	fInv, err := excelize.OpenReader(bytes.NewReader(excelBytesInv))
	require.NoError(t, err)
	defer fInv.Close()

	excelRowsInv, err := fInv.GetRows("Proforma Invoice")
	require.NoError(t, err)
	var foundInInv1, foundInInv2 bool
	for _, row := range excelRowsInv {
		for _, cell := range row {
			if strings.Contains(cell, "INS-INV-001") {
				foundInInv1 = true
			}
			if strings.Contains(cell, "INS-INV-002") {
				foundInInv2 = true
			}
		}
	}
	assert.True(t, foundInInv1, "Invoiced instruction INS-INV-001 must appear in Invoiced Excel")
	assert.False(t, foundInInv2, "Uninvoiced instruction INS-INV-002 must NOT appear in Invoiced Excel")
}

func TestProformaService_AWBPrefixCarrierMatching(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewProformaService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama:       "PT AWB Unit Test",
		Kurs:       models.KursKMK,
		Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	acceptedNew := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	q := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QUO-AWB-UNIT-01",
		ShippingMethod: "Air International",
		Commodity:      models.StringArray{"Gold Bars"},
		Status:         models.QuotationStatusAccepted,
		AcceptedDate:   &acceptedNew,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Singapore (SQ)",
				RouteType:       models.RouteExport,
				CarrierCode:     "SQ",
				OriginName:      "Jakarta",
				DestinationName: "Singapore",
				PricingItems: []models.QuotationPricingItem{
					{ChargeName: "Base", ChargeMatrix: models.ChargeMatrixPerShipment, ChargeDenom: models.ChargeDenomUSD, RateAmount: floatPtr(100)},
				},
			},
			{
				RouteName:       "Jakarta - Singapore (Air Cargo)",
				RouteType:       models.RouteExport,
				CarrierCode:     "Air Cargo",
				OriginName:      "Jakarta",
				DestinationName: "Singapore",
				PricingItems: []models.QuotationPricingItem{
					{ChargeName: "Base", ChargeMatrix: models.ChargeMatrixPerShipment, ChargeDenom: models.ChargeDenomUSD, RateAmount: floatPtr(200)},
				},
			},
		},
	}
	require.NoError(t, dbInstance.DB.Create(&q).Error)

	actDate := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	acts := []models.Activity{
		// 618 -> prefers SQ over Air Cargo
		{ClientID: &client.ClientID, QuotationClientID: &client.ClientID, Client: client.Nama, InstructionNo: "ACT-618", Category: "Gold Bars", FromLocation: "Jakarta", ToLocation: "Singapore", Shipment: "Export", Method: "Air Cargo", AWBSMU: "618-12345678", StartDate: &actDate, DueDate: &actDate, WeightGross: 10},
		// 235 -> TK not found, falls back to Method ('Air Cargo')
		{ClientID: &client.ClientID, QuotationClientID: &client.ClientID, Client: client.Nama, InstructionNo: "ACT-235", Category: "Gold Bars", FromLocation: "Jakarta", ToLocation: "Singapore", Shipment: "Export", Method: "Air Cargo", AWBSMU: "235-12345678", StartDate: &actDate, DueDate: &actDate, WeightGross: 10},
	}
	for i := range acts {
		require.NoError(t, dbInstance.DB.Create(&acts[i]).Error)
	}

	res, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:  &client.ClientID,
		StartDate: "2026-07-01",
		DueDate:   "2026-07-31",
		Shipment:  "export",
	})
	require.NoError(t, err)
	require.Len(t, res.Rows, 2)

	rowByInst := make(map[string]string, 2)
	for _, r := range res.Rows {
		rowByInst[r.InstructionNo] = r.MatchedRouteName
	}
	assert.Equal(t, "Jakarta - Singapore (SQ)", rowByInst["ACT-618"])
	assert.Equal(t, "Jakarta - Singapore (Air Cargo)", rowByInst["ACT-235"])
}



