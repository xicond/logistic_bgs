package services_test

import (
	"context"
	"strings"
	"testing"

	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/services"
)

func TestCommodityServiceDefaultSeedingAndList(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewCommodityService(dbInstance)

	// 1. Verify all 37 default commodities are seeded
	list, err := svc.List(ctx, "")
	if err != nil {
		t.Fatalf("Failed to list commodities: %v", err)
	}

	if len(list) != len(database.DefaultCommodities) {
		t.Fatalf("Expected %d commodities, got %d", len(database.DefaultCommodities), len(list))
	}

	// Verify alphabetical order
	for i := 1; i < len(list); i++ {
		if strings.ToLower(list[i-1].Nama) > strings.ToLower(list[i].Nama) {
			t.Errorf("Commodities not sorted alphabetically: %s comes after %s", list[i].Nama, list[i-1].Nama)
		}
	}

	// 2. Test search filter case-insensitivity
	filtered, err := svc.List(ctx, "gold")
	if err != nil {
		t.Fatalf("Failed to list filtered commodities: %v", err)
	}
	if len(filtered) == 0 {
		t.Fatalf("Expected commodities matching 'gold', got 0")
	}
	for _, item := range filtered {
		if !strings.Contains(strings.ToLower(item.Nama), "gold") {
			t.Errorf("Expected item '%s' to contain 'gold'", item.Nama)
		}
	}

	// 3. Test uniqueness constraint on nama when active
	duplicate := models.Commodity{Nama: "Gold"}
	err = dbInstance.DB.WithContext(ctx).Create(&duplicate).Error
	if err == nil {
		t.Errorf("Expected error when inserting duplicate commodity name, got nil")
	}
}
