package models_test

import (
	"path/filepath"
	"testing"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	_ "logistic_bgs/pkg/database/sqlite"
)

func TestActivityUoM_ValidationAndScanner(t *testing.T) {
	// 1. IsValidActivityUoM
	validUoM := []models.ActivityUoM{
		models.ActivityUoMKg,
		models.ActivityUoMGram,
	}
	for _, u := range validUoM {
		if !models.IsValidActivityUoM(u) {
			t.Errorf("Expected IsValidActivityUoM(%q) to be true", u)
		}
	}

	invalidUoM := []models.ActivityUoM{"", "box", "lbs", "tonne", "Kg "}
	for _, u := range invalidUoM {
		if models.IsValidActivityUoM(u) {
			t.Errorf("Expected IsValidActivityUoM(%q) to be false", u)
		}
	}

	// 2. Value()
	valKg, err := models.ActivityUoMKg.Value()
	if err != nil || valKg != "Kg" {
		t.Errorf("Expected Value() to return 'Kg', got %v, err=%v", valKg, err)
	}

	valGram, err := models.ActivityUoMGram.Value()
	if err != nil || valGram != "Gram" {
		t.Errorf("Expected Value() to return 'Gram', got %v, err=%v", valGram, err)
	}

	valEmpty, err := models.ActivityUoM("").Value()
	if err != nil || valEmpty != nil {
		t.Errorf("Expected empty ActivityUoM Value() to return nil, got %v, err=%v", valEmpty, err)
	}

	_, err = models.ActivityUoM("invalid").Value()
	if err == nil {
		t.Errorf("Expected invalid ActivityUoM Value() to return error")
	}

	// 3. Scan()
	var scanned models.ActivityUoM
	if err := scanned.Scan("Kg"); err != nil || scanned != models.ActivityUoMKg {
		t.Errorf("Expected scanned to be Kg, got %v, err=%v", scanned, err)
	}

	if err := scanned.Scan([]byte("Gram")); err != nil || scanned != models.ActivityUoMGram {
		t.Errorf("Expected scanned to be Gram, got %v, err=%v", scanned, err)
	}

	if err := scanned.Scan("kg"); err != nil || scanned != models.ActivityUoMKg {
		t.Errorf("Expected lowercase 'kg' scan to normalize to Kg, got %v, err=%v", scanned, err)
	}

	if err := scanned.Scan([]byte("gram")); err != nil || scanned != models.ActivityUoMGram {
		t.Errorf("Expected lowercase 'gram' scan to normalize to Gram, got %v, err=%v", scanned, err)
	}

	if err := scanned.Scan(nil); err != nil || scanned != "" {
		t.Errorf("Expected nil scanned to be empty, got %v, err=%v", scanned, err)
	}

	if err := scanned.Scan(""); err != nil || scanned != "" {
		t.Errorf("Expected empty string scanned to be empty, got %v, err=%v", scanned, err)
	}

	if err := scanned.Scan("unsupported_unit"); err == nil {
		t.Errorf("Expected unsupported string scan to return error")
	}

	if err := scanned.Scan(12345); err == nil {
		t.Errorf("Expected int scan to return error")
	}

	// 4. ParseActivityUoM
	tests := []struct {
		input    string
		expected *models.ActivityUoM
	}{
		{"Kg", &[]models.ActivityUoM{models.ActivityUoMKg}[0]},
		{"kg", &[]models.ActivityUoM{models.ActivityUoMKg}[0]},
		{"KGS", &[]models.ActivityUoM{models.ActivityUoMKg}[0]},
		{"kilogram", &[]models.ActivityUoM{models.ActivityUoMKg}[0]},
		{"Gram", &[]models.ActivityUoM{models.ActivityUoMGram}[0]},
		{"gram", &[]models.ActivityUoM{models.ActivityUoMGram}[0]},
		{"gr", &[]models.ActivityUoM{models.ActivityUoMGram}[0]},
		{"g", &[]models.ActivityUoM{models.ActivityUoMGram}[0]},
		{"", nil},
		{"   ", nil},
		{"box", nil},
		{"pallet", nil},
	}

	for _, tt := range tests {
		res := models.ParseActivityUoM(tt.input)
		if tt.expected == nil {
			if res != nil {
				t.Errorf("ParseActivityUoM(%q): expected nil, got %v", tt.input, *res)
			}
		} else {
			if res == nil || *res != *tt.expected {
				t.Errorf("ParseActivityUoM(%q): expected %v, got %v", tt.input, *tt.expected, res)
			}
		}
	}
}

func TestActivity_EnumPersistence(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "activity_enum_test.db")

	cfg := &config.Config{
		AppEnv:                   "test",
		DBDriver:                 "sqlite",
		DBName:                   dbPath,
		DBMaxOpenConns:           1,
		DBMaxIdleConns:           1,
		DBConnMaxLifetimeMinutes: 1,
	}

	dbInstance, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("Failed to initialize test sqlite database: %v", err)
	}
	_ = dbInstance.DB.AutoMigrate(&models.Activity{})

	uomKg := models.ActivityUoMKg
	actKg := models.Activity{
		InstructionNo: "CGO_TEST_KG_01",
		Client:        "Test Client",
		UoM:           &uomKg,
	}
	if err := dbInstance.DB.Create(&actKg).Error; err != nil {
		t.Fatalf("Failed to create activity with Kg UoM: %v", err)
	}

	var fetchedKg models.Activity
	if err := dbInstance.DB.First(&fetchedKg, actKg.ID).Error; err != nil {
		t.Fatalf("Failed to fetch activity: %v", err)
	}
	if fetchedKg.UoM == nil || *fetchedKg.UoM != models.ActivityUoMKg {
		t.Errorf("Expected fetched UoM to be Kg, got %v", fetchedKg.UoM)
	}

	// Test nullable (nil) UoM
	actNull := models.Activity{
		InstructionNo: "CGO_TEST_NULL_01",
		Client:        "Test Client",
		UoM:           nil,
	}
	if err := dbInstance.DB.Create(&actNull).Error; err != nil {
		t.Fatalf("Failed to create activity with null UoM: %v", err)
	}

	var fetchedNull models.Activity
	if err := dbInstance.DB.First(&fetchedNull, actNull.ID).Error; err != nil {
		t.Fatalf("Failed to fetch activity: %v", err)
	}
	if fetchedNull.UoM != nil {
		t.Errorf("Expected fetched UoM to be nil, got %v", *fetchedNull.UoM)
	}
}
