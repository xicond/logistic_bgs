package models

import (
	"database/sql/driver"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// ActivityUoM represents the unit of measurement enum for activities ('Kg', 'Gram').
type ActivityUoM string

const (
	ActivityUoMKg   ActivityUoM = "Kg"
	ActivityUoMGram ActivityUoM = "Gram"
)

// AllActivityUoMs lists all valid ActivityUoM values for enum migrations and schema definitions.
var AllActivityUoMs = []ActivityUoM{
	ActivityUoMKg,
	ActivityUoMGram,
}

// IsValidActivityUoM checks if a given string matches one of the valid ActivityUoM enum values.
func IsValidActivityUoM(u ActivityUoM) bool {
	switch u {
	case ActivityUoMKg, ActivityUoMGram:
		return true
	default:
		return false
	}
}

// Value implements the database/sql/driver.Valuer interface for ActivityUoM.
func (u ActivityUoM) Value() (driver.Value, error) {
	if u == "" {
		return nil, nil
	}
	if !IsValidActivityUoM(u) {
		return nil, fmt.Errorf("invalid ActivityUoM: %s", u)
	}
	return string(u), nil
}

// Scan implements the database/sql.Scanner interface for ActivityUoM.
func (u *ActivityUoM) Scan(value any) error {
	if value == nil {
		*u = ""
		return nil
	}
	var strVal string
	switch v := value.(type) {
	case string:
		strVal = v
	case []byte:
		strVal = string(v)
	default:
		return fmt.Errorf("cannot scan %T into ActivityUoM", value)
	}
	strVal = strings.TrimSpace(strVal)
	if strVal == "" {
		*u = ""
		return nil
	}
	parsed := ActivityUoM(strVal)
	if !IsValidActivityUoM(parsed) {
		switch strings.ToLower(strVal) {
		case "kg", "kgs", "kilogram", "kilograms":
			*u = ActivityUoMKg
			return nil
		case "gram", "grams", "gr", "g":
			*u = ActivityUoMGram
			return nil
		}
		return fmt.Errorf("invalid ActivityUoM: %s", strVal)
	}
	*u = parsed
	return nil
}

// ParseActivityUoM parses and normalizes a string into a valid *ActivityUoM, or returns nil if empty or unrecognized.
func ParseActivityUoM(s string) *ActivityUoM {
	clean := strings.TrimSpace(s)
	if clean == "" {
		return nil
	}
	switch strings.ToLower(clean) {
	case "kg", "kgs", "kilogram", "kilograms":
		v := ActivityUoMKg
		return &v
	case "gram", "grams", "gr", "g":
		v := ActivityUoMGram
		return &v
	default:
		return nil
	}
}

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
	BillTo1             string         `gorm:"column:bill_to1;type:varchar(255)" json:"bill_to_1"`
	BillTo2             string         `gorm:"column:bill_to2;type:varchar(255)" json:"bill_to_2"`
	RefNo               string         `gorm:"type:varchar(100)" json:"ref_no"`
	FromLocation        string         `gorm:"column:from_location;type:varchar(100);index:idx_activities_from" json:"from"`
	ToLocation          string         `gorm:"column:to_location;type:varchar(100);index:idx_activities_to" json:"to"`
	FromAddress         string         `gorm:"column:from_address;type:text" json:"from_address"`
	ToAddress           string         `gorm:"column:to_address;type:text" json:"to_address"`
	FromPostCode        *string        `gorm:"column:from_post_code;type:varchar(32)" json:"from_post_code"`
	ToPostCode          *string        `gorm:"column:to_post_code;type:varchar(32)" json:"to_post_code"`
	Method              string         `gorm:"type:varchar(100)" json:"method"`
	Shipment            string         `gorm:"type:varchar(100)" json:"shipment"`
	ShipmentNo          string         `gorm:"type:varchar(100)" json:"shipment_no"`
	CashAdvanceNo       string         `gorm:"type:varchar(100)" json:"cash_advance_no"`
	ReqForm             string         `gorm:"type:varchar(100)" json:"req_form"`
	InstructionNo       string         `gorm:"type:varchar(255);not null;uniqueIndex:idx_activities_instruction_no" json:"instruction_no"`
	ORNumber            string         `gorm:"type:text;index:idx_activities_or_number" json:"or_number"`
	UoM                 *ActivityUoM   `gorm:"type:activity_uom;column:uo_m" json:"uom"`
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
	MetalValueIDR       string         `gorm:"column:metal_value_id_r;type:varchar(100)" json:"metal_value_idr"`
	AWBSMU              string         `gorm:"column:awbsmu;type:text" json:"awb_smu"`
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
	ClientID            *uint    `json:"client_id" validate:"omitempty,db_exists=clients.client_id"`
	Client              string   `json:"client" validate:"required,min=1,max=255"`
	SubClient           string   `json:"sub_client" validate:"omitempty,max=255"`
	Category            string   `json:"category" validate:"omitempty,max=100"`
	BillTo1             string   `json:"bill_to_1" validate:"omitempty,max=255"`
	BillTo2             string   `json:"bill_to_2" validate:"omitempty,max=255"`
	RefNo               string   `json:"ref_no" validate:"omitempty,max=100"`
	FromLocation        string   `json:"from" validate:"omitempty,max=100"`
	ToLocation          string   `json:"to" validate:"omitempty,max=100"`
	FromAddress         string   `json:"from_address" validate:"omitempty"`
	ToAddress           string   `json:"to_address" validate:"omitempty"`
	FromPostCode        *string  `json:"from_post_code" validate:"omitempty,max=32"`
	ToPostCode          *string  `json:"to_post_code" validate:"omitempty,max=32"`
	Method              string   `json:"method" validate:"omitempty,max=100"`
	Shipment            string   `json:"shipment" validate:"omitempty,max=100"`
	ShipmentNo          string   `json:"shipment_no" validate:"omitempty,max=100"`
	CashAdvanceNo       string   `json:"cash_advance_no" validate:"omitempty,max=100"`
	ReqForm             string   `json:"req_form" validate:"omitempty,max=100"`
	InstructionNo       string   `json:"instruction_no" validate:"required,min=1,max=255"`
	ORNumber            string       `json:"or_number" validate:"omitempty"`
	UoM                 *ActivityUoM `json:"uom" validate:"omitempty,oneof=Kg Gram"`
	CrewsOutgoing       string       `json:"crews_outgoing" validate:"omitempty,max=255"`
	CrewsIncoming       string   `json:"crews_incoming" validate:"omitempty,max=255"`
	WeightNetto         *float64 `json:"weight_netto" validate:"omitempty,gte=0"`
	WeightGross         *float64 `json:"weight_gross" validate:"omitempty,gte=0"`
	Box                 *float64 `json:"box" validate:"omitempty,gte=0"`
	CurAmount           string   `json:"cur_amount" validate:"omitempty"`
	ValueUSD            *float64 `json:"value_usd" validate:"omitempty,gte=0"`
	MetalType           string   `json:"metal_type" validate:"omitempty,max=100"`
	TroyOunce           string   `json:"troy_ounce" validate:"omitempty,max=100"`
	MetalCur            string   `json:"metal_cur" validate:"omitempty,max=50"`
	MetalPrice          string   `json:"metal_price" validate:"omitempty,max=100"`
	MetalValueIDR       string   `json:"metal_value_idr" validate:"omitempty,max=100"`
	AWBSMU              string   `json:"awb_smu" validate:"omitempty,max=100"`
	Start               string   `json:"start" validate:"omitempty,date"`
	Due                 string   `json:"due" validate:"omitempty,date,date_gte_field=Start"`
	ExpensesTicket      string   `json:"expenses_ticket" validate:"omitempty,max=100"`
	ExpensesFreight     string   `json:"expenses_freight" validate:"omitempty,max=100"`
	ExpensesOthers      string   `json:"expenses_others" validate:"omitempty,max=100"`
	ExpensesNonRecovery string   `json:"expenses_non_recovery" validate:"omitempty,max=100"`
	ExpensesTotal       string   `json:"expenses_total" validate:"omitempty,max=100"`
	BranchOutgoing      string   `json:"branch_outgoing" validate:"omitempty,max=100"`
	BranchIncoming      string   `json:"branch_incoming" validate:"omitempty,max=100"`
	VehicleList         string   `json:"vehicle_list" validate:"omitempty"`
}

// UpdateActivityRequest defines the schema for updating an existing activity record.
type UpdateActivityRequest struct {
	ClientID            *uint    `json:"client_id" validate:"omitempty,db_exists=clients.client_id"`
	Client              *string  `json:"client" validate:"omitempty,min=1,max=255"`
	SubClient           *string  `json:"sub_client" validate:"omitempty,max=255"`
	Category            *string  `json:"category" validate:"omitempty,max=100"`
	BillTo1             *string  `json:"bill_to_1" validate:"omitempty,max=255"`
	BillTo2             *string  `json:"bill_to_2" validate:"omitempty,max=255"`
	RefNo               *string  `json:"ref_no" validate:"omitempty,max=100"`
	FromLocation        *string  `json:"from" validate:"omitempty,max=100"`
	ToLocation          *string  `json:"to" validate:"omitempty,max=100"`
	FromAddress         *string  `json:"from_address" validate:"omitempty"`
	ToAddress           *string  `json:"to_address" validate:"omitempty"`
	FromPostCode        *string  `json:"from_post_code" validate:"omitempty,max=32"`
	ToPostCode          *string  `json:"to_post_code" validate:"omitempty,max=32"`
	Method              *string  `json:"method" validate:"omitempty,max=100"`
	Shipment            *string  `json:"shipment" validate:"omitempty,max=100"`
	ShipmentNo          *string  `json:"shipment_no" validate:"omitempty,max=100"`
	CashAdvanceNo       *string  `json:"cash_advance_no" validate:"omitempty,max=100"`
	ReqForm             *string  `json:"req_form" validate:"omitempty,max=100"`
	InstructionNo       *string  `json:"instruction_no" validate:"omitempty,min=1,max=255"`
	ORNumber            *string      `json:"or_number" validate:"omitempty"`
	UoM                 *ActivityUoM `json:"uom" validate:"omitempty,oneof=Kg Gram"`
	CrewsOutgoing       *string      `json:"crews_outgoing" validate:"omitempty,max=255"`
	CrewsIncoming       *string  `json:"crews_incoming" validate:"omitempty,max=255"`
	WeightNetto         *float64 `json:"weight_netto" validate:"omitempty,gte=0"`
	WeightGross         *float64 `json:"weight_gross" validate:"omitempty,gte=0"`
	Box                 *float64 `json:"box" validate:"omitempty,gte=0"`
	CurAmount           *string  `json:"cur_amount" validate:"omitempty"`
	ValueUSD            *float64 `json:"value_usd" validate:"omitempty,gte=0"`
	MetalType           *string  `json:"metal_type" validate:"omitempty,max=100"`
	TroyOunce           *string  `json:"troy_ounce" validate:"omitempty,max=100"`
	MetalCur            *string  `json:"metal_cur" validate:"omitempty,max=50"`
	MetalPrice          *string  `json:"metal_price" validate:"omitempty,max=100"`
	MetalValueIDR       *string  `json:"metal_value_idr" validate:"omitempty,max=100"`
	AWBSMU              *string  `json:"awb_smu" validate:"omitempty,max=100"`
	Start               *string  `json:"start" validate:"omitempty,date"`
	Due                 *string  `json:"due" validate:"omitempty,date,date_gte_field=Start"`
	ExpensesTicket      *string  `json:"expenses_ticket" validate:"omitempty,max=100"`
	ExpensesFreight     *string  `json:"expenses_freight" validate:"omitempty,max=100"`
	ExpensesOthers      *string  `json:"expenses_others" validate:"omitempty,max=100"`
	ExpensesNonRecovery *string  `json:"expenses_non_recovery" validate:"omitempty,max=100"`
	ExpensesTotal       *string  `json:"expenses_total" validate:"omitempty,max=100"`
	BranchOutgoing      *string  `json:"branch_outgoing" validate:"omitempty,max=100"`
	BranchIncoming      *string  `json:"branch_incoming" validate:"omitempty,max=100"`
	VehicleList         *string  `json:"vehicle_list" validate:"omitempty"`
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
