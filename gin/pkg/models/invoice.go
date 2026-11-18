package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Invoice represents a finalized, frozen invoice entity corresponding to the "invoices" table.
// Stores header information, period (e.g. "Juni 2026"), client reference, currency, exchange rate,
// and frozen JSON summaries of all footer charges, VAT calculations, and grand totals.
type Invoice struct {
	ID                uint            `gorm:"primaryKey;autoIncrement;column:id" json:"id"`
	InvoiceNumber     string          `gorm:"type:varchar(100);not null;uniqueIndex:idx_invoices_number" json:"invoice_number"`
	Period            string          `gorm:"type:varchar(100);not null;index:idx_invoices_period" json:"period"` // e.g., "Juni 2026"
	ClientID          *uint           `gorm:"column:client_id;index:idx_invoices_client_id" json:"client_id"`
	ClientDetail      *Client         `gorm:"foreignKey:ClientID;references:ClientID;constraint:-" json:"client_detail,omitempty"`
	ClientName        *string         `gorm:"type:varchar(255);index:idx_invoices_client" json:"client_name"`
	BillToID          *uint           `gorm:"column:bill_to_id;index:idx_invoices_bill_to_id" json:"bill_to_id"`
	BillToDetail      *Client         `gorm:"foreignKey:BillToID;references:ClientID;constraint:-" json:"bill_to_detail,omitempty"`
	BillTo            string          `gorm:"column:bill_to;type:varchar(255);index:idx_invoices_bill_to" json:"bill_to"`
	StartDate         *time.Time      `gorm:"type:date;index:idx_invoices_start" json:"start_date"`
	DueDate           *time.Time      `gorm:"type:date;index:idx_invoices_due" json:"due_date"`
	Shipment          string          `gorm:"type:varchar(50)" json:"shipment"`
	Currency          string          `gorm:"type:varchar(10);not null;default:'IDR'" json:"currency"`
	ExchangeRate      float64         `gorm:"type:numeric(18,4);default:1" json:"exchange_rate"`
	KursType          string          `gorm:"type:varchar(50)" json:"kurs_type"`
	Charges           datatypes.JSON  `gorm:"type:jsonb;not null" json:"charges"` // semua jenis charges total footer
	SubtotalNoVAT     float64         `gorm:"type:numeric(18,2);default:0" json:"subtotal_no_vat"`
	SubtotalVAT1_1    float64         `gorm:"type:numeric(18,2);default:0" json:"subtotal_vat_1_1"`
	SubtotalVAT11     float64         `gorm:"type:numeric(18,2);default:0" json:"subtotal_vat_11"`
	TotalVAT          float64         `gorm:"type:numeric(18,2);default:0" json:"total_vat"`
	GrandTotal        float64         `gorm:"type:numeric(18,2);not null;default:0" json:"grand_total"`
	SubtotalNoVATIDR  float64         `gorm:"type:numeric(18,2);default:0" json:"subtotal_no_vat_idr,omitempty"`
	SubtotalVAT1_1IDR float64         `gorm:"type:numeric(18,2);default:0" json:"subtotal_vat_1_1_idr,omitempty"`
	SubtotalVAT11IDR  float64         `gorm:"type:numeric(18,2);default:0" json:"subtotal_vat_11_idr,omitempty"`
	GrandTotalIDR     float64         `gorm:"type:numeric(18,2);default:0" json:"grand_total_idr,omitempty"`
	TotalActivities   int             `gorm:"default:0" json:"total_activities"`
	Details           []InvoiceDetail `gorm:"foreignKey:InvoiceID;references:ID;constraint:OnDelete:CASCADE" json:"details,omitempty"`
	ModifiedBy        *string         `gorm:"type:varchar(128)" json:"modified_by"`
	CreatedAt         time.Time       `gorm:"autoCreateTime" json:"created_at"`
	ModifiedAt        time.Time       `gorm:"autoUpdateTime;column:modified_at" json:"modified_at"`
	DeletedAt         gorm.DeletedAt  `gorm:"index:idx_invoices_deleted" json:"-"`
}

// TableName explicitly specifies the database table name for Invoice.
func (Invoice) TableName() string {
	return "invoices"
}

// InvoiceDetail represents an itemized cargo activity frozen into an invoice corresponding to the "invoice_details" table.
// Contains all fields from activities, plus frozen charges (JSON), VAT breakdown, and exchange rate metrics.
type InvoiceDetail struct {
	ID                  uint         `gorm:"primaryKey;autoIncrement;column:id" json:"id"`
	InvoiceID           uint         `gorm:"column:invoice_id;not null;index:idx_invoice_details_invoice_id" json:"invoice_id"`
	ActivityID          *uint        `gorm:"column:activity_id;index:idx_invoice_details_activity_id" json:"activity_id"`
	ClientID            *uint        `gorm:"column:client_id" json:"client_id"`
	QuotationClientID   *uint        `gorm:"column:quotation_client_id" json:"quotation_client_id"`
	Client              string       `gorm:"type:varchar(255)" json:"client"`
	SubClient           string       `gorm:"type:varchar(255)" json:"sub_client"`
	Category            string       `gorm:"type:varchar(100)" json:"category"`
	BillTo1             string       `gorm:"column:bill_to1;type:varchar(255)" json:"bill_to_1"`
	BillTo2             string       `gorm:"column:bill_to2;type:varchar(255)" json:"bill_to_2"`
	RefNo               string       `gorm:"type:varchar(100)" json:"ref_no"`
	FromLocation        string       `gorm:"column:from_location;type:varchar(100)" json:"from"`
	ToLocation          string       `gorm:"column:to_location;type:varchar(100)" json:"to"`
	FromAddress         string       `gorm:"column:from_address;type:text" json:"from_address"`
	ToAddress           string       `gorm:"column:to_address;type:text" json:"to_address"`
	FromPostCode        *string      `gorm:"column:from_post_code;type:varchar(32)" json:"from_post_code"`
	ToPostCode          *string      `gorm:"column:to_post_code;type:varchar(32)" json:"to_post_code"`
	Method              string       `gorm:"type:varchar(100)" json:"method"`
	Shipment            string       `gorm:"type:varchar(100)" json:"shipment"`
	ShipmentNo          string       `gorm:"type:varchar(100)" json:"shipment_no"`
	CashAdvanceNo       string       `gorm:"type:varchar(100)" json:"cash_advance_no"`
	ReqForm             string       `gorm:"type:varchar(100)" json:"req_form"`
	InstructionNo       string       `gorm:"type:varchar(255);not null;index:idx_invoice_details_instruction_no" json:"instruction_no"`
	ORNumber            string       `gorm:"type:text" json:"or_number"`
	UoM                 *ActivityUoM `gorm:"type:activity_uom;column:uo_m" json:"uom"`
	CrewsOutgoing       string       `gorm:"type:varchar(255)" json:"crews_outgoing"`
	CrewsIncoming       string       `gorm:"type:varchar(255)" json:"crews_incoming"`
	WeightNetto         float64      `gorm:"type:numeric(15,2)" json:"weight_netto"`
	WeightGross         float64      `gorm:"type:numeric(15,2)" json:"weight_gross"`
	ChargeableWeight    float64      `gorm:"type:numeric(15,2)" json:"chargeable_weight"`
	Box                 float64      `gorm:"type:numeric(15,2)" json:"box"`
	CurAmount           string       `gorm:"type:text" json:"cur_amount"`
	ValueUSD            float64      `gorm:"type:numeric(18,2)" json:"value_usd"`
	MetalType           string       `gorm:"type:varchar(100)" json:"metal_type"`
	TroyOunce           string       `gorm:"type:varchar(100)" json:"troy_ounce"`
	MetalCur            string       `gorm:"type:varchar(50)" json:"metal_cur"`
	MetalPrice          string       `gorm:"type:varchar(100)" json:"metal_price"`
	MetalValueIDR       string       `gorm:"column:metal_value_id_r;type:varchar(100)" json:"metal_value_idr"`
	AWBSMU              string       `gorm:"column:awbsmu;type:text" json:"awb_smu"`
	StartDate           *time.Time   `gorm:"type:date" json:"start"`
	DueDate             *time.Time   `gorm:"type:date" json:"due"`
	ExpensesTicket      string       `gorm:"type:varchar(100)" json:"expenses_ticket"`
	ExpensesFreight     string       `gorm:"type:varchar(100)" json:"expenses_freight"`
	ExpensesOthers      string       `gorm:"type:varchar(100)" json:"expenses_others"`
	ExpensesNonRecovery string       `gorm:"type:varchar(100)" json:"expenses_non_recovery"`
	ExpensesTotal       string       `gorm:"type:varchar(100)" json:"expenses_total"`
	BranchOutgoing      string       `gorm:"type:varchar(100)" json:"branch_outgoing"`
	BranchIncoming      string       `gorm:"type:varchar(100)" json:"branch_incoming"`
	VehicleList         string       `gorm:"type:text" json:"vehicle_list"`
	MatchedRouteName    string       `gorm:"type:varchar(255)" json:"matched_route_name"`
	QuotationID         *uint        `gorm:"column:quotation_id;index:idx_invoice_details_quotation_id" json:"quotation_id"`
	QuotationRouteID    *uint        `gorm:"column:quotation_route_id;index:idx_invoice_details_quotation_route_id" json:"quotation_route_id"`

	// Frozen calculation charges, along with vat type & kurs:
	Charges          datatypes.JSON `gorm:"type:jsonb;not null" json:"charges"` // semua jenis charges (map of charge names and calculated amounts)
	VATType          string         `gorm:"type:varchar(50)" json:"vat_type"`   // e.g. "no_vat", "vat_1_1", "vat_11", "mixed"
	Currency         string         `gorm:"type:varchar(10)" json:"currency"`
	KursType         string         `gorm:"type:varchar(50)" json:"kurs_type"`
	ExchangeRate     float64        `gorm:"type:numeric(18,4)" json:"exchange_rate"`
	SubtotalNoVAT    float64        `gorm:"type:numeric(18,2);default:0" json:"subtotal_no_vat"`
	SubtotalVAT1_1   float64        `gorm:"type:numeric(18,2);default:0" json:"subtotal_vat_1_1"`
	SubtotalVAT11    float64        `gorm:"type:numeric(18,2);default:0" json:"subtotal_vat_11"`
	Total            float64        `gorm:"type:numeric(18,2);not null;default:0" json:"total"`
	TotalIDR         float64        `gorm:"type:numeric(18,2);default:0" json:"total_idr"`
	InsuranceDetails datatypes.JSON `gorm:"type:jsonb" json:"insurance_details,omitempty"`

	ModifiedBy *string        `gorm:"type:varchar(128)" json:"modified_by"`
	CreatedAt  time.Time      `gorm:"autoCreateTime" json:"created_at"`
	ModifiedAt time.Time      `gorm:"autoUpdateTime;column:modified_at" json:"modified_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index:idx_invoice_details_deleted" json:"-"`
}

// TableName explicitly specifies the database table name for InvoiceDetail.
func (InvoiceDetail) TableName() string {
	return "invoice_details"
}

// GenerateInvoiceRequest defines the payload submitted from proforma to create a frozen invoice.
type GenerateInvoiceRequest struct {
	InvoiceNumber string  `json:"invoice_number" validate:"required,min=1,max=100"`
	Period        string  `json:"period" validate:"required,min=1,max=100"` // e.g., "Juni 2026"
	ClientID      *uint   `json:"client_id" validate:"omitempty,db_exists=clients.client_id"`
	ClientName    *string `json:"client_name" validate:"omitempty,max=255"`
	BillToID      *uint   `json:"bill_to_id" validate:"omitempty,db_exists=clients.client_id"`
	BillTo        string  `json:"bill_to" validate:"omitempty,max=255"`
	BillTo1       string  `json:"bill_to_1" validate:"omitempty,max=255"`
	StartDate     string  `json:"start_date" validate:"required,date"`
	DueDate       string  `json:"due_date" validate:"required,date,date_gte_field=StartDate"`
	Shipment      string  `json:"shipment" validate:"omitempty"`
	ExchangeRate  float64 `json:"exchange_rate" validate:"omitempty,gte=0"`
	ActivityIDs   []uint  `json:"activity_ids" validate:"required,min=1,dive,gt=0"`
}

// InvoiceFilter defines pagination and search criteria for listing invoices.
type InvoiceFilter struct {
	Page          int    `form:"page,default=1"`
	Limit         int    `form:"limit,default=20"`
	InvoiceNumber string `form:"invoice_number"`
	ClientName    string `form:"client_name"`
	ClientID      *uint  `form:"client_id"`
	BillToID      *uint  `form:"bill_to_id"`
	BillTo        string `form:"bill_to"`
	Period        string `form:"period"`
	StartDate     string `form:"start_date"`
	DueDate       string `form:"due_date"`
	SortBy        string `form:"sort_by,default=id"`
	SortOrder     string `form:"sort_order,default=desc"`
}
