package models

import (
	"database/sql/driver"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// KursType represents the supported currency exchange rate classifications.
type KursType string

const (
	KursKMK      KursType = "kmk"
	KursJisdor   KursType = "jisdor"
	KursBCA      KursType = "bca"
	KursOnDemand KursType = "ondemand"
)

// AllKursTypes lists all valid KursType enum values for enum migrations and schema definitions.
var AllKursTypes = []KursType{
	KursKMK,
	KursJisdor,
	KursBCA,
	KursOnDemand,
}

// IsValidKurs checks if a given string matches one of the valid KursType enum values.
//
// Params:
//   - k: KursType string to check.
//
// Returns:
//   - bool: true if valid, false otherwise.
func IsValidKurs(k KursType) bool {
	switch k {
	case KursKMK, KursJisdor, KursBCA, KursOnDemand:
		return true
	default:
		return false
	}
}

// Value implements the database/sql/driver.Valuer interface for KursType.
func (k KursType) Value() (driver.Value, error) {
	if k == "" {
		return string(KursKMK), nil
	}
	if !IsValidKurs(k) {
		return nil, fmt.Errorf("invalid KursType: %s", k)
	}
	return string(k), nil
}

// Scan implements the database/sql.Scanner interface for KursType.
func (k *KursType) Scan(value any) error {
	if value == nil {
		*k = KursKMK
		return nil
	}
	var strVal string
	switch v := value.(type) {
	case string:
		strVal = v
	case []byte:
		strVal = string(v)
	default:
		return fmt.Errorf("cannot scan %T into KursType", value)
	}
	parsed := KursType(strVal)
	if !IsValidKurs(parsed) {
		return fmt.Errorf("invalid KursType: %s", strVal)
	}
	*k = parsed
	return nil
}

// WeightType represents the supported weight basis classifications for client cargo.
type WeightType string

const (
	WeightNet      WeightType = "net"
	WeightGross    WeightType = "gross"
	WeightTryounce WeightType = "tryounce"
)

// AllWeightTypes lists all valid WeightType enum values for enum migrations and schema definitions.
var AllWeightTypes = []WeightType{
	WeightNet,
	WeightGross,
	WeightTryounce,
}

// IsValidWeightType checks if a given string matches one of the valid WeightType enum values.
//
// Params:
//   - w: WeightType string to check.
//
// Returns:
//   - bool: true if valid, false otherwise.
func IsValidWeightType(w WeightType) bool {
	switch w {
	case WeightNet, WeightGross, WeightTryounce:
		return true
	default:
		return false
	}
}

// Value implements the database/sql/driver.Valuer interface for WeightType.
func (w WeightType) Value() (driver.Value, error) {
	if w == "" {
		return string(WeightNet), nil
	}
	if !IsValidWeightType(w) {
		return nil, fmt.Errorf("invalid WeightType: %s", w)
	}
	return string(w), nil
}

// Scan implements the database/sql.Scanner interface for WeightType.
func (w *WeightType) Scan(value any) error {
	if value == nil {
		*w = WeightNet
		return nil
	}
	var strVal string
	switch v := value.(type) {
	case string:
		strVal = v
	case []byte:
		strVal = string(v)
	default:
		return fmt.Errorf("cannot scan %T into WeightType", value)
	}
	parsed := WeightType(strVal)
	if !IsValidWeightType(parsed) {
		return fmt.Errorf("invalid WeightType: %s", strVal)
	}
	*w = parsed
	return nil
}

// Client represents a logistics client profile corresponding to the "clients" table.
// Supports automated primary keys, audit tracking via ModifiedBy, and GORM soft deletion.
type Client struct {
	ClientID    uint           `gorm:"primaryKey;autoIncrement;column:client_id" json:"client_id"`
	Nama        string         `gorm:"type:varchar(255);not null;index:idx_clients_nama" json:"nama"`
	NPWP        string         `gorm:"type:varchar(64);index:idx_clients_npwp" json:"npwp"`
	Kurs        KursType       `gorm:"type:kurs_type;not null;default:'kmk';index:idx_clients_kurs" json:"kurs"`
	Alamat      string         `gorm:"type:text" json:"alamat"`
	CarrierCode *string        `gorm:"type:varchar(32)" json:"carrier_code"`
	WeightType  WeightType     `gorm:"type:weight_type;not null;default:'net';index:idx_clients_weight_type" json:"weight_type"`
	ModifiedBy  string         `gorm:"type:varchar(128)" json:"modified_by"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index:idx_clients_deleted" json:"-"`

	// Relations
	Quotations []Quotation `gorm:"foreignKey:ClientID;references:ClientID;constraint:-" json:"quotations,omitempty"`
}

// TableName explicitly specifies the database table name for Client.
//
// Returns:
//   - string: "clients"
func (Client) TableName() string {
	return "clients"
}
