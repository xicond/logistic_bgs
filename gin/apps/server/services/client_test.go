package services_test

import (
	"bytes"
	"context"
	"os"
	"testing"

	"logistic_bgs/apps/server/dtos"
	"logistic_bgs/apps/server/models"
	"logistic_bgs/apps/server/services"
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

func TestClientService_InstCombineCRUD(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewClientService(dbInstance)
	ctx := context.Background()

	// 1. Create client with nil InstCombine
	c1 := models.Client{
		Nama: "PT Client Without InstCombine",
		Kurs: models.KursKMK,
	}
	if err := svc.Create(ctx, &c1); err != nil {
		t.Fatalf("Failed to create client c1: %v", err)
	}
	fetched1, err := svc.GetByID(ctx, c1.ClientID)
	if err != nil {
		t.Fatalf("Failed to fetch c1: %v", err)
	}
	if dom := fetched1.ShipmentConfig(models.ShipmentDomestic); dom == nil || dom.InstCombine != nil {
		t.Errorf("Expected domestic InstCombine to be nil, got %+v", dom)
	}

	// 2. Create client with split_flat on domestic
	sf := models.InstCombineSplitFlat
	c2 := models.Client{
		Nama: "PT Client Split Flat",
		Kurs: models.KursJisdor,
		Shipments: []models.ClientShipment{
			{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet, InstCombine: &sf},
		},
	}
	if err := svc.Create(ctx, &c2); err != nil {
		t.Fatalf("Failed to create client c2: %v", err)
	}
	fetched2, err := svc.GetByID(ctx, c2.ClientID)
	if err != nil {
		t.Fatalf("Failed to fetch c2: %v", err)
	}
	dom2 := fetched2.ShipmentConfig(models.ShipmentDomestic)
	if dom2 == nil || dom2.InstCombine == nil || *dom2.InstCombine != models.InstCombineSplitFlat {
		t.Errorf("Expected domestic InstCombine = split_flat, got %+v", dom2)
	}

	// 3. Create client with invalid InstCombine
	inv := models.InstCombineType("unknown_mode")
	cInvalid := models.Client{
		Nama: "PT Client Invalid",
		Kurs: models.KursKMK,
		Shipments: []models.ClientShipment{
			{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet, InstCombine: &inv},
		},
	}
	if err := svc.Create(ctx, &cInvalid); err == nil {
		t.Errorf("Expected error creating client with invalid inst_combine, got nil")
	}

	// 4. Update c1 domestic from nil to base_additional
	ba := models.InstCombineBaseAdditional
	updated, err := svc.Update(ctx, c1.ClientID, map[string]any{
		"shipments": []models.ClientShipment{
			{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet, InstCombine: &ba},
		},
	}, "test_admin")
	if err != nil {
		t.Fatalf("Failed to update c1 inst_combine: %v", err)
	}
	domUp := updated.ShipmentConfig(models.ShipmentDomestic)
	if domUp == nil || domUp.InstCombine == nil || *domUp.InstCombine != models.InstCombineBaseAdditional {
		t.Errorf("Expected updated domestic InstCombine = base_additional, got %+v", domUp)
	}

	// 5. Update c1 domestic back to nil
	updatedNil, err := svc.Update(ctx, c1.ClientID, map[string]any{
		"shipments": []models.ClientShipment{
			{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet, InstCombine: nil},
		},
	}, "test_admin")
	if err != nil {
		t.Fatalf("Failed to reset c1 inst_combine to nil: %v", err)
	}
	if domNil := updatedNil.ShipmentConfig(models.ShipmentDomestic); domNil == nil || domNil.InstCombine != nil {
		t.Errorf("Expected reset domestic InstCombine = nil, got %+v", domNil)
	}

	// 6. Update with invalid string value
	_, err = svc.Update(ctx, c1.ClientID, map[string]any{
		"inst_combine": "random_value",
	}, "test_admin")
	if err == nil {
		t.Errorf("Expected error updating client with invalid inst_combine, got nil")
	}
}

func TestClientService_ListReference(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewClientService(dbInstance)
	ctx := context.Background()

	// Seed 3 clients
	c1 := models.Client{Nama: "PT Alpha Logistics", Kurs: models.KursKMK}
	c2 := models.Client{Nama: "PT Beta Trans", Kurs: models.KursJisdor}
	c3 := models.Client{Nama: "PT Gamma Express", Kurs: models.KursKMK}

	for _, c := range []*models.Client{&c1, &c2, &c3} {
		if err := svc.Create(ctx, c); err != nil {
			t.Fatalf("Failed to create client %s: %v", c.Nama, err)
		}
	}

	// 1. ListReference without filters -> returns all 3 sorted by Nama ASC
	res, err := svc.ListReference(ctx, dtos.ClientReferenceFilter{})
	if err != nil {
		t.Fatalf("ListReference failed: %v", err)
	}
	if len(res.Items) != 3 || res.Total != 3 {
		t.Fatalf("Expected 3 items and total 3, got len=%d total=%d", len(res.Items), res.Total)
	}
	if res.Items[0].Nama != "PT Alpha Logistics" || res.Items[1].Nama != "PT Beta Trans" || res.Items[2].Nama != "PT Gamma Express" {
		t.Errorf("Unexpected ordering or names: %+v", res.Items)
	}
	if res.Items[0].Kurs != "kmk" || res.Items[1].Kurs != "jisdor" {
		t.Errorf("Unexpected kurs values: %+v", res.Items)
	}

	// 2. Filter by client_id
	resByID, err := svc.ListReference(ctx, dtos.ClientReferenceFilter{ClientID: &c2.ClientID})
	if err != nil {
		t.Fatalf("ListReference by ClientID failed: %v", err)
	}
	if len(resByID.Items) != 1 || resByID.Items[0].ClientID != c2.ClientID {
		t.Errorf("Expected 1 item with ID %d, got %+v", c2.ClientID, resByID.Items)
	}

	// 3. Filter by LIKE nama (case-insensitive)
	resByNama, err := svc.ListReference(ctx, dtos.ClientReferenceFilter{Nama: "beta"})
	if err != nil {
		t.Fatalf("ListReference by Nama failed: %v", err)
	}
	if len(resByNama.Items) != 1 || resByNama.Items[0].Nama != "PT Beta Trans" {
		t.Errorf("Expected 'PT Beta Trans', got %+v", resByNama.Items)
	}

	// 4. Filter by LIKE nama returning multiple
	resByCommon, err := svc.ListReference(ctx, dtos.ClientReferenceFilter{Nama: "pt"})
	if err != nil {
		t.Fatalf("ListReference by Nama 'pt' failed: %v", err)
	}
	if len(resByCommon.Items) != 3 {
		t.Errorf("Expected 3 items matching 'pt', got %d", len(resByCommon.Items))
	}

	// 5. Filter with non-matching criteria
	resEmpty, err := svc.ListReference(ctx, dtos.ClientReferenceFilter{Nama: "NonExistentCompany"})
	if err != nil {
		t.Fatalf("ListReference non-matching failed: %v", err)
	}
	if len(resEmpty.Items) != 0 {
		t.Errorf("Expected 0 items, got %d", len(resEmpty.Items))
	}
}
