package dtos

import (
	"time"

	"logistic_bgs/apps/server/models"
)

// QuotationPricingItemRequest represents a nested charge/pricing line item in quotation requests.
type QuotationPricingItemRequest struct {
	PricingItemID  uint                      `json:"pricing_item_id"`
	RouteID        uint                      `json:"route_id"`
	ChargeMatrix   models.ChargeMatrix `json:"charge_matrix" validate:"required,oneof=flat per_kg per_additional_kg per_excess_weight minimum_charge"`
	ChargeDenom    models.ChargeDenom  `json:"charge_denom" validate:"required,oneof=idr usd"`
	Currency       models.ChargeDenom  `json:"currency" validate:"omitempty,oneof=idr usd"`
	ChargeName     string                    `json:"charge_name" validate:"required,min=1,max=255"`
	Rate           float64                   `json:"rate" validate:"gte=0"`
	Unit           string                    `json:"unit"`
	Condition      string                    `json:"condition"`
	TaxPercentage  float64                   `json:"tax_percentage" validate:"gte=0,lte=100"`
	VatType        *models.VatType           `json:"vat_type" validate:"omitempty,oneof=include exclude non_vat"`
	MinimumWeight  *models.FlexFloat         `json:"minimum_weight" validate:"omitempty,gte=0"`
	MaximumWeight  *models.FlexFloat         `json:"maximum_weight" validate:"omitempty,gte=0"`
	MinimumCharge  *models.FlexFloat         `json:"minimum_charge" validate:"omitempty,gte=0"`
	ExcessRate     *models.FlexFloat         `json:"excess_rate" validate:"omitempty,gte=0"`
	AdditionalRate *models.FlexFloat         `json:"additional_rate" validate:"omitempty,gte=0"`
	Percentage     *models.FlexFloat         `json:"percentage" validate:"omitempty,gte=0,lte=100"`
	Notes          string                    `json:"notes"`
	Remarks        string                    `json:"remarks"`
	ChargeCategory string                    `json:"charge_category"`
	ChargeVariable string                    `json:"charge_variable"`
	MinWeight      *models.FlexFloat         `json:"min_weight" validate:"omitempty,gte=0"`
	MaxWeight      *models.FlexFloat         `json:"max_weight" validate:"omitempty,gte=0"`
	RateFormula    string                    `json:"rate_formula"`
	IsOptional     bool                      `json:"is_optional"`
	CreatedAt      *time.Time                `json:"created_at"`
	UpdatedAt      *time.Time                `json:"updated_at"`
}

// QuotationRouteRequest represents a route origin-destination pair in quotation requests.
type QuotationRouteRequest struct {
	RouteID      uint                          `json:"route_id"`
	Origin       string                        `json:"origin" validate:"required,min=1,max=255"`
	Destination  string                        `json:"destination" validate:"required,min=1,max=255"`
	Carrier      string                        `json:"carrier"`
	CarrierCode  string                        `json:"carrier_code"`
	PricingItems []QuotationPricingItemRequest `json:"pricing_items" validate:"dive"`
	OriginCode   string                        `json:"origin_code"`
	DestCode     string                        `json:"destination_code"`
	Description  string                        `json:"description"`
	CreatedAt    *time.Time                    `json:"created_at"`
	UpdatedAt    *time.Time                    `json:"updated_at"`
}

// QuotationRequest represents the top-level payload for creating or updating a quotation.
type QuotationRequest struct {
	ClientID             *uint                   `json:"client_id" validate:"omitempty,db_exists=clients.client_id"`
	QuotationNumber      string                  `json:"quotation_number" validate:"required,min=1,max=100"`
	Commodity            models.StringArray      `json:"commodity" validate:"required,min=1,dive,min=1,max=128"`
	AcceptedDate         *models.DateOnly        `json:"accepted_date" validate:"omitempty"`
	EffectiveStartDate   *models.DateOnly        `json:"effective_start_date" validate:"omitempty"`
	EffectiveEndDate     *models.DateOnly        `json:"effective_end_date" validate:"omitempty,date_gte_field=EffectiveStartDate"`
	Notes                string                  `json:"notes"`
	Routes               []QuotationRouteRequest `json:"routes" validate:"dive"`
	ServiceTerm          string                  `json:"service_term"`
	DefaultTaxPercentage float64                 `json:"default_tax_percentage" validate:"gte=0,lte=100"`
	DefaultVatType       *models.VatType         `json:"default_vat_type" validate:"omitempty,oneof=include exclude non_vat"`
}

// ImportProgressResponse encapsulates the real-time progress state of an asynchronous quotation Excel import job.
type ImportProgressResponse struct {
	JobID       string     `json:"job_id"`
	Status      string     `json:"status"` // queued, processing, completed, failed
	Progress    int        `json:"progress"`
	Total       int        `json:"total"`
	Processed   int        `json:"processed"`
	CurrentItem string     `json:"current_item"`
	Error       string     `json:"error,omitempty"`
	FailedAWBs  []string   `json:"failed_awbs,omitempty"`
	QuotationID *uint      `json:"quotation_id,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

// ImportJobSummary encapsulates the metadata summary of an active or completed quotation import job.
type ImportJobSummary struct {
	JobID       string     `json:"job_id"`
	Status      string     `json:"status"`
	Progress    int        `json:"progress"`
	Total       int        `json:"total"`
	Processed   int        `json:"processed"`
	Error       string     `json:"error,omitempty"`
	QuotationID *uint      `json:"quotation_id,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}
