package models

import (
	"database/sql/driver"
	"fmt"
	"log"
	"strings"
	"time"

	"gorm.io/datatypes"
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
		return nil, nil //nolint:nilnil // SQL NULL representation for empty ActivityUoM
	}
	if !IsValidActivityUoM(u) {
		log.Printf("[ERROR] invalid ActivityUoM: %s", u)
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
		log.Printf("[ERROR] cannot scan %T into ActivityUoM", value)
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
		log.Printf("[ERROR] invalid ActivityUoM: %s", strVal)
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
	ClientID              *uint          `gorm:"column:client_id;index:idx_activities_client_id" json:"client_id"`
	ClientDetail          *Client        `gorm:"foreignKey:ClientID;references:ClientID;constraint:-" json:"client_detail,omitempty"`
	QuotationClientID     *uint          `gorm:"column:quotation_client_id;index:idx_activities_quotation_client_id" json:"quotation_client_id"`
	QuotationClientDetail *Client        `gorm:"foreignKey:QuotationClientID;references:ClientID;constraint:-" json:"quotation_client_detail,omitempty"`
	FromPostCode          *string        `gorm:"column:from_post_code;type:varchar(32)" json:"from_post_code"`
	ToPostCode            *string        `gorm:"column:to_post_code;type:varchar(32)" json:"to_post_code"`
	UoM                   *ActivityUoM   `gorm:"type:activity_uom;column:uo_m" json:"uom"`
	StartDate             *time.Time     `gorm:"type:date;index:idx_activities_start" json:"start"`
	DueDate               *time.Time     `gorm:"type:date;index:idx_activities_due" json:"due"`
	ModifiedBy            *string        `gorm:"type:varchar(128)" json:"modified_by"`
	AWBNotes              datatypes.JSON `gorm:"column:awb_notes;type:jsonb" json:"awb_notes"`
	Client                string         `gorm:"type:varchar(255);not null;index:idx_activities_client" json:"client"`
	SubClient             string         `gorm:"type:varchar(255)" json:"sub_client"`
	Category              string         `gorm:"type:varchar(100)" json:"category"`
	BillTo1               string         `gorm:"column:bill_to1;type:varchar(255)" json:"bill_to_1"`
	BillTo2               string         `gorm:"column:bill_to2;type:varchar(255)" json:"bill_to_2"`
	RefNo                 string         `gorm:"type:varchar(100)" json:"ref_no"`
	FromLocation          string         `gorm:"column:from_location;type:varchar(100);index:idx_activities_from" json:"from"`
	ToLocation            string         `gorm:"column:to_location;type:varchar(100);index:idx_activities_to" json:"to"`
	FromAddress           string         `gorm:"column:from_address;type:text" json:"from_address"`
	ToAddress             string         `gorm:"column:to_address;type:text" json:"to_address"`
	Method                string         `gorm:"type:varchar(100)" json:"method"`
	Shipment              string         `gorm:"type:varchar(100)" json:"shipment"`
	ShipmentNo            string         `gorm:"type:varchar(100)" json:"shipment_no"`
	CashAdvanceNo         string         `gorm:"type:varchar(100)" json:"cash_advance_no"`
	ReqForm               string         `gorm:"type:varchar(100)" json:"req_form"`
	InstructionNo         string         `gorm:"type:varchar(255);not null" json:"instruction_no"`
	ORNumber              string         `gorm:"type:text;index:idx_activities_or_number" json:"or_number"`
	CrewsOutgoing         string         `gorm:"type:varchar(255)" json:"crews_outgoing"`
	CrewsIncoming         string         `gorm:"type:varchar(255)" json:"crews_incoming"`
	CurAmount             string         `gorm:"type:text" json:"cur_amount"`
	MetalType             string         `gorm:"type:varchar(100)" json:"metal_type"`
	TroyOunce             string         `gorm:"type:varchar(100)" json:"troy_ounce"`
	MetalCur              string         `gorm:"type:varchar(50)" json:"metal_cur"`
	MetalPrice            string         `gorm:"type:varchar(100)" json:"metal_price"`
	MetalValueIDR         string         `gorm:"column:metal_value_id_r;type:varchar(100)" json:"metal_value_idr"`
	AWBSMU                string         `gorm:"column:awbsmu;type:text" json:"awb_smu"`
	ExpensesTicket        string         `gorm:"type:varchar(100)" json:"expenses_ticket"`
	ExpensesFreight       string         `gorm:"type:varchar(100)" json:"expenses_freight"`
	ExpensesOthers        string         `gorm:"type:varchar(100)" json:"expenses_others"`
	ExpensesNonRecovery   string         `gorm:"type:varchar(100)" json:"expenses_non_recovery"`
	ExpensesTotal         string         `gorm:"type:varchar(100)" json:"expenses_total"`
	BranchOutgoing        string         `gorm:"type:varchar(100)" json:"branch_outgoing"`
	BranchIncoming        string         `gorm:"type:varchar(100)" json:"branch_incoming"`
	VehicleList           string         `gorm:"type:text" json:"vehicle_list"`
	CreatedAt             time.Time      `gorm:"autoCreateTime" json:"created_at"`
	ModifiedAt            time.Time      `gorm:"autoUpdateTime;column:modified_at" json:"modified_at"`
	DeletedAt             gorm.DeletedAt `gorm:"index:idx_activities_deleted" json:"-"`
	ID                    uint           `gorm:"primaryKey;autoIncrement;column:id" json:"id"`
	WeightNetto           float64        `gorm:"type:numeric(15,2)" json:"weight_netto"`
	WeightGross           float64        `gorm:"type:numeric(15,2)" json:"weight_gross"`
	Box                   float64        `gorm:"type:numeric(15,2)" json:"box"`
	ValueUSD              float64        `gorm:"type:numeric(18,2)" json:"value_usd"`
}

// TableName explicitly specifies the database table name for Activity.
func (Activity) TableName() string {
	return "activities"
}

// StringPtr returns a pointer to the passed string.
func StringPtr(s string) *string {
	return &s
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
