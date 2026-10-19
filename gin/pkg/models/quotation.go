package models

import (
	"time"

	"gorm.io/gorm"
)

// Quotation represents the master header of logistics pricing quotation.
// Supports client relation, validity tracking,
// audit tracking (CreatedBy, ModifiedBy), and soft deletion.
type Quotation struct {
	QuotationID       uint           `gorm:"primaryKey;autoIncrement;column:quotation_id" json:"quotation_id"`
	ClientID          *uint          `gorm:"index:idx_quotations_client;uniqueIndex:idx_quotations_no_client,priority:2;column:client_id" json:"client_id"`
	ClientName        string         `gorm:"type:varchar(255);not null;index:idx_quotations_client_name" json:"client_name"`
	QuotationNo       string         `gorm:"type:varchar(128);uniqueIndex:idx_quotations_no_client,priority:1;not null" json:"quotation_no"`
	ShippingMethod    string         `gorm:"type:varchar(64);not null;index:idx_quotations_method" json:"shipping_method"` // Air International / Air Domestic
	Commodity         string         `gorm:"type:varchar(128);not null" json:"commodity"`                                  // Silver / Gold
	QuotationValidity string         `gorm:"type:varchar(64)" json:"quotation_validity"`                                   // e.g. "20th May 2025"
	ValidityDate      *time.Time     `gorm:"type:date;index" json:"validity_date"`
	Status            string         `gorm:"type:varchar(32);default:'Draft';index" json:"status"` // Draft, Issued, Accepted, Rejected, Expired
	CreatedBy         string         `gorm:"type:varchar(128)" json:"created_by"`
	ModifiedBy        string         `gorm:"type:varchar(128)" json:"modified_by"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index:idx_quotations_deleted" json:"-"`

	// Relations
	Client *Client          `gorm:"foreignKey:ClientID;references:ClientID;constraint:-" json:"client,omitempty"`
	Routes []QuotationRoute `gorm:"foreignKey:QuotationID;references:QuotationID;constraint:OnDelete:CASCADE" json:"routes,omitempty"`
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
	ChargeMatrixPerShipment       ChargeMatrix = "per_shipment"
	ChargeMatrixPerKg             ChargeMatrix = "per_kg"
	ChargeMatrixPerAdditionalKg   ChargeMatrix = "per_additional_kg"
	ChargeMatrixPercentageBase    ChargeMatrix = "per_base"
	ChargeMatrixPerValue          ChargeMatrix = "per_value"
	ChargeMatrixPerDay            ChargeMatrix = "per_day"
	ChargeMatrixPerHoliday        ChargeMatrix = "per_holiday"
	ChargeMatrixPerHolidayBase    ChargeMatrix = "per_holiday_base"
	ChargeMatrixPerNight          ChargeMatrix = "per_night"
	ChargeMatrixPerNightD2        ChargeMatrix = "per_night_d2"
	ChargeMatrixPerTrip           ChargeMatrix = "per_trip"
	ChargeMatrixPerMonth          ChargeMatrix = "per_month"
	ChargeMatrixPerOThour         ChargeMatrix = "per_othour"
	ChargeMatrixPerDayPerDelivery ChargeMatrix = "per_day_per_delivery"
)

// AllChargeMatrices lists all valid ChargeMatrix values for enum migrations and schema definitions.
var AllChargeMatrices = []ChargeMatrix{
	ChargeMatrixPerShipment,
	ChargeMatrixPerKg,
	ChargeMatrixPerAdditionalKg,
	ChargeMatrixPercentageBase,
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
}

// IsValidChargeMatrix validates whether a given ChargeMatrix matches supported enum values.
func IsValidChargeMatrix(m ChargeMatrix) bool {
	switch m {
	case ChargeMatrixPerShipment, ChargeMatrixPerKg, ChargeMatrixPerAdditionalKg, ChargeMatrixPercentageBase, ChargeMatrixPerValue,
		ChargeMatrixPerDay, ChargeMatrixPerHoliday, ChargeMatrixPerHolidayBase, ChargeMatrixPerNight, ChargeMatrixPerNightD2, ChargeMatrixPerTrip, ChargeMatrixPerMonth, ChargeMatrixPerOThour, ChargeMatrixPerDayPerDelivery:
		return true
	default:
		return false
	}
}

// SupportsTiering indicates whether a ChargeMatrix supports min_value_tier and max_value_tier brackets.
func (m ChargeMatrix) SupportsTiering() bool {
	return m == ChargeMatrixPerKg || m == ChargeMatrixPerValue
}

// SupportsProgressiveTier indicates whether a ChargeMatrix supports progressive min_value_tier threshold.
func (m ChargeMatrix) SupportsProgressiveTier() bool {
	return m == ChargeMatrixPerAdditionalKg
}

// AllowsTierValues indicates whether a ChargeMatrix allows any tier field (min_value_tier or max_value_tier).
func (m ChargeMatrix) AllowsTierValues() bool {
	return m.SupportsTiering() || m.SupportsProgressiveTier()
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

// QuotationRoute represents a specific transport/flight routing within a quotation.
// Examples: "Shipment by Air (Seaplane + Garuda) From Benete-Lombok/Bali-Jakarta/Surabaya" or "Jakarta - Hongkong by SQ".
type QuotationRoute struct {
	RouteID         uint           `gorm:"primaryKey;autoIncrement;column:route_id" json:"route_id"`
	QuotationID     uint           `gorm:"not null;index:idx_routes_quotation;uniqueIndex:idx_quotation_route_carrier,priority:1;column:quotation_id" json:"quotation_id"`
	RouteName       string         `gorm:"type:varchar(255);not null;uniqueIndex:idx_quotation_route_carrier,priority:2" json:"route_name"`
	CarrierCode     string         `gorm:"type:varchar(32);default:'';uniqueIndex:idx_quotation_route_carrier,priority:3" json:"carrier_code"` // e.g. SQ, CX, EK, GA, Seaplane + Garuda
	RouteType       RouteType      `gorm:"type:varchar(32);not null;default:'domestic';index:idx_routes_type" json:"route_type"`               // domestic, export, import, vaulting
	OriginName      string         `gorm:"type:varchar(64)" json:"origin_name"`                                                                // e.g. Jakarta, Benete
	DestinationName string         `gorm:"type:varchar(64)" json:"destination_name"`                                                           // e.g. Hongkong, Zurich, Singapore, Jakarta/Surabaya
	SortOrder       int            `gorm:"default:0" json:"sort_order"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`

	// Relations
	PricingItems []QuotationPricingItem `gorm:"foreignKey:RouteID;references:RouteID;constraint:OnDelete:CASCADE" json:"pricing_items,omitempty"`
}

// TableName explicitly specifies the database table name for QuotationRoute.
//
// Returns:
//   - string: "quotation_routes"
func (QuotationRoute) TableName() string {
	return "quotation_routes"
}

// QuotationPricingItem represents individual charge breakdown (handling, airfreight, flat, variable, etc.)
// Examples:
// - Handling charge bracket: 500Kgs-2000Kgs -> USD 2805.00
// - Airfreight bracket: 10Kg-99Kg -> USD 5.78 / kg
// - Value declaration percentage: ChargeDenom = "Percent", RateAmount = 0.01 (0.01%)
type QuotationPricingItem struct {
	ItemID       uint           `gorm:"primaryKey;autoIncrement;column:item_id" json:"item_id"`
	RouteID      uint           `gorm:"not null;index:idx_items_route;column:route_id" json:"route_id"`
	ChargeName   string         `gorm:"type:varchar(255);not null;index:idx_items_charge_name" json:"charge_name"`
	MinValueTier *float64       `gorm:"type:decimal(15,2)" json:"min_value_tier,omitempty"`
	MaxValueTier *float64       `gorm:"type:decimal(15,2)" json:"max_value_tier,omitempty"`
	RateAmount   *float64       `gorm:"type:decimal(15,4)" json:"rate_amount,omitempty"`
	ChargeDenom  ChargeDenom    `gorm:"type:charge_denom;not null;default:'USD';index:idx_items_denom" json:"charge_denom"`
	ChargeMatrix ChargeMatrix   `gorm:"type:charge_matrix;not null;default:'per_shipment';index:idx_items_matrix" json:"charge_matrix"`
	IsIncludeVAT bool           `gorm:"default:false" json:"is_include_vat"`
	SortOrder    int            `gorm:"default:0" json:"sort_order"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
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
	Search         string `json:"search"`
	ClientID       uint   `json:"client_id,omitempty"`
	ShippingMethod string `json:"shipping_method"`
	Commodity      string `json:"commodity"`
	Status         string `json:"status"`
	Page           int    `json:"page"`
	Limit          int    `json:"limit"`
	SortBy         string `json:"sort_by"`
	SortOrder      string `json:"sort_order"`
}

// QuotationPagination wraps paginated quotation records and metadata.
type QuotationPagination struct {
	Total int64       `json:"total"`
	Page  int         `json:"page"`
	Limit int         `json:"limit"`
	Items []Quotation `json:"items"`
}

// QuotationImportWarning describes a warning or parsing failure encountered during Excel import.
type QuotationImportWarning struct {
	Row         int    `json:"row"`
	QuotationNo string `json:"quotation_no,omitempty"`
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
