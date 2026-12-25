package models

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Quotation represents the master header of logistics pricing quotation.
// Supports client relation, validity tracking,
// audit tracking (CreatedBy, ModifiedBy), and soft deletion.
type Quotation struct {
	ClientID          *uint            `gorm:"index:idx_quotations_client;column:client_id" json:"client_id"`
	ValidityDate      *DateOnly        `gorm:"type:date;index:idx_quotations_validity_status,priority:1;index" json:"validity_date"`
	AcceptedDate      *time.Time       `gorm:"index" json:"accepted_date"`
	Client            *Client          `gorm:"foreignKey:ClientID;references:ClientID;constraint:-" json:"client,omitempty"`
	Routes            []QuotationRoute `gorm:"foreignKey:QuotationID;references:QuotationID;constraint:OnDelete:CASCADE" json:"routes,omitempty"`
	Commodity         StringArray      `gorm:"type:text[];not null;default:'{}'" json:"commodity"` // Silver, Gold, etc.
	ClientName        string           `gorm:"type:varchar(255);not null;index:idx_quotations_client_name" json:"client_name"`
	QuotationNo       string           `gorm:"type:varchar(128);not null" json:"quotation_no"`
	ShippingMethod    string           `gorm:"type:varchar(64);not null;index:idx_quotations_method" json:"shipping_method"` // Air International / Air Domestic
	Shipment          ShipmentType     `gorm:"type:shipment_type;not null;default:'domestic';index:idx_quotations_shipment;column:shipment" json:"shipment"` // export, import, domestic
	QuotationValidity string           `gorm:"type:varchar(64)" json:"quotation_validity"`                                   // e.g. "20th May 2025"
	Remark            string           `gorm:"type:text" json:"remark"`
	Status            string           `gorm:"type:varchar(32);default:'Draft';index:idx_quotations_validity_status,priority:2;index" json:"status"` // Draft, Issued, Accepted, Rejected, Expired
	CreatedBy         string           `gorm:"type:varchar(128)" json:"created_by"`
	ModifiedBy        string           `gorm:"type:varchar(128)" json:"modified_by"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
	DeletedAt         gorm.DeletedAt   `gorm:"index:idx_quotations_deleted" json:"-"`
	QuotationID       uint             `gorm:"primaryKey;autoIncrement;column:quotation_id" json:"quotation_id"`
	// Clear flags for partial update semantics
	ClearValidityText bool     `gorm:"-" json:"-"`
	ClearValidityDate bool     `gorm:"-" json:"-"`
	ClearRemark       bool     `gorm:"-" json:"-"`
	Warnings          []string `gorm:"-" json:"warnings,omitempty"`
}

// Quotation status constants
const (
	QuotationStatusDraft    = "Draft"
	QuotationStatusIssued   = "Issued"
	QuotationStatusAccepted = "Accepted"
	QuotationStatusRejected = "Rejected"
	QuotationStatusExpired  = "Expired"
	QuotationStatusArchived = "Archived"
)

// IsArchivedQuotationStatus checks whether quotation status is Archived (or archieved).
func IsArchivedQuotationStatus(status string) bool {
	st := strings.ToLower(strings.TrimSpace(status))
	return st == "archived" || st == "archieved"
}

// IsExpiredQuotationStatus checks whether quotation status is Expired.
func IsExpiredQuotationStatus(status string) bool {
	return strings.EqualFold(strings.TrimSpace(status), QuotationStatusExpired)
}

// IsLockedQuotationStatus checks whether quotation status is in a finalized, locked state (Accepted, Rejected, Expired, Archived).
func IsLockedQuotationStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "accepted", "rejected", "expired", "archived", "archieved":
		return true
	default:
		return false
	}
}

// IsIssuedQuotationStatus checks whether quotation status is Issued.
func IsIssuedQuotationStatus(status string) bool {
	return strings.EqualFold(strings.TrimSpace(status), QuotationStatusIssued)
}

// IsDraftQuotationStatus checks whether quotation status is Draft or empty.
func IsDraftQuotationStatus(status string) bool {
	st := strings.ToLower(strings.TrimSpace(status))
	return st == "" || st == "draft"
}

// TableName explicitly specifies the database table name for Quotation.
//
// Returns:
//   - string: "quotations"
func (Quotation) TableName() string {
	return "quotations"
}

// RouteType represents the routing category within a quotation.
type RouteType string

const (
	RouteDomestic RouteType = "domestic"
	RouteExport   RouteType = "export"
	RouteImport   RouteType = "import"
	RouteVaulting RouteType = "vaulting"
)

// IsValidRouteType validates whether a given RouteType matches supported enum values.
func IsValidRouteType(r RouteType) bool {
	switch r {
	case RouteDomestic, RouteExport, RouteImport, RouteVaulting:
		return true
	default:
		return false
	}
}

// ChargeMatrix represents the calculation matrix or billing logic for pricing line items.
type ChargeMatrix string

const (
	ChargeMatrixPerShipment           ChargeMatrix = "per_shipment"
	ChargeMatrixPerKg                 ChargeMatrix = "per_kg"
	ChargeMatrixPerAdditionalKg       ChargeMatrix = "per_additional_kg"
	ChargeMatrixProgressiveValPerBase ChargeMatrix = "progressive_val_per_base"
	ChargeMatrixPercentageBase        ChargeMatrix = "per_base"
	ChargeMatrixPerVaulting           ChargeMatrix = "per_vaulting"
	ChargeMatrixPerValue              ChargeMatrix = "per_value"
	ChargeMatrixPerDay                ChargeMatrix = "per_day"
	ChargeMatrixPerHoliday            ChargeMatrix = "per_holiday"
	ChargeMatrixPerHolidayBase        ChargeMatrix = "per_holiday_base"
	ChargeMatrixPerNight              ChargeMatrix = "per_night"
	ChargeMatrixPerNightD2            ChargeMatrix = "per_night_d2"
	ChargeMatrixPerTrip               ChargeMatrix = "per_trip"
	ChargeMatrixPerMonth              ChargeMatrix = "per_month"
	ChargeMatrixPerOThour             ChargeMatrix = "per_othour"
	ChargeMatrixPerDayPerDelivery     ChargeMatrix = "per_day_per_delivery"
	ChargeMatrixPerExcessWeight       ChargeMatrix = "per_excess_weight"
)

// AllChargeMatrices lists all valid ChargeMatrix values for enum migrations and schema definitions.
var AllChargeMatrices = []ChargeMatrix{
	ChargeMatrixPerShipment,
	ChargeMatrixPerKg,
	ChargeMatrixPerAdditionalKg,
	ChargeMatrixProgressiveValPerBase,
	ChargeMatrixPercentageBase,
	ChargeMatrixPerVaulting,
	ChargeMatrixPerValue,
	ChargeMatrixPerDay,
	ChargeMatrixPerHoliday,
	ChargeMatrixPerHolidayBase,
	ChargeMatrixPerNight,
	ChargeMatrixPerNightD2,
	ChargeMatrixPerTrip,
	ChargeMatrixPerMonth,
	ChargeMatrixPerOThour,
	ChargeMatrixPerDayPerDelivery,
	ChargeMatrixPerExcessWeight,
}

// IsValidChargeMatrix validates whether a given ChargeMatrix matches supported enum values.
func IsValidChargeMatrix(m ChargeMatrix) bool {
	switch m {
	case ChargeMatrixPerShipment, ChargeMatrixPerKg, ChargeMatrixPerAdditionalKg, ChargeMatrixProgressiveValPerBase, ChargeMatrixPercentageBase, ChargeMatrixPerVaulting, ChargeMatrixPerValue,
		ChargeMatrixPerDay, ChargeMatrixPerHoliday, ChargeMatrixPerHolidayBase, ChargeMatrixPerNight, ChargeMatrixPerNightD2, ChargeMatrixPerTrip, ChargeMatrixPerMonth, ChargeMatrixPerOThour, ChargeMatrixPerDayPerDelivery, ChargeMatrixPerExcessWeight:
		return true
	default:
		return false
	}
}

// SupportsTiering indicates whether a ChargeMatrix supports min_value_tier and max_value_tier brackets.
func (m ChargeMatrix) SupportsTiering() bool {
	return m == ChargeMatrixPerKg || m == ChargeMatrixPerValue || m == ChargeMatrixProgressiveValPerBase
}

// SupportsProgressiveTier indicates whether a ChargeMatrix supports progressive min_value_tier threshold.
func (m ChargeMatrix) SupportsProgressiveTier() bool {
	return m == ChargeMatrixPerAdditionalKg || m == ChargeMatrixProgressiveValPerBase
}

// ChargeDenom represents the denomination unit for pricing rates (currency or percentage).
type ChargeDenom string

const (
	ChargeDenomUSD     ChargeDenom = "USD"
	ChargeDenomIDR     ChargeDenom = "IDR"
	ChargeDenomPercent ChargeDenom = "Percent"
)

// AllChargeDenoms lists all valid ChargeDenom values for enum migrations and schema definitions.
var AllChargeDenoms = []ChargeDenom{
	ChargeDenomUSD,
	ChargeDenomIDR,
	ChargeDenomPercent,
}

// IsValidChargeDenom validates whether a given ChargeDenom matches supported enum values.
func IsValidChargeDenom(d ChargeDenom) bool {
	switch d {
	case ChargeDenomUSD, ChargeDenomIDR, ChargeDenomPercent:
		return true
	default:
		return false
	}
}

// VatType represents supported VAT categories for quotation pricing items.
type VatType string

const (
	VatType1_1 VatType = "1_1"
	VatType11  VatType = "11"
)

// AllVatTypes lists all valid VatType enum values for database schema migrations and validations.
var AllVatTypes = []VatType{
	VatType1_1,
	VatType11,
}

// IsValidVatType validates whether a given VatType matches supported enum values.
func IsValidVatType(v VatType) bool {
	switch v {
	case VatType1_1, VatType11:
		return true
	default:
		return false
	}
}

// Value implements the database/sql/driver.Valuer interface for VatType.
func (v VatType) Value() (driver.Value, error) {
	if v == "" {
		return nil, nil
	}
	if !IsValidVatType(v) {
		log.Printf("[ERROR] invalid VatType: %s", v)
		return nil, fmt.Errorf("invalid VatType: %s", v)
	}
	return string(v), nil
}

// Scan implements the database/sql.Scanner interface for VatType.
func (v *VatType) Scan(value any) error {
	if value == nil {
		*v = ""
		return nil
	}
	var strVal string
	switch val := value.(type) {
	case string:
		strVal = val
	case []byte:
		strVal = string(val)
	case int64:
		if val == 11 {
			strVal = "11"
		} else if val == 0 {
			strVal = string(VatType1_1)
		} else {
			strVal = strconv.FormatInt(val, 10)
		}
	case int:
		if val == 11 {
			strVal = "11"
		} else if val == 0 {
			strVal = string(VatType1_1)
		} else {
			strVal = strconv.Itoa(val)
		}
	case bool:
		if !val {
			strVal = string(VatType1_1)
		} else {
			strVal = ""
		}
	default:
		log.Printf("[ERROR] cannot scan %T into VatType", value)
		return fmt.Errorf("cannot scan %T into VatType", value)
	}
	parsed := VatType(strVal)
	if parsed != "" && !IsValidVatType(parsed) {
		log.Printf("[ERROR] invalid VatType: %s", strVal)
		return fmt.Errorf("invalid VatType: %s", strVal)
	}
	*v = parsed
	return nil
}

// UnmarshalJSON implements custom JSON unmarshaling for VatType supporting "1_1", "11", legacy booleans, and null.
func (v *VatType) UnmarshalJSON(data []byte) error {
	str := strings.TrimSpace(string(data))
	if str == "" || str == "null" || str == `""` {
		*v = ""
		return nil
	}
	if len(str) >= 2 && str[0] == '"' && str[len(str)-1] == '"' {
		str = str[1 : len(str)-1]
		str = strings.TrimSpace(str)
	}
	if str == "" {
		*v = ""
		return nil
	}
	switch str {
	case "1_1", "1.1", "1,1":
		*v = VatType1_1
		return nil
	case "11":
		*v = VatType11
		return nil
	case "true":
		*v = VatType1_1
		return nil
	case "false", "0":
		*v = ""
		return nil
	default:
		log.Printf("[ERROR] must be one of: 1_1, 11, or null")
		return errors.New("must be one of: 1_1, 11, or null")
	}
}

// QuotationRoute represents a specific transport/flight routing within a quotation.
// Examples: "Shipment by Air (Seaplane + Garuda) From Benete-Lombok/Bali-Jakarta/Surabaya" or "Jakarta - Hongkong by SQ".
type QuotationRoute struct {
	PricingItems    []QuotationPricingItem `gorm:"foreignKey:RouteID;references:RouteID;constraint:OnDelete:CASCADE" json:"pricing_items,omitempty"`
	RouteName       string                 `gorm:"type:varchar(255);not null" json:"route_name"`
	CarrierCode     string                 `gorm:"type:varchar(32);default:''" json:"carrier_code"`                              // e.g. SQ, CX, EK, GA, Seaplane + Garuda
	RouteType       RouteType              `gorm:"type:varchar(32);not null;default:'domestic';index:idx_routes_type" json:"route_type"` // domestic, export, import, vaulting
	OriginName      string                 `gorm:"type:varchar(64)" json:"origin_name"`                                         // e.g. Jakarta, Benete
	DestinationName string                 `gorm:"type:varchar(64)" json:"destination_name"`                                    // e.g. Hongkong, Zurich, Singapore, Jakarta/Surabaya
	OriginPostCode  string                 `gorm:"type:varchar(32);column:origin_post_code" json:"origin_post_code"`
	DestPostCode    string                 `gorm:"type:varchar(32);column:dest_post_code" json:"dest_post_code"`
	CreatedAt       time.Time              `json:"created_at"`
	UpdatedAt       time.Time              `json:"updated_at"`
	DeletedAt       gorm.DeletedAt         `gorm:"index" json:"-"`
	RouteID         uint                   `gorm:"primaryKey;autoIncrement;column:route_id" json:"route_id"`
	QuotationID     uint                   `gorm:"not null;index:idx_routes_quotation;column:quotation_id" json:"quotation_id"`
	SortOrder       int                    `gorm:"default:0" json:"sort_order"`
	Viseverse       bool                   `gorm:"default:false;column:viseverse" json:"viseverse"`
}

// TableName explicitly specifies the database table name for QuotationRoute.
//
// Returns:
//   - string: "quotation_routes"
func (QuotationRoute) TableName() string {
	return "quotation_routes"
}

// IsFiveDigitPostCode checks if a string is composed of exactly 5 numeric digits.
func IsFiveDigitPostCode(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) != 5 {
		return false
	}
	for i := 0; i < 5; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Normalize auto-detects 5-digit postal codes and enforces mutual exclusivity:
// - If OriginName is 5 digits, it is converted to OriginPostCode and OriginName is cleared.
// - If DestinationName is 5 digits, it is converted to DestPostCode and DestinationName is cleared.
// - If OriginPostCode is set, OriginName is cleared.
// - If OriginName is set, OriginPostCode is cleared.
// - If DestPostCode is set, DestinationName is cleared.
// - If DestinationName is set, DestPostCode is cleared.
func (r *QuotationRoute) Normalize() {
	r.RouteName = strings.TrimSpace(r.RouteName)
	r.CarrierCode = strings.TrimSpace(r.CarrierCode)
	origName := strings.TrimSpace(r.OriginName)
	origPost := strings.TrimSpace(r.OriginPostCode)
	destName := strings.TrimSpace(r.DestinationName)
	destPost := strings.TrimSpace(r.DestPostCode)

	if IsFiveDigitPostCode(origName) {
		origPost = origName
		origName = ""
	}
	if IsFiveDigitPostCode(destName) {
		destPost = destName
		destName = ""
	}

	if origPost != "" {
		r.OriginPostCode = origPost
		r.OriginName = ""
	} else if origName != "" {
		r.OriginName = origName
		r.OriginPostCode = ""
	} else {
		r.OriginName = ""
		r.OriginPostCode = ""
	}

	if destPost != "" {
		r.DestPostCode = destPost
		r.DestinationName = ""
	} else if destName != "" {
		r.DestinationName = destName
		r.DestPostCode = ""
	} else {
		r.DestinationName = ""
		r.DestPostCode = ""
	}
}

// QuotationPricingItem represents individual charge breakdown (handling, airfreight, flat, variable, etc.)
// Examples:
// - Handling charge bracket: 500Kgs-2000Kgs -> USD 2805.00
// - Airfreight bracket: 10Kg-99Kg -> USD 5.78 / kg
// - Value declaration percentage: ChargeDenom = "Percent", RateAmount = 0.01 (0.01%)
type QuotationPricingItem struct {
	MinValueTier *float64       `gorm:"type:decimal(15,2)" json:"min_value_tier,omitempty"`
	MaxValueTier *float64       `gorm:"type:decimal(15,2)" json:"max_value_tier,omitempty"`
	RateAmount   *float64       `gorm:"type:decimal(15,4)" json:"rate_amount,omitempty"`
	IsIncludeVAT *VatType       `gorm:"type:vat_type;column:is_include_vat" json:"is_include_vat"`
	ChargeName   string         `gorm:"type:varchar(255);not null;index:idx_items_charge_name" json:"charge_name"`
	ChargeDenom  ChargeDenom    `gorm:"type:charge_denom;not null;default:'USD';index:idx_items_denom" json:"charge_denom"`
	ChargeMatrix ChargeMatrix   `gorm:"type:charge_matrix;not null;default:'per_shipment';index:idx_items_matrix" json:"charge_matrix"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
	ItemID       uint           `gorm:"primaryKey;autoIncrement;column:item_id" json:"item_id"`
	RouteID      uint           `gorm:"not null;index:idx_items_route;column:route_id" json:"route_id"`
	SortOrder    int            `gorm:"default:0" json:"sort_order"`
}

// IsPercentage returns true if the charge denomination is Percent.
func (item QuotationPricingItem) IsPercentage() bool {
	return item.ChargeDenom == ChargeDenomPercent
}

// Currency returns the currency string ("USD" or "IDR"), or empty if it's Percent.
func (item QuotationPricingItem) Currency() string {
	if item.ChargeDenom == ChargeDenomPercent {
		return ""
	}
	return string(item.ChargeDenom)
}

// TableName explicitly specifies the database table name for QuotationPricingItem.
//
// Returns:
//   - string: "quotation_pricing_items"
func (QuotationPricingItem) TableName() string {
	return "quotation_pricing_items"
}

// QuotationFilter defines filtering criteria and pagination parameters for quotation queries.
type QuotationFilter struct {
	Search          string   `json:"search"`
	ClientID        uint     `json:"client_id,omitempty"`
	ShippingMethod  string   `json:"shipping_method"`
	Shipment        string   `json:"shipment"`
	Commodity       string   `json:"commodity"`
	Status          []string `json:"status"`
	OriginName      string   `json:"origin_name"`
	DestinationName string   `json:"destination_name"`
	CarrierCode     string   `json:"carrier_code"`
	Page            int      `json:"page"`
	Limit           int      `json:"limit"`
	SortBy          string   `json:"sort_by"`
	SortOrder       string   `json:"sort_order"`
}

// QuotationImportWarning describes a warning or parsing failure encountered during Excel import.
type QuotationImportWarning struct {
	Row         int    `json:"row"`
	QuotationNo string `json:"quotation_no,omitempty"`
	RouteName   string `json:"route_name,omitempty"`
	Warning     string `json:"warning"`
}

// QuotationImportResult summarizes the outcome of the Quotation Excel import operation.
type QuotationImportResult struct {
	TotalRows     int                      `json:"total_rows"`
	ImportedCount int                      `json:"imported_count"`
	ErrorCount    int                      `json:"error_count"`
	Warnings      []QuotationImportWarning `json:"warnings"`
	QuotationIDs  []uint                   `json:"quotation_ids,omitempty"`
}
