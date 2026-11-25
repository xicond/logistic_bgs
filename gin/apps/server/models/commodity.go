package models

import (
	"time"

	"gorm.io/gorm"
)

// Commodity represents a billable cargo classification corresponding to the "commodities" table.
type Commodity struct {
	ID         uint           `gorm:"primaryKey;autoIncrement;column:id" json:"id"`
	Nama       string         `gorm:"type:varchar(255);not null;uniqueIndex:idx_commodities_nama_deleted,priority:1;column:nama" json:"nama"`
	CreatedAt  time.Time      `gorm:"autoCreateTime" json:"created_at"`
	ModifiedAt time.Time      `gorm:"autoUpdateTime;column:modified_at" json:"modified_at"`
	DeletedAt  gorm.DeletedAt `gorm:"uniqueIndex:idx_commodities_nama_deleted,priority:2;column:deleted_at" json:"-"`
}

// TableName explicitly specifies the database table name for Commodity.
//
// Returns:
//   - string: "commodities"
func (Commodity) TableName() string {
	return "commodities"
}
