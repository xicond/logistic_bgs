package services_test

import (
	"bytes"
	"context"
	"errors"
	"logistic_bgs/apps/server/services"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	serverDatabase "logistic_bgs/apps/server/database"
	"logistic_bgs/apps/server/dtos"
	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	_ "logistic_bgs/pkg/database/sqlite"

	"github.com/xuri/excelize/v2"
)

func setupTestDB(t *testing.T) *database.DBInstance {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "service_test.db")

	dbInstance, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("Failed to initialize test DB: %v", err)
	}
	_ = serverDatabase.AutoMigrate(context.Background(), dbInstance, "sqlite")

	return dbInstance
}

func TestActivityServiceCRUDAndClientLookup(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewActivityService(dbInstance)

	// Clean up existing test records if any
	dbInstance.DB.WithContext(ctx).Unscoped().Where("instruction_no IN (?, ?, ?, ?)", "CGO01260712002", "CGO99999999999", "CGO01260706070", "CGO08260710002").Delete(&models.Activity{})
	dbInstance.DB.WithContext(ctx).Unscoped().Where("nama IN (?, ?)", "PT. Luvitasindo", "Unregistered Corporation").Delete(&models.Client{})

	// Seed client
	client := models.Client{
		Nama:       "PT. Luvitasindo",
		NPWP:       "01.234.567.8-999.000",
		Kurs:       models.KursKMK,
		Alamat:     "Jakarta",
		ModifiedBy: "admin",
	}
	if err := dbInstance.DB.WithContext(ctx).Create(&client).Error; err != nil {
		t.Fatalf("Failed to seed client: %v", err)
	}

	// 1. Create activity where client matches client name
	// "clientId adalah lookup ke table client, jika client dan client name match, column client tetap di buat ambil dari client name"
	weight := 19.0
	box := 1.0
	valUSD := 109847.22
	uomKg := models.ActivityUoMKg
	sPtr := models.StringPtr
	actReq1 := dtos.ActivityRequest{
		Client:        sPtr("Luvitasindo, PT"), // normalized should match PT. Luvitasindo
		InstructionNo: sPtr("CGO01260712002"),
		ORNumber:      sPtr("106300360827"),
		UoM:           &uomKg,
		FromLocation:  sPtr("Jakarta"),
		ToLocation:    sPtr("Medan"),
		FromAddress:   sPtr("Jl. Sudirman No. 1, Jakarta"),
		ToAddress:     sPtr("Jl. Gatot Subroto No. 2, Medan"),
		Method:        sPtr("Air Cargo"),
		Shipment:      sPtr("Domestic"),
		Start:         sPtr("2026-07-13"),
		Due:           sPtr("2026-07-14"),
		WeightGross:   &weight,
		Box:           &box,
		ValueUSD:      &valUSD,
	}

	act1, err := svc.Create(ctx, &actReq1, "admin")
	if err != nil {
		t.Fatalf("Create activity failed: %v", err)
	}

	if act1.ClientID == nil || *act1.ClientID != client.ClientID {
		t.Errorf("Expected ClientID=%d, got %v", client.ClientID, act1.ClientID)
	}
	if act1.Client != client.Nama {
		t.Errorf("Expected Client=%s, got %s", client.Nama, act1.Client)
	}
	if act1.UoM == nil || *act1.UoM != models.ActivityUoMKg {
		t.Errorf("Expected UoM=Kg, got %v", act1.UoM)
	}
	if act1.ModifiedBy == nil || *act1.ModifiedBy != "admin" {
		t.Errorf("Expected ModifiedBy=admin, got %v", act1.ModifiedBy)
	}

	if act1.FromAddress != "Jl. Sudirman No. 1, Jakarta" {
		t.Errorf("Expected FromAddress='Jl. Sudirman No. 1, Jakarta', got %s", act1.FromAddress)
	}
	if act1.ToAddress != "Jl. Gatot Subroto No. 2, Medan" {
		t.Errorf("Expected ToAddress='Jl. Gatot Subroto No. 2, Medan', got %s", act1.ToAddress)
	}

	// 2. Create activity where client does NOT match any registered client
	actReq2 := dtos.ActivityRequest{
		Client:        sPtr("Unknown Unregistered Client"),
		InstructionNo: sPtr("CGO99999999999"),
		ORNumber:      sPtr("999999999999"),
		FromLocation:  sPtr("Bandung"),
		ToLocation:    sPtr("Surabaya"),
		Start:         sPtr("2026-07-15"),
		Due:           sPtr("2026-07-16"),
	}

	act2, err := svc.Create(ctx, &actReq2, "admin")
	if err != nil {
		t.Fatalf("Create unmatched activity failed: %v", err)
	}
	if act2.ClientID != nil {
		t.Errorf("Expected ClientID=nil for manually created unknown client, got %v", act2.ClientID)
	}
	if act2.Client != "Unknown Unregistered Client" {
		t.Errorf("Expected Client='Unknown Unregistered Client', got %s", act2.Client)
	}

	// 3. Collision check: Attempting to create activity with duplicate Instruction No.
	dupReq := dtos.ActivityRequest{
		Client:        sPtr("Duplicate Test Client"),
		InstructionNo: sPtr("CGO01260712002"), // already used by act1
		ORNumber:      sPtr("123456789"),
	}
	_, errDup := svc.Create(ctx, &dupReq, "admin")
	if !errors.Is(errDup, services.ErrInstructionNoTaken) {
		t.Errorf("Expected ErrInstructionNoTaken, got %v", errDup)
	}

	// 4. Collision check: Attempting to update act2 to use act1's Instruction No.
	dupIns := "CGO01260712002"
	_, errUpdDup := svc.Update(ctx, act2.ID, &dtos.ActivityRequest{
		InstructionNo: &dupIns,
	}, "admin")
	if !errors.Is(errUpdDup, services.ErrInstructionNoTaken) {
		t.Errorf("Expected ErrInstructionNoTaken on update collision, got %v", errUpdDup)
	}

	// 5. GetByID
	fetched, err := svc.GetByID(ctx, act1.ID)
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if fetched.InstructionNo != "CGO01260712002" {
		t.Errorf("Expected InstructionNo CGO01260712002, got %s", fetched.InstructionNo)
	}

	// 6. Update
	newCategory := "Valuable Cargo"
	newUoM := models.ActivityUoMGram
	newAWBSMU := "AWB-9988-1234"
	newMetalVal := "150000000"
	updAct, err := svc.Update(ctx, act1.ID, &dtos.ActivityRequest{
		Category:      &newCategory,
		UoM:           &newUoM,
		AWBSMU:        &newAWBSMU,
		MetalValueIDR: &newMetalVal,
	}, "editor_user")
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updAct.Category != newCategory {
		t.Errorf("Expected Category=%s, got %s", newCategory, updAct.Category)
	}
	if updAct.UoM == nil || *updAct.UoM != models.ActivityUoMGram {
		t.Errorf("Expected UoM=Gram, got %v", updAct.UoM)
	}
	if updAct.AWBSMU != newAWBSMU {
		t.Errorf("Expected AWBSMU=%s, got %s", newAWBSMU, updAct.AWBSMU)
	}
	if updAct.MetalValueIDR != newMetalVal {
		t.Errorf("Expected MetalValueIDR=%s, got %s", newMetalVal, updAct.MetalValueIDR)
	}
	if updAct.ModifiedBy == nil || *updAct.ModifiedBy != "editor_user" {
		t.Errorf("Expected ModifiedBy=editor_user, got %v", updAct.ModifiedBy)
	}

	// 5. Filter tests: client, instruction_no, or_number, start, due, from, to
	// Filter by client
	resFilterClient, err := svc.List(ctx, dtos.ActivityFilter{Client: "Luvitasindo"})
	if err != nil || resFilterClient.Total != 1 {
		t.Errorf("Expected 1 result for Client filter, got %d (err: %v)", resFilterClient.Total, err)
	}

	// Filter by Instruction No.
	resFilterInst, err := svc.List(ctx, dtos.ActivityFilter{InstructionNo: "CGO999"})
	if err != nil || resFilterInst.Total != 1 {
		t.Errorf("Expected 1 result for InstructionNo filter, got %d", resFilterInst.Total)
	}

	// Filter by OR Number
	resFilterOR, err := svc.List(ctx, dtos.ActivityFilter{ORNumber: "106300360827"})
	if err != nil || resFilterOR.Total != 1 {
		t.Errorf("Expected 1 result for ORNumber filter, got %d", resFilterOR.Total)
	}

	// Filter by From Location
	resFilterFrom, err := svc.List(ctx, dtos.ActivityFilter{From: "Jakarta"})
	if err != nil || resFilterFrom.Total != 1 {
		t.Errorf("Expected 1 result for From filter, got %d", resFilterFrom.Total)
	}

	// Filter by To Location
	resFilterTo, err := svc.List(ctx, dtos.ActivityFilter{To: "Medan"})
	if err != nil || resFilterTo.Total != 1 {
		t.Errorf("Expected 1 result for To filter, got %d", resFilterTo.Total)
	}

	// Filter by Start & Due
	resFilterDate, err := svc.List(ctx, dtos.ActivityFilter{Start: "2026-07-13", Due: "2026-07-14"})
	if err != nil || resFilterDate.Total != 1 {
		t.Errorf("Expected 1 result for Start/Due date filter, got %d", resFilterDate.Total)
	}

	// Filter by Start & Due with end-of-month date (e.g. 2026-08-31)
	resFilterAugust, err := svc.List(ctx, dtos.ActivityFilter{Client: "amman", Start: "2026-08-01", Due: "2026-08-31"})
	if err != nil {
		t.Errorf("Expected no error for August date filter, got %v", err)
	}
	if resFilterAugust == nil {
		t.Error("Expected non-nil pagination response")
	}

	// 6. Delete
	if err := svc.Delete(ctx, act2.ID, "admin"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	// Verify soft delete
	_, err = svc.GetByID(ctx, act2.ID)
	if err == nil {
		t.Error("Expected error fetching soft-deleted activity, got nil")
	}
}

func TestActivityServiceExcelizeImport(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewActivityService(dbInstance)

	// Seed client
	client := models.Client{
		Nama:   "Bank CIMB Niaga, PT. Tbk",
		NPWP:   "01.111.222.3-444.000",
		Kurs:   models.KursKMK,
		Alamat: "Jakarta",
	}
	_ = dbInstance.DB.WithContext(ctx).Create(&client)

	// Build a valid test Excel (.xlsx) file in memory using excelize
	f := excelize.NewFile()
	sheet := "Cargo Monthly Activity"
	f.SetSheetName("Sheet1", sheet)

	// Rows 0-1: Headers/Period
	f.SetCellValue(sheet, "A1", "Cargo Monthly Activity Report")
	f.SetCellValue(sheet, "A2", "Period: July 2026")

	// Row 3 (Index 2): Main Headers
	headers := map[string]string{
		"A3": "No", "B3": "Client", "D3": "Sub Client", "E3": "Category",
		"I3": "From", "J3": "To", "K3": "Method", "L3": "Shipment",
		"P3": "Instruction No.", "Q3": "OR Number", "R3": "UoM",
		"AF3": "Start", "AG3": "Due",
	}
	for cell, val := range headers {
		f.SetCellValue(sheet, cell, val)
	}

	// Row 6 (Index 5): Data Row 1 (Matches client)
	f.SetCellValue(sheet, "A6", 1)
	f.SetCellValue(sheet, "B6", "Bank CIMB Niaga, PT. Tbk")
	f.SetCellValue(sheet, "I6", "Jakarta")
	f.SetCellValue(sheet, "J6", "Medan")
	f.SetCellValue(sheet, "P6", "CGO01260706070")
	f.SetCellValue(sheet, "Q6", "106300335771")
	f.SetCellValue(sheet, "R6", "kg")
	f.SetCellValue(sheet, "AF6", "2026-07-06")
	f.SetCellValue(sheet, "AG6", "2026-07-07")

	// Row 7 (Index 6): Data Row 2 (Unmatched client - should still import with clientId null)
	f.SetCellValue(sheet, "A7", 2)
	f.SetCellValue(sheet, "B7", "Unregistered Corporation")
	f.SetCellValue(sheet, "I7", "Surabaya")
	f.SetCellValue(sheet, "J7", "Denpasar")
	f.SetCellValue(sheet, "P7", "CGO08260710002")
	f.SetCellValue(sheet, "Q7", "106733123464")
	f.SetCellValue(sheet, "R7", "Gram")
	f.SetCellValue(sheet, "AF7", "2026-07-10")
	f.SetCellValue(sheet, "AG7", "2026-07-11")

	// Row 8 (Index 7): Data Row 3 (Missing Instruction No - should produce warning per instruction no)
	f.SetCellValue(sheet, "A8", 3)
	f.SetCellValue(sheet, "B8", "Faulty Corporation")
	f.SetCellValue(sheet, "I8", "Jakarta")
	// Leave P8 empty!

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("Failed to write test excel buffer: %v", err)
	}

	// Import via service
	res, err := svc.ImportExcel(ctx, &buf, "test_activities.xlsx", "import_user")
	if err != nil {
		t.Fatalf("ImportExcel failed: %v", err)
	}

	if res.ImportedCount != 2 {
		t.Errorf("Expected 2 imported rows, got %d", res.ImportedCount)
	}
	if res.ErrorCount != 1 {
		t.Errorf("Expected 1 warning/error row, got %d", res.ErrorCount)
	}
	if len(res.Warnings) == 0 {
		t.Errorf("Expected warning collected, got 0 warnings")
	}

	// Verify imported rows in DB
	var actMatched models.Activity
	if err := dbInstance.DB.WithContext(ctx).First(&actMatched, "instruction_no = ?", "CGO01260706070").Error; err != nil {
		t.Fatalf("Failed to find matched activity: %v", err)
	}
	if actMatched.ClientID == nil || *actMatched.ClientID != client.ClientID {
		t.Errorf("Expected ClientID=%d, got %v", client.ClientID, actMatched.ClientID)
	}
	if actMatched.Client != client.Nama {
		t.Errorf("Expected Client=%s, got %s", client.Nama, actMatched.Client)
	}
	if actMatched.UoM == nil || *actMatched.UoM != models.ActivityUoMKg {
		t.Errorf("Expected actMatched.UoM=Kg, got %v", actMatched.UoM)
	}

	var actUnmatched models.Activity
	if err := dbInstance.DB.WithContext(ctx).First(&actUnmatched, "instruction_no = ?", "CGO08260710002").Error; err != nil {
		t.Fatalf("Failed to find unmatched activity: %v", err)
	}
	// Missing client is kept as unlinked (ClientID is nil) without auto-creating client
	if actUnmatched.ClientID != nil {
		t.Errorf("Expected ClientID to be nil (unlinked client) for missing client, got %v", actUnmatched.ClientID)
	}
	if actUnmatched.UoM == nil || *actUnmatched.UoM != models.ActivityUoMGram {
		t.Errorf("Expected actUnmatched.UoM=Gram, got %v", actUnmatched.UoM)
	}
	if actUnmatched.Client != "Unregistered Corporation" {
		t.Errorf("Expected Client='Unregistered Corporation', got %s", actUnmatched.Client)
	}

	// 5. Re-upload Excel with identical Instruction No. (CGO01260706070) with updated destination and OR Number
	f2 := excelize.NewFile()
	f2.SetSheetName("Sheet1", sheet)
	for cell, val := range headers {
		f2.SetCellValue(sheet, cell, val)
	}
	f2.SetCellValue(sheet, "A6", 1)
	f2.SetCellValue(sheet, "B6", "Bank CIMB Niaga, PT. Tbk")
	f2.SetCellValue(sheet, "I6", "Jakarta")
	f2.SetCellValue(sheet, "J6", "Denpasar (Updated)")
	f2.SetCellValue(sheet, "P6", "CGO01260706070")
	f2.SetCellValue(sheet, "Q6", "999999999999")
	f2.SetCellValue(sheet, "AF6", "2026-07-06")
	f2.SetCellValue(sheet, "AG6", "2026-07-07")

	var buf2 bytes.Buffer
	if err := f2.Write(&buf2); err != nil {
		t.Fatalf("Failed to write test excel buffer 2: %v", err)
	}

	res2, err := svc.ImportExcel(ctx, &buf2, "test_activities_update.xlsx", "updater_user")
	if err != nil {
		t.Fatalf("Re-import Excel failed: %v", err)
	}
	if res2.ImportedCount != 1 {
		t.Errorf("Expected 1 imported/updated row on re-upload, got %d", res2.ImportedCount)
	}

	// Verify total row count is still 2 (upserted, not duplicated)
	var totalActivities int64
	dbInstance.DB.WithContext(ctx).Model(&models.Activity{}).Count(&totalActivities)
	if totalActivities != 2 {
		t.Errorf("Expected 2 total activities in DB after upsert, got %d", totalActivities)
	}

	// Verify updated fields on the upserted record
	var actUpserted models.Activity
	if err := dbInstance.DB.WithContext(ctx).First(&actUpserted, "instruction_no = ?", "CGO01260706070").Error; err != nil {
		t.Fatalf("Failed to find upserted activity: %v", err)
	}
	if actUpserted.ToLocation != "Denpasar (Updated)" {
		t.Errorf("Expected ToLocation='Denpasar (Updated)', got %s", actUpserted.ToLocation)
	}
	if actUpserted.ORNumber != "999999999999" {
		t.Errorf("Expected ORNumber='999999999999', got %s", actUpserted.ORNumber)
	}
	if actUpserted.ModifiedBy == nil || *actUpserted.ModifiedBy != "updater_user" {
		t.Errorf("Expected ModifiedBy='updater_user', got %v", actUpserted.ModifiedBy)
	}

	// Cleanup test records
	dbInstance.DB.WithContext(ctx).Unscoped().Where("instruction_no IN (?, ?, ?, ?)", "CGO01260712002", "CGO99999999999", "CGO01260706070", "CGO08260710002").Delete(&models.Activity{})
	dbInstance.DB.WithContext(ctx).Unscoped().Where("nama IN (?, ?)", "PT. Luvitasindo", "Unregistered Corporation").Delete(&models.Client{})
}

func TestImportActivityAddressPreservationOnOverwrite(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewActivityService(dbInstance)

	headers := map[string]string{
		"A5":  "NO",
		"B5":  "CLIENT",
		"I5":  "FROM",
		"J5":  "TO",
		"P5":  "INSTRUCTION NO",
		"Q5":  "OR NUMBER",
		"AF5": "START",
		"AG5": "DUE",
	}

	sheet := "Data Cargo"
	insNo := "CGO_ADDR_TEST_001"

	// 1. Initial import with full address in From and To
	f1 := excelize.NewFile()
	f1.SetSheetName("Sheet1", sheet)
	for cell, val := range headers {
		f1.SetCellValue(sheet, cell, val)
	}
	f1.SetCellValue(sheet, "A6", 1)
	f1.SetCellValue(sheet, "B6", "PT Testing Address")
	f1.SetCellValue(sheet, "I6", "Gedung Menara Sudirman, Jl. Jend Sudirman Kav 60 Jakarta 12190")
	f1.SetCellValue(sheet, "J6", "Ruko Darmo Park, Jl. Mayjen Sungkono No 14 Surabaya 60256")
	f1.SetCellValue(sheet, "P6", insNo)
	f1.SetCellValue(sheet, "Q6", "111111111111")
	f1.SetCellValue(sheet, "AF6", "2026-07-01")
	f1.SetCellValue(sheet, "AG6", "2026-07-02")

	var buf1 bytes.Buffer
	if err := f1.Write(&buf1); err != nil {
		t.Fatalf("Failed to write buffer 1: %v", err)
	}

	res1, err := svc.ImportExcel(ctx, &buf1, "test_initial.xlsx", "user1")
	if err != nil || res1.ImportedCount != 1 {
		t.Fatalf("Import 1 failed: count=%d, err=%v", res1.ImportedCount, err)
	}

	// Verify initial address parsed and stored
	var act1 models.Activity
	if err := dbInstance.DB.WithContext(ctx).First(&act1, "instruction_no = ?", insNo).Error; err != nil {
		t.Fatalf("Failed to find act1: %v", err)
	}
	if act1.FromLocation != "Jakarta" || act1.FromAddress == "" || act1.FromPostCode == nil || *act1.FromPostCode != "12190" {
		t.Errorf("act1 From mismatch: loc=%s, addr=%s, zip=%v", act1.FromLocation, act1.FromAddress, act1.FromPostCode)
	}
	if act1.ToLocation != "Surabaya" || act1.ToAddress == "" || act1.ToPostCode == nil || *act1.ToPostCode != "60256" {
		t.Errorf("act1 To mismatch: loc=%s, addr=%s, zip=%v", act1.ToLocation, act1.ToAddress, act1.ToPostCode)
	}

	// 2. Re-import SAME instruction_no, but ONLY city (no street address or postal code)
	f2 := excelize.NewFile()
	f2.SetSheetName("Sheet1", sheet)
	for cell, val := range headers {
		f2.SetCellValue(sheet, cell, val)
	}
	f2.SetCellValue(sheet, "A6", 1)
	f2.SetCellValue(sheet, "B6", "PT Testing Address Updated")
	f2.SetCellValue(sheet, "I6", "Jakarta")
	f2.SetCellValue(sheet, "J6", "Surabaya")
	f2.SetCellValue(sheet, "P6", insNo)
	f2.SetCellValue(sheet, "Q6", "222222222222")
	f2.SetCellValue(sheet, "AF6", "2026-07-01")
	f2.SetCellValue(sheet, "AG6", "2026-07-02")

	var buf2 bytes.Buffer
	if err := f2.Write(&buf2); err != nil {
		t.Fatalf("Failed to write buffer 2: %v", err)
	}

	res2, err := svc.ImportExcel(ctx, &buf2, "test_overwrite_no_addr.xlsx", "user2")
	if err != nil || res2.ImportedCount != 1 {
		t.Fatalf("Import 2 failed: count=%d, err=%v", res2.ImportedCount, err)
	}

	// Verify that address and postal code are PRESERVED and not forced to empty/null!
	var act2 models.Activity
	if err := dbInstance.DB.WithContext(ctx).First(&act2, "instruction_no = ?", insNo).Error; err != nil {
		t.Fatalf("Failed to find act2: %v", err)
	}
	if act2.ORNumber != "222222222222" {
		t.Errorf("Expected updated ORNumber '222222222222', got %s", act2.ORNumber)
	}
	if act2.FromLocation != "Jakarta" {
		t.Errorf("Expected FromLocation 'Jakarta', got %s", act2.FromLocation)
	}
	if act2.FromAddress != act1.FromAddress {
		t.Errorf("Expected preserved FromAddress %q, got %q", act1.FromAddress, act2.FromAddress)
	}
	if act2.FromPostCode == nil || *act2.FromPostCode != "12190" {
		t.Errorf("Expected preserved FromPostCode '12190', got %v", act2.FromPostCode)
	}
	if act2.ToAddress != act1.ToAddress {
		t.Errorf("Expected preserved ToAddress %q, got %q", act1.ToAddress, act2.ToAddress)
	}
	if act2.ToPostCode == nil || *act2.ToPostCode != "60256" {
		t.Errorf("Expected preserved ToPostCode '60256', got %v", act2.ToPostCode)
	}

	// 3. Re-import with a NEW address explicitly provided -> Should overwrite with new address!
	f3 := excelize.NewFile()
	f3.SetSheetName("Sheet1", sheet)
	for cell, val := range headers {
		f3.SetCellValue(sheet, cell, val)
	}
	f3.SetCellValue(sheet, "A6", 1)
	f3.SetCellValue(sheet, "B6", "PT Testing Address Updated")
	f3.SetCellValue(sheet, "I6", "Gedung Thamrin 9, Jl. MH Thamrin No 9 Jakarta 10350")
	f3.SetCellValue(sheet, "J6", "Surabaya")
	f3.SetCellValue(sheet, "P6", insNo)
	f3.SetCellValue(sheet, "Q6", "333333333333")
	f3.SetCellValue(sheet, "AF6", "2026-07-01")
	f3.SetCellValue(sheet, "AG6", "2026-07-02")

	var buf3 bytes.Buffer
	if err := f3.Write(&buf3); err != nil {
		t.Fatalf("Failed to write buffer 3: %v", err)
	}

	res3, err := svc.ImportExcel(ctx, &buf3, "test_overwrite_new_addr.xlsx", "user3")
	if err != nil || res3.ImportedCount != 1 {
		t.Fatalf("Import 3 failed: count=%d, err=%v", res3.ImportedCount, err)
	}

	var act3 models.Activity
	if err := dbInstance.DB.WithContext(ctx).First(&act3, "instruction_no = ?", insNo).Error; err != nil {
		t.Fatalf("Failed to find act3: %v", err)
	}
	if act3.FromAddress != "Gedung Thamrin 9, Jl. MH Thamrin No 9 Jakarta 10350" {
		t.Errorf("Expected new FromAddress, got %q", act3.FromAddress)
	}
	if act3.FromPostCode == nil || *act3.FromPostCode != "10350" {
		t.Errorf("Expected new FromPostCode '10350', got %v", act3.FromPostCode)
	}
	// ToAddress was only "Surabaya" in f3, so it should STILL preserve Surabaya address from act1!
	if act3.ToAddress != act1.ToAddress {
		t.Errorf("Expected preserved ToAddress %q, got %q", act1.ToAddress, act3.ToAddress)
	}
}

func TestExtractCityAndAddressUnit(t *testing.T) {
	testCases := []struct {
		name         string
		input        string
		expectedCity string
		expectedAddr string
	}{
		{
			name:         "Pure city name",
			input:        "Jakarta",
			expectedCity: "Jakarta",
			expectedAddr: "",
		},
		{
			name:         "Multi-word city name",
			input:        "Pematang Siantar",
			expectedCity: "Pematang Siantar",
			expectedAddr: "",
		},
		{
			name:         "Full address with Gedung and Jl",
			input:        "Gedung BRI II Lt. 17 Jl. Jend. Sudirman Kav. 44-46 Jakarta Pusat",
			expectedCity: "Jakarta",
			expectedAddr: "Gedung BRI II Lt. 17 Jl. Jend. Sudirman Kav. 44-46 Jakarta Pusat",
		},
		{
			name:         "Full address with PT and street number",
			input:        "PT ANTAM UBPP LM JL. PEMUDA NO.1 JAKARTA TIMUR",
			expectedCity: "Jakarta",
			expectedAddr: "PT ANTAM UBPP LM JL. PEMUDA NO.1 JAKARTA TIMUR",
		},
		{
			name:         "Address with Kudus destination",
			input:        "Jl. Raya Kudus - Pati Km. 5, Kudus",
			expectedCity: "Kudus",
			expectedAddr: "Jl. Raya Kudus - Pati Km. 5, Kudus",
		},
		{
			name:         "Amman Mineral NTB",
			input:        "PT. Amman Mineral Industri - Desa Mantun, Desa/ Keluranan Mantun, Kec. Maluk, Kab. Sumbawa Barat, Provinsi Nusa Tenggara Barat, 84459",
			expectedCity: "Nusa Tenggara Barat",
			expectedAddr: "PT. Amman Mineral Industri - Desa Mantun, Desa/ Keluranan Mantun, Kec. Maluk, Kab. Sumbawa Barat, Provinsi Nusa Tenggara Barat, 84459",
		},
		{
			name:         "Empty input",
			input:        "  ",
			expectedCity: "",
			expectedAddr: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			city, addr := services.ExtractCityAndAddress(tc.input)
			if city != tc.expectedCity {
				t.Errorf("ExtractCityAndAddress(%q) city = %q, expected %q", tc.input, city, tc.expectedCity)
			}
			if addr != tc.expectedAddr {
				t.Errorf("ExtractCityAndAddress(%q) address = %q, expected %q", tc.input, addr, tc.expectedAddr)
			}
		})
	}
}

func TestActivityServiceLegacyXLSImport(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewActivityService(dbInstance)

	// Clean up potential colliding activity
	dbInstance.DB.WithContext(ctx).Unscoped().Where("instruction_no IN (?, ?)", "CGO01260708010", "CGO01260708011").Delete(&models.Activity{})

	// Seed one matching client: "Nojorono Tobacco International, PT"
	client := models.Client{
		Nama:   "PT. Nojorono International Tobacco",
		NPWP:   "02.222.333.4-555.000",
		Kurs:   models.KursKMK,
		Alamat: "Kudus",
	}
	_ = dbInstance.DB.WithContext(ctx).Create(&client)

	// Read the legacy .xls file
	candidatePaths := []string{
		"/workspace/testdata/Cargo Activity (Ops) 7_2026 (8).xls",
		"../../../../data/Cargo Activity (Ops) 7_2026 (8).xls",
		"../../../../gin/testdata/Cargo Activity (Ops) 7_2026 (8).xls",
		"../../../data/Cargo Activity (Ops) 7_2026 (8).xls",
		"../../testdata/Cargo Activity (Ops) 7_2026 (8).xls",
	}
	var fileBytes []byte
	for _, p := range candidatePaths {
		if b, err := os.ReadFile(p); err == nil {
			fileBytes = b
			break
		}
	}
	if len(fileBytes) == 0 {
		t.Skip("Skipping legacy XLS test, file not found in candidate paths")
		return
	}

	res, err := svc.ImportExcel(ctx, bytes.NewReader(fileBytes), "Cargo Activity (Ops) 7_2026 (8).xls", "admin")
	if err != nil {
		t.Fatalf("ImportExcel for legacy XLS failed: %v", err)
	}

	if res.ImportedCount != 825 {
		t.Errorf("Expected 825 imported rows, got %d", res.ImportedCount)
	}

	// 1. Verify that row 812 was NOT shifted:
	// Instruction: CGO01260708010, OR: 106733088312, Client: Nikorama Citra Tobacco, PT, From: Jakarta, To: Kudus
	var act812 models.Activity
	if err := dbInstance.DB.WithContext(ctx).First(&act812, "instruction_no = ?", "CGO01260708010").Error; err != nil {
		t.Fatalf("Failed to find act812: %v", err)
	}
	if act812.Client != "Nikorama Citra Tobacco, PT" {
		t.Errorf("Expected Client='Nikorama Citra Tobacco, PT', got %q", act812.Client)
	}
	if act812.FromLocation != "Jakarta" {
		t.Errorf("Expected FromLocation='Jakarta', got %q", act812.FromLocation)
	}
	if act812.ToLocation != "Kudus" {
		t.Errorf("Expected ToLocation='Kudus', got %q", act812.ToLocation)
	}
	if act812.ORNumber != "106733088312" {
		t.Errorf("Expected ORNumber='106733088312', got %q", act812.ORNumber)
	}

	// 2. Verify that row 819 was matched to client and NOT shifted:
	// Instruction: CGO01260708011, OR: 106733088329, To: Kudus
	var act819 models.Activity
	if err := dbInstance.DB.WithContext(ctx).First(&act819, "instruction_no = ?", "CGO01260708011").Error; err != nil {
		t.Fatalf("Failed to find act819: %v", err)
	}
	if act819.ToLocation != "Kudus" {
		t.Errorf("Expected ToLocation='Kudus', got %q", act819.ToLocation)
	}
	if act819.ORNumber != "106733088329" {
		t.Errorf("Expected ORNumber='106733088329', got %q", act819.ORNumber)
	}
	if act819.ClientID == nil || *act819.ClientID != client.ClientID {
		t.Errorf("Expected matched ClientID=%d, got %v", client.ClientID, act819.ClientID)
	}
	if act819.Client != client.Nama {
		t.Errorf("Expected Client=%s, got %s", client.Nama, act819.Client)
	}
}

func TestValidateActivityHeaders(t *testing.T) {
	// 1. Valid ops style (without address)
	opsRowsWithoutAddr := [][]string{
		{"Cargo Monthly Activity Report (Operational)"},
		{"Period: July 2026"},
		{"No", "Client", "Sub Client", "Category", "Bill To 1", "Bill To 2", "Ref No", "From", "To", "Method", "Shipment", "Shipment No", "Cash Advance", "", "Instruction No.", "OR Number", "UoM"},
	}
	idx, err := services.ValidateActivityHeaders(opsRowsWithoutAddr)
	if err != nil {
		t.Fatalf("Expected valid ops headers to pass, got error: %v", err)
	}
	if idx != 2 {
		t.Errorf("Expected header row index 2, got %d", idx)
	}

	// 2. Valid ops style (with address - same header columns)
	opsRowsWithAddr := [][]string{
		{"Cargo Monthly Activity Report (Operational)"},
		{"Period: July 2026"},
		{"No", "Client", "", "Sub Client", "Category", "Bill To 1", "Bill To 2", "Ref No", "From", "To", "Method", "Shipment", "Shipment No", "Cash Advance", "", "Instruction No.", "OR Number", "UoM"},
	}
	idx, err = services.ValidateActivityHeaders(opsRowsWithAddr)
	if err != nil {
		t.Fatalf("Expected valid ops with address headers to pass, got error: %v", err)
	}
	if idx != 2 {
		t.Errorf("Expected header row index 2, got %d", idx)
	}

	// 3. Incomplete headers: missing "Instruction No."
	incompleteRows := [][]string{
		{"No", "Client", "From", "To", "OR Number"},
	}
	if _, err := services.ValidateActivityHeaders(incompleteRows); err == nil {
		t.Error("Expected error for missing Instruction No., got nil")
	}

	// 4. Incomplete headers: missing "OR Number"
	missingORRows := [][]string{
		{"No", "Client", "From", "To", "Instruction No."},
	}
	if _, err := services.ValidateActivityHeaders(missingORRows); err == nil {
		t.Error("Expected error for missing OR Number, got nil")
	}

	// 5. Incomplete headers: missing "From" and "To"
	missingRouteRows := [][]string{
		{"No", "Client", "Instruction No.", "OR Number"},
	}
	if _, err := services.ValidateActivityHeaders(missingRouteRows); err == nil {
		t.Error("Expected error for missing From and To, got nil")
	}

	// 6. Completely empty rows
	if _, err := services.ValidateActivityHeaders([][]string{}); err == nil {
		t.Error("Expected error for empty rows, got nil")
	}
}

func TestActivityServiceImportExcel_RejectNonActivityFile(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewActivityService(dbInstance)

	// 1. Create a non-activity Excel file (e.g. Quotation or arbitrary data)
	fInvalid := excelize.NewFile()
	sheet := "Sheet1"
	fInvalid.SetCellValue(sheet, "A1", "QUOTATION INFORMATION")
	fInvalid.SetCellValue(sheet, "A2", "Quotation No")
	fInvalid.SetCellValue(sheet, "B2", "Q-12345")
	fInvalid.SetCellValue(sheet, "A3", "Client Name")
	fInvalid.SetCellValue(sheet, "B3", "PT Sample")

	var bufInvalid bytes.Buffer
	if err := fInvalid.Write(&bufInvalid); err != nil {
		t.Fatalf("Failed to write invalid excel buffer: %v", err)
	}

	res, err := svc.ImportExcel(ctx, &bufInvalid, "quotation.xlsx", "test_user")
	if err == nil {
		t.Fatal("Expected ImportExcel to reject non-activity Excel file, but got nil error")
	}
	if res != nil {
		t.Errorf("Expected nil result on rejection, got %+v", res)
	}
	if !strings.Contains(err.Error(), "invalid excel template: file headers do not match cargo activity format") {
		t.Errorf("Expected error to mention header mismatch, got: %v", err)
	}

	// 2. Test rejection on real Quotation file if exists
	quotationPath := "/Users/xicond/Workspace/www/logistic_bgs/data/Quotation_Brinks_CIMB_Niaga.xlsx"
	if qBytes, readErr := os.ReadFile(quotationPath); readErr == nil {
		_, err := svc.ImportExcel(ctx, bytes.NewReader(qBytes), "Quotation_Brinks_CIMB_Niaga.xlsx", "test_user")
		if err == nil {
			t.Fatal("Expected real Quotation Excel to be rejected by ImportExcel, got nil error")
		}
		if !strings.Contains(err.Error(), "invalid excel template") {
			t.Errorf("Expected invalid excel template error, got: %v", err)
		}
	}
}

func TestExtractPostCode(t *testing.T) {
	tests := []struct {
		input string
		want  *string
	}{
		{
			input: "Jl. Sudirman No. 45, Jakarta Selatan 12190",
			want:  strPtr("12190"),
		},
		{
			input: "Komplek Pergudangan Soekarno Hatta No. 8, Tangerang 15126, Banten",
			want:  strPtr("15126"),
		},
		{
			input: "Jakarta Pusat",
			want:  nil,
		},
		{
			input: "No 1234 or 123456",
			want:  nil,
		},
		{
			input: "",
			want:  nil,
		},
	}

	for _, tt := range tests {
		got := services.ExtractPostCode(tt.input)
		if tt.want == nil {
			if got != nil {
				t.Errorf("ExtractPostCode(%q) = %q, want nil", tt.input, *got)
			}
		} else {
			if got == nil || *got != *tt.want {
				t.Errorf("ExtractPostCode(%q) = %v, want %q", tt.input, got, *tt.want)
			}
		}
	}
}

func strPtr(s string) *string {
	return &s
}

func TestActivityService_PostCodeExtraction(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewActivityService(dbInstance)
	ctx := context.Background()

	client := models.Client{
		Nama: "PT PostCode Extraction Client",
		Kurs: models.KursKMK,
	}
	if err := dbInstance.DB.Create(&client).Error; err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	// 1. Create with addresses containing 5-digit post codes
	sPtr := models.StringPtr
	req := dtos.ActivityRequest{
		Client:        sPtr(client.Nama),
		InstructionNo: sPtr("INS-POSTCODE-001"),
		FromLocation:  sPtr("Jakarta"),
		FromAddress:   sPtr("Gedung Artha Graha Lt. 15, Jl. Jend Sudirman Kav 52-53, Jakarta 12190"),
		ToLocation:    sPtr("Surabaya"),
		ToAddress:     sPtr("Jl. Pemuda No. 33-37, Surabaya 60271"),
	}

	created, err := svc.Create(ctx, &req, "test_admin")
	if err != nil {
		t.Fatalf("Failed to create activity: %v", err)
	}

	if created.FromPostCode == nil || *created.FromPostCode != "12190" {
		t.Errorf("Expected FromPostCode = '12190', got %v", created.FromPostCode)
	}
	if created.ToPostCode == nil || *created.ToPostCode != "60271" {
		t.Errorf("Expected ToPostCode = '60271', got %v", created.ToPostCode)
	}

	// 2. Update location/address to new values with different post codes
	newFromAddr := "Kawasan Industri MM2100, Cikarang Barat 17530"
	newToAddr := "Jl. Asia Afrika No. 8, Bandung 40111"
	updateReq := dtos.ActivityRequest{
		FromAddress: &newFromAddr,
		ToAddress:   &newToAddr,
	}

	updated, err := svc.Update(ctx, created.ID, &updateReq, "test_admin")
	if err != nil {
		t.Fatalf("Failed to update activity: %v", err)
	}

	if updated.FromPostCode == nil || *updated.FromPostCode != "17530" {
		t.Errorf("Expected updated FromPostCode = '17530', got %v", updated.FromPostCode)
	}
	if updated.ToPostCode == nil || *updated.ToPostCode != "40111" {
		t.Errorf("Expected updated ToPostCode = '40111', got %v", updated.ToPostCode)
	}
}

func TestActivityService_Update_AllVueParameters(t *testing.T) {
	ctx := context.Background()
	dbInstance := setupTestDB(t)
	svc := services.NewActivityService(dbInstance)

	// Seed client
	client := models.Client{
		Nama:       "PT. Antam Logistik",
		NPWP:       "01.111.222.3-444.000",
		Kurs:       models.KursKMK,
		Alamat:     "Jakarta Pusat",
		ModifiedBy: "admin",
	}
	if err := dbInstance.DB.WithContext(ctx).Create(&client).Error; err != nil {
		t.Fatalf("Failed to seed client: %v", err)
	}

	// 1. Create base activity
	sPtr := models.StringPtr
	created, err := svc.Create(ctx, &dtos.ActivityRequest{
		ClientID:      &client.ClientID,
		Client:        sPtr("PT. Antam Logistik"),
		InstructionNo: sPtr("INS-VUE-SYNC-001"),
		FromLocation:  sPtr("Jakarta"),
		ToLocation:    sPtr("Surabaya"),
		Start:         sPtr("2026-10-01"),
		Due:           sPtr("2026-10-05"),
	}, "test_creator")
	if err != nil {
		t.Fatalf("Failed to create activity: %v", err)
	}

	// 2. Prepare update payload containing ALL 40+ fields that Vue ActivityManagement.vue form submits
	newClientID := client.ClientID
	newClient := "PT. Antam Logistik"
	newSubClient := "Sub Client Branch 1"
	newCategory := "General Cargo"
	newBillTo1 := "Billing Entity Alpha Corp"
	newBillTo2 := "Billing Entity Beta Ltd"
	newRefNo := "REF-2026-999"
	newFrom := "Semarang"
	newTo := "Denpasar"
	newFromAddress := "Jl. Pemuda No. 10, Semarang 50132"
	newToAddress := "Jl. Teuku Umar No. 50, Denpasar 80114"
	newFromPostCode := "50132"
	newToPostCode := "80114"
	newMethod := "Trucking"
	newShipment := "Domestic"
	newShipmentNo := "SHP-8877"
	newCashAdvanceNo := "CA-12345"
	newReqForm := "REQ-FORM-001"
	newInstructionNo := "INS-VUE-SYNC-001-UPDATED"
	newORNumber := "OR-101, OR-102, OR-103, OR-104"
	newUoM := models.ActivityUoMKg
	newCrewsOutgoing := "Crew Budi, Crew Joko"
	newCrewsIncoming := "Crew Wayan, Crew Made"
	newWeightNetto := 125.5
	newWeightGross := 130.0
	newBox := 5.0
	newCurAmount := "USD 5000"
	newValueUSD := 5000.0
	newMetalType := "Gold Bars"
	newTroyOunce := "100.5"
	newMetalCur := "USD"
	newMetalPrice := "2600.50"
	newMetalValueIDR := "4200000000"
	newAWBSMU := "AWB-888-12100115"
	newStart := "2026-10-10"
	newDue := "2026-10-15"
	newExpensesTicket := "500000"
	newExpensesFreight := "1200000"
	newExpensesOthers := "150000"
	newExpensesNonRecovery := "50000"
	newExpensesTotal := "1900000"
	newBranchOutgoing := "CGK"
	newBranchIncoming := "DPS"
	newVehicleList := "B 1234 CD, B 5678 EF"

	vueUpdateReq := dtos.ActivityRequest{
		ClientID:            &newClientID,
		Client:              &newClient,
		SubClient:           &newSubClient,
		Category:            &newCategory,
		BillTo1:             &newBillTo1,
		BillTo2:             &newBillTo2,
		RefNo:               &newRefNo,
		FromLocation:        &newFrom,
		ToLocation:          &newTo,
		FromAddress:         &newFromAddress,
		ToAddress:           &newToAddress,
		FromPostCode:        &newFromPostCode,
		ToPostCode:          &newToPostCode,
		Method:              &newMethod,
		Shipment:            &newShipment,
		ShipmentNo:          &newShipmentNo,
		CashAdvanceNo:       &newCashAdvanceNo,
		ReqForm:             &newReqForm,
		InstructionNo:       &newInstructionNo,
		ORNumber:            &newORNumber,
		UoM:                 &newUoM,
		CrewsOutgoing:       &newCrewsOutgoing,
		CrewsIncoming:       &newCrewsIncoming,
		WeightNetto:         &newWeightNetto,
		WeightGross:         &newWeightGross,
		Box:                 &newBox,
		CurAmount:           &newCurAmount,
		ValueUSD:            &newValueUSD,
		MetalType:           &newMetalType,
		TroyOunce:           &newTroyOunce,
		MetalCur:            &newMetalCur,
		MetalPrice:          &newMetalPrice,
		MetalValueIDR:       &newMetalValueIDR,
		AWBSMU:              &newAWBSMU,
		Start:               &newStart,
		Due:                 &newDue,
		ExpensesTicket:      &newExpensesTicket,
		ExpensesFreight:     &newExpensesFreight,
		ExpensesOthers:      &newExpensesOthers,
		ExpensesNonRecovery: &newExpensesNonRecovery,
		ExpensesTotal:       &newExpensesTotal,
		BranchOutgoing:      &newBranchOutgoing,
		BranchIncoming:      &newBranchIncoming,
		VehicleList:         &newVehicleList,
	}

	updated, err := svc.Update(ctx, created.ID, &vueUpdateReq, "vue_editor_user")
	if err != nil {
		t.Fatalf("svc.Update failed with Vue form parameters: %v", err)
	}

	// Verify updated properties
	if updated.BillTo1 != newBillTo1 {
		t.Errorf("Expected BillTo1=%q, got %q", newBillTo1, updated.BillTo1)
	}
	if updated.BillTo2 != newBillTo2 {
		t.Errorf("Expected BillTo2=%q, got %q", newBillTo2, updated.BillTo2)
	}
	if updated.AWBSMU != newAWBSMU {
		t.Errorf("Expected AWBSMU=%q, got %q", newAWBSMU, updated.AWBSMU)
	}
	if updated.MetalValueIDR != newMetalValueIDR {
		t.Errorf("Expected MetalValueIDR=%q, got %q", newMetalValueIDR, updated.MetalValueIDR)
	}
	if updated.ORNumber != newORNumber {
		t.Errorf("Expected ORNumber=%q, got %q", newORNumber, updated.ORNumber)
	}
	if updated.FromLocation != newFrom {
		t.Errorf("Expected FromLocation=%q, got %q", newFrom, updated.FromLocation)
	}
	if updated.ToLocation != newTo {
		t.Errorf("Expected ToLocation=%q, got %q", newTo, updated.ToLocation)
	}
	if updated.InstructionNo != newInstructionNo {
		t.Errorf("Expected InstructionNo=%q, got %q", newInstructionNo, updated.InstructionNo)
	}
	if updated.ModifiedBy == nil || *updated.ModifiedBy != "vue_editor_user" {
		t.Errorf("Expected ModifiedBy=vue_editor_user, got %v", updated.ModifiedBy)
	}
}

func TestQuotationClientMapping(t *testing.T) {
	dbInst := setupTestDB(t)
	svc := services.NewActivityService(dbInst)
	ctx := context.Background()

	// Seed two clients:
	// 1. Standard client with distinct nama and bill_to_name
	c1 := models.Client{
		Nama:       "PT Antam Tbk",
		BillToName: "PT Aneka Tambang Billing",
		Kurs:       models.KursKMK,
		Shipments:  []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet}},
	}
	if err := dbInst.DB.Create(&c1).Error; err != nil {
		t.Fatalf("failed to create c1: %v", err)
	}
	// 2. Client matched for Brinks CH special rule (nama matches activity.client)
	c2 := models.Client{
		Nama:       "PT Freeport Indonesia",
		BillToName: "Freeport Billing",
		Kurs:       models.KursKMK,
		Shipments:  []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightNet}},
	}
	if err := dbInst.DB.Create(&c2).Error; err != nil {
		t.Fatalf("failed to create c2: %v", err)
	}
	services.InvalidateClientCache()

	// Case 1: Standard bill_to1 -> clients.bill_to_name
	act1, err := svc.Create(ctx, &dtos.ActivityRequest{
		InstructionNo: models.StringPtr("QC-001"),
		Client:        models.StringPtr("Some Sender"),
		BillTo1:       models.StringPtr("PT Aneka Tambang Billing"),
	}, "tester")
	if err != nil {
		t.Fatalf("Create act1 failed: %v", err)
	}
	if act1.QuotationClientID == nil || *act1.QuotationClientID != c1.ClientID {
		t.Errorf("Expected act1 QuotationClientID=%d, got %v", c1.ClientID, act1.QuotationClientID)
	}

	// Case 2: Special Brinks CH bill_to1 -> activity.client -> clients.nama
	act2, err := svc.Create(ctx, &dtos.ActivityRequest{
		InstructionNo: models.StringPtr("QC-002"),
		Client:        models.StringPtr("PT Freeport Indonesia"),
		BillTo1:       models.StringPtr("Brink's Global Service - CH"),
	}, "tester")
	if err != nil {
		t.Fatalf("Create act2 failed: %v", err)
	}
	if act2.QuotationClientID == nil || *act2.QuotationClientID != c2.ClientID {
		t.Errorf("Expected act2 QuotationClientID=%d, got %v", c2.ClientID, act2.QuotationClientID)
	}

	// Case 3: Unmatched bill_to1 -> nil (no auto-create)
	act3, err := svc.Create(ctx, &dtos.ActivityRequest{
		InstructionNo: models.StringPtr("QC-003"),
		Client:        models.StringPtr("Unknown Client"),
		BillTo1:       models.StringPtr("Unknown Billing Entity"),
	}, "tester")
	if err != nil {
		t.Fatalf("Create act3 failed: %v", err)
	}
	if act3.QuotationClientID != nil {
		t.Errorf("Expected act3 QuotationClientID=nil, got %v", *act3.QuotationClientID)
	}
	if act3.ClientID != nil {
		t.Errorf("Expected act3 ClientID=nil (no auto-create), got %v", *act3.ClientID)
	}

	// Case 4: Update with explicit QuotationClientID
	updated, err := svc.Update(ctx, act3.ID, &dtos.ActivityRequest{
		QuotationClientID: &c1.ClientID,
	}, "tester")
	if err != nil {
		t.Fatalf("Update act3 failed: %v", err)
	}
	if updated.QuotationClientID == nil || *updated.QuotationClientID != c1.ClientID {
		t.Errorf("Expected updated QuotationClientID=%d, got %v", c1.ClientID, updated.QuotationClientID)
	}
}

func TestResolveCityFastAndDistrictMapping(t *testing.T) {
	testCases := []struct {
		name         string
		input        string
		expectedCity string
	}{
		{
			name:         "District sunter maps to Jakarta",
			input:        "Jl. Danau Sunter Barat Blok A3, Kel. Sunter Agung",
			expectedCity: "Jakarta",
		},
		{
			name:         "District jak-sel maps to Jakarta deterministically",
			input:        "Gedung Perkantoran Jl. TB Simatupang Kav 10 Jak-Sel 12560",
			expectedCity: "Jakarta",
		},
		{
			name:         "District Kuta maps to Denpasar",
			input:        "Jl. Sunset Road No. 88 Kuta Badung Area",
			expectedCity: "Denpasar",
		},
		{
			name:         "Word boundary prevents partial match inside unrelated word",
			input:        "Kawasan Industri Pajakama Raya, Blok B1, Bekasi Barat",
			expectedCity: "Bekasi",
		},
		{
			name:         "Fallback comma-separated city strips 5-digit postal code",
			input:        "Komp. Pergudangan Sentra Prima Blok C2, Cikande, Serang 42186",
			expectedCity: "Serang",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			city, addr := services.ExtractCityAndAddress(tc.input)
			if city != tc.expectedCity {
				t.Errorf("ExtractCityAndAddress(%q) city = %q, want %q", tc.input, city, tc.expectedCity)
			}
			if addr != tc.input {
				t.Errorf("ExtractCityAndAddress(%q) addr = %q, want %q", tc.input, addr, tc.input)
			}
		})
	}

	// Direct ResolveCityFast check: non-empty city short-circuits immediately
	if got := services.ResolveCityFast("ExistingCity", "Jl. Sunter Jakarta", nil); got != "ExistingCity" {
		t.Errorf("Expected short-circuit to return ExistingCity, got %q", got)
	}
	if got := services.ResolveCityFast("", "", nil); got != "" {
		t.Errorf("Expected empty input to return empty string, got %q", got)
	}
}

func BenchmarkExtractCityAndAddress(b *testing.B) {
	inputs := []string{
		"Gedung BRI II Lt. 17 Jl. Jend. Sudirman Kav. 44-46 Jakarta Pusat",
		"PT. Amman Mineral Industri - Desa Mantun, Kec. Maluk, Kab. Sumbawa Barat, Nusa Tenggara Barat, 84459",
		"Komp. Sentra Niaga Blok B5, Sunter Podomoro",
		"Komp. Pergudangan Sentra Prima Blok C2, Cikande, Serang 42186",
		"Jakarta",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = services.ExtractCityAndAddress(inputs[i%len(inputs)])
	}
}

func TestExtractCityAndAddress_MultiByteUTF8Safe(t *testing.T) {
	input := "🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢"
	city, addr := services.ExtractCityAndAddress(input)
	if len(city) > 50 {
		t.Errorf("Expected city byte length <= 50, got %d", len(city))
	}
	if !utf8.ValidString(city) {
		t.Errorf("Expected valid UTF-8 city, got invalid bytes: %q", city)
	}
	if addr != input {
		t.Errorf("Expected addr=%q, got %q", input, addr)
	}
}

func TestNormalizeActivityCategory(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"Jewelery", "Jewellery"},
		{"jewelery", "Jewellery"},
		{"  JEWELERY  ", "Jewellery"},
		{"Gold Jewelery", "Gold Jewellery"},
		{"gold jewelery", "gold Jewellery"},
		{"Jewelry", "Jewellery"},
		{"Gold Jewelry", "Gold Jewellery"},
		{"Jewellery", "Jewellery"},
		{"Gold Jewellery", "Gold Jewellery"},
		{"Bank Notes", "Bank Notes"},
		{"", ""},
	}

	for _, tc := range cases {
		if got := services.NormalizeActivityCategory(tc.input); got != tc.want {
			t.Errorf("NormalizeActivityCategory(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
