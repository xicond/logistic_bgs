package models

import (
	"time"

	"gorm.io/datatypes"
)

// ProformaFilter defines criteria for generating a proforma invoice from cargo activities.
type ProformaFilter struct {
	ClientID     *uint   `form:"client_id" json:"client_id" validate:"omitempty,db_exists=clients.client_id"`
	ClientName   string  `form:"client_name" json:"client_name" validate:"omitempty,max=255"`
	BillTo1      string  `form:"bill_to_1" json:"bill_to_1" validate:"omitempty,max=255"`
	StartDate    string  `form:"start_date" json:"start_date" validate:"required,date"`
	DueDate      string  `form:"due_date" json:"due_date" validate:"required,date,date_gte_field=StartDate,date_max_days_field=StartDate:31"`
	Shipment      string   `form:"shipment" json:"shipment" validate:"omitempty,oneof=domestic import export Domestic Import Export"`
	Commodity     []string `form:"commodity" json:"commodity" validate:"omitempty"`
	ExchangeRate float64 `form:"exchange_rate" json:"exchange_rate" validate:"omitempty,gte=0"` // Exchange rate USD -> IDR (optional, fallback from client Kurs/default)
	ViewMode      string  `form:"view_mode" json:"view_mode" validate:"omitempty"`
	ActivityIDs   []uint  `form:"activity_ids" json:"activity_ids" validate:"omitempty"`
	InvoiceStatus string  `form:"invoice_status" json:"invoice_status" validate:"omitempty,oneof=all uninvoiced invoiced All Uninvoiced Invoiced"`
}

// BillToClientOption represents a distinct client option under a specific bill_to1.
type BillToClientOption struct {
	ClientID uint   `json:"client_id"`
	Nama     string `json:"nama"`
}

// ProformaChargeColumn represents a distinct dynamic charge column in the horizontal pricing matrix.
type ProformaChargeColumn struct {
	ChargeName   string   `json:"charge_name"`
	ChargeDenom  string   `json:"charge_denom,omitempty"`
	ChargeMatrix string   `json:"charge_matrix,omitempty"`
	IsIncludeVAT *string  `json:"is_include_vat"`
	SortOrder    int      `json:"sort_order"`
	SubColumns   []string `json:"sub_columns,omitempty"`
}

// ProformaActivityRow represents an activity row augmented with calculated dynamic quotation charges.
type ProformaActivityRow struct {
	ClientID              *uint                     `json:"client_id,omitempty"`
	QuotationClientID     *uint                     `json:"quotation_client_id,omitempty"`
	FromPostCode          *string                   `json:"from_post_code,omitempty"`
	ToPostCode            *string                   `json:"to_post_code,omitempty"`
	StartDate             *time.Time                `json:"start"`
	DueDate               *time.Time                `json:"due"`
	UoM                   *ActivityUoM              `json:"uom,omitempty"`
	QuotationID           *uint                     `json:"quotation_id,omitempty"`
	QuotationRouteID      *uint                     `json:"quotation_route_id,omitempty"`
	OriginalUoM           *ActivityUoM              `json:"original_uom,omitempty"`
	Charges               map[string]any            `json:"charges"` // Map containing currency, value, and calculated charges
	InvoiceID             *uint                     `json:"invoice_id,omitempty"`
	InvoiceDetailID       *uint                     `json:"invoice_detail_id,omitempty"`
	AWBNotes              datatypes.JSON            `json:"awb_notes,omitempty"`
	InsuranceDetails      []ProformaInsuranceDetail `json:"insurance_details"`
	InstructionNo         string                    `json:"instruction_no"`
	ORNumber              string                    `json:"or_number"`
	Category              string                    `json:"category,omitempty"`
	AWBSMU                string                    `json:"awb_smu"`
	Client                string                    `json:"client"`
	FromLocation          string                    `json:"from"`
	ToLocation            string                    `json:"to"`
	FromAddress           string                    `json:"from_address,omitempty"`
	ToAddress             string                    `json:"to_address,omitempty"`
	Shipment              string                    `json:"shipment"`
	Method                string                    `json:"method"`
	CurAmount             string                    `json:"cur_amount,omitempty"`
	MatchedRouteName      string                    `json:"matched_route_name"`
	ExpiredWarning        string                    `json:"expired_warning,omitempty"`
	UoMWarning            string                    `json:"uom_warning,omitempty"`
	Currency              string                    `json:"currency"` // Active currency: "IDR" or "USD"
	InvoiceNumber         string                    `json:"invoice_number,omitempty"`
	ActivityID            uint                      `json:"activity_id"`
	WeightNetto           float64                   `json:"weight_netto"`
	WeightGross           float64                   `json:"weight_gross"`
	ChargeableWeight      float64                   `json:"chargeable_weight"`
	ValueUSD              float64                   `json:"value_usd"`
	SubtotalNoVAT         float64                   `json:"subtotal_no_vat"`
	SubtotalVAT1_1        float64                   `json:"subtotal_vat_1_1"`
	SubtotalVAT11         float64                   `json:"subtotal_vat_11"`
	SubtotalExcludeVAT    float64                   `json:"subtotal_exclude_vat"` // Alias to SubtotalVAT1_1
	SubtotalIncludeVAT    float64                   `json:"subtotal_include_vat"` // Alias to SubtotalVAT11
	Total                 float64                   `json:"total"`                // Row total in active currency
	SubtotalNoVATIDR      float64                   `json:"subtotal_no_vat_idr,omitempty"`
	SubtotalVAT1_1IDR     float64                   `json:"subtotal_vat_1_1_idr,omitempty"`
	SubtotalVAT11IDR      float64                   `json:"subtotal_vat_11_idr,omitempty"`
	SubtotalExcludeVATIDR float64                   `json:"subtotal_exclude_vat_idr,omitempty"`
	SubtotalIncludeVATIDR float64                   `json:"subtotal_include_vat_idr,omitempty"`
	TotalIDR              float64                   `json:"total_idr,omitempty"`
	IsExpiredRoute        bool                      `json:"is_expired_route,omitempty"`
	IsInvoiced            bool                      `json:"is_invoiced"`
}

// ProformaInsuranceDetail provides granular breakdown of currency conversion and insurance calculation per banknote currency line.
type ProformaInsuranceDetail struct {
	CurrencyCode       string  `json:"currency_code"`
	Amount             float64 `json:"amount"`
	ExchangeRate       float64 `json:"exchange_rate"`
	AmountIDR          float64 `json:"amount_idr"`
	InsuranceRate      float64 `json:"insurance_rate"`
	InsuranceAmountIDR float64 `json:"insurance_amount_idr"`
}

// ProformaSummary provides aggregated subtotals and grand totals in active currency, plus converted IDR totals if currency is USD.
type ProformaSummary struct {
	Currency           string         `json:"currency"`
	ColumnTotals       map[string]any `json:"column_totals"`
	TotalNoVAT         float64        `json:"total_no_vat"`
	TotalVAT1_1        float64        `json:"total_vat_1_1"`
	TotalVAT11         float64        `json:"total_vat_11"`
	TotalExcludeVAT    float64        `json:"total_exclude_vat"` // Alias to TotalVAT1_1
	TotalIncludeVAT    float64        `json:"total_include_vat"` // Alias to TotalVAT11
	GrandTotal         float64        `json:"grand_total"`
	TotalNoVATIDR      float64        `json:"total_no_vat_idr,omitempty"`
	TotalVAT1_1IDR     float64        `json:"total_vat_1_1_idr,omitempty"`
	TotalVAT11IDR      float64        `json:"total_vat_11_idr,omitempty"`
	TotalExcludeVATIDR float64        `json:"total_exclude_vat_idr,omitempty"`
	TotalIncludeVATIDR float64        `json:"total_include_vat_idr,omitempty"`
	GrandTotalIDR      float64        `json:"grand_total_idr,omitempty"`
}

// ProformaResult encapsulates the complete generated proforma invoice dataset.
type ProformaResult struct {
	Client             *Client                `json:"client,omitempty"`
	Summary            ProformaSummary        `json:"summary"`
	ChargeColumns      []ProformaChargeColumn `json:"charge_columns"`
	NoVATColumns       []string               `json:"no_vat_columns"`
	VAT11Columns       []string               `json:"vat_1_1_columns"`
	VATStandardColumns []string               `json:"vat_11_columns"`
	ExcludeVATColumns  []string               `json:"exclude_vat_columns"` // Backward compat alias
	IncludeVATColumns  []string               `json:"include_vat_columns"` // Backward compat alias
	Rows               []ProformaActivityRow  `json:"rows"`
	Warnings           []string               `json:"warnings,omitempty"`
	ClientName         string                 `json:"client_name"`
	Shipment           string                 `json:"shipment,omitempty"`
	StartDate          string                 `json:"start_date"`
	DueDate            string                 `json:"due_date"`
	KursType           KursType               `json:"kurs_type"`
	Currency           string                 `json:"currency"`
	ViewMode           string                 `json:"view_mode,omitempty"`
	TempTableName      string                 `json:"temp_table_name,omitempty"`
	ExchangeRate       float64                `json:"exchange_rate"`
	CurrencyRate       float64                `json:"currency_rate,omitempty"`
	InvoicedCount      int                    `json:"invoiced_count"`
	UninvoicedCount    int                    `json:"uninvoiced_count"`
	HasInvoiced        bool                   `json:"has_invoiced"`
}
