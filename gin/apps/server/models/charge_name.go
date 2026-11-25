package models

import (
	"time"

	"gorm.io/gorm"
)

// ChargeName represents a standard or custom quotation pricing charge classification.
type ChargeName struct {
	ID         uint           `gorm:"primaryKey;autoIncrement;column:id" json:"id"`
	Nama       string         `gorm:"type:varchar(255);not null;uniqueIndex:idx_charge_names_nama_deleted,priority:1;column:nama" json:"nama"`
	CreatedAt  time.Time      `gorm:"autoCreateTime" json:"created_at"`
	ModifiedAt time.Time      `gorm:"autoUpdateTime;column:modified_at" json:"modified_at"`
	DeletedAt  gorm.DeletedAt `gorm:"uniqueIndex:idx_charge_names_nama_deleted,priority:2;column:deleted_at" json:"-"`
}

// TableName explicitly specifies the database table name for ChargeName.
//
// Returns:
//   - string: "charge_names"
func (ChargeName) TableName() string {
	return "charge_names"
}
