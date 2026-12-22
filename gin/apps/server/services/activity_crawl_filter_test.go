package services

import (
	"context"
	"path/filepath"
	"testing"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	_ "logistic_bgs/pkg/database/sqlite"
	"logistic_bgs/apps/server/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractSupportedAWBs(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		expected []string
	}{
		{
			name:     "empty string",
			raw:      "",
			expected: nil,
		},
		{
			name:     "supported carrier AWBs",
			raw:      "618-12345678, 126-87654321; 888-11112222 160-33334444/176-55556666 235-77778888",
			expected: []string{"618-12345678", "126-87654321", "888-11112222", "160-33334444", "176-55556666", "235-77778888"},
		},
		{
			name:     "unsupported prefix",
			raw:      "999-12345678 000-88889999",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractSupportedAWBs(tt.raw)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestShouldCrawlActivity(t *testing.T) {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "filter_test.db")
	cfg.DBReplicaHosts = ""
	cfg.DBReplicaDSNs = ""

	inst, err := database.Connect(cfg)
	require.NoError(t, err)
	require.NotNil(t, inst)
	require.NoError(t, MigrateAndSeed(context.Background(), inst, "sqlite"))

	ctx := context.Background()

	// 1. Nil activity or db
	should, awbs := ShouldCrawlActivity(ctx, nil, nil)
	assert.False(t, should)
	assert.Nil(t, awbs)

	// 2. Activity with unsupported AWB
	act := &models.Activity{
		AWBSMU: "999-12345678",
	}
	should, awbs = ShouldCrawlActivity(ctx, inst, act)
	assert.False(t, should)
	assert.Nil(t, awbs)

	// 3. Create client with non-gross weight
	clientNonGross := models.Client{
		Nama:       "Non Gross Client",
		Shipments:  []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet}},
	}
	require.NoError(t, inst.DB.Create(&clientNonGross).Error)

	act.AWBSMU = "618-12345678"
	act.ClientID = &clientNonGross.ClientID
	should, awbs = ShouldCrawlActivity(ctx, inst, act)
	assert.False(t, should)
	assert.Nil(t, awbs)

	// 4. Create client with gross weight
	clientGross := models.Client{
		Nama:       "Gross Client",
		Shipments:  []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, inst.DB.Create(&clientGross).Error)

	act.ClientID = &clientGross.ClientID
	// Without quotation, should be false
	should, awbs = ShouldCrawlActivity(ctx, inst, act)
	assert.False(t, should)
	assert.Nil(t, awbs)

	// 5. Create active quotation, route, and pricing items
	quotation := models.Quotation{
		ClientID:   &clientGross.ClientID,
		ClientName: clientGross.Nama,
		Status:     "Accepted",
	}
	require.NoError(t, inst.DB.Create(&quotation).Error)

	route := models.QuotationRoute{
		QuotationID:     quotation.QuotationID,
		OriginName:      "Jakarta",
		DestinationName: "Surabaya",
		Viseverse:       true,
	}
	require.NoError(t, inst.DB.Create(&route).Error)

	pricingItem := models.QuotationPricingItem{
		RouteID:      route.RouteID,
		ChargeMatrix: "per_kg",
	}
	require.NoError(t, inst.DB.Create(&pricingItem).Error)

	// 6. Test matching with location
	act.FromLocation = "Jakarta"
	act.ToLocation = "Surabaya"
	should, awbs = ShouldCrawlActivity(ctx, inst, act)
	assert.True(t, should)
	assert.Equal(t, []string{"618-12345678"}, awbs)

	// 7. Test matching viseverse location
	act.FromLocation = "Surabaya"
	act.ToLocation = "Jakarta"
	should, awbs = ShouldCrawlActivity(ctx, inst, act)
	assert.True(t, should)
	assert.Equal(t, []string{"618-12345678"}, awbs)

	// 8. Test without location (fallback to any route with matrix)
	act.FromLocation = ""
	act.ToLocation = ""
	should, awbs = ShouldCrawlActivity(ctx, inst, act)
	assert.True(t, should)
	assert.Equal(t, []string{"618-12345678"}, awbs)
}

func TestFindActivitiesSharingAWB(t *testing.T) {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "sharing_awb_test.db")
	cfg.DBReplicaHosts = ""
	cfg.DBReplicaDSNs = ""

	inst, err := database.Connect(cfg)
	require.NoError(t, err)
	require.NotNil(t, inst)
	require.NoError(t, MigrateAndSeed(context.Background(), inst, "sqlite"))

	ctx := context.Background()

	// Create 3 activities: 2 sharing AWB 618-11112222, 1 with prefix-similar AWB 618-111122229, 1 soft-deleted
	act1 := models.Activity{Client: "Client A", InstructionNo: "INS-001", AWBSMU: "618-11112222", WeightGross: 100}
	act2 := models.Activity{Client: "Client A", InstructionNo: "INS-002", AWBSMU: "160-99998888, 618-11112222", WeightGross: 50}
	actOther := models.Activity{Client: "Client A", InstructionNo: "INS-003", AWBSMU: "618-111122229", WeightGross: 20}
	actDeleted := models.Activity{Client: "Client A", InstructionNo: "INS-004", AWBSMU: "618-11112222", WeightGross: 30}

	require.NoError(t, inst.DB.Create(&act1).Error)
	require.NoError(t, inst.DB.Create(&act2).Error)
	require.NoError(t, inst.DB.Create(&actOther).Error)
	require.NoError(t, inst.DB.Create(&actDeleted).Error)
	require.NoError(t, inst.DB.Delete(&actDeleted).Error)

	// Shared AWB should match act1 and act2 only (not actOther, not actDeleted)
	matched, isMulti := FindActivitiesSharingAWB(ctx, inst, "618-11112222")
	assert.True(t, isMulti)
	require.Len(t, matched, 2)
	assert.Equal(t, act1.ID, matched[0].ID)
	assert.Equal(t, act2.ID, matched[1].ID)

	// Single AWB should return isMulti = false
	matchedSingle, isMultiSingle := FindActivitiesSharingAWB(ctx, inst, "160-99998888")
	assert.False(t, isMultiSingle)
	require.Len(t, matchedSingle, 1)
	assert.Equal(t, act2.ID, matchedSingle[0].ID)
}
