package services

import (
	"context"
	"path/filepath"
	"testing"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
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
		WeightType: models.WeightNet,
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
		WeightType: models.WeightGross,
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
