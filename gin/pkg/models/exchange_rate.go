package models

import (
	"time"

	"gorm.io/gorm"
)

// ExchangeRate represents a daily currency exchange rate for logistics transactions.
// It maps foreign currencies to IDR under different KursType standards (kmk, jisdor, bca, ondemand).
type ExchangeRate struct {
	ID           uint           `gorm:"primaryKey;autoIncrement;column:id" json:"id"`
	KursType     KursType       `gorm:"type:kurs_type;not null;uniqueIndex:idx_exchange_rates_kurs_date_curr_deleted,priority:1;column:kurs_type" json:"kurs_type"`
	DateValidity time.Time      `gorm:"type:date;not null;uniqueIndex:idx_exchange_rates_kurs_date_curr_deleted,priority:2;column:date_validity" json:"date_validity"`
	Rate         float64        `gorm:"type:decimal(18,4);not null;column:rate" json:"rate"`
	CurrencyCode string         `gorm:"type:varchar(16);not null;default:'USD';uniqueIndex:idx_exchange_rates_kurs_date_curr_deleted,priority:3;column:currency_code" json:"currency_code"`
	CreatedAt    time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"uniqueIndex:idx_exchange_rates_kurs_date_curr_deleted,priority:4;column:deleted_at" json:"-"`
}

// TableName explicitly specifies the database table name for ExchangeRate.
//
// Returns:
//   - string: "exchange_rates"
func (ExchangeRate) TableName() string {
	return "exchange_rates"
}
