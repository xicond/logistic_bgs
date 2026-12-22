package services

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	_ "logistic_bgs/pkg/database/sqlite"
	"logistic_bgs/apps/server/dtos"
	"logistic_bgs/apps/server/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestDB(t *testing.T) *database.DBInstance {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "service_test.db")

	dbInstance, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("Failed to initialize test DB: %v", err)
	}
	_ = MigrateAndSeed(context.Background(), dbInstance, "sqlite")

	return dbInstance
}

func TestParseFloat_NegativeClamping(t *testing.T) {
	tests := []struct {
		input    string
		expected float64
	}{
		{"100.5", 100.5},
		{"0", 0.0},
		{"-50", 0.0},
		{"-0.01", 0.0},
		{"-1,234.56", 0.0},
		{"invalid", 0.0},
		{"", 0.0},
		{"1,500.75", 1500.75},
	}

	for _, tc := range tests {
		val := parseFloat(tc.input)
		if val != tc.expected {
			t.Errorf("parseFloat(%q) = %f; expected %f", tc.input, val, tc.expected)
		}
	}
}

func TestComputeChargeableWeight_NonNegativeAssertion(t *testing.T) {
	clientGross := &models.Client{Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}}}
	clientNet := &models.Client{Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet}}}
	clientTroy := &models.Client{Shipments: []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightTroyounce}}}

	// 1. Both negative weights must clamp strictly to 0
	w1 := computeChargeableWeight(clientGross, -50.0, -100.0)
	assert.Equal(t, 0.0, w1, "Negative weights on gross client must evaluate to 0")

	w2 := computeChargeableWeight(clientNet, -50.0, -100.0)
	assert.Equal(t, 0.0, w2, "Negative weights on net client must evaluate to 0")

	w3 := computeChargeableWeight(clientTroy, -10.0, -20.0)
	assert.Equal(t, 0.0, w3, "Negative weights on troy client must evaluate to 0")

	w4 := computeChargeableWeight(nil, -10.0, -20.0)
	assert.Equal(t, 0.0, w4, "Negative weights on nil client must evaluate to 0")

	// 2. Positive weight with negative alternative should use positive value
	w5 := computeChargeableWeight(clientGross, -50.0, 100.0)
	assert.Equal(t, 100.0, w5, "Positive gross weight must be used")

	w6 := computeChargeableWeight(clientNet, 75.0, -100.0)
	assert.Equal(t, 75.0, w6, "Positive net weight must be used")
}

func TestInvoiceService_NegativeGrandTotalRejected(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)

	// Create test client
	client := models.Client{
		Nama:       "PT Negative Test",
		Kurs:       models.KursKMK,
		Shipments:  []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet}},
		ModifiedBy: "admin",
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&client).Error)

	now := time.Now()
	// Create activity with 0 weight
	act := models.Activity{
		ClientID:      &client.ClientID,
		Client:        client.Nama,
		InstructionNo: "NEG-ACT-001",
		WeightNetto:   0,
		WeightGross:   0,
		StartDate:     &now,
		DueDate:       &now,
	}
	require.NoError(t, dbInstance.DB.WithContext(ctx).Create(&act).Error)

	proformaService := NewProformaService(dbInstance)
	invoiceService := NewInvoiceService(dbInstance, proformaService)

	// Try generating invoice
	inv, err := invoiceService.GenerateFromProforma(ctx, dtos.GenerateInvoiceRequest{
		InvoiceNumber: "INV-NEG-001",
		Period:        "Nov 2026",
		ClientID:      &client.ClientID,
		ActivityIDs:   []uint{act.ID},
	}, "tester")

	// Should either succeed with GrandTotal >= 0 or return error, but never have negative GrandTotal
	if err == nil && inv != nil {
		assert.GreaterOrEqual(t, inv.GrandTotal, 0.0)
		assert.GreaterOrEqual(t, inv.GrandTotalIDR, 0.0)
	}
}
