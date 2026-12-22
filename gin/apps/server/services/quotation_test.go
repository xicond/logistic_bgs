package services_test

import (
	"logistic_bgs/apps/server/services"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"logistic_bgs/apps/server/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

func TestQuotationService_CRUD(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	// 1. Create a client first
	client := models.Client{
		Nama: "PT Amman Mineral Nusa Tenggara",
		Kurs: models.KursKMK,
		NPWP: "01.234.567.8-901.000",
	}
	if err := dbInstance.DB.Create(&client).Error; err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	rateAmountBase := 3000.0
	rateAmountFreight := 10.55
	rateAmountInsurance := 0.005
	validityDate := time.Now().AddDate(0, 1, 0)

	// 2. Create Quotation (Domestic Silver)
	q1 := models.Quotation{
		ClientID:          &client.ClientID,
		ClientName:        client.Nama,
		QuotationNo:       "449/COM-DOM/III2025/AMNT",
		ShippingMethod:    "Air Domestic",
		Commodity:         models.StringArray{"Silver"},
		QuotationValidity: "20th May 2025",
		ValidityDate:      models.DateOnlyPtr(validityDate),
		Remark:            "Initial Note Reference",
		Status:            "Draft",
		CreatedBy:         "admin",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Shipment by Air (Seaplane + Garuda) From Benete-Lombok/Bali-Jakarta/Surabaya",
				CarrierCode:     "GA",
				RouteType:       models.RouteDomestic,
				OriginName:      "Benete",
				DestinationName: "Jakarta/Surabaya",
				SortOrder:       1,
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base price (per shipment)",
						RateAmount:   &rateAmountBase,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						SortOrder:    1,
					},
					{
						ChargeName:   "Airfreight/kg",
						RateAmount:   &rateAmountFreight,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						SortOrder:    2,
					},
					{
						ChargeName:   "Secure Transport Asuransi",
						RateAmount:   &rateAmountInsurance,
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPerValue,
						SortOrder:    3,
					},
				},
			},
		},
	}

	if err := svc.Create(ctx, &q1); err != nil {
		t.Fatalf("Failed to create quotation: %v", err)
	}

	if q1.QuotationID == 0 {
		t.Fatalf("Expected generated QuotationID, got 0")
	}

	// 3. GetByID
	fetched, err := svc.GetByID(ctx, q1.QuotationID)
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if fetched.QuotationNo != "449/COM-DOM/III2025/AMNT" {
		t.Errorf("Expected QuotationNo '449/COM-DOM/III2025/AMNT', got '%s'", fetched.QuotationNo)
	}
	if fetched.ClientName != client.Nama {
		t.Errorf("Expected ClientName '%s', got '%s'", client.Nama, fetched.ClientName)
	}
	if fetched.Remark != "Initial Note Reference" {
		t.Errorf("Expected Remark 'Initial Note Reference', got '%s'", fetched.Remark)
	}
	if len(fetched.Routes) != 1 {
		t.Fatalf("Expected 1 route, got %d", len(fetched.Routes))
	}
	if len(fetched.Routes[0].PricingItems) != 3 {
		t.Fatalf("Expected 3 pricing items, got %d", len(fetched.Routes[0].PricingItems))
	}

	// 4. GetByQuotationNo
	byNo, err := svc.GetByQuotationNo(ctx, "449/COM-DOM/III2025/AMNT")
	if err != nil {
		t.Fatalf("GetByQuotationNo failed: %v", err)
	}
	if byNo.QuotationID != q1.QuotationID {
		t.Errorf("Expected QuotationID %d, got %d", q1.QuotationID, byNo.QuotationID)
	}

	// 5. List with filtering
	listRes, err := svc.List(ctx, models.QuotationFilter{
		Search:         "449/COM",
		ShippingMethod: "Air Domestic",
		Page:           1,
		Limit:          10,
	})
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if listRes.Total != 1 || len(listRes.Data) != 1 {
		t.Fatalf("Expected total 1, got total=%d data=%d", listRes.Total, len(listRes.Data))
	}

	// 6. Update Quotation
	newStatus := "Issued"
	updated, err := svc.Update(ctx, q1.QuotationID, &models.Quotation{
		Status: newStatus,
		Remark: "Updated Note Reference",
	}, "editor_user")
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.Status != "Issued" {
		t.Errorf("Expected status 'Issued', got '%s'", updated.Status)
	}
	if updated.Remark != "Updated Note Reference" {
		t.Errorf("Expected Remark 'Updated Note Reference', got '%s'", updated.Remark)
	}
	if updated.ModifiedBy != "editor_user" {
		t.Errorf("Expected ModifiedBy 'editor_user', got '%s'", updated.ModifiedBy)
	}

	// 6b. Search by Remark
	searchRemarkRes, err := svc.List(ctx, models.QuotationFilter{
		Search: "Updated Note",
		Page:   1,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("List by remark failed: %v", err)
	}
	if searchRemarkRes.Total != 1 {
		t.Errorf("Expected 1 result searching by remark, got %d", searchRemarkRes.Total)
	}

	// 7. Deleting Quotation in Issued status must be rejected
	if err := svc.Delete(ctx, q1.QuotationID, "admin"); !errors.Is(err, services.ErrQuotationLocked) {
		t.Fatalf("Expected ErrQuotationLocked on deleting Issued quotation, got: %v", err)
	}

	// 7b. Deleting Quotation in Draft status must succeed
	qDraftTest := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "BGS/QUO/TEST/DRAFT-DEL",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Silver"},
		Status:         "Draft",
	}
	if err := svc.Create(ctx, &qDraftTest); err != nil {
		t.Fatalf("Failed to create draft quotation: %v", err)
	}
	if err := svc.Delete(ctx, qDraftTest.QuotationID, "admin"); err != nil {
		t.Fatalf("Delete draft failed: %v", err)
	}

	// Verify not found after delete
	_, err = svc.GetByID(ctx, qDraftTest.QuotationID)
	if !errors.Is(err, services.ErrQuotationNotFound) {
		t.Errorf("Expected ErrQuotationNotFound after delete, got: %v", err)
	}
}

func TestQuotationService_DuplicateQuotationNo(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	client := models.Client{Nama: "Client Dup", Kurs: models.KursKMK}
	dbInstance.DB.Create(&client)

	q1 := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-DUP-001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Silver"},
	}
	if err := svc.Create(ctx, &q1); err != nil {
		t.Fatalf("Failed to create first quotation: %v", err)
	}

	q2 := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-DUP-001",
		ShippingMethod: "Air International",
		Commodity:      models.StringArray{"Gold"},
	}
	err := svc.Create(ctx, &q2)
	if !errors.Is(err, services.ErrQuotationNoTaken) {
		t.Fatalf("Expected ErrQuotationNoTaken, got: %v", err)
	}
}

func TestQuotationService_ListByClient(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	clientA := models.Client{Nama: "Client A", Kurs: models.KursKMK}
	clientB := models.Client{Nama: "Client B", Kurs: models.KursKMK}
	dbInstance.DB.Create(&clientA)
	dbInstance.DB.Create(&clientB)

	// Create 2 quotations for Client A, 1 for Client B
	svc.Create(ctx, &models.Quotation{
		ClientID:       &clientA.ClientID,
		ClientName:     clientA.Nama,
		QuotationNo:    "QUO-A-001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Silver"},
	})
	svc.Create(ctx, &models.Quotation{
		ClientID:       &clientA.ClientID,
		ClientName:     clientA.Nama,
		QuotationNo:    "QUO-A-002",
		ShippingMethod: "Air International",
		Commodity:      models.StringArray{"Gold"},
	})
	svc.Create(ctx, &models.Quotation{
		ClientID:       &clientB.ClientID,
		ClientName:     clientB.Nama,
		QuotationNo:    "QUO-B-001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Silver"},
	})

	listA, err := svc.ListByClient(ctx, clientA.ClientID)
	if err != nil {
		t.Fatalf("ListByClient(A) failed: %v", err)
	}
	if len(listA) != 2 {
		t.Errorf("Expected 2 quotations for Client A, got %d", len(listA))
	}

	listB, err := svc.ListByClient(ctx, clientB.ClientID)
	if err != nil {
		t.Fatalf("ListByClient(B) failed: %v", err)
	}
	if len(listB) != 1 {
		t.Errorf("Expected 1 quotation for Client B, got %d", len(listB))
	}
}

func TestQuotationService_ContextCancelled(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	_, err := svc.List(ctx, models.QuotationFilter{})
	if err == nil {
		t.Errorf("Expected error on cancelled context in List, got nil")
	}

	_, err = svc.GetByID(ctx, 1)
	if err == nil {
		t.Errorf("Expected error on cancelled context in GetByID, got nil")
	}

	err = svc.Create(ctx, &models.Quotation{QuotationNo: "Q-TEST"})
	if err == nil {
		t.Errorf("Expected error on cancelled context in Create, got nil")
	}

	_, err = svc.Update(ctx, 1, &models.Quotation{}, "admin")
	if err == nil {
		t.Errorf("Expected error on cancelled context in Update, got nil")
	}

	err = svc.Delete(ctx, 1, "admin")
	if err == nil {
		t.Errorf("Expected error on cancelled context in Delete, got nil")
	}
}

func TestQuotationService_ImportPDF(t *testing.T) {
	t.Skip("skipping PDF import test per user instruction")
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	pdfPath := "/Users/xicond/Workspace/www/logistic_bgs/python/quotation_449.pdf"
	if _, err := os.Stat(pdfPath); os.IsNotExist(err) {
		t.Skip("Sample PDF not found, skipping ImportPDF test")
	}

	imported, err := svc.ImportPDF(ctx, nil, pdfPath, "admin")
	if err != nil {
		t.Fatalf("ImportPDF failed: %v", err)
	}

	if imported.QuotationNo != "449/COM-DOM/III2025/AMNT" {
		t.Errorf("Expected quotation_no '449/COM-DOM/III2025/AMNT', got '%s'", imported.QuotationNo)
	}
	if len(imported.Routes) == 0 {
		t.Fatalf("Expected at least 1 route, got 0")
	}
	if len(imported.Routes[0].PricingItems) == 0 {
		t.Fatalf("Expected pricing items in route, got 0")
	}

	// Re-importing same PDF should replace/update rather than error
	reimported, err := svc.ImportPDF(ctx, imported.ClientID, pdfPath, "admin")
	if err != nil {
		t.Fatalf("Re-importing existing quotation failed: %v", err)
	}
	if reimported.QuotationNo != "449/COM-DOM/III2025/AMNT" {
		t.Errorf("Expected quotation_no '449/COM-DOM/III2025/AMNT', got '%s'", reimported.QuotationNo)
	}
}

func TestQuotationService_ImportPDF_CIMBNiaga(t *testing.T) {
	t.Skip("skipping PDF import test per user instruction")
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	pdfPath := "/Users/xicond/Workspace/www/logistic_bgs/gin/testdata/1178  - Proposal BRINK'S_CIMB Niaga Secure Logistic Valas_2025.PDF"
	if _, err := os.Stat(pdfPath); os.IsNotExist(err) {
		t.Skip("CIMB Niaga Sample PDF not found, skipping test")
	}

	imported, err := svc.ImportPDF(ctx, nil, pdfPath, "admin")
	if err != nil {
		t.Fatalf("ImportPDF for CIMB Niaga failed: %v", err)
	}

	if imported.QuotationNo != "1178/NR/CIMB_SL/XII/2024" {
		t.Errorf("Expected quotation_no '1178/NR/CIMB_SL/XII/2024', got '%s'", imported.QuotationNo)
	}
	if len(imported.Routes) < 30 {
		t.Errorf("Expected at least 30 routes for CIMB Niaga, got %d", len(imported.Routes))
	}
	// Check first route
	r1 := imported.Routes[0]
	if len(r1.PricingItems) < 2 {
		t.Errorf("Expected at least 2 pricing items for route %s, got %d", r1.RouteName, len(r1.PricingItems))
	}
}

func TestQuotationService_IsPercentageValidation(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	// 1. Invalid: ChargeDenom Percent but RateAmount is nil
	q1 := models.Quotation{
		QuotationNo:    "Q-PERC-001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Silver"},
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Benete - Jakarta",
				RouteType:       models.RouteDomestic,
				OriginName:      "Benete",
				DestinationName: "Jakarta",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Insurance",
						RateAmount:   nil,
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPercentageBase,
					},
				},
			},
		},
	}
	if err := svc.Create(ctx, &q1); err == nil {
		t.Fatalf("Expected error when ChargeDenom=Percent and RateAmount=nil, got nil")
	}

	// 2. Invalid: ChargeDenom Percent but RateAmount <= 0
	rateZero := 0.0
	q2 := models.Quotation{
		QuotationNo:    "Q-PERC-002",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Silver"},
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Benete - Jakarta",
				RouteType:       models.RouteDomestic,
				OriginName:      "Benete",
				DestinationName: "Jakarta",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Insurance",
						RateAmount:   &rateZero,
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPercentageBase,
					},
				},
			},
		},
	}
	if err := svc.Create(ctx, &q2); err == nil {
		t.Fatalf("Expected error when ChargeDenom=Percent and RateAmount=0, got nil")
	}

	// 3. Invalid: ChargeDenom Percent but RateAmount > 100
	rateOver := 105.0
	q3 := models.Quotation{
		QuotationNo:    "Q-PERC-003",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Silver"},
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Benete - Jakarta",
				RouteType:       models.RouteDomestic,
				OriginName:      "Benete",
				DestinationName: "Jakarta",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Insurance",
						RateAmount:   &rateOver,
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPercentageBase,
					},
				},
			},
		},
	}
	if err := svc.Create(ctx, &q3); err == nil {
		t.Fatalf("Expected error when ChargeDenom=Percent and RateAmount=105, got nil")
	}

	// 4. Valid: ChargeDenom Percent and 0 < RateAmount <= 100 with Base Charge
	rateValid := 0.01
	rateBase := 5000000.0
	q4 := models.Quotation{
		QuotationNo:    "Q-PERC-004",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Silver"},
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Benete - Jakarta",
				RouteType:       models.RouteDomestic,
				OriginName:      "Benete",
				DestinationName: "Jakarta",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Charge",
						RateAmount:   &rateBase,
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
					},
					{
						ChargeName:   "Insurance",
						RateAmount:   &rateValid,
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPercentageBase,
					},
				},
			},
		},
	}
	if err := svc.Create(ctx, &q4); err != nil {
		t.Fatalf("Expected success when ChargeDenom=Percent and RateAmount=0.01 with Base Charge, got: %v", err)
	}

	// 5. Valid: Secure Transport Asuransi with rate_amount=0.005, ChargeDenom=Percent and Base Charge
	rateAsuransi := 0.005
	q5 := models.Quotation{
		QuotationNo:    "Q-PERC-005",
		ShippingMethod: "Cargo Valas (Door to Door)",
		Commodity:      models.StringArray{"Valas"},
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Lhokseumawe - Medan by Darat",
				RouteType:       models.RouteDomestic,
				OriginName:      "Lhokseumawe",
				DestinationName: "Medan",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Secure Transport Asuransi",
						RateAmount:   &rateAsuransi,
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPercentageBase,
					},
					{
						ChargeName:   "Base Charge",
						RateAmount:   &rateBase,
						ChargeDenom:  models.ChargeDenomIDR,
						ChargeMatrix: models.ChargeMatrixPerShipment,
					},
				},
			},
		},
	}
	if err := svc.Create(ctx, &q5); err != nil {
		t.Fatalf("Expected success when Secure Transport Asuransi rate_amount=0.005 and ChargeDenom=Percent with Base Charge, got: %v", err)
	}
	fetched5, err := svc.GetByID(ctx, q5.QuotationID)
	if err != nil {
		t.Fatalf("Failed to fetch q5: %v", err)
	}
	if len(fetched5.Routes) == 0 || len(fetched5.Routes[0].PricingItems) == 0 {
		t.Fatalf("Expected routes and pricing items in q5")
	}

	// 6. Invalid: route with per_base matrix but missing 'Base Charge'
	q6 := models.Quotation{
		QuotationNo:    "Q-PERC-006",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Silver"},
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Denpasar - Surabaya",
				RouteType:       models.RouteDomestic,
				OriginName:      "Denpasar",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Insurance Only",
						RateAmount:   &rateValid,
						ChargeDenom:  models.ChargeDenomPercent,
						ChargeMatrix: models.ChargeMatrixPercentageBase,
					},
				},
			},
		},
	}
	if err := svc.Create(ctx, &q6); err == nil {
		t.Fatalf("Expected validation error when per_base matrix has no Base Charge, got nil")
	}
	pi5 := fetched5.Routes[0].PricingItems[0]
	if pi5.RateAmount == nil || *pi5.RateAmount != 0.005 {
		t.Fatalf("Expected rate_amount 0.005, got %v", pi5.RateAmount)
	}
	if pi5.ChargeDenom != models.ChargeDenomPercent {
		t.Fatalf("Expected ChargeDenom Percent, got %v", pi5.ChargeDenom)
	}
}

func TestQuotationService_Update_SoftDeletedClient(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	// 1. Create client and quotation
	client := models.Client{
		Nama: "PT Client Soft Delete",
		Kurs: models.KursKMK,
	}
	if err := dbInstance.DB.Create(&client).Error; err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	q := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "Q-SOFT-DEL-001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
	}
	if err := svc.Create(ctx, &q); err != nil {
		t.Fatalf("Failed to create quotation: %v", err)
	}

	// 2. Soft-delete the client
	if err := dbInstance.DB.Delete(&client).Error; err != nil {
		t.Fatalf("Failed to soft-delete client: %v", err)
	}

	// 3. Updating the quotation without changing client should succeed (e.g. updating commodity)
	updatePayload := models.Quotation{
		ClientID:    &client.ClientID,
		ClientName:  client.Nama,
		QuotationNo: q.QuotationNo,
		Commodity:   models.StringArray{"Silver"},
	}
	updated, err := svc.Update(ctx, q.QuotationID, &updatePayload, "admin")
	if err != nil {
		t.Fatalf("Expected updating quotation with unchanged soft-deleted client to succeed, got: %v", err)
	}
	if updated.Commodity.Join(", ") != "Silver" {
		t.Fatalf("Expected commodity 'Silver', got %s", updated.Commodity.Join(", "))
	}
	if updated.ClientID == nil || *updated.ClientID != client.ClientID {
		t.Fatalf("Expected client_id %d, got %v", client.ClientID, updated.ClientID)
	}

	// 4. Updating quotation to a DIFFERENT soft-deleted client should fail
	client2 := models.Client{
		Nama: "PT Second Soft Delete Client",
		Kurs: models.KursKMK,
	}
	if err := dbInstance.DB.Create(&client2).Error; err != nil {
		t.Fatalf("Failed to create client2: %v", err)
	}
	if err := dbInstance.DB.Delete(&client2).Error; err != nil {
		t.Fatalf("Failed to soft-delete client2: %v", err)
	}

	switchPayload := models.Quotation{
		ClientID: &client2.ClientID,
	}
	_, err = svc.Update(ctx, q.QuotationID, &switchPayload, "admin")
	if err == nil {
		t.Fatalf("Expected error when switching to a soft-deleted client, got nil")
	}
	if !errors.Is(err, services.ErrInvalidQuotationData) {
		t.Fatalf("Expected ErrInvalidQuotationData, got: %v", err)
	}
}

func TestQuotationService_TieringValidation(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama: "PT Tiering Test",
		Kurs: models.KursKMK,
	}
	if err := dbInstance.DB.Create(&client).Error; err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	minVal := 10.0
	maxVal := 100.0
	rate := 50.0

	// 1. Success: per_kg with min and max tier
	qPerKg := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-TIER-KG-OK",
		ShippingMethod: "Air",
		Commodity:      models.StringArray{"Gold"},
		Status:         "Draft",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Route 1",
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Airfreight Tier",
						MinValueTier: &minVal,
						MaxValueTier: &maxVal,
						RateAmount:   &rate,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
					},
				},
			},
		},
	}
	if err := svc.Create(ctx, &qPerKg); err != nil {
		t.Fatalf("Expected per_kg tiering to succeed, got: %v", err)
	}

	// 2. Success: per_value with min and max tier
	qPerVal := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-TIER-VAL-OK",
		ShippingMethod: "Air",
		Commodity:      models.StringArray{"Gold"},
		Status:         "Draft",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Route 1",
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Insurance Tier",
						MinValueTier: &minVal,
						MaxValueTier: &maxVal,
						RateAmount:   &rate,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerValue,
					},
				},
			},
		},
	}
	if err := svc.Create(ctx, &qPerVal); err != nil {
		t.Fatalf("Expected per_value tiering to succeed, got: %v", err)
	}

	// 3. Success: per_additional_kg with min_value_tier (progressive)
	qPerAddKg := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-TIER-ADDKG-OK",
		ShippingMethod: "Air",
		Commodity:      models.StringArray{"Gold"},
		Status:         "Draft",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Route 1",
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Additional Weight",
						MinValueTier: &minVal,
						RateAmount:   &rate,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerAdditionalKg,
					},
				},
			},
		},
	}
	if err := svc.Create(ctx, &qPerAddKg); err != nil {
		t.Fatalf("Expected per_additional_kg with min tier to succeed, got: %v", err)
	}

	// 4. Fail: per_additional_kg with max_value_tier
	qPerAddKgMax := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-TIER-ADDKG-FAIL",
		ShippingMethod: "Air",
		Commodity:      models.StringArray{"Gold"},
		Status:         "Draft",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Route 1",
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Additional Weight Invalid Max",
						MinValueTier: &minVal,
						MaxValueTier: &maxVal,
						RateAmount:   &rate,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerAdditionalKg,
					},
				},
			},
		},
	}
	err := svc.Create(ctx, &qPerAddKgMax)
	if err == nil || !errors.Is(err, services.ErrInvalidQuotationData) {
		t.Fatalf("Expected ErrInvalidQuotationData for per_additional_kg with max_value_tier, got: %v", err)
	}

	// 5. Fail: per_shipment with min_value_tier or max_value_tier
	qPerShipmentFail := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-TIER-SHIPMENT-FAIL",
		ShippingMethod: "Air",
		Commodity:      models.StringArray{"Gold"},
		Status:         "Draft",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Route 1",
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Handling Charge invalid tier",
						MinValueTier: &minVal,
						RateAmount:   &rate,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
					},
				},
			},
		},
	}
	err = svc.Create(ctx, &qPerShipmentFail)
	if err == nil || !errors.Is(err, services.ErrInvalidQuotationData) {
		t.Fatalf("Expected ErrInvalidQuotationData for per_shipment with min_value_tier, got: %v", err)
	}

	// 6. Fail: min_value_tier > max_value_tier
	invalidMin := 200.0
	invalidMax := 100.0
	qInvertedTier := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-TIER-INVERTED-FAIL",
		ShippingMethod: "Air",
		Commodity:      models.StringArray{"Gold"},
		Status:         "Draft",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Route 1",
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Airfreight Inverted Tier",
						MinValueTier: &invalidMin,
						MaxValueTier: &invalidMax,
						RateAmount:   &rate,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
					},
				},
			},
		},
	}
	err = svc.Create(ctx, &qInvertedTier)
	if err == nil || !errors.Is(err, services.ErrInvalidQuotationData) {
		t.Fatalf("Expected ErrInvalidQuotationData when min > max tier, got: %v", err)
	}

	// 7. Success: per_shipment with null tier (or 0) succeeds (not tiering)
	zeroTier := 0.0
	qPerShipmentNull := models.Quotation{
		ClientID:       &client.ClientID,
		QuotationNo:    "Q-TIER-SHIPMENT-NULL",
		ShippingMethod: "Air",
		Commodity:      models.StringArray{"Gold"},
		Status:         "Draft",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Route 1",
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Handling Charge Null Tier",
						MinValueTier: nil,
						MaxValueTier: nil,
						RateAmount:   &rate,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
					},
					{
						ChargeName:   "Handling Charge Zero Tier",
						MinValueTier: &zeroTier,
						MaxValueTier: &zeroTier,
						RateAmount:   &rate,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
					},
				},
			},
		},
	}
	if err := svc.Create(ctx, &qPerShipmentNull); err != nil {
		t.Fatalf("Expected per_shipment with null/zero tier to succeed, got: %v", err)
	}
}

func TestQuotationService_ExcelTemplate(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)

	data, filename, err := svc.GenerateExcelTemplate()
	if err != nil {
		t.Fatalf("GenerateExcelTemplate failed: %v", err)
	}
	if filename != "quotation_template.xlsx" {
		t.Errorf("Expected filename quotation_template.xlsx, got %s", filename)
	}
	if len(data) == 0 {
		t.Fatal("Expected non-empty template bytes")
	}

	// Verify valid Excel file
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Failed to open generated Excel template: %v", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) < 2 {
		t.Fatalf("Expected at least 2 sheets, got %v", sheets)
	}

	rows, err := f.GetRows("Quotations")
	if err != nil {
		t.Fatalf("Failed to get rows from Quotations sheet: %v", err)
	}
	if len(rows) < 6 { // 1 header + 5 default rows
		t.Fatalf("Expected at least 6 rows in Quotations template, got %d", len(rows))
	}

	// Verify merged cells for Route columns (A to F) across rows 11 to 15
	mergeCells, err := f.GetMergeCells("Quotations")
	if err != nil {
		t.Fatalf("Failed to get merge cells from template: %v", err)
	}

	expectedMerges := map[string]bool{
		"A11:A15": false,
		"B11:B15": false,
		"C11:C15": false,
		"D11:D15": false,
		"E11:E15": false,
		"F11:F15": false,
	}

	for _, mc := range mergeCells {
		ref := fmt.Sprintf("%s:%s", mc.GetStartAxis(), mc.GetEndAxis())
		if _, ok := expectedMerges[ref]; ok {
			expectedMerges[ref] = true
		}
	}

	for ref, found := range expectedMerges {
		if !found {
			t.Errorf("Expected merged cells for %s with rowspan in template, but was not found", ref)
		}
	}

	// Verify sample vice versa in F11 is 'No'
	valF11, err := f.GetCellValue("Quotations", "F11")
	if err != nil || valF11 != "No" {
		t.Errorf("Expected cell F11 to be 'No' for Vice Versa, got %q (err: %v)", valF11, err)
	}

	// Verify sample charge name in G11 is Base Charge
	valG11, err := f.GetCellValue("Quotations", "G11")
	if err != nil || valG11 != "Base Charge" {
		t.Errorf("Expected cell G11 to be 'Base Charge', got %q (err: %v)", valG11, err)
	}

	// Verify Instructions sheet has Commodities and Charge Names columns
	instD1, _ := f.GetCellValue("Instructions", "D1")
	if instD1 != "Standard Commodities" {
		t.Errorf("Expected Instructions D1 to be 'Standard Commodities', got %q", instD1)
	}
	instE1, _ := f.GetCellValue("Instructions", "E1")
	if instE1 != "Standard Charge Names" {
		t.Errorf("Expected Instructions E1 to be 'Standard Charge Names', got %q", instE1)
	}

	// Verify Instructions sheet has non-empty commodity and charge name values
	instD2, _ := f.GetCellValue("Instructions", "D2")
	if instD2 == "" {
		t.Error("Expected Instructions D2 to contain commodity name, got empty")
	}
	instE2, _ := f.GetCellValue("Instructions", "E2")
	if instE2 == "" {
		t.Error("Expected Instructions E2 to contain charge name, got empty")
	}

	// Verify data validations on Quotations sheet
	dvs, err := f.GetDataValidations("Quotations")
	if err != nil {
		t.Fatalf("Failed to get data validations from Quotations sheet: %v", err)
	}
	var hasCommodityDV, hasChargeNameDV, hasViceVersaDV, hasCarrierCodeDV bool
	for _, dv := range dvs {
		if dv.Sqref == "B5:D5" {
			hasCommodityDV = true
			if dv.Formula1 == "" || !strings.Contains(dv.Formula1, "Instructions") {
				t.Errorf("Expected commodity DV to reference Instructions sheet, got %q", dv.Formula1)
			}
		}
		if strings.HasPrefix(dv.Sqref, "B11:B") {
			hasCarrierCodeDV = true
			if !strings.Contains(dv.Formula1, "SQ") || !strings.Contains(dv.Formula1, "Air Cargo") {
				t.Errorf("Expected carrier code DV to contain standard carrier values, got %q", dv.Formula1)
			}
			if dv.ShowErrorMessage {
				t.Error("Expected carrier code DV ShowErrorMessage to be false to allow custom carrier codes")
			}
		}
		if strings.HasPrefix(dv.Sqref, "F11:F") {
			hasViceVersaDV = true
		}
		if strings.HasPrefix(dv.Sqref, "G11:G") {
			hasChargeNameDV = true
			if dv.Formula1 == "" || !strings.Contains(dv.Formula1, "Instructions") {
				t.Errorf("Expected charge name DV to reference Instructions sheet, got %q", dv.Formula1)
			}
			if dv.ShowErrorMessage {
				t.Error("Expected charge name DV ShowErrorMessage to be false to allow custom charge names")
			}
		}
	}
	if !hasCommodityDV {
		t.Error("Expected commodity data validation on B5:D5, but not found")
	}
	if !hasCarrierCodeDV {
		t.Error("Expected carrier code data validation on Column B, but not found")
	}
	if !hasViceVersaDV {
		t.Error("Expected Vice Versa data validation on Column F, but not found")
	}
	if !hasChargeNameDV {
		t.Error("Expected charge name data validation on Column G, but not found")
	}
}

func TestQuotationService_ExcelExportAndImport(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	// 1. Create client
	client := models.Client{
		Nama: "PT Amman Mineral Nusa Tenggara",
		Kurs: models.KursKMK,
	}
	if err := dbInstance.DB.Create(&client).Error; err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	rate := 2500.0
	rate2 := 120.0
	// 2. Create test quotation with 2 pricing items on 1 route to test rowspan merge
	q := models.Quotation{
		ClientID:          &client.ClientID,
		ClientName:        client.Nama,
		QuotationNo:       "BGS/QUO/TEST/001",
		ShippingMethod:    "Air Domestic",
		Commodity:         models.StringArray{"Silver"},
		QuotationValidity: "30 Days",
		Status:            "Draft",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta to Benete",
				CarrierCode:     "GA",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Benete",
				Viseverse:       true,
				SortOrder:       1,
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Transport",
						RateAmount:   &rate,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						SortOrder:    1,
					},
					{
						ChargeName:   "Handling Fee",
						RateAmount:   &rate2,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						SortOrder:    2,
					},
				},
			},
		},
	}
	if err := svc.Create(ctx, &q); err != nil {
		t.Fatalf("Failed to create quotation: %v", err)
	}

	// 3. Export to Excel
	excelBytes, filename, err := svc.ExportExcel(ctx, q.QuotationID)
	if err != nil {
		t.Fatalf("ExportExcel failed: %v", err)
	}
	if len(excelBytes) == 0 {
		t.Fatal("Exported Excel bytes should not be empty")
	}
	if filename != "Quotation_BGS_QUO_TEST_001.xlsx" {
		t.Errorf("Unexpected export filename: %s", filename)
	}

	// Verify exported Excel contains merged cells A11:A12 to F11:F12 for the route with 2 items
	fExp, err := excelize.OpenReader(bytes.NewReader(excelBytes))
	if err != nil {
		t.Fatalf("Failed to open exported Excel: %v", err)
	}
	defer fExp.Close()

	f11Val, _ := fExp.GetCellValue("Quotations", "F11")
	if f11Val != "Yes" {
		t.Errorf("Expected cell F11 to have 'Yes' for Vice Versa, got '%s'", f11Val)
	}

	expMerges, err := fExp.GetMergeCells("Quotations")
	if err != nil {
		t.Fatalf("Failed to read merge cells from exported Excel: %v", err)
	}

	expectedExportMerges := map[string]bool{
		"A11:A12": false,
		"B11:B12": false,
		"C11:C12": false,
		"D11:D12": false,
		"E11:E12": false,
		"F11:F12": false,
	}
	for _, mc := range expMerges {
		ref := fmt.Sprintf("%s:%s", mc.GetStartAxis(), mc.GetEndAxis())
		if _, ok := expectedExportMerges[ref]; ok {
			expectedExportMerges[ref] = true
		}
	}
	for ref, found := range expectedExportMerges {
		if !found {
			t.Errorf("Expected merged cells for %s in exported quotation, but was not found", ref)
		}
	}

	// 4. Import the exported Excel file (Update operation)
	res, err := svc.ImportExcel(ctx, bytes.NewReader(excelBytes), filename, "test_admin")
	if err != nil {
		t.Fatalf("ImportExcel failed: %v", err)
	}
	if res.ImportedCount != 1 {
		t.Errorf("Expected 1 imported/updated quotation, got %d", res.ImportedCount)
	}
	if res.ErrorCount != 0 {
		t.Errorf("Expected 0 error count, got %d (warnings: %v)", res.ErrorCount, res.Warnings)
	}

	var importedExportedQuo models.Quotation
	if err := dbInstance.DB.Preload("Routes.PricingItems").Where("quotation_id = ?", q.QuotationID).First(&importedExportedQuo).Error; err != nil {
		t.Fatalf("Failed to load quotation after re-import: %v", err)
	}
	if len(importedExportedQuo.Routes) != 1 || !importedExportedQuo.Routes[0].Viseverse {
		t.Errorf("Expected imported route to preserve Viseverse=true")
	}

	// 5. Import the standard template (Create new quotation with merged route and 5 items)
	templateBytes, tmplFilename, err := svc.GenerateExcelTemplate()
	if err != nil {
		t.Fatalf("Failed to generate template for import test: %v", err)
	}
	resTemplate, err := svc.ImportExcel(ctx, bytes.NewReader(templateBytes), tmplFilename, "test_admin")
	if err != nil {
		t.Fatalf("ImportExcel with template failed: %v", err)
	}
	if resTemplate.ImportedCount < 1 {
		t.Errorf("Expected at least 1 imported quotation from template, got %d", resTemplate.ImportedCount)
	}

	// Verify template import created 1 quotation with 1 route having all 5 pricing items intact
	var importedQuo models.Quotation
	expectedTmplNo := fmt.Sprintf("BGS/QUO/%d/001", time.Now().Year())
	err = dbInstance.DB.Preload("Routes.PricingItems").Where("quotation_no = ?", expectedTmplNo).First(&importedQuo).Error
	if err != nil {
		t.Fatalf("Failed to find quotation imported from template (%s): %v", expectedTmplNo, err)
	}
	if len(importedQuo.Routes) != 1 {
		t.Fatalf("Expected 1 route from template import, got %d", len(importedQuo.Routes))
	}
	if len(importedQuo.Routes[0].PricingItems) != 5 {
		t.Errorf("Expected 5 pricing items under merged route from template import, got %d", len(importedQuo.Routes[0].PricingItems))
	}

	// 6. Test re-importing when quotation status is 'Issued': status should remain 'Issued', and routes/pricing updated
	// First, transition imported quotation to 'Issued'
	importedQuo.Status = models.QuotationStatusIssued
	if err := dbInstance.DB.Save(&importedQuo).Error; err != nil {
		t.Fatalf("Failed to update status to Issued: %v", err)
	}

	resIssued, err := svc.ImportExcel(ctx, bytes.NewReader(templateBytes), tmplFilename, "test_admin")
	if err != nil {
		t.Fatalf("ImportExcel on Issued quotation failed: %v", err)
	}
	if resIssued.ImportedCount != 1 || resIssued.ErrorCount != 0 {
		t.Errorf("Expected 1 imported and 0 error for Issued quotation, got imported=%d, errors=%d", resIssued.ImportedCount, resIssued.ErrorCount)
	}

	var recheckedQuo models.Quotation
	if err := dbInstance.DB.Preload("Routes.PricingItems").Where("quotation_id = ?", importedQuo.QuotationID).First(&recheckedQuo).Error; err != nil {
		t.Fatalf("Failed to reload quotation after re-import: %v", err)
	}
	if recheckedQuo.Status != models.QuotationStatusIssued {
		t.Errorf("Expected status to remain 'Issued', got '%s'", recheckedQuo.Status)
	}
	if len(recheckedQuo.Routes) != 1 || len(recheckedQuo.Routes[0].PricingItems) != 5 {
		t.Errorf("Expected routes and pricing items intact after re-import on Issued status")
	}

	// 7. Test re-importing when quotation status is 'Accepted' (locked): should be rejected with warning/error
	recheckedQuo.Status = models.QuotationStatusAccepted
	if err := dbInstance.DB.Save(&recheckedQuo).Error; err != nil {
		t.Fatalf("Failed to update status to Accepted: %v", err)
	}

	resAccepted, err := svc.ImportExcel(ctx, bytes.NewReader(templateBytes), tmplFilename, "test_admin")
	if err != nil {
		t.Fatalf("ImportExcel returned unexpected top-level error: %v", err)
	}
	if resAccepted.ErrorCount != 1 {
		t.Errorf("Expected 1 error for locked/Accepted quotation, got %d", resAccepted.ErrorCount)
	}

	// 8. Test re-importing when quotation was soft-deleted: should restore quotation as Draft with updated routes/items
	recheckedQuo.Status = models.QuotationStatusDraft
	if err := dbInstance.DB.Save(&recheckedQuo).Error; err != nil {
		t.Fatalf("Failed to reset status to Draft: %v", err)
	}

	if err := svc.Delete(ctx, recheckedQuo.QuotationID, "test_admin"); err != nil {
		t.Fatalf("Failed to soft-delete quotation: %v", err)
	}

	// Verify it is indeed soft-deleted
	var checkDeleted models.Quotation
	err = dbInstance.DB.Where("quotation_id = ?", recheckedQuo.QuotationID).First(&checkDeleted).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("Expected quotation to not be found with regular query (soft-deleted), got err: %v", err)
	}

	// Re-import the template (with same quotation_no)
	resSoftDeleted, err := svc.ImportExcel(ctx, bytes.NewReader(templateBytes), tmplFilename, "test_admin")
	if err != nil {
		t.Fatalf("ImportExcel failed on soft-deleted quotation: %v", err)
	}
	if resSoftDeleted.ImportedCount != 1 || resSoftDeleted.ErrorCount != 0 {
		t.Fatalf("Expected 1 imported and 0 error for soft-deleted quotation re-import, got imported=%d, errors=%d (warnings: %v)",
			resSoftDeleted.ImportedCount, resSoftDeleted.ErrorCount, resSoftDeleted.Warnings)
	}

	// Verify quotation is restored with status Draft and routes intact
	var restoredQuo models.Quotation
	err = dbInstance.DB.Preload("Routes.PricingItems").Where("quotation_id = ?", recheckedQuo.QuotationID).First(&restoredQuo).Error
	if err != nil {
		t.Fatalf("Failed to find restored quotation: %v", err)
	}
	if restoredQuo.DeletedAt.Valid {
		t.Errorf("Expected quotation deleted_at to be NULL, but was valid")
	}
	if restoredQuo.Status != models.QuotationStatusDraft {
		t.Errorf("Expected restored quotation status to be 'Draft', got '%s'", restoredQuo.Status)
	}
	if len(restoredQuo.Routes) != 1 || len(restoredQuo.Routes[0].PricingItems) != 5 {
		t.Errorf("Expected routes and pricing items to be restored properly")
	}
}

func TestQuotationService_ExcelImport_NegativeValues(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	// 1. Generate template
	templateBytes, tmplFilename, err := svc.GenerateExcelTemplate()
	if err != nil {
		t.Fatalf("GenerateExcelTemplate failed: %v", err)
	}

	// 2. Open template and write negative values into Row 11
	f, err := excelize.OpenReader(bytes.NewReader(templateBytes))
	if err != nil {
		t.Fatalf("Failed to open template: %v", err)
	}
	defer f.Close()

	// Set Quotation No (Row 2 in Form at Top)
	_ = f.SetCellValue("Quotations", "B2", "BGS/QUO/2026/NEG-TEST")
	// Set Min Tier (col H11) to -10, Max Tier (col I11) to -50, Rate Amount (col J11) to -250000
	_ = f.SetCellValue("Quotations", "H11", "-10")
	_ = f.SetCellValue("Quotations", "I11", "-50")
	_ = f.SetCellValue("Quotations", "J11", "-250000")

	var modifiedBuf bytes.Buffer
	if err := f.Write(&modifiedBuf); err != nil {
		t.Fatalf("Failed to write modified Excel: %v", err)
	}

	// 3. Import
	res, err := svc.ImportExcel(ctx, &modifiedBuf, tmplFilename, "test_admin")
	if err != nil {
		t.Fatalf("ImportExcel failed: %v", err)
	}

	// Import must succeed (tidak ditolak)
	if res.ImportedCount != 1 {
		t.Errorf("Expected 1 imported quotation, got %d", res.ImportedCount)
	}

	// Warnings must be collected for negative values
	if len(res.Warnings) < 3 {
		t.Errorf("Expected at least 3 warnings for negative values, got %d (warnings: %+v)", len(res.Warnings), res.Warnings)
	}

	var hasMinTierWarn, hasMaxTierWarn, hasRateWarn bool
	for _, w := range res.Warnings {
		if strings.Contains(w.Warning, "Min Tier") && strings.Contains(w.Warning, "negatif") {
			hasMinTierWarn = true
		}
		if strings.Contains(w.Warning, "Max Tier") && strings.Contains(w.Warning, "negatif") {
			hasMaxTierWarn = true
		}
		if strings.Contains(w.Warning, "Rate Amount") && strings.Contains(w.Warning, "negatif") {
			hasRateWarn = true
		}
		if w.Row != 11 {
			t.Errorf("Expected warning row 11, got %d", w.Row)
		}
		if w.RouteName == "" {
			t.Errorf("Expected non-empty RouteName in warning")
		}
	}

	if !hasMinTierWarn || !hasMaxTierWarn || !hasRateWarn {
		t.Errorf("Missing expected negative warning: minTier=%v, maxTier=%v, rate=%v", hasMinTierWarn, hasMaxTierWarn, hasRateWarn)
	}

	// Verify database values are clamped to 0.0 (tetap dinolkan)
	var importedQuo models.Quotation
	if err := dbInstance.DB.Preload("Routes.PricingItems").Where("quotation_no = ?", "BGS/QUO/2026/NEG-TEST").First(&importedQuo).Error; err != nil {
		t.Fatalf("Failed to find imported quotation: %v", err)
	}

	if len(importedQuo.Routes) == 0 || len(importedQuo.Routes[0].PricingItems) == 0 {
		t.Fatalf("Expected routes and pricing items in imported quotation")
	}

	pi := importedQuo.Routes[0].PricingItems[0]
	if pi.MinValueTier == nil || *pi.MinValueTier != 0.0 {
		t.Errorf("Expected MinValueTier to be 0.0, got %v", pi.MinValueTier)
	}
	if pi.MaxValueTier == nil || *pi.MaxValueTier != 0.0 {
		t.Errorf("Expected MaxValueTier to be 0.0, got %v", pi.MaxValueTier)
	}
	if pi.RateAmount == nil || *pi.RateAmount != 0.0 {
		t.Errorf("Expected RateAmount to be 0.0, got %v", pi.RateAmount)
	}
}

func TestQuotationService_ExcelImport_RejectNonTemplate(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	// Case 1: Arbitrary/random excel without quotation form header (e.g. Invoice / Activities sheet)
	fRandom := excelize.NewFile()
	_ = fRandom.SetCellValue("Sheet1", "A1", "Invoice Number")
	_ = fRandom.SetCellValue("Sheet1", "B1", "Customer")
	_ = fRandom.SetCellValue("Sheet1", "C1", "Total Amount")
	_ = fRandom.SetCellValue("Sheet1", "A2", "INV-2026-001")
	_ = fRandom.SetCellValue("Sheet1", "B2", "PT ABC")
	_ = fRandom.SetCellValue("Sheet1", "C2", "5000000")

	var bufRandom bytes.Buffer
	if err := fRandom.Write(&bufRandom); err != nil {
		t.Fatalf("Failed to write random excel: %v", err)
	}

	_, err := svc.ImportExcel(ctx, &bufRandom, "invoice.xlsx", "admin")
	if err == nil {
		t.Fatal("Expected random Excel to be rejected total, but import succeeded")
	}
	if !strings.Contains(err.Error(), "format Excel ditolak") && !strings.Contains(err.Error(), "Bukan format Template") {
		t.Errorf("Expected rejection error message about non-template format, got: %v", err)
	}

	// Case 2: Template with empty Quotation No in form header
	templateBytes, tmplFilename, err := svc.GenerateExcelTemplate()
	if err != nil {
		t.Fatalf("GenerateExcelTemplate failed: %v", err)
	}

	fEmptyQuo, err := excelize.OpenReader(bytes.NewReader(templateBytes))
	if err != nil {
		t.Fatalf("Failed to open template: %v", err)
	}
	_ = fEmptyQuo.SetCellValue("Quotations", "B2", "") // Clear Quotation No value
	var bufEmptyQuo bytes.Buffer
	_ = fEmptyQuo.Write(&bufEmptyQuo)

	_, err = svc.ImportExcel(ctx, &bufEmptyQuo, tmplFilename, "admin")
	if err == nil {
		t.Fatal("Expected template with empty Quotation No to be rejected, but succeeded")
	}
	if !strings.Contains(err.Error(), "Quotation No") {
		t.Errorf("Expected error to mention 'Quotation No', got: %v", err)
	}

	// Case 3: Template with missing required table column (e.g. Rate Amount)
	fMissingCol, err := excelize.OpenReader(bytes.NewReader(templateBytes))
	if err != nil {
		t.Fatalf("Failed to open template: %v", err)
	}
	_ = fMissingCol.SetCellValue("Quotations", "J10", "Unrelated Header") // overwrite Rate Amount column
	var bufMissingCol bytes.Buffer
	_ = fMissingCol.Write(&bufMissingCol)

	_, err = svc.ImportExcel(ctx, &bufMissingCol, tmplFilename, "admin")
	if err == nil {
		t.Fatal("Expected template with missing Rate Amount column to be rejected, but succeeded")
	}
	if !strings.Contains(err.Error(), "Rate Amount") {
		t.Errorf("Expected error to mention missing 'Rate Amount', got: %v", err)
	}
}

func TestQuotationRoute_Normalize(t *testing.T) {
	tests := []struct {
		name         string
		in           models.QuotationRoute
		wantOrigName string
		wantOrigPost string
		wantDestName string
		wantDestPost string
	}{
		{
			name: "5 digit origin and dest converted to post codes",
			in: models.QuotationRoute{
				OriginName:      "12345",
				DestinationName: "54321",
			},
			wantOrigName: "",
			wantOrigPost: "12345",
			wantDestName: "",
			wantDestPost: "54321",
		},
		{
			name: "named origin and dest preserved",
			in: models.QuotationRoute{
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
			},
			wantOrigName: "Jakarta",
			wantOrigPost: "",
			wantDestName: "Surabaya",
			wantDestPost: "",
		},
		{
			name: "postcode specified clears non-postcode name",
			in: models.QuotationRoute{
				OriginName:      "Jakarta",
				OriginPostCode:  "12345",
				DestinationName: "Surabaya",
				DestPostCode:    "54321",
			},
			wantOrigName: "",
			wantOrigPost: "12345",
			wantDestName: "",
			wantDestPost: "54321",
		},
		{
			name: "only postcodes specified",
			in: models.QuotationRoute{
				OriginPostCode: "12345",
				DestPostCode:   "54321",
			},
			wantOrigName: "",
			wantOrigPost: "12345",
			wantDestName: "",
			wantDestPost: "54321",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route := tt.in
			route.Normalize()
			if route.OriginName != tt.wantOrigName {
				t.Errorf("OriginName = %q, want %q", route.OriginName, tt.wantOrigName)
			}
			if route.OriginPostCode != tt.wantOrigPost {
				t.Errorf("OriginPostCode = %q, want %q", route.OriginPostCode, tt.wantOrigPost)
			}
			if route.DestinationName != tt.wantDestName {
				t.Errorf("DestinationName = %q, want %q", route.DestinationName, tt.wantDestName)
			}
			if route.DestPostCode != tt.wantDestPost {
				t.Errorf("DestPostCode = %q, want %q", route.DestPostCode, tt.wantDestPost)
			}
		})
	}
}

func TestQuotationService_RoutePostCodeAutoDetect(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama: "PT PostCode Detection Test",
		Kurs: models.KursKMK,
	}
	if err := dbInstance.DB.Create(&client).Error; err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	rate := 150.0
	// Create quotation where OriginName is 5 digits and Destination is a normal city name
	q := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "BGS/QUO/POSTCODE/001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         "Draft",
		CreatedBy:      "test_admin",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Route 12345 to CGK",
				CarrierCode:     "GA",
				RouteType:       models.RouteDomestic,
				OriginName:      "12345", // Should auto-detect as OriginPostCode
				DestinationName: "Jakarta",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Airfreight",
						ChargeMatrix: models.ChargeMatrixPerKg,
						ChargeDenom:  models.ChargeDenomUSD,
						RateAmount:   &rate,
					},
				},
			},
		},
	}

	err := svc.Create(ctx, &q)
	if err != nil {
		t.Fatalf("Failed to create quotation: %v", err)
	}

	created, err := svc.GetByID(ctx, q.QuotationID)
	if err != nil {
		t.Fatalf("Failed to retrieve created quotation: %v", err)
	}

	if len(created.Routes) != 1 {
		t.Fatalf("Expected 1 route, got %d", len(created.Routes))
	}
	r := created.Routes[0]
	if r.OriginPostCode != "12345" {
		t.Errorf("Expected OriginPostCode = '12345', got %q", r.OriginPostCode)
	}
	if r.OriginName != "" {
		t.Errorf("Expected OriginName = '', got %q", r.OriginName)
	}
	if r.DestinationName != "Jakarta" {
		t.Errorf("Expected DestinationName = 'Jakarta', got %q", r.DestinationName)
	}
	if r.DestPostCode != "" {
		t.Errorf("Expected DestPostCode = '', got %q", r.DestPostCode)
	}

	// Update quotation: replace route where DestinationName is 5 digits "54321" and Origin is "Surabaya"
	updatePayload := *created
	updatePayload.Routes = []models.QuotationRoute{
		{
			RouteName:       "Route Surabaya to 54321",
			CarrierCode:     "GA",
			RouteType:       models.RouteDomestic,
			OriginName:      "Surabaya",
			DestinationName: "54321", // Should auto-detect as DestPostCode
			PricingItems: []models.QuotationPricingItem{
				{
					ChargeName:   "Handling",
					ChargeMatrix: models.ChargeMatrixPerShipment,
					ChargeDenom:  models.ChargeDenomUSD,
					RateAmount:   &rate,
				},
			},
		},
	}

	updated, err := svc.Update(ctx, created.QuotationID, &updatePayload, "test_admin")
	if err != nil {
		t.Fatalf("Failed to update quotation: %v", err)
	}
	if len(updated.Routes) != 1 {
		t.Fatalf("Expected 1 route after update, got %d", len(updated.Routes))
	}
	ur := updated.Routes[0]
	if ur.OriginName != "Surabaya" {
		t.Errorf("Expected OriginName = 'Surabaya', got %q", ur.OriginName)
	}
	if ur.OriginPostCode != "" {
		t.Errorf("Expected OriginPostCode = '', got %q", ur.OriginPostCode)
	}
	if ur.DestPostCode != "54321" {
		t.Errorf("Expected DestPostCode = '54321', got %q", ur.DestPostCode)
	}
	if ur.DestinationName != "" {
		t.Errorf("Expected DestinationName = '', got %q", ur.DestinationName)
	}
}

func TestQuotationService_StatusPermissions(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama: "PT Status Permission Test",
		NPWP: "09.876.543.2-109.000",
	}
	if err := dbInstance.DB.Create(&client).Error; err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	rate := 1500.0
	q := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "PERM-TEST/2026/001",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusDraft,
		CreatedBy:      "tester",
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Denpasar by GA",
				CarrierCode:     "GA",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Denpasar",
				SortOrder:       1,
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Airfreight",
						RateAmount:   &rate,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						SortOrder:    1,
					},
				},
			},
		},
	}

	if err := svc.Create(ctx, &q); err != nil {
		t.Fatalf("Failed to create quotation: %v", err)
	}

	// 1. In Draft status: can add, delete, and edit routes and pricing items freely
	rate2 := 2000.0
	rateAdd := 500.0
	draftUpdate := models.Quotation{
		Status: models.QuotationStatusDraft,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Denpasar by GA (Updated)",
				CarrierCode:     "GA",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Denpasar",
				SortOrder:       1,
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Airfreight",
						RateAmount:   &rate2,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						SortOrder:    1,
					},
					{
						ChargeName:   "Handling Fee",
						RateAmount:   &rateAdd,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						SortOrder:    2,
					},
				},
			},
			{
				RouteName:       "Jakarta - Surabaya by GA",
				CarrierCode:     "GA",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Surabaya",
				SortOrder:       2,
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Airfreight",
						RateAmount:   &rate,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						SortOrder:    1,
					},
				},
			},
		},
	}

	updDraft, err := svc.Update(ctx, q.QuotationID, &draftUpdate, "tester")
	if err != nil {
		t.Fatalf("Expected Draft update to succeed, got: %v", err)
	}
	if len(updDraft.Routes) != 2 {
		t.Fatalf("Expected 2 routes in Draft update, got %d", len(updDraft.Routes))
	}

	// Now transition quotation to Issued
	updToIssued, err := svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: models.QuotationStatusIssued,
	}, "tester")
	if err != nil {
		t.Fatalf("Failed to update status to Issued: %v", err)
	}

	// 2. In Issued status: ONLY editing existing routes & pricing items is allowed
	// 2a. Adding a new route should fail
	rateNew := 100.0
	addRouteFailPayload := models.Quotation{
		Status: models.QuotationStatusIssued,
		Routes: append(updToIssued.Routes, models.QuotationRoute{
			RouteName:       "Surabaya - Bali",
			CarrierCode:     "GA",
			RouteType:       models.RouteDomestic,
			OriginName:      "Surabaya",
			DestinationName: "Bali",
			PricingItems: []models.QuotationPricingItem{
				{
					ChargeName:   "Base",
					RateAmount:   &rateNew,
					ChargeDenom:  models.ChargeDenomUSD,
					ChargeMatrix: models.ChargeMatrixPerShipment,
				},
			},
		}),
	}
	_, err = svc.Update(ctx, q.QuotationID, &addRouteFailPayload, "tester")
	if err == nil {
		t.Fatal("Expected error when adding new route to Issued quotation, got nil")
	}

	// 2b. Deleting a route should fail
	delRouteFailPayload := models.Quotation{
		Status: models.QuotationStatusIssued,
		Routes: []models.QuotationRoute{updToIssued.Routes[0]},
	}
	_, err = svc.Update(ctx, q.QuotationID, &delRouteFailPayload, "tester")
	if err == nil {
		t.Fatal("Expected error when deleting route from Issued quotation, got nil")
	}

	// 2c. Adding pricing item to existing route should fail
	addPricingFailPayload := models.Quotation{
		Status: models.QuotationStatusIssued,
		Routes: []models.QuotationRoute{
			{
				RouteID:         updToIssued.Routes[0].RouteID,
				RouteName:       updToIssued.Routes[0].RouteName,
				CarrierCode:     updToIssued.Routes[0].CarrierCode,
				RouteType:       updToIssued.Routes[0].RouteType,
				OriginName:      updToIssued.Routes[0].OriginName,
				DestinationName: updToIssued.Routes[0].DestinationName,
				PricingItems: append(updToIssued.Routes[0].PricingItems, models.QuotationPricingItem{
					ChargeName:   "Extra charge",
					RateAmount:   &rateNew,
					ChargeDenom:  models.ChargeDenomUSD,
					ChargeMatrix: models.ChargeMatrixPerShipment,
				}),
			},
			updToIssued.Routes[1],
		},
	}
	_, err = svc.Update(ctx, q.QuotationID, &addPricingFailPayload, "tester")
	if err == nil {
		t.Fatal("Expected error when adding new pricing item to Issued quotation, got nil")
	}

	// 2d. Editing existing routes & pricing items SHOULD SUCCEED
	newRateVal := 2750.0
	validIssuedEditPayload := models.Quotation{
		Status: models.QuotationStatusIssued,
		Routes: []models.QuotationRoute{
			{
				RouteID:         updToIssued.Routes[0].RouteID,
				RouteName:       "Jakarta - Denpasar by GA (Renamed in Issued)",
				CarrierCode:     "GA",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta",
				DestinationName: "Denpasar",
				SortOrder:       1,
				PricingItems: []models.QuotationPricingItem{
					{
						ItemID:       updToIssued.Routes[0].PricingItems[0].ItemID,
						ChargeName:   "Airfreight (Edited)",
						RateAmount:   &newRateVal,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
						SortOrder:    1,
					},
					{
						ItemID:       updToIssued.Routes[0].PricingItems[1].ItemID,
						ChargeName:   "Handling Fee",
						RateAmount:   updToIssued.Routes[0].PricingItems[1].RateAmount,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerShipment,
						SortOrder:    2,
					},
				},
			},
			updToIssued.Routes[1],
		},
	}
	updIssuedSuccess, err := svc.Update(ctx, q.QuotationID, &validIssuedEditPayload, "tester")
	if err != nil {
		t.Fatalf("Expected valid Issued route/pricing edit to succeed, got: %v", err)
	}
	if updIssuedSuccess.Routes[0].RouteName != "Jakarta - Denpasar by GA (Renamed in Issued)" {
		t.Errorf("Expected edited route name, got: %s", updIssuedSuccess.Routes[0].RouteName)
	}
	if *updIssuedSuccess.Routes[0].PricingItems[0].RateAmount != 2750.0 {
		t.Errorf("Expected edited rate 2750, got: %f", *updIssuedSuccess.Routes[0].PricingItems[0].RateAmount)
	}

	// 3. Transition to Accepted with full Routes supplied (mimicking Vue frontend payload with VAT options)
	vat1_1 := models.VatType1_1
	transitionToAcceptedPayload := models.Quotation{
		Status: models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteID:         updIssuedSuccess.Routes[0].RouteID,
				RouteName:       updIssuedSuccess.Routes[0].RouteName,
				CarrierCode:     updIssuedSuccess.Routes[0].CarrierCode,
				RouteType:       updIssuedSuccess.Routes[0].RouteType,
				OriginName:      updIssuedSuccess.Routes[0].OriginName,
				DestinationName: updIssuedSuccess.Routes[0].DestinationName,
				PricingItems: []models.QuotationPricingItem{
					{
						ItemID:       updIssuedSuccess.Routes[0].PricingItems[0].ItemID,
						ChargeName:   updIssuedSuccess.Routes[0].PricingItems[0].ChargeName,
						RateAmount:   updIssuedSuccess.Routes[0].PricingItems[0].RateAmount,
						ChargeDenom:  updIssuedSuccess.Routes[0].PricingItems[0].ChargeDenom,
						ChargeMatrix: updIssuedSuccess.Routes[0].PricingItems[0].ChargeMatrix,
						IsIncludeVAT: &vat1_1,
					},
					{
						ItemID:       updIssuedSuccess.Routes[0].PricingItems[1].ItemID,
						ChargeName:   updIssuedSuccess.Routes[0].PricingItems[1].ChargeName,
						RateAmount:   updIssuedSuccess.Routes[0].PricingItems[1].RateAmount,
						ChargeDenom:  updIssuedSuccess.Routes[0].PricingItems[1].ChargeDenom,
						ChargeMatrix: updIssuedSuccess.Routes[0].PricingItems[1].ChargeMatrix,
					},
				},
			},
			updIssuedSuccess.Routes[1],
		},
	}
	updAccepted, err := svc.Update(ctx, q.QuotationID, &transitionToAcceptedPayload, "tester")
	if err != nil {
		t.Fatalf("Failed to transition to Accepted with routes supplied: %v", err)
	}
	if updAccepted.Status != models.QuotationStatusAccepted {
		t.Fatalf("Expected status 'Accepted', got: %s", updAccepted.Status)
	}

	// 3a. Modifying route/pricing while status is Accepted must return ErrQuotationLocked
	modRouteRate := 9999.0
	tryModRoutesPayload := models.Quotation{
		Status: models.QuotationStatusAccepted,
		Routes: []models.QuotationRoute{
			{
				RouteID:         updAccepted.Routes[0].RouteID,
				RouteName:       "Tampered Route",
				CarrierCode:     updAccepted.Routes[0].CarrierCode,
				RouteType:       updAccepted.Routes[0].RouteType,
				OriginName:      updAccepted.Routes[0].OriginName,
				DestinationName: updAccepted.Routes[0].DestinationName,
				PricingItems: []models.QuotationPricingItem{
					{
						ItemID:       updAccepted.Routes[0].PricingItems[0].ItemID,
						ChargeName:   "Airfreight",
						RateAmount:   &modRouteRate,
						ChargeDenom:  models.ChargeDenomUSD,
						ChargeMatrix: models.ChargeMatrixPerKg,
					},
				},
			},
		},
	}
	_, err = svc.Update(ctx, q.QuotationID, &tryModRoutesPayload, "tester")
	if !errors.Is(err, services.ErrQuotationLocked) {
		t.Fatalf("Expected ErrQuotationLocked when modifying routes on Accepted quotation, got: %v", err)
	}

	// 3b. Status and header fields can still be edited on Accepted quotation
	statusChanged, err := svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: models.QuotationStatusExpired,
		Remark: "Updated note on accepted quotation",
	}, "tester")
	if err != nil {
		t.Fatalf("Expected status change to Expired to succeed, got: %v", err)
	}
	if statusChanged.Status != models.QuotationStatusExpired {
		t.Fatalf("Expected status 'Expired', got: %s", statusChanged.Status)
	}

	// 3c. When quotation status is Expired, it cannot have its status changed to Accepted or Draft
	_, err = svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: models.QuotationStatusAccepted,
	}, "tester")
	if !errors.Is(err, services.ErrQuotationLocked) {
		t.Fatalf("Expected ErrQuotationLocked when attempting to update Expired quotation status, got: %v", err)
	}
	_, err = svc.Update(ctx, q.QuotationID, &models.Quotation{
		Remark: "Attempt modifying note on expired",
	}, "tester")
	if !errors.Is(err, services.ErrQuotationLocked) {
		t.Fatalf("Expected ErrQuotationLocked when attempting to modify note on Expired quotation, got: %v", err)
	}

	// 3d. Delete on Expired quotation must return ErrQuotationLocked
	err = svc.Delete(ctx, q.QuotationID, "tester")
	if !errors.Is(err, services.ErrQuotationLocked) {
		t.Fatalf("Expected ErrQuotationLocked on Delete, got: %v", err)
	}

	// 3e. Transitioning to Archived from Expired is permitted
	archivedQ, err := svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: models.QuotationStatusArchived,
	}, "tester")
	if err != nil {
		t.Fatalf("Expected transition from Expired to Archived to succeed, got: %v", err)
	}
	if archivedQ.Status != models.QuotationStatusArchived {
		t.Fatalf("Expected status 'Archived', got: %s", archivedQ.Status)
	}

	// 3f. When quotation status is Archived, it is completely locked (cannot modify, change status, or delete)
	_, err = svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: models.QuotationStatusDraft,
	}, "tester")
	if !errors.Is(err, services.ErrQuotationLocked) {
		t.Fatalf("Expected ErrQuotationLocked when attempting to update Archived quotation status, got: %v", err)
	}
	err = svc.Delete(ctx, q.QuotationID, "tester")
	if !errors.Is(err, services.ErrQuotationLocked) {
		t.Fatalf("Expected ErrQuotationLocked when attempting to delete Archived quotation, got: %v", err)
	}
}

func TestQuotationService_AcceptedDateAndValidityDate(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := services.WithQuotationAdmin(context.Background(), true)

	// 1. Create client
	client := models.Client{
		Nama: "PT Accepted Date Test Client",
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	vDate := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)

	// 2. Create Quotation in Draft status
	quoDraft := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QUO-TEST-ACCEPTED-01",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   models.DateOnlyPtr(vDate),
		Status:         models.QuotationStatusDraft,
		CreatedBy:      "admin",
	}
	require.NoError(t, svc.Create(ctx, &quoDraft))
	assert.Nil(t, quoDraft.AcceptedDate, "AcceptedDate should be nil for Draft quotation")
	assert.NotNil(t, quoDraft.ValidityDate)
	assert.Equal(t, "2026-06-30", quoDraft.ValidityDate.String())

	// Verify JSON serialization of ValidityDate produces YYYY-MM-DD
	jsonBytes, err := json.Marshal(quoDraft)
	require.NoError(t, err)
	assert.Contains(t, string(jsonBytes), `"validity_date":"2026-06-30"`)

	// 3. Update status to Accepted -> AcceptedDate must be populated
	timeBefore := time.Now().Add(-1 * time.Second)
	updated, err := svc.Update(ctx, quoDraft.QuotationID, &models.Quotation{
		Status: models.QuotationStatusAccepted,
	}, "admin")
	require.NoError(t, err)
	require.NotNil(t, updated.AcceptedDate, "AcceptedDate should be set when status becomes Accepted")
	assert.True(t, updated.AcceptedDate.After(timeBefore), "AcceptedDate should be recent")
	firstAcceptedDate := *updated.AcceptedDate

	// 4. Update Remark while status stays Accepted -> AcceptedDate should NOT change
	time.Sleep(10 * time.Millisecond)
	updatedRemark, err := svc.Update(ctx, quoDraft.QuotationID, &models.Quotation{
		Remark: "Updated note",
	}, "admin")
	require.NoError(t, err)
	require.NotNil(t, updatedRemark.AcceptedDate)
	assert.Equal(t, firstAcceptedDate.UnixNano(), updatedRemark.AcceptedDate.UnixNano(), "AcceptedDate should not change on non-status update")

	// 5. Change to Draft, then back to Accepted -> AcceptedDate MUST be updated to new timestamp
	_, err = svc.Update(ctx, quoDraft.QuotationID, &models.Quotation{
		Status: models.QuotationStatusDraft,
	}, "admin")
	require.NoError(t, err)

	time.Sleep(50 * time.Millisecond)
	timeBeforeReaccept := time.Now().Add(-1 * time.Second)
	reaccepted, err := svc.Update(ctx, quoDraft.QuotationID, &models.Quotation{
		Status: models.QuotationStatusAccepted,
	}, "admin")
	require.NoError(t, err)
	require.NotNil(t, reaccepted.AcceptedDate)
	assert.True(t, reaccepted.AcceptedDate.After(timeBeforeReaccept))
	assert.True(t, reaccepted.AcceptedDate.After(firstAcceptedDate), "AcceptedDate should be renewed on re-acceptance")

	// 6. Create quotation directly with Status = Accepted -> AcceptedDate populated on create
	quoDirectAccepted := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "QUO-TEST-ACCEPTED-02",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   models.DateOnlyPtr(vDate),
		Status:         models.QuotationStatusAccepted,
		CreatedBy:      "admin",
	}
	require.NoError(t, svc.Create(ctx, &quoDirectAccepted))
	assert.NotNil(t, quoDirectAccepted.AcceptedDate, "AcceptedDate should be populated when quotation is created as Accepted")
}

func TestQuotationService_LazyAutoExpire(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama: "PT Auto Expire Test",
		NPWP: "08.765.432.1-087.000",
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	now := time.Now()
	pastDate1 := models.DateOnlyPtr(now.AddDate(0, 0, -2))
	pastDate2 := models.DateOnlyPtr(now.AddDate(0, 0, -5))
	pastDate3 := models.DateOnlyPtr(now.AddDate(0, 0, -10))
	pastDate4 := models.DateOnlyPtr(now.AddDate(0, 0, -1))
	futureDate1 := models.DateOnlyPtr(now.AddDate(0, 1, 0))
	futureDate2 := models.DateOnlyPtr(now.AddDate(0, 2, 0))

	// 1. Setup quotations with various statuses and validity dates
	qDraftPast := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "AUTO-EXP-01",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   pastDate1,
		Status:         models.QuotationStatusDraft,
		CreatedBy:      "admin",
	}
	require.NoError(t, svc.Create(ctx, &qDraftPast))

	qIssuedPast := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "AUTO-EXP-02",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   pastDate2,
		Status:         models.QuotationStatusIssued,
		CreatedBy:      "admin",
	}
	require.NoError(t, svc.Create(ctx, &qIssuedPast))

	acceptedTime := now.AddDate(0, 0, -15)
	qAcceptedPast := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "AUTO-EXP-03",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   pastDate3,
		AcceptedDate:   &acceptedTime,
		Status:         models.QuotationStatusAccepted,
		CreatedBy:      "admin",
	}
	require.NoError(t, svc.Create(ctx, &qAcceptedPast))

	qRejectedPast := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "AUTO-EXP-04",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   pastDate4,
		Status:         models.QuotationStatusRejected,
		CreatedBy:      "admin",
	}
	require.NoError(t, svc.Create(ctx, &qRejectedPast))

	qDraftFuture := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "AUTO-EXP-05",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   futureDate1,
		Status:         models.QuotationStatusDraft,
		CreatedBy:      "admin",
	}
	require.NoError(t, svc.Create(ctx, &qDraftFuture))

	qAcceptedFuture := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "AUTO-EXP-06",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   futureDate2,
		Status:         models.QuotationStatusAccepted,
		CreatedBy:      "admin",
	}
	require.NoError(t, svc.Create(ctx, &qAcceptedFuture))

	qNoValidity := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "AUTO-EXP-07",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   nil,
		Status:         models.QuotationStatusDraft,
		CreatedBy:      "admin",
	}
	require.NoError(t, svc.Create(ctx, &qNoValidity))

	// 2. Direct AutoExpire invocation test
	affected, err := svc.AutoExpire(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(3), affected, "Should transition exactly 3 past quotations (Draft, Issued, Accepted)")

	// 3. Verify DB state
	var chkDraftPast, chkIssuedPast, chkAcceptedPast, chkRejectedPast, chkDraftFuture, chkAcceptedFuture, chkNoValidity models.Quotation
	require.NoError(t, dbInstance.DB.First(&chkDraftPast, qDraftPast.QuotationID).Error)
	assert.Equal(t, models.QuotationStatusExpired, chkDraftPast.Status)

	require.NoError(t, dbInstance.DB.First(&chkIssuedPast, qIssuedPast.QuotationID).Error)
	assert.Equal(t, models.QuotationStatusExpired, chkIssuedPast.Status)

	require.NoError(t, dbInstance.DB.First(&chkAcceptedPast, qAcceptedPast.QuotationID).Error)
	assert.Equal(t, models.QuotationStatusExpired, chkAcceptedPast.Status)
	assert.NotNil(t, chkAcceptedPast.AcceptedDate, "AcceptedDate must be preserved when quotation expires")

	require.NoError(t, dbInstance.DB.First(&chkRejectedPast, qRejectedPast.QuotationID).Error)
	assert.Equal(t, models.QuotationStatusRejected, chkRejectedPast.Status, "Rejected quotation must stay Rejected")

	require.NoError(t, dbInstance.DB.First(&chkDraftFuture, qDraftFuture.QuotationID).Error)
	assert.Equal(t, models.QuotationStatusDraft, chkDraftFuture.Status, "Future draft quotation must stay Draft")

	require.NoError(t, dbInstance.DB.First(&chkAcceptedFuture, qAcceptedFuture.QuotationID).Error)
	assert.Equal(t, models.QuotationStatusAccepted, chkAcceptedFuture.Status, "Future accepted quotation must stay Accepted")

	require.NoError(t, dbInstance.DB.First(&chkNoValidity, qNoValidity.QuotationID).Error)
	assert.Equal(t, models.QuotationStatusDraft, chkNoValidity.Status, "Quotation without validity date must stay Draft")

	// 4. Test Lazy sweep on Read Queries (GetByID, List, GetByQuotationNo, ListByClient)
	// Create another past quotation via direct DB insert with Draft status
	qLazy := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "AUTO-EXP-LAZY-01",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   pastDate1,
		Status:         models.QuotationStatusDraft,
		CreatedBy:      "tester",
	}
	require.NoError(t, dbInstance.DB.Create(&qLazy).Error)
	assert.Equal(t, models.QuotationStatusDraft, qLazy.Status)

	// Calling GetByID triggers lazy auto-expire
	fetchedByID, err := svc.GetByID(ctx, qLazy.QuotationID)
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusExpired, fetchedByID.Status, "GetByID must return auto-expired status")

	// Insert another past quotation directly
	qLazyList := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "AUTO-EXP-LAZY-02",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   pastDate1,
		Status:         models.QuotationStatusIssued,
		CreatedBy:      "tester",
	}
	require.NoError(t, dbInstance.DB.Create(&qLazyList).Error)

	// Calling List triggers lazy auto-expire
	listRes, err := svc.List(ctx, models.QuotationFilter{Search: "AUTO-EXP-LAZY-02"})
	require.NoError(t, err)
	require.Len(t, listRes.Data, 1)
	assert.Equal(t, models.QuotationStatusExpired, listRes.Data[0].Status, "List query must return auto-expired status")

	// Insert another past quotation for GetByQuotationNo
	qLazyNo := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "AUTO-EXP-LAZY-03",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   pastDate1,
		Status:         models.QuotationStatusDraft,
		CreatedBy:      "tester",
	}
	require.NoError(t, dbInstance.DB.Create(&qLazyNo).Error)

	fetchedByNo, err := svc.GetByQuotationNo(ctx, "AUTO-EXP-LAZY-03")
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusExpired, fetchedByNo.Status, "GetByQuotationNo must return auto-expired status")

	// Insert another past quotation for ListByClient
	qLazyClient := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "AUTO-EXP-LAZY-04",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   pastDate1,
		Status:         models.QuotationStatusDraft,
		CreatedBy:      "tester",
	}
	require.NoError(t, dbInstance.DB.Create(&qLazyClient).Error)

	clientQuotations, err := svc.ListByClient(ctx, client.ClientID)
	require.NoError(t, err)
	for _, cq := range clientQuotations {
		if cq.QuotationNo == "AUTO-EXP-LAZY-04" {
			assert.Equal(t, models.QuotationStatusExpired, cq.Status, "ListByClient must return auto-expired status")
		}
	}
}

func TestQuotationService_AutoExpireAsync(t *testing.T) {
	dbInstance := setupTestDB(t)
	ctx := context.Background()

	client := models.Client{
		Nama: "PT Auto Expire Async",
		NPWP: "09.111.222.3-444.000",
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	pastDate := models.DateOnlyPtr(time.Now().AddDate(0, 0, -3))
	q := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "AUTO-EXP-ASYNC-01",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		ValidityDate:   pastDate,
		Status:         models.QuotationStatusDraft,
		CreatedBy:      "tester",
	}
	require.NoError(t, dbInstance.DB.Create(&q).Error)

	// Burst concurrent hit-and-run triggers must coalesce safely without errors or race conditions
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			services.AutoExpireQuotationsAsync(dbInstance.DB)
		}()
	}
	wg.Wait()

	// Wait briefly for the coalesced background goroutine to persist status transition
	require.Eventually(t, func() bool {
		var reloaded models.Quotation
		if err := dbInstance.DB.WithContext(ctx).First(&reloaded, q.QuotationID).Error; err != nil {
			return false
		}
		return reloaded.Status == models.QuotationStatusExpired
	}, 2*time.Second, 20*time.Millisecond, "Background AutoExpireQuotationsAsync should mark past quotation Expired")
}

func TestQuotationService_AutoQuotationNo(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama: "PT Auto Number Test",
		NPWP: "07.654.321.0-987.000",
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	now := time.Now()
	expectedPrefix := fmt.Sprintf("BGS/QUO/%04d/%02d/", now.Year(), int(now.Month()))

	// 1. Initial next auto number should be 0001
	nextNo1, err := svc.GenerateQuotationNo(ctx)
	require.NoError(t, err)
	assert.Equal(t, expectedPrefix+"0001", nextNo1)

	// 2. Create quotation with empty QuotationNo -> auto-assigns 0001
	qAuto1 := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "",
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusDraft,
		CreatedBy:      "tester",
	}
	require.NoError(t, svc.Create(ctx, &qAuto1))
	assert.Equal(t, expectedPrefix+"0001", qAuto1.QuotationNo)

	// 3. Next auto number should now be 0002
	nextNo2, err := svc.GenerateQuotationNo(ctx)
	require.NoError(t, err)
	assert.Equal(t, expectedPrefix+"0002", nextNo2)

	// 4. Create another quotation with manual/custom number and different status (e.g. Rejected)
	qCustom := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "CUSTOM-QUO-MANUAL/2026/XYZ",
		ShippingMethod: "Air International",
		Commodity:      models.StringArray{"Silver"},
		Status:         models.QuotationStatusRejected,
		CreatedBy:      "tester",
	}
	require.NoError(t, svc.Create(ctx, &qCustom))
	assert.Equal(t, "CUSTOM-QUO-MANUAL/2026/XYZ", qCustom.QuotationNo)

	// 5. Next auto number should count both quotations and increment to 0003
	// "auto number XXXX dihitung dalam tahun yg sama, tanpa memperdulikan number atau status quotation"
	nextNo3, err := svc.GenerateQuotationNo(ctx)
	require.NoError(t, err)
	assert.Equal(t, expectedPrefix+"0003", nextNo3)

	// 6. Create another quotation with empty QuotationNo -> automatically receives 0003
	qAuto2 := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		QuotationNo:    "",
		ShippingMethod: "Sea Domestic",
		Commodity:      models.StringArray{"General Cargo"},
		Status:         models.QuotationStatusAccepted,
		CreatedBy:      "tester",
	}
	require.NoError(t, svc.Create(ctx, &qAuto2))
	assert.Equal(t, expectedPrefix+"0003", qAuto2.QuotationNo)
}

func TestQuotationService_ArchivedStatusRules(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama: "PT Archive Status Test Client",
	}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// 1. Cannot create new quotation directly with status Archived (or archieved)
	qDirectArchived := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusArchived,
	}
	err := svc.Create(ctx, &qDirectArchived)
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationStatusTransition))

	// 2. Create quotation with status Draft
	q := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusDraft,
	}
	require.NoError(t, svc.Create(ctx, &q))

	// 3. Attempting transition from Draft to Archived must fail
	_, err = svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: models.QuotationStatusArchived,
	}, "tester")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationStatusTransition))

	// 4. Transition Draft -> Issued
	_, err = svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: models.QuotationStatusIssued,
	}, "tester")
	require.NoError(t, err)

	// Attempting transition from Issued to Archived must fail
	_, err = svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: models.QuotationStatusArchived,
	}, "tester")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationStatusTransition))

	// 5. Transition Issued -> Accepted
	_, err = svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: models.QuotationStatusAccepted,
	}, "tester")
	require.NoError(t, err)

	// Attempting transition from Accepted to Archived must fail
	_, err = svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: models.QuotationStatusArchived,
	}, "tester")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationStatusTransition))

	// 6. Transition Accepted -> Expired
	_, err = svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: models.QuotationStatusExpired,
	}, "tester")
	require.NoError(t, err)

	// 7. Transition from Expired to Archived (with "archieved" spelling test) must SUCCEED!
	updArchived, err := svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: "archieved",
	}, "tester")
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusArchived, updArchived.Status)

	// 8. Once Archived, any update or status change must be rejected with ErrQuotationLocked
	_, err = svc.Update(ctx, q.QuotationID, &models.Quotation{
		Status: models.QuotationStatusDraft,
	}, "tester")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationLocked))

	_, err = svc.Update(ctx, q.QuotationID, &models.Quotation{
		Remark: "Should not change",
	}, "tester")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationLocked))

	// 9. Deleting Archived quotation must be rejected with ErrQuotationLocked
	err = svc.Delete(ctx, q.QuotationID, "tester")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationLocked))
}

func TestQuotationService_LifecycleAndStatusTransitions(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	client := models.Client{Nama: "PT Lifecycle Test Client"}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// --- 1. DRAFT LIFECYCLE ---
	qDraft := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusDraft,
	}
	require.NoError(t, svc.Create(ctx, &qDraft))

	// Draft cannot transition directly to Accepted, Rejected, Expired, or Archived
	for _, invalidTarget := range []string{models.QuotationStatusAccepted, models.QuotationStatusRejected, models.QuotationStatusExpired, models.QuotationStatusArchived} {
		_, err := svc.Update(ctx, qDraft.QuotationID, &models.Quotation{Status: invalidTarget}, "tester")
		require.Error(t, err, "Draft should not transition directly to %s", invalidTarget)
		assert.True(t, errors.Is(err, services.ErrQuotationStatusTransition))
	}

	// Draft can be deleted
	qDraftToDelete := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusDraft,
	}
	require.NoError(t, svc.Create(ctx, &qDraftToDelete))
	require.NoError(t, svc.Delete(ctx, qDraftToDelete.QuotationID, "tester"))

	// Draft can transition to Issued
	qIssued, err := svc.Update(ctx, qDraft.QuotationID, &models.Quotation{Status: models.QuotationStatusIssued}, "tester")
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusIssued, qIssued.Status)

	// --- 2. ISSUED LIFECYCLE ---
	// Issued CANNOT be deleted
	err = svc.Delete(ctx, qIssued.QuotationID, "tester")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationLocked))

	// Issued cannot transition back to Draft, or jump to Expired/Archived
	for _, invalidTarget := range []string{models.QuotationStatusDraft, models.QuotationStatusExpired, models.QuotationStatusArchived} {
		_, err := svc.Update(ctx, qIssued.QuotationID, &models.Quotation{Status: invalidTarget}, "tester")
		require.Error(t, err, "Issued should not transition to %s", invalidTarget)
		assert.True(t, errors.Is(err, services.ErrQuotationStatusTransition))
	}

	// Issued can transition to Rejected
	qIssuedToReject := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Gold"},
		Status:         models.QuotationStatusDraft,
	}
	require.NoError(t, svc.Create(ctx, &qIssuedToReject))
	_, err = svc.Update(ctx, qIssuedToReject.QuotationID, &models.Quotation{Status: models.QuotationStatusIssued}, "tester")
	require.NoError(t, err)
	qRejected, err := svc.Update(ctx, qIssuedToReject.QuotationID, &models.Quotation{Status: models.QuotationStatusRejected}, "tester")
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusRejected, qRejected.Status)

	// Rejected cannot be deleted and cannot transition to anything
	err = svc.Delete(ctx, qRejected.QuotationID, "tester")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationLocked))
	_, err = svc.Update(ctx, qRejected.QuotationID, &models.Quotation{Status: models.QuotationStatusDraft}, "tester")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationLocked))

	// Issued can transition to Accepted
	qAccepted, err := svc.Update(ctx, qIssued.QuotationID, &models.Quotation{Status: models.QuotationStatusAccepted}, "tester")
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusAccepted, qAccepted.Status)
	assert.NotNil(t, qAccepted.AcceptedDate)

	// --- 3. ACCEPTED LIFECYCLE ---
	// Accepted CANNOT be deleted
	err = svc.Delete(ctx, qAccepted.QuotationID, "tester")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationLocked))

	// Accepted cannot transition to Draft, Issued, Rejected, Archived
	for _, invalidTarget := range []string{models.QuotationStatusDraft, models.QuotationStatusIssued, models.QuotationStatusRejected, models.QuotationStatusArchived} {
		_, err := svc.Update(ctx, qAccepted.QuotationID, &models.Quotation{Status: invalidTarget}, "tester")
		require.Error(t, err, "Accepted should not transition to %s", invalidTarget)
		assert.True(t, errors.Is(err, services.ErrQuotationStatusTransition))
	}

	// Accepted can transition to Expired, and validity_date is forced to today!
	initialValidityDate := time.Now().AddDate(0, 6, 0)
	_, err = svc.Update(ctx, qAccepted.QuotationID, &models.Quotation{
		ValidityDate: models.DateOnlyPtr(initialValidityDate),
	}, "tester")
	require.NoError(t, err)

	qExpired, err := svc.Update(ctx, qAccepted.QuotationID, &models.Quotation{
		Status: models.QuotationStatusExpired,
	}, "tester")
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusExpired, qExpired.Status)
	require.NotNil(t, qExpired.ValidityDate)
	todayStr := time.Now().Format("2006-01-02")
	assert.Equal(t, todayStr, qExpired.ValidityDate.String(), "validity_date must be forced to today upon manual expiration")

	// --- 4. EXPIRED LIFECYCLE ---
	// Expired CANNOT be deleted
	err = svc.Delete(ctx, qExpired.QuotationID, "tester")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationLocked))

	// Expired can only transition to Archived
	for _, invalidTarget := range []string{models.QuotationStatusDraft, models.QuotationStatusIssued, models.QuotationStatusAccepted, models.QuotationStatusRejected} {
		_, err := svc.Update(ctx, qExpired.QuotationID, &models.Quotation{Status: invalidTarget}, "tester")
		require.Error(t, err, "Expired should not transition to %s", invalidTarget)
	}

	qArchived, err := svc.Update(ctx, qExpired.QuotationID, &models.Quotation{Status: models.QuotationStatusArchived}, "tester")
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusArchived, qArchived.Status)

	// --- 5. ARCHIVED LIFECYCLE ---
	// Archived CANNOT be deleted
	err = svc.Delete(ctx, qArchived.QuotationID, "tester")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationLocked))
}

func TestQuotationService_AdminPermissionOverride(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()
	adminCtx := services.WithQuotationAdmin(ctx, true)

	client := models.Client{Nama: "PT Admin Override Client"}
	require.NoError(t, dbInstance.DB.Create(&client).Error)

	// 1. Create a quotation in Accepted status
	initialAcceptedDate := time.Now().AddDate(0, 0, -5)
	qAccepted := models.Quotation{
		ClientID:       &client.ClientID,
		ClientName:     client.Nama,
		ShippingMethod: "Air Domestic",
		Commodity:      models.StringArray{"Electronics"},
		Status:         models.QuotationStatusAccepted,
		AcceptedDate:   &initialAcceptedDate,
	}
	require.NoError(t, svc.Create(ctx, &qAccepted))
	assert.NotNil(t, qAccepted.AcceptedDate)

	// 2. Normal user cannot downgrade Accepted to Draft or Issued
	_, err := svc.Update(ctx, qAccepted.QuotationID, &models.Quotation{Status: models.QuotationStatusDraft}, "user")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationStatusTransition))

	// 3. quotation:admin downgrades Accepted to Draft -> accepted_date becomes NULL
	qDraft, err := svc.Update(adminCtx, qAccepted.QuotationID, &models.Quotation{Status: models.QuotationStatusDraft}, "admin")
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusDraft, qDraft.Status)
	assert.Nil(t, qDraft.AcceptedDate, "AcceptedDate must be cleared to nil upon downgrade to Draft")

	// Re-fetch from DB to verify persistence of NULL accepted_date
	reloaded, err := svc.GetByID(ctx, qAccepted.QuotationID)
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusDraft, reloaded.Status)
	assert.Nil(t, reloaded.AcceptedDate, "AcceptedDate in DB must be NULL")

	// 4. Admin transitions to Accepted -> accepted_date is stamped
	qAccepted2, err := svc.Update(adminCtx, qAccepted.QuotationID, &models.Quotation{Status: models.QuotationStatusAccepted}, "admin")
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusAccepted, qAccepted2.Status)
	assert.NotNil(t, qAccepted2.AcceptedDate)

	// 5. Admin downgrades Accepted to Issued -> accepted_date becomes NULL again
	qIssued, err := svc.Update(adminCtx, qAccepted.QuotationID, &models.Quotation{Status: models.QuotationStatusIssued}, "admin")
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusIssued, qIssued.Status)
	assert.Nil(t, qIssued.AcceptedDate, "AcceptedDate must be cleared to nil upon downgrade to Issued")

	reloaded2, err := svc.GetByID(ctx, qAccepted.QuotationID)
	require.NoError(t, err)
	assert.Nil(t, reloaded2.AcceptedDate)

	// 6. Admin transitions to Expired -> validity_date is stamped to today
	qExpired, err := svc.Update(adminCtx, qAccepted.QuotationID, &models.Quotation{Status: models.QuotationStatusExpired}, "admin")
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusExpired, qExpired.Status)
	require.NotNil(t, qExpired.ValidityDate)
	todayStr := time.Now().Format("2006-01-02")
	assert.Equal(t, todayStr, qExpired.ValidityDate.String(), "validity_date must be set to today when admin sets Expired")

	// 7. Admin transitions to Archived -> validity_date stamped to today
	qArchived, err := svc.Update(adminCtx, qAccepted.QuotationID, &models.Quotation{Status: models.QuotationStatusArchived}, "admin")
	require.NoError(t, err)
	assert.Equal(t, models.QuotationStatusArchived, qArchived.Status)
	require.NotNil(t, qArchived.ValidityDate)
	assert.Equal(t, todayStr, qArchived.ValidityDate.String(), "validity_date must be set to today when admin sets Archived")

	// 8. Admin can delete non-draft quotation (normal user cannot)
	err = svc.Delete(ctx, qArchived.QuotationID, "user")
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationLocked))

	err = svc.Delete(adminCtx, qArchived.QuotationID, "admin")
	require.NoError(t, err, "Admin with quotation:admin permission must be able to delete non-draft quotation")

	_, err = svc.GetByID(ctx, qArchived.QuotationID)
	require.Error(t, err)
	assert.True(t, errors.Is(err, services.ErrQuotationNotFound))
}

func TestQuotationService_ClearValidityAndRemark(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	validDate := models.NewDateOnly(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
	initial := models.Quotation{
		QuotationNo:       "QUO-CLEAR-TEST-001",
		ClientName:        "Test Client Clear",
		ShippingMethod:    "Air Domestic",
		Commodity:         models.StringArray{"General Cargo"},
		Status:            models.QuotationStatusDraft,
		QuotationValidity: "31st December 2026",
		ValidityDate:      &validDate,
		Remark:            "Initial remark note",
	}
	err := svc.Create(ctx, &initial)
	require.NoError(t, err)
	assert.Equal(t, "31st December 2026", initial.QuotationValidity)
	require.NotNil(t, initial.ValidityDate)
	assert.Equal(t, "2026-12-31", initial.ValidityDate.String())
	assert.Equal(t, "Initial remark note", initial.Remark)

	// Update with ClearValidityText, ClearValidityDate, and ClearRemark
	cleared, err := svc.Update(ctx, initial.QuotationID, &models.Quotation{
		ClearValidityText: true,
		ClearValidityDate: true,
		ClearRemark:       true,
	}, "tester")
	require.NoError(t, err)
	assert.Equal(t, "", cleared.QuotationValidity)
	assert.Nil(t, cleared.ValidityDate)
	assert.Equal(t, "", cleared.Remark)

	// Verify persistence in DB
	reloaded, err := svc.GetByID(ctx, initial.QuotationID)
	require.NoError(t, err)
	assert.Equal(t, "", reloaded.QuotationValidity)
	assert.Nil(t, reloaded.ValidityDate)
	assert.Equal(t, "", reloaded.Remark)
}

func TestValidateQuotationRoutesAndItems_ViseverseConstraints(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	t.Run("rejects viseverse=true for export route", func(t *testing.T) {
		err := svc.Create(ctx, &models.Quotation{
			QuotationNo: "QUO-VV-EXP-001",
			ClientName:  "Test Client VV",
			Status:      models.QuotationStatusDraft,
			Routes: []models.QuotationRoute{
				{
					RouteName:       "Surabaya - Hong Kong",
					CarrierCode:     "CX",
					RouteType:       models.RouteExport,
					OriginName:      "Surabaya",
					DestinationName: "Hong Kong",
					Viseverse:       true,
				},
			},
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, services.ErrInvalidQuotationData)
	})

	t.Run("rejects viseverse=true for import route", func(t *testing.T) {
		err := svc.Create(ctx, &models.Quotation{
			QuotationNo: "QUO-VV-IMP-001",
			ClientName:  "Test Client VV",
			Status:      models.QuotationStatusDraft,
			Routes: []models.QuotationRoute{
				{
					RouteName:       "Hong Kong - Surabaya",
					CarrierCode:     "CX",
					RouteType:       models.RouteImport,
					OriginName:      "Hong Kong",
					DestinationName: "Surabaya",
					Viseverse:       true,
				},
			},
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, services.ErrInvalidQuotationData)
	})

	t.Run("allows export/import with viseverse omitted (default false) and domestic with viseverse=true", func(t *testing.T) {
		q := models.Quotation{
			QuotationNo: "QUO-VV-OK-001",
			ClientName:  "Test Client VV",
			Status:      models.QuotationStatusDraft,
			Routes: []models.QuotationRoute{
				{
					RouteName:       "Surabaya - Hong Kong",
					CarrierCode:     "CX",
					RouteType:       models.RouteExport,
					OriginName:      "Surabaya",
					DestinationName: "Hong Kong",
				},
				{
					RouteName:       "Jakarta - Surabaya",
					CarrierCode:     "GA",
					RouteType:       models.RouteDomestic,
					OriginName:      "Jakarta",
					DestinationName: "Surabaya",
					Viseverse:       true,
				},
			},
		}
		err := svc.Create(ctx, &q)
		require.NoError(t, err)

		reloaded, err := svc.GetByID(ctx, q.QuotationID)
		require.NoError(t, err)
		require.Len(t, reloaded.Routes, 2)
		assert.False(t, reloaded.Routes[0].Viseverse)
		assert.True(t, reloaded.Routes[1].Viseverse)
	})
}

func TestQuotationService_List_RouteExistsFilters(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	require.NoError(t, svc.Create(ctx, &models.Quotation{
		QuotationNo: "QUO-FLT-001",
		ClientName:  "Client Filter 1",
		Status:      models.QuotationStatusDraft,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Surabaya - Hong Kong (CX)",
				CarrierCode:     "CX",
				RouteType:       models.RouteExport,
				OriginName:      "Surabaya",
				DestinationName: "Hong Kong",
			},
		},
	}))
	require.NoError(t, svc.Create(ctx, &models.Quotation{
		QuotationNo: "QUO-FLT-002",
		ClientName:  "Client Filter 2",
		Status:      models.QuotationStatusDraft,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Singapore (SQ)",
				CarrierCode:     "SQ",
				RouteType:       models.RouteExport,
				OriginName:      "Jakarta",
				DestinationName: "Singapore",
			},
		},
	}))

	resOrig, err := svc.List(ctx, models.QuotationFilter{OriginName: "surabaya"})
	require.NoError(t, err)
	require.Len(t, resOrig.Data, 1)
	assert.Equal(t, "QUO-FLT-001", resOrig.Data[0].QuotationNo)

	resDest, err := svc.List(ctx, models.QuotationFilter{DestinationName: "singapore"})
	require.NoError(t, err)
	require.Len(t, resDest.Data, 1)
	assert.Equal(t, "QUO-FLT-002", resDest.Data[0].QuotationNo)

	resCarrier, err := svc.List(ctx, models.QuotationFilter{CarrierCode: "cx"})
	require.NoError(t, err)
	require.Len(t, resCarrier.Data, 1)
	assert.Equal(t, "QUO-FLT-001", resCarrier.Data[0].QuotationNo)

	resMismatch, err := svc.List(ctx, models.QuotationFilter{OriginName: "Surabaya", CarrierCode: "SQ"})
	require.NoError(t, err)
	assert.Empty(t, resMismatch.Data)
}

func TestQuotationService_List_FilterByStatusArray(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewQuotationService(dbInstance)
	ctx := context.Background()

	for _, tc := range []struct {
		no     string
		status string
	}{
		{no: "QUO-ST-DRAFT", status: models.QuotationStatusDraft},
		{no: "QUO-ST-ISSUED", status: models.QuotationStatusIssued},
		{no: "QUO-ST-ACCEPTED", status: models.QuotationStatusAccepted},
	} {
		require.NoError(t, svc.Create(ctx, &models.Quotation{
			QuotationNo: tc.no,
			ClientName:  "Status Filter Client",
			Status:      tc.status,
		}))
	}

	// Empty status slice -> returns all statuses
	resAll, err := svc.List(ctx, models.QuotationFilter{})
	require.NoError(t, err)
	assert.Equal(t, int64(3), resAll.Total)

	// Slice with whitespace-only entries -> returns all statuses
	resBlank, err := svc.List(ctx, models.QuotationFilter{Status: []string{"  ", ""}})
	require.NoError(t, err)
	assert.Equal(t, int64(3), resBlank.Total)

	// Multiple statuses -> Issued + Accepted
	resMulti, err := svc.List(ctx, models.QuotationFilter{Status: []string{"issued", "Accepted"}})
	require.NoError(t, err)
	assert.Equal(t, int64(2), resMulti.Total)
}

