package models

import (
	"time"

	"gorm.io/gorm"
)

// Holiday represents a public, national, or corporate holiday for logistics billing.
// It is designed to be lean and high-performance, storing date-only values in PostgreSQL.
type Holiday struct {
	ID          uint           `gorm:"primaryKey;autoIncrement;column:id" json:"id"`
	Date        time.Time      `gorm:"type:date;not null;index:idx_holidays_date;column:date" json:"date"`
	Description string         `gorm:"type:varchar(255);column:description" json:"description,omitempty"`
	CreatedAt   time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt   time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index:idx_holidays_deleted;column:deleted_at" json:"-"`
}

// TableName explicitly specifies the database table name for Holiday.
//
// Returns:
//   - string: "holidays"
func (Holiday) TableName() string {
	return "holidays"
}

// DateInt converts the holiday date to an integer representation (YYYYMMDD).
// Enables allocation-free, O(1) integer map lookups during high-frequency charge calculations.
//
// Returns:
//   - int: date formatted as YYYYMMDD (e.g., 20260706)
func (h Holiday) DateInt() int {
	return TimeToDateInt(h.Date)
}

// TimeToDateInt converts any time.Time to an integer representation (YYYYMMDD).
//
// Params:
//   - t: time.Time to convert
//
// Returns:
//   - int: date formatted as YYYYMMDD
func TimeToDateInt(t time.Time) int {
	return t.Year()*10000 + int(t.Month())*100 + t.Day()
}
