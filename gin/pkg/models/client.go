package models

import (
	"database/sql/driver"
	"fmt"
	"log"
	"strings"
	"time"

	"gorm.io/gorm"
)

// KursType represents the supported currency exchange rate classifications.
type KursType string

const (
	KursKMK      KursType = "kmk"
	KursJisdor   KursType = "jisdor"
	KursOnDemand KursType = "ondemand"
)

// AllKursTypes lists all valid KursType enum values for enum migrations and schema definitions.
var AllKursTypes = []KursType{
	KursKMK,
	KursJisdor,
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
	case KursKMK, KursJisdor, KursOnDemand:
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
		log.Printf("[ERROR] invalid KursType: %s", k)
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
		log.Printf("[ERROR] cannot scan %T into KursType", value)
		return fmt.Errorf("cannot scan %T into KursType", value)
	}
	parsed := KursType(strVal)
	if !IsValidKurs(parsed) {
		log.Printf("[ERROR] invalid KursType: %s", strVal)
		return fmt.Errorf("invalid KursType: %s", strVal)
	}
	*k = parsed
	return nil
}

// WeightType represents the supported weight basis classifications for client cargo.
type WeightType string

const (
	WeightNet       WeightType = "net"
	WeightGross     WeightType = "gross"
	WeightTroyounce WeightType = "troyounce"
)

// AllWeightTypes lists all valid WeightType enum values for enum migrations and schema definitions.
var AllWeightTypes = []WeightType{
	WeightNet,
	WeightGross,
	WeightTroyounce,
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
	case WeightNet, WeightGross, WeightTroyounce:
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
		log.Printf("[ERROR] invalid WeightType: %s", w)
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
		log.Printf("[ERROR] cannot scan %T into WeightType", value)
		return fmt.Errorf("cannot scan %T into WeightType", value)
	}
	parsed := WeightType(strVal)
	if !IsValidWeightType(parsed) {
		log.Printf("[ERROR] invalid WeightType: %s", strVal)
		return fmt.Errorf("invalid WeightType: %s", strVal)
	}
	*w = parsed
	return nil
}

// InstCombineType represents the cargo activity instruction combine strategy for a client.
type InstCombineType string

const (
	InstCombineSplitFlat                     InstCombineType = "split_flat"
	InstCombineBaseAdditional                InstCombineType = "base_additional"
	InstCombineUniqueTripCommodityPrecedence InstCombineType = "unique_trip_commodity_precedence"
)

// AllInstCombineTypes lists all valid InstCombineType enum values for migrations and validations.
var AllInstCombineTypes = []InstCombineType{
	InstCombineSplitFlat,
	InstCombineBaseAdditional,
	InstCombineUniqueTripCommodityPrecedence,
}

// IsValidInstCombineType checks if a given string matches one of the valid InstCombineType enum values.
func IsValidInstCombineType(t InstCombineType) bool {
	switch t {
	case InstCombineSplitFlat, InstCombineBaseAdditional, InstCombineUniqueTripCommodityPrecedence:
		return true
	default:
		return false
	}
}

// Value implements the database/sql/driver.Valuer interface for InstCombineType.
func (t InstCombineType) Value() (driver.Value, error) {
	if t == "" {
		return nil, nil
	}
	if !IsValidInstCombineType(t) {
		log.Printf("[ERROR] invalid InstCombineType: %s", t)
		return nil, fmt.Errorf("invalid InstCombineType: %s", t)
	}
	return string(t), nil
}

// Scan implements the database/sql.Scanner interface for InstCombineType.
func (t *InstCombineType) Scan(value any) error {
	if value == nil {
		*t = ""
		return nil
	}
	var strVal string
	switch v := value.(type) {
	case string:
		strVal = v
	case []byte:
		strVal = string(v)
	default:
		log.Printf("[ERROR] cannot scan %T into InstCombineType", value)
		return fmt.Errorf("cannot scan %T into InstCombineType", value)
	}
	if strVal == "" {
		*t = ""
		return nil
	}
	parsed := InstCombineType(strVal)
	if !IsValidInstCombineType(parsed) {
		log.Printf("[ERROR] invalid InstCombineType: %s", strVal)
		return fmt.Errorf("invalid InstCombineType: %s", strVal)
	}
	*t = parsed
	return nil
}

// UnmarshalJSON implements custom JSON unmarshaling for InstCombineType supporting null, empty string, or valid enum.
func (t *InstCombineType) UnmarshalJSON(data []byte) error {
	str := strings.TrimSpace(string(data))
	if str == "" || str == "null" || str == `""` {
		*t = ""
		return nil
	}
	if len(str) >= 2 && str[0] == '"' && str[len(str)-1] == '"' {
		str = str[1 : len(str)-1]
		str = strings.TrimSpace(str)
	}
	if str == "" {
		*t = ""
		return nil
	}
	parsed := InstCombineType(str)
	if !IsValidInstCombineType(parsed) {
		log.Printf("[ERROR] must be one of: split_flat, base_additional, unique_trip_commodity_precedence, or null")
		return fmt.Errorf("must be one of: split_flat, base_additional, unique_trip_commodity_precedence, or null")
	}
	*t = parsed
	return nil
}

// Client represents a logistics client profile corresponding to the "clients" table.
// Supports automated primary keys, audit tracking via ModifiedBy, and GORM soft deletion.
type Client struct {
	ClientID      uint             `gorm:"primaryKey;autoIncrement;column:client_id" json:"client_id"`
	Nama          string           `gorm:"type:varchar(255);not null;index:idx_clients_nama" json:"nama"`
	BillToName    string           `gorm:"column:bill_to_name;type:varchar(255);index:idx_clients_bill_to_name" json:"bill_to_name"`
	NPWP          string           `gorm:"type:varchar(64);index:idx_clients_npwp" json:"npwp"`
	Kurs          KursType         `gorm:"type:kurs_type;not null;default:'kmk';index:idx_clients_kurs" json:"kurs"`
	Alamat        string           `gorm:"type:text" json:"alamat"`
	CarrierCode   *string          `gorm:"type:varchar(32)" json:"carrier_code"`
	WeightType    WeightType       `gorm:"type:weight_type;not null;default:'net';index:idx_clients_weight_type" json:"weight_type"`
	TroyounceRate *float64         `gorm:"type:numeric(15,4);column:troyounce_rate" json:"troyounce_rate"`
	InstCombine   *InstCombineType `gorm:"type:inst_combine_type;column:inst_combine" json:"inst_combine"`
	ModifiedBy    string           `gorm:"type:varchar(128)" json:"modified_by"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
	DeletedAt     gorm.DeletedAt   `gorm:"index:idx_clients_deleted" json:"-"`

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

// ClientRequest defines the unified schema for client create and update request payloads.
type ClientRequest struct {
	Nama          *string          `json:"nama" validate:"omitempty,min=2,max=255"`
	BillToName    *string          `json:"bill_to_name" validate:"omitempty,max=255"`
	NPWP          *string          `json:"npwp" validate:"omitempty,max=64"`
	Kurs          *KursType        `json:"kurs" validate:"omitempty,oneof=kmk jisdor ondemand"`
	Alamat        *string          `json:"alamat" validate:"omitempty,max=1000"`
	CarrierCode   *string          `json:"carrier_code" validate:"omitempty,max=32"`
	WeightType    *WeightType      `json:"weight_type" validate:"omitempty,oneof=net gross troyounce"`
	TroyounceRate *float64         `json:"troyounce_rate" validate:"omitempty,gte=0"`
	InstCombine   *InstCombineType `json:"inst_combine" validate:"omitempty,oneof=split_flat base_additional unique_trip_commodity_precedence"`
}
