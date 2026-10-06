package services_test

import (
	"bytes"
	"context"
	"os"
	"testing"

	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/services"
)

func TestClientServiceSeedAndRemapActivities(t *testing.T) {
	dbInstance := setupTestDB(t)
	clientSvc := services.NewClientService(dbInstance)
	actSvc := services.NewActivityService(dbInstance)
	ctx := context.Background()

	path := "/workspace/testdata/Cargo Activity (Ops) 7_2026 (8).xls"
	fileBytes, err := os.ReadFile(path)
	if err != nil {
		path = "../../testdata/Cargo Activity (Ops) 7_2026 (8).xls"
		fileBytes, err = os.ReadFile(path)
		if err != nil {
			t.Skipf("Skipping test, file not found: %v", err)
			return
		}
	}

	// 1. Extract clients from Excel
	clients, err := clientSvc.ExtractClientsFromExcel(fileBytes)
	if err != nil {
		t.Fatalf("ExtractClientsFromExcel failed: %v", err)
	}
	if len(clients) == 0 {
		t.Fatalf("Expected extracted clients, got 0")
	}

	// 2. Seed clients into database
	seededCount, err := clientSvc.SeedClientsFromExcel(ctx, fileBytes, "admin")
	if err != nil {
		t.Fatalf("SeedClientsFromExcel failed: %v", err)
	}
	if seededCount == 0 {
		t.Fatalf("Expected seeded clients > 0, got %d", seededCount)
	}

	// Verify properties of seeded clients
	var allClients []models.Client
	if err := dbInstance.DB.WithContext(ctx).Find(&allClients).Error; err != nil {
		t.Fatalf("Failed to fetch clients: %v", err)
	}
	for _, c := range allClients {
		if c.NPWP != "1234567890123456" {
			t.Errorf("Expected NPWP=1234567890123456 for client %s, got %s", c.Nama, c.NPWP)
		}
		if c.Kurs != models.KursKMK {
			t.Errorf("Expected Kurs=kmk for client %s, got %s", c.Nama, c.Kurs)
		}
		if c.Alamat == "" {
			t.Errorf("Expected fake address for client %s, got empty", c.Nama)
		}
	}

	// 3. Re-seeding should not create duplicate clients
	secondSeedCount, err := clientSvc.SeedClientsFromExcel(ctx, fileBytes, "admin")
	if err != nil {
		t.Fatalf("Second SeedClientsFromExcel failed: %v", err)
	}
	if secondSeedCount != 0 {
		t.Errorf("Expected 0 new clients on second seed, got %d", secondSeedCount)
	}

	// 4. Import activities with newly seeded clients
	res, err := actSvc.ImportExcel(ctx, bytes.NewReader(fileBytes), "Cargo Activity (Ops) 7_2026 (8).xls", "admin")
	if err != nil {
		t.Fatalf("ImportExcel failed: %v", err)
	}
	if res.ImportedCount != 825 {
		t.Errorf("Expected 825 imported activities, got %d", res.ImportedCount)
	}

	// 5. Verify all activities have re-mapped client_id
	var actsWithClientID int64
	if err := dbInstance.DB.WithContext(ctx).Model(&models.Activity{}).Where("client_id IS NOT NULL").Count(&actsWithClientID).Error; err != nil {
		t.Fatalf("Failed to count activities with client_id: %v", err)
	}
	if actsWithClientID != 825 {
		t.Errorf("Expected all 825 activities to have client_id, got %d", actsWithClientID)
	}

	// 6. Re-import should update existing Instruction No. records without duplicating rows
	resReimport, err := actSvc.ImportExcel(ctx, bytes.NewReader(fileBytes), "Cargo Activity (Ops) 7_2026 (8).xls", "reimport_user")
	if err != nil {
		t.Fatalf("Re-import failed: %v", err)
	}
	if resReimport.ImportedCount != 825 {
		t.Errorf("Expected 825 updated activities, got %d", resReimport.ImportedCount)
	}

	var totalActs int64
	if err := dbInstance.DB.WithContext(ctx).Model(&models.Activity{}).Count(&totalActs).Error; err != nil {
		t.Fatalf("Failed to count total activities: %v", err)
	}
	if totalActs != 825 {
		t.Errorf("Expected total activities to remain 825, got %d", totalActs)
	}
}
