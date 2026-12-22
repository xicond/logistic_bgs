package models_test

import (
	"path/filepath"
	"testing"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	_ "logistic_bgs/pkg/database/sqlite"
)

func TestKursType_ValidationAndScanner(t *testing.T) {
	// 1. IsValidKurs
	validKurs := []models.KursType{
		models.KursKMK,
		models.KursJisdor,
		models.KursOnDemand,
	}
	for _, k := range validKurs {
		if !models.IsValidKurs(k) {
			t.Errorf("Expected IsValidKurs(%q) to be true", k)
		}
	}

	invalidKurs := []models.KursType{"", "invalid", "usd", "idr", "bca"}
	for _, k := range invalidKurs {
		if models.IsValidKurs(k) {
			t.Errorf("Expected IsValidKurs(%q) to be false", k)
		}
	}

	// 2. Value()
	val, err := models.KursKMK.Value()
	if err != nil || val != "kmk" {
		t.Errorf("Expected Value() to return kmk, got %v, err=%v", val, err)
	}

	valDefault, err := models.KursType("").Value()
	if err != nil || valDefault != "kmk" {
		t.Errorf("Expected empty KursType Value() to default to kmk, got %v, err=%v", valDefault, err)
	}

	_, err = models.KursType("unknown").Value()
	if err == nil {
		t.Errorf("Expected invalid KursType Value() to return error")
	}

	// 3. Scan()
	var scanned models.KursType
	if err := scanned.Scan("jisdor"); err != nil || scanned != models.KursJisdor {
		t.Errorf("Expected scanned to be jisdor, got %v, err=%v", scanned, err)
	}

	if err := scanned.Scan([]byte("ondemand")); err != nil || scanned != models.KursOnDemand {
		t.Errorf("Expected scanned to be ondemand, got %v, err=%v", scanned, err)
	}

	if err := scanned.Scan(nil); err != nil || scanned != models.KursKMK {
		t.Errorf("Expected nil scanned to default to kmk, got %v, err=%v", scanned, err)
	}

	if err := scanned.Scan("invalid"); err == nil {
		t.Errorf("Expected scanning invalid kurs to return error")
	}
}

func TestWeightType_ValidationAndScanner(t *testing.T) {
	// 1. IsValidWeightType
	validWeights := []models.WeightType{
		models.WeightNet,
		models.WeightGross,
		models.WeightTroyounce,
	}
	for _, w := range validWeights {
		if !models.IsValidWeightType(w) {
			t.Errorf("Expected IsValidWeightType(%q) to be true", w)
		}
	}

	invalidWeights := []models.WeightType{"", "invalid", "kg", "lbs", "tryounce"}
	for _, w := range invalidWeights {
		if models.IsValidWeightType(w) {
			t.Errorf("Expected IsValidWeightType(%q) to be false", w)
		}
	}

	// 2. Value()
	val, err := models.WeightGross.Value()
	if err != nil || val != "gross" {
		t.Errorf("Expected Value() to return gross, got %v, err=%v", val, err)
	}

	valDefault, err := models.WeightType("").Value()
	if err != nil || valDefault != "net" {
		t.Errorf("Expected empty WeightType Value() to default to net, got %v, err=%v", valDefault, err)
	}

	_, err = models.WeightType("unknown").Value()
	if err == nil {
		t.Errorf("Expected invalid WeightType Value() to return error")
	}

	// 3. Scan()
	var scanned models.WeightType
	if err := scanned.Scan("troyounce"); err != nil || scanned != models.WeightTroyounce {
		t.Errorf("Expected scanned to be troyounce, got %v, err=%v", scanned, err)
	}
	if err := scanned.Scan("tryounce"); err == nil {
		t.Errorf("Expected scanning legacy tryounce to return error, but got nil")
	}

	if err := scanned.Scan([]byte("gross")); err != nil || scanned != models.WeightGross {
		t.Errorf("Expected scanned to be gross, got %v, err=%v", scanned, err)
	}

	if err := scanned.Scan(nil); err != nil || scanned != models.WeightNet {
		t.Errorf("Expected nil scanned to default to net, got %v, err=%v", scanned, err)
	}

	if err := scanned.Scan("invalid"); err == nil {
		t.Errorf("Expected scanning invalid weight to return error")
	}
}

func TestClient_EnumPersistence(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "client_enum_test.db")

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
		t.Fatalf("Failed to initialize test DB: %v", err)
	}
	_ = dbInstance.DB.AutoMigrate(&models.Client{}, &models.ClientShipment{})

	client := models.Client{
		Nama:       "PT Logistik Nusantara",
		NPWP:       "01.234.567.8-123.000",
		Kurs:       models.KursOnDemand,
		Alamat:     "Jakarta",
		ModifiedBy: "admin",
		Shipments: []models.ClientShipment{
			{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross},
		},
	}

	if err := dbInstance.DB.Create(&client).Error; err != nil {
		t.Fatalf("Failed to create client with enums: %v", err)
	}

	var fetched models.Client
	if err := dbInstance.DB.Preload("Shipments").First(&fetched, "client_id = ?", client.ClientID).Error; err != nil {
		t.Fatalf("Failed to fetch client: %v", err)
	}

	if fetched.Kurs != models.KursOnDemand {
		t.Errorf("Expected Kurs=ondemand, got %s", fetched.Kurs)
	}
	dom := fetched.ShipmentConfig(models.ShipmentDomestic)
	if dom == nil || dom.WeightType != models.WeightGross {
		t.Errorf("Expected domestic WeightType=gross, got %+v", dom)
	}
}
