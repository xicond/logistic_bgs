package models_test

import (
	"path/filepath"
	"testing"
	"time"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	_ "logistic_bgs/pkg/database/sqlite"
)

func TestExchangeRate_UniqueConstraintAndSoftDelete(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "exchange_rate_test.db")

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
	_ = dbInstance.DB.AutoMigrate(&models.ExchangeRate{})
	dbInstance.DB.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_exchange_rates_active ON exchange_rates (kurs_type, date_validity, currency_code) WHERE deleted_at IS NULL`)

	dateVal, err := time.Parse("2006-01-02", "2026-10-02")
	if err != nil {
		t.Fatalf("Failed to parse date: %v", err)
	}

	// 1. Create initial exchange rate record
	rate1 := models.ExchangeRate{
		KursType:     models.KursKMK,
		DateValidity: dateVal,
		Rate:         16250.50,
		CurrencyCode: "USD",
	}
	if err := dbInstance.DB.Create(&rate1).Error; err != nil {
		t.Fatalf("Failed to create first exchange rate: %v", err)
	}

	// 2. Inserting duplicate with identical (KursType, DateValidity, CurrencyCode) while active should fail
	rateDuplicate := models.ExchangeRate{
		KursType:     models.KursKMK,
		DateValidity: dateVal,
		Rate:         16300.00,
		CurrencyCode: "USD",
	}
	if err := dbInstance.DB.Create(&rateDuplicate).Error; err == nil {
		t.Fatalf("Expected unique constraint violation error on duplicate active exchange rate, got nil")
	}

	// 3. Different KursType on same date & currency should succeed
	rateJisdor := models.ExchangeRate{
		KursType:     models.KursJisdor,
		DateValidity: dateVal,
		Rate:         16280.00,
		CurrencyCode: "USD",
	}
	if err := dbInstance.DB.Create(&rateJisdor).Error; err != nil {
		t.Fatalf("Failed to insert different KursType: %v", err)
	}

	// 4. Different currency on same date & KursType should succeed
	rateEUR := models.ExchangeRate{
		KursType:     models.KursKMK,
		DateValidity: dateVal,
		Rate:         17500.00,
		CurrencyCode: "EUR",
	}
	if err := dbInstance.DB.Create(&rateEUR).Error; err != nil {
		t.Fatalf("Failed to insert different currency code: %v", err)
	}

	// 5. Soft-delete initial record
	if err := dbInstance.DB.Delete(&rate1).Error; err != nil {
		t.Fatalf("Failed to soft delete exchange rate: %v", err)
	}

	// 6. After soft delete, creating a new record with the same (KursType, DateValidity, CurrencyCode)
	// succeeds because DeletedAt is different
	rateRecreated := models.ExchangeRate{
		KursType:     models.KursKMK,
		DateValidity: dateVal,
		Rate:         16290.00,
		CurrencyCode: "USD",
	}
	if err := dbInstance.DB.Create(&rateRecreated).Error; err != nil {
		t.Fatalf("Failed to recreate exchange rate after soft delete: %v", err)
	}
}
