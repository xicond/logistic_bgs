package models

import (
	"database/sql/driver"
	"fmt"
	"log"
	"strings"
	"time"
)

// ShipmentType represents the supported logistics shipment types.
type ShipmentType string

const (
	ShipmentExport   ShipmentType = "export"
	ShipmentImport   ShipmentType = "import"
	ShipmentDomestic ShipmentType = "domestic"
)

// AllShipmentTypes lists all valid ShipmentType enum values for migrations and defaults.
var AllShipmentTypes = []ShipmentType{
	ShipmentExport,
	ShipmentImport,
	ShipmentDomestic,
}

// IsValidShipmentType checks whether a given string matches one of the valid ShipmentType enum values.
//
// Params:
//   - s: ShipmentType value to check.
//
// Returns:
//   - bool: true if valid, false otherwise.
func IsValidShipmentType(s ShipmentType) bool {
	switch s {
	case ShipmentExport, ShipmentImport, ShipmentDomestic:
		return true
	default:
		return false
	}
}

// ParseShipmentType normalizes and validates a raw shipment string.
//
// Params:
//   - raw: raw string value (e.g. "export", "Import", "DOMESTIC").
//
// Returns:
//   - ShipmentType: normalized enum value.
//   - bool: true if valid, false otherwise.
func ParseShipmentType(raw string) (ShipmentType, bool) {
	s := ShipmentType(strings.ToLower(strings.TrimSpace(raw)))
	if IsValidShipmentType(s) {
		return s, true
	}
	return "", false
}

// InferQuotationShipment maps shipping_method and quotation_no to ShipmentType.
// Rules:
//   - shipping_method contains "export", OR ("air international" AND quotation_no contains "EX") -> export
//   - shipping_method contains "import", OR ("air international" AND quotation_no contains "IM") -> import
//   - otherwise -> domestic
//
// Params:
//   - shippingMethod: quotation shipping_method text.
//   - quotationNo: quotation_no text.
//
// Returns:
//   - ShipmentType: inferred enum value (default domestic).
func InferQuotationShipment(shippingMethod, quotationNo string) ShipmentType {
	sm := strings.ToLower(strings.TrimSpace(shippingMethod))
	qn := strings.ToLower(strings.TrimSpace(quotationNo))
	if strings.Contains(sm, "export") || (strings.Contains(sm, "air international") && strings.Contains(qn, "ex")) {
		return ShipmentExport
	}
	if strings.Contains(sm, "import") || (strings.Contains(sm, "air international") && strings.Contains(qn, "im")) {
		return ShipmentImport
	}
	return ShipmentDomestic
}

// Value implements the database/sql/driver.Valuer interface for ShipmentType.
func (s ShipmentType) Value() (driver.Value, error) {
	if s == "" {
		return string(ShipmentDomestic), nil
	}
	if !IsValidShipmentType(s) {
		log.Printf("[ERROR] invalid ShipmentType: %s", s)
		return nil, fmt.Errorf("invalid ShipmentType: %s", s)
	}
	return string(s), nil
}

// Scan implements the database/sql.Scanner interface for ShipmentType.
func (s *ShipmentType) Scan(value any) error {
	if value == nil {
		*s = ShipmentDomestic
		return nil
	}
	var strVal string
	switch v := value.(type) {
	case string:
		strVal = v
	case []byte:
		strVal = string(v)
	default:
		log.Printf("[ERROR] cannot scan %T into ShipmentType", value)
		return fmt.Errorf("cannot scan %T into ShipmentType", value)
	}
	parsed := ShipmentType(strings.ToLower(strings.TrimSpace(strVal)))
	if !IsValidShipmentType(parsed) {
		log.Printf("[ERROR] invalid ShipmentType: %s", strVal)
		return fmt.Errorf("invalid ShipmentType: %s", strVal)
	}
	*s = parsed
	return nil
}

// ClientShipment maps a client to per-shipment billing configuration (weight_type, troyounce_rate, inst_combine).
type ClientShipment struct {
	ID            uint             `gorm:"primaryKey;autoIncrement;column:id" json:"id"`
	ClientID      uint             `gorm:"not null;uniqueIndex:idx_client_shipment_unique,priority:1;index:idx_client_shipment_client;column:client_id" json:"client_id"`
	Shipment      ShipmentType     `gorm:"type:shipment_type;not null;uniqueIndex:idx_client_shipment_unique,priority:2;index:idx_client_shipment_shipment;column:shipment" json:"shipment"`
	WeightType    WeightType       `gorm:"type:weight_type;not null;default:'net';index:idx_client_shipment_weight_type;column:weight_type" json:"weight_type"`
	TroyounceRate *float64         `gorm:"type:numeric(15,4);column:troyounce_rate" json:"troyounce_rate"`
	InstCombine   *InstCombineType `gorm:"type:inst_combine_type;index:idx_client_shipment_inst_combine;column:inst_combine" json:"inst_combine"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

// TableName explicitly specifies the database table name for ClientShipment.
//
// Returns:
//   - string: "client_shipment"
func (ClientShipment) TableName() string {
	return "client_shipment"
}

// DefaultClientShipments returns the standard 3 shipment configs (export, import, domestic) for a client.
//
// Params:
//   - clientID: uint owning client_id.
//
// Returns:
//   - []ClientShipment: default slice with weight_type='net'.
func DefaultClientShipments(clientID uint) []ClientShipment {
	out := make([]ClientShipment, 0, len(AllShipmentTypes))
	for _, s := range AllShipmentTypes {
		out = append(out, ClientShipment{
			ClientID:   clientID,
			Shipment:   s,
			WeightType: WeightNet,
		})
	}
	return out
}
