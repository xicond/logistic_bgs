package models

import (
	"time"

	"gorm.io/gorm"
)

// Activity represents an operational cargo activity record corresponding to the "activities" table.
// Supports client relation lookup, detailed logistics/customs fields, audit tracking (ModifiedBy, ModifiedAt),
// and GORM soft deletion (DeletedAt).
type Activity struct {
	ID                  uint           `gorm:"primaryKey;autoIncrement;column:id" json:"id"`
	ClientID            *uint          `gorm:"column:client_id;index:idx_activities_client_id" json:"client_id"`
	ClientDetail        *Client        `gorm:"foreignKey:ClientID;references:ClientID;constraint:-" json:"client_detail,omitempty"`
	Client              string         `gorm:"type:varchar(255);not null;index:idx_activities_client" json:"client"`
	SubClient           string         `gorm:"type:varchar(255)" json:"sub_client"`
	Category            string         `gorm:"type:varchar(100)" json:"category"`
	BillTo1             string         `gorm:"type:varchar(255)" json:"bill_to_1"`
	BillTo2             string         `gorm:"type:varchar(255)" json:"bill_to_2"`
	RefNo               string         `gorm:"type:varchar(100)" json:"ref_no"`
	FromLocation        string         `gorm:"column:from_location;type:varchar(100);index:idx_activities_from" json:"from"`
	ToLocation          string         `gorm:"column:to_location;type:varchar(100);index:idx_activities_to" json:"to"`
	Method              string         `gorm:"type:varchar(100)" json:"method"`
	Shipment            string         `gorm:"type:varchar(100)" json:"shipment"`
	ShipmentNo          string         `gorm:"type:varchar(100)" json:"shipment_no"`
	CashAdvanceNo       string         `gorm:"type:varchar(100)" json:"cash_advance_no"`
	ReqForm             string         `gorm:"type:varchar(100)" json:"req_form"`
	InstructionNo       string         `gorm:"type:varchar(255);not null;uniqueIndex:idx_activities_instruction_no" json:"instruction_no"`
	ORNumber            string         `gorm:"type:text;index:idx_activities_or_number" json:"or_number"`
	UoM                 string         `gorm:"type:varchar(50)" json:"uom"`
	CrewsOutgoing       string         `gorm:"type:varchar(255)" json:"crews_outgoing"`
	CrewsIncoming       string         `gorm:"type:varchar(255)" json:"crews_incoming"`
	WeightNetto         float64        `gorm:"type:numeric(15,2)" json:"weight_netto"`
	WeightGross         float64        `gorm:"type:numeric(15,2)" json:"weight_gross"`
	Box                 float64        `gorm:"type:numeric(15,2)" json:"box"`
	CurAmount           string         `gorm:"type:text" json:"cur_amount"`
	ValueUSD            float64        `gorm:"type:numeric(18,2)" json:"value_usd"`
	MetalType           string         `gorm:"type:varchar(100)" json:"metal_type"`
	TroyOunce           string         `gorm:"type:varchar(100)" json:"troy_ounce"`
	MetalCur            string         `gorm:"type:varchar(50)" json:"metal_cur"`
	MetalPrice          string         `gorm:"type:varchar(100)" json:"metal_price"`
	MetalValueIDR       string         `gorm:"type:varchar(100)" json:"metal_value_idr"`
	AWBSMU              string         `gorm:"type:varchar(100)" json:"awb_smu"`
	StartDate           *time.Time     `gorm:"type:date;index:idx_activities_start" json:"start"`
	DueDate             *time.Time     `gorm:"type:date;index:idx_activities_due" json:"due"`
	ExpensesTicket      string         `gorm:"type:varchar(100)" json:"expenses_ticket"`
	ExpensesFreight     string         `gorm:"type:varchar(100)" json:"expenses_freight"`
	ExpensesOthers      string         `gorm:"type:varchar(100)" json:"expenses_others"`
	ExpensesNonRecovery string         `gorm:"type:varchar(100)" json:"expenses_non_recovery"`
	ExpensesTotal       string         `gorm:"type:varchar(100)" json:"expenses_total"`
	BranchOutgoing      string         `gorm:"type:varchar(100)" json:"branch_outgoing"`
	BranchIncoming      string         `gorm:"type:varchar(100)" json:"branch_incoming"`
	VehicleList         string         `gorm:"type:text" json:"vehicle_list"`
	ModifiedBy          *string        `gorm:"type:varchar(128)" json:"modified_by"`
	CreatedAt           time.Time      `gorm:"autoCreateTime" json:"created_at"`
	ModifiedAt          time.Time      `gorm:"autoUpdateTime;column:modified_at" json:"modified_at"`
	DeletedAt           gorm.DeletedAt `gorm:"index:idx_activities_deleted" json:"-"`
}

// TableName explicitly specifies the database table name for Activity.
func (Activity) TableName() string {
	return "activities"
}

// ActivityFilter encapsulates criteria for listing and filtering activities.
type ActivityFilter struct {
	Page          int    `form:"page,default=1"`
	Limit         int    `form:"limit,default=20"`
	Client        string `form:"client"`
	InstructionNo string `form:"instruction_no"`
	ORNumber      string `form:"or_number"`
	Start         string `form:"start"`
	Due           string `form:"due"`
	From          string `form:"from"`
	To            string `form:"to"`
	SortBy        string `form:"sort_by,default=id"`
	SortOrder     string `form:"sort_order,default=desc"`
}

// CreateActivityRequest defines the schema for creating a new activity record manually.
type CreateActivityRequest struct {
	ClientID            *uint    `json:"client_id"`
	Client              string   `json:"client" binding:"required"`
	SubClient           string   `json:"sub_client"`
	Category            string   `json:"category"`
	BillTo1             string   `json:"bill_to_1"`
	BillTo2             string   `json:"bill_to_2"`
	RefNo               string   `json:"ref_no"`
	FromLocation        string   `json:"from"`
	ToLocation          string   `json:"to"`
	Method              string   `json:"method"`
	Shipment            string   `json:"shipment"`
	ShipmentNo          string   `json:"shipment_no"`
	CashAdvanceNo       string   `json:"cash_advance_no"`
	ReqForm             string   `json:"req_form"`
	InstructionNo       string   `json:"instruction_no" binding:"required"`
	ORNumber            string   `json:"or_number"`
	UoM                 string   `json:"uom"`
	CrewsOutgoing       string   `json:"crews_outgoing"`
	CrewsIncoming       string   `json:"crews_incoming"`
	WeightNetto         *float64 `json:"weight_netto"`
	WeightGross         *float64 `json:"weight_gross"`
	Box                 *float64 `json:"box"`
	CurAmount           string   `json:"cur_amount"`
	ValueUSD            *float64 `json:"value_usd"`
	MetalType           string   `json:"metal_type"`
	TroyOunce           string   `json:"troy_ounce"`
	MetalCur            string   `json:"metal_cur"`
	MetalPrice          string   `json:"metal_price"`
	MetalValueIDR       string   `json:"metal_value_idr"`
	AWBSMU              string   `json:"awb_smu"`
	Start               string   `json:"start"`
	Due                 string   `json:"due"`
	ExpensesTicket      string   `json:"expenses_ticket"`
	ExpensesFreight     string   `json:"expenses_freight"`
	ExpensesOthers      string   `json:"expenses_others"`
	ExpensesNonRecovery string   `json:"expenses_non_recovery"`
	ExpensesTotal       string   `json:"expenses_total"`
	BranchOutgoing      string   `json:"branch_outgoing"`
	BranchIncoming      string   `json:"branch_incoming"`
	VehicleList         string   `json:"vehicle_list"`
}

// UpdateActivityRequest defines the schema for updating an existing activity record.
type UpdateActivityRequest struct {
	ClientID            *uint    `json:"client_id"`
	Client              *string  `json:"client"`
	SubClient           *string  `json:"sub_client"`
	Category            *string  `json:"category"`
	BillTo1             *string  `json:"bill_to_1"`
	BillTo2             *string  `json:"bill_to_2"`
	RefNo               *string  `json:"ref_no"`
	FromLocation        *string  `json:"from"`
	ToLocation          *string  `json:"to"`
	Method              *string  `json:"method"`
	Shipment            *string  `json:"shipment"`
	ShipmentNo          *string  `json:"shipment_no"`
	CashAdvanceNo       *string  `json:"cash_advance_no"`
	ReqForm             *string  `json:"req_form"`
	InstructionNo       *string  `json:"instruction_no"`
	ORNumber            *string  `json:"or_number"`
	UoM                 *string  `json:"uom"`
	CrewsOutgoing       *string  `json:"crews_outgoing"`
	CrewsIncoming       *string  `json:"crews_incoming"`
	WeightNetto         *float64 `json:"weight_netto"`
	WeightGross         *float64 `json:"weight_gross"`
	Box                 *float64 `json:"box"`
	CurAmount           *string  `json:"cur_amount"`
	ValueUSD            *float64 `json:"value_usd"`
	MetalType           *string  `json:"metal_type"`
	TroyOunce           *string  `json:"troy_ounce"`
	MetalCur            *string  `json:"metal_cur"`
	MetalPrice          *string  `json:"metal_price"`
	MetalValueIDR       *string  `json:"metal_value_idr"`
	AWBSMU              *string  `json:"awb_smu"`
	Start               *string  `json:"start"`
	Due                 *string  `json:"due"`
	ExpensesTicket      *string  `json:"expenses_ticket"`
	ExpensesFreight     *string  `json:"expenses_freight"`
	ExpensesOthers      *string  `json:"expenses_others"`
	ExpensesNonRecovery *string  `json:"expenses_non_recovery"`
	ExpensesTotal       *string  `json:"expenses_total"`
	BranchOutgoing      *string  `json:"branch_outgoing"`
	BranchIncoming      *string  `json:"branch_incoming"`
	VehicleList         *string  `json:"vehicle_list"`
}

// ActivityPagination wraps paginated results for activities query.
type ActivityPagination struct {
	Total int64      `json:"total"`
	Page  int        `json:"page"`
	Limit int        `json:"limit"`
	Data  []Activity `json:"data"`
}

// ImportWarning describes a warning or parsing failure encountered for a specific row during Excel import.
type ImportWarning struct {
	Row           int    `json:"row"`
	InstructionNo string `json:"instruction_no"`
	Warning       string `json:"warning"`
}

// ActivityImportResult summarizes the outcome of the Excel import operation.
type ActivityImportResult struct {
	TotalRows     int             `json:"total_rows"`
	ImportedCount int             `json:"imported_count"`
	ErrorCount    int             `json:"error_count"`
	Warnings      []ImportWarning `json:"warnings"`
}
