package services_test

import (
	"logistic_bgs/apps/server/services"
	"context"
	"encoding/json"
	"testing"
	"time"

	"logistic_bgs/apps/server/dtos"
	"logistic_bgs/apps/server/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInvoiceService_GenerateFromProforma_Success(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)

	// Seed client
	client := models.Client{
		Nama:       "PT. Antam Tbk",
		NPWP:       "01.000.111.2-333.000",
		Kurs:       models.KursKMK,
		Alamat:     "Jakarta",
		Shipments:  []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet}},
		ModifiedBy: "admin",
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&client).Error)

	// Seed quotation with route and pricing item
	validityDate := time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC)
	quotation := models.Quotation{
		QuotationNo:  "QUO-2026-ANTAM-001",
		ClientID:     &client.ClientID,
		ClientName:   client.Nama,
		Commodity:    models.StringArray{"Gold Bars"},
		ValidityDate: models.DateOnlyPtr(validityDate),
		Status:       "Accepted",
		ModifiedBy:   "admin",
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&quotation).Error)

	route := models.QuotationRoute{
		QuotationID:     quotation.QuotationID,
		RouteName:       "Jakarta - Surabaya",
		RouteType:       models.RouteDomestic,
		OriginName:      "Jakarta",
		DestinationName: "Surabaya",
		Viseverse:       true,
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&route).Error)

	rateAmt := 500000.0
	pricingItem := models.QuotationPricingItem{
		RouteID:      route.RouteID,
		ChargeName:   "Handling Fee",
		ChargeMatrix: models.ChargeMatrixPerShipment,
		ChargeDenom:  models.ChargeDenomIDR,
		RateAmount:   &rateAmt,
		IsIncludeVAT: nil,
		SortOrder:    1,
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&pricingItem).Error)

	// Seed 2 cargo activities
	startDate := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	dueDate1 := time.Date(2026, 6, 5, 10, 0, 0, 0, time.UTC)
	dueDate2 := time.Date(2026, 6, 8, 10, 0, 0, 0, time.UTC)
	uomKg := models.ActivityUoMKg

	act1 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-INV-001",
		ORNumber:      "OR-001",
		Category:      "Gold Bars",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "domestic",
		WeightNetto:   50.0,
		WeightGross:   55.0,
		UoM:           &uomKg,
		StartDate:     &startDate,
		DueDate:       &dueDate1,
		BillTo1:       "Antam Pusat",
		BillTo2:       "Antam Finance",
		AWBSMU:        "AWB-111",
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&act1).Error)

	act2 := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "CGO-INV-002",
		ORNumber:      "OR-002",
		Category:      "Gold Bars",
		FromLocation:  "Jakarta",
		ToLocation:    "Surabaya",
		Shipment:      "domestic",
		WeightNetto:   80.0,
		WeightGross:   85.0,
		UoM:           &uomKg,
		StartDate:     &startDate,
		DueDate:       &dueDate2,
		BillTo1:       "Antam Cabang",
		AWBSMU:        "AWB-222",
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&act2).Error)

	proformaService := services.NewProformaService(dbInstance)
	invoiceService := services.NewInvoiceService(dbInstance, proformaService)

	// User selects act1 only to freeze into invoice
	req := dtos.GenerateInvoiceRequest{
		InvoiceNumber: "INV-2026-06-001",
		Period:        "Juni 2026",
		ClientID:      &client.ClientID,
		ClientName:    &client.Nama,
		StartDate:     "2026-06-01",
		DueDate:       "2026-06-30",
		Shipment:      "domestic",
		ActivityIDs:   []uint{act1.ID},
	}

	invoice, err := invoiceService.GenerateFromProforma(ctx, req, "test-user")
	require.NoError(t, err)
	assert.NotZero(t, invoice.ID)
	assert.Equal(t, "INV-2026-06-001", invoice.InvoiceNumber)
	assert.Equal(t, "Juni 2026", invoice.Period)
	assert.Equal(t, 1, invoice.TotalActivities)
	assert.Equal(t, 500000.0, invoice.SubtotalNoVAT)
	assert.Equal(t, 500000.0, invoice.GrandTotal)
	assert.NotNil(t, invoice.ModifiedBy)
	assert.Equal(t, "test-user", *invoice.ModifiedBy)
	assert.NotNil(t, invoice.ClientID)
	assert.Equal(t, client.ClientID, *invoice.ClientID)
	assert.NotNil(t, invoice.ClientName)
	assert.Equal(t, client.Nama, *invoice.ClientName)
	assert.NotNil(t, invoice.BillToID)
	assert.Equal(t, client.ClientID, *invoice.BillToID)
	assert.Equal(t, client.Nama, invoice.BillTo)

	// Verify frozen details
	require.Len(t, invoice.Details, 1)
	detail := invoice.Details[0]
	assert.Equal(t, act1.ID, *detail.ActivityID)
	assert.Equal(t, "CGO-INV-001", detail.InstructionNo)
	assert.Equal(t, "Antam Pusat", detail.BillTo1)
	assert.Equal(t, "Antam Finance", detail.BillTo2)
	assert.Equal(t, "AWB-111", detail.AWBSMU)
	assert.Equal(t, 500000.0, detail.Total)
	assert.NotEmpty(t, detail.Charges)
	require.NotNil(t, detail.QuotationID)
	assert.Equal(t, quotation.QuotationID, *detail.QuotationID)
	require.NotNil(t, detail.QuotationRouteID)
	assert.Equal(t, route.RouteID, *detail.QuotationRouteID)

	// Verify unmarshalling frozen charges
	var detailCharges map[string]any
	require.NoError(t, json.Unmarshal(detail.Charges, &detailCharges))
	assert.Contains(t, detailCharges, "Handling Fee")

	// Verify duplicate invoice number rejection
	_, errDup := invoiceService.GenerateFromProforma(ctx, req, "test-user")
	assert.ErrorIs(t, errDup, services.ErrInvoiceNumberExists)

	// Verify that already invoiced activity cannot be re-invoiced in a new invoice
	req2 := req
	req2.InvoiceNumber = "INV-2026-06-002"
	_, errAlreadyInvoiced := invoiceService.GenerateFromProforma(ctx, req2, "test-user")
	assert.Error(t, errAlreadyInvoiced)
	assert.Contains(t, errAlreadyInvoiced.Error(), "already included in active invoice")

	// Test GetByID
	fetched, err := invoiceService.GetByID(ctx, invoice.ID)
	require.NoError(t, err)
	assert.Equal(t, invoice.InvoiceNumber, fetched.InvoiceNumber)
	assert.Len(t, fetched.Details, 1)

	// Test List
	listResult, err := invoiceService.List(ctx, dtos.InvoiceFilter{
		InvoiceNumber: "INV-2026",
		Period:        "Juni 2026",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), listResult.Total)
	assert.Equal(t, "INV-2026-06-001", listResult.Data[0].InvoiceNumber)

	// Test Delete
	err = invoiceService.Delete(ctx, invoice.ID, "test-user")
	require.NoError(t, err)

	_, errNotFound := invoiceService.GetByID(ctx, invoice.ID)
	assert.ErrorIs(t, errNotFound, services.ErrInvoiceNotFound)

	// Verify details were soft-deleted
	var detailsCount int64
	dbInstance.DB.WithContext(ctx).Model(&models.InvoiceDetail{}).Where("invoice_id = ?", invoice.ID).Count(&detailsCount)
	assert.Zero(t, detailsCount)
}

func TestInvoiceService_ValidationFailures(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	proformaService := services.NewProformaService(dbInstance)
	invoiceService := services.NewInvoiceService(dbInstance, proformaService)

	// 1. Missing invoice number
	_, err := invoiceService.GenerateFromProforma(ctx, dtos.GenerateInvoiceRequest{
		Period:      "Juni 2026",
		ActivityIDs: []uint{1},
	}, "user")
	assert.Error(t, err)

	// 2. Missing period
	_, err = invoiceService.GenerateFromProforma(ctx, dtos.GenerateInvoiceRequest{
		InvoiceNumber: "INV-001",
		ActivityIDs:   []uint{1},
	}, "user")
	assert.Error(t, err)

	// 3. No activities
	_, err = invoiceService.GenerateFromProforma(ctx, dtos.GenerateInvoiceRequest{
		InvoiceNumber: "INV-001",
		Period:        "Juni 2026",
		ActivityIDs:   []uint{},
	}, "user")
	assert.ErrorIs(t, err, services.ErrInvoiceNoActivities)
}

func TestInvoiceService_ErrInvoiceNegativeGrandTotal(t *testing.T) {
	assert.Equal(t, "invoice grand total must be strictly non-negative", services.ErrInvoiceNegativeGrandTotal.Error())
}

func TestInvoiceService_GenerateFromProforma_NoClientDefault(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)

	// Seed client for Bill To entity
	billToClient := models.Client{
		Nama:       "PT. Pihak Pembayar",
		NPWP:       "01.222.333.4-555.000",
		Kurs:       models.KursKMK,
		Alamat:     "Jakarta Pusat",
		Shipments:  []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet}},
		ModifiedBy: "admin",
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&billToClient).Error)

	// Seed quotation for the bill to entity
	validityDate := time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC)
	quotation := models.Quotation{
		QuotationNo:  "QUO-2026-BILLTO-001",
		ClientID:     &billToClient.ClientID,
		ClientName:   billToClient.Nama,
		ValidityDate: models.DateOnlyPtr(validityDate),
		Status:       "Accepted",
		ModifiedBy:   "admin",
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&quotation).Error)

	route := models.QuotationRoute{
		QuotationID:     quotation.QuotationID,
		RouteName:       "Jakarta - Bali",
		RouteType:       models.RouteDomestic,
		OriginName:      "Jakarta",
		DestinationName: "Bali",
		Viseverse:       true,
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&route).Error)

	rateAmt := 750000.0
	pricingItem := models.QuotationPricingItem{
		RouteID:      route.RouteID,
		ChargeName:   "Base Charge",
		ChargeMatrix: models.ChargeMatrixPerShipment,
		ChargeDenom:  models.ChargeDenomIDR,
		RateAmount:   &rateAmt,
		SortOrder:    1,
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&pricingItem).Error)

	startDate := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	dueDate := time.Date(2026, 6, 5, 10, 0, 0, 0, time.UTC)
	uomKg := models.ActivityUoMKg

	act := models.Activity{
		InstructionNo: "CGO-NOCLIENT-001",
		FromLocation:  "Jakarta",
		ToLocation:    "Bali",
		Shipment:      "domestic",
		WeightNetto:   10.0,
		WeightGross:   12.0,
		UoM:           &uomKg,
		StartDate:     &startDate,
		DueDate:       &dueDate,
		BillTo1:       billToClient.Nama,
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&act).Error)

	proformaService := services.NewProformaService(dbInstance)
	invoiceService := services.NewInvoiceService(dbInstance, proformaService)

	// No client_id and no client_name provided in request
	req := dtos.GenerateInvoiceRequest{
		InvoiceNumber: "INV-NOCLIENT-001",
		Period:        "Juni 2026",
		BillTo1:       billToClient.Nama,
		StartDate:     "2026-06-01",
		DueDate:       "2026-06-30",
		Shipment:      "domestic",
		ActivityIDs:   []uint{act.ID},
	}

	invoice, err := invoiceService.GenerateFromProforma(ctx, req, "admin")
	require.NoError(t, err)
	assert.NotZero(t, invoice.ID)
	assert.Equal(t, "INV-NOCLIENT-001", invoice.InvoiceNumber)
	// ClientID and ClientName must be NIL by default when not specified
	assert.Nil(t, invoice.ClientID, "client_id must be nil when no client is specified")
	assert.Nil(t, invoice.ClientName, "client_name must be nil when no client is specified")
	// BillTo and BillToID must be populated
	assert.Equal(t, billToClient.Nama, invoice.BillTo)
	assert.NotNil(t, invoice.BillToID)
	assert.Equal(t, billToClient.ClientID, *invoice.BillToID)
}
