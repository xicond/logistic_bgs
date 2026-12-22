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

func TestHoliday_UniqueConstraintAndSoftDelete(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "holiday_test.db")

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
	_ = dbInstance.DB.AutoMigrate(&models.Holiday{})
	dbInstance.DB.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_holidays_date_active ON holidays (date) WHERE deleted_at IS NULL`)

	holidayDate, err := time.Parse("2006-01-02", "2026-08-17")
	if err != nil {
		t.Fatalf("Failed to parse date: %v", err)
	}

	// 1. Create initial holiday record
	h1 := models.Holiday{
		Date:        holidayDate,
		Description: "Hari Kemerdekaan RI",
	}
	if err := dbInstance.DB.Create(&h1).Error; err != nil {
		t.Fatalf("Failed to create first holiday: %v", err)
	}

	if h1.DateInt() != 20260817 {
		t.Fatalf("Expected DateInt 20260817, got %d", h1.DateInt())
	}

	// 2. Inserting duplicate with identical Date while active should fail
	hDuplicate := models.Holiday{
		Date:        holidayDate,
		Description: "Duplicate Independence Day",
	}
	if err := dbInstance.DB.Create(&hDuplicate).Error; err == nil {
		t.Fatalf("Expected unique constraint violation error on duplicate active holiday date, got nil")
	}

	// 3. Soft-delete the first holiday
	if err := dbInstance.DB.Delete(&h1).Error; err != nil {
		t.Fatalf("Failed to soft-delete holiday: %v", err)
	}

	// 4. Verify it is excluded from standard active query
	var count int64
	dbInstance.DB.Model(&models.Holiday{}).Where("date = ?", holidayDate).Count(&count)
	if count != 0 {
		t.Fatalf("Expected 0 active records after soft delete, got %d", count)
	}

	// 5. Verify it is still visible in unscoped query
	dbInstance.DB.Unscoped().Model(&models.Holiday{}).Where("date = ?", holidayDate).Count(&count)
	if count != 1 {
		t.Fatalf("Expected 1 unscoped record, got %d", count)
	}

	// 6. Test TimeToDateInt helper
	testDate := time.Date(2026, 12, 25, 15, 30, 0, 0, time.UTC)
	if models.TimeToDateInt(testDate) != 20261225 {
		t.Fatalf("Expected TimeToDateInt 20261225, got %d", models.TimeToDateInt(testDate))
	}
}
