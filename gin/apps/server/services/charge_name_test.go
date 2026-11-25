package services_test

import (
	"logistic_bgs/apps/server/services"
	"context"
	"strings"
	"testing"

	"logistic_bgs/apps/server/models"
)

func TestChargeNameServiceDefaultSeedingAndList(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewChargeNameService(dbInstance)

	// 1. Verify all 18 default charge names are seeded
	list, err := svc.List(ctx, "")
	if err != nil {
		t.Fatalf("Failed to list charge names: %v", err)
	}

	if len(list) != len(services.DefaultChargeNames) {
		t.Fatalf("Expected %d charge names, got %d", len(services.DefaultChargeNames), len(list))
	}

	// Verify alphabetical order
	for i := 1; i < len(list); i++ {
		if strings.ToLower(list[i-1].Nama) > strings.ToLower(list[i].Nama) {
			t.Errorf("Charge names not sorted alphabetically: %s comes after %s", list[i].Nama, list[i-1].Nama)
		}
	}

	// 2. Test search filter case-insensitivity
	filtered, err := svc.List(ctx, "insurance")
	if err != nil {
		t.Fatalf("Failed to list filtered charge names: %v", err)
	}
	if len(filtered) == 0 {
		t.Fatalf("Expected charge names matching 'insurance', got 0")
	}
	for _, item := range filtered {
		if !strings.Contains(strings.ToLower(item.Nama), "insurance") {
			t.Errorf("Expected item '%s' to contain 'insurance'", item.Nama)
		}
	}

	// 3. Test uniqueness constraint on nama when active
	duplicate := models.ChargeName{Nama: "Base Charge"}
	err = dbInstance.DB.WithContext(ctx).Create(&duplicate).Error
	if err == nil {
		t.Errorf("Expected error when inserting duplicate charge name, got nil")
	}

	// 4. Test Create service method
	created, err := svc.Create(ctx, "Custom Quarantine Fee")
	if err != nil {
		t.Fatalf("Failed to create custom charge name: %v", err)
	}
	if created.Nama != "Custom Quarantine Fee" {
		t.Fatalf("Expected 'Custom Quarantine Fee', got '%s'", created.Nama)
	}

	// Creating same again returns existing
	same, err := svc.Create(ctx, "Custom Quarantine Fee")
	if err != nil {
		t.Fatalf("Failed to create duplicate charge name via service: %v", err)
	}
	if same.ID != created.ID {
		t.Fatalf("Expected existing ID %d, got %d", created.ID, same.ID)
	}
}
