package dtos

import "logistic_bgs/apps/server/models"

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

// ActivityRequest defines the unified schema for creating or updating an activity record.
type ActivityRequest struct {
	ClientID            *uint               `json:"client_id" validate:"omitempty,db_exists=clients.client_id"`
	QuotationClientID   *uint               `json:"quotation_client_id" validate:"omitempty,db_exists=clients.client_id"`
	Client              *string             `json:"client" validate:"omitempty,min=1,max=255"`
	SubClient           *string             `json:"sub_client" validate:"omitempty,max=255"`
	Category            *string             `json:"category" validate:"omitempty,max=100"`
	BillTo1             *string             `json:"bill_to_1" validate:"omitempty,max=255"`
	BillTo2             *string             `json:"bill_to_2" validate:"omitempty,max=255"`
	RefNo               *string             `json:"ref_no" validate:"omitempty,max=100"`
	FromLocation        *string             `json:"from" validate:"omitempty,max=100"`
	ToLocation          *string             `json:"to" validate:"omitempty,max=100"`
	FromAddress         *string             `json:"from_address" validate:"omitempty"`
	ToAddress           *string             `json:"to_address" validate:"omitempty"`
	FromPostCode        *string             `json:"from_post_code" validate:"omitempty,max=32"`
	ToPostCode          *string             `json:"to_post_code" validate:"omitempty,max=32"`
	Method              *string             `json:"method" validate:"omitempty,max=100"`
	Shipment            *string             `json:"shipment" validate:"omitempty,max=100"`
	ShipmentNo          *string             `json:"shipment_no" validate:"omitempty,max=100"`
	CashAdvanceNo       *string             `json:"cash_advance_no" validate:"omitempty,max=100"`
	ReqForm             *string             `json:"req_form" validate:"omitempty,max=100"`
	InstructionNo       *string             `json:"instruction_no" validate:"omitempty,min=1,max=255"`
	ORNumber            *string             `json:"or_number" validate:"omitempty"`
	UoM                 *models.ActivityUoM `json:"uom" validate:"omitempty,oneof=Kg Gram"`
	CrewsOutgoing       *string             `json:"crews_outgoing" validate:"omitempty,max=255"`
	CrewsIncoming       *string             `json:"crews_incoming" validate:"omitempty,max=255"`
	WeightNetto         *float64            `json:"weight_netto" validate:"omitempty,gte=0"`
	WeightGross         *float64            `json:"weight_gross" validate:"omitempty,gte=0"`
	Box                 *float64            `json:"box" validate:"omitempty,gte=0"`
	CurAmount           *string             `json:"cur_amount" validate:"omitempty"`
	ValueUSD            *float64            `json:"value_usd" validate:"omitempty,gte=0"`
	MetalType           *string             `json:"metal_type" validate:"omitempty,max=100"`
	TroyOunce           *string             `json:"troy_ounce" validate:"omitempty,max=100"`
	MetalCur            *string             `json:"metal_cur" validate:"omitempty,max=50"`
	MetalPrice          *string             `json:"metal_price" validate:"omitempty,max=100"`
	MetalValueIDR       *string             `json:"metal_value_idr" validate:"omitempty,max=100"`
	AWBSMU              *string             `json:"awb_smu" validate:"omitempty,max=100"`
	Start               *string             `json:"start" validate:"omitempty,date"`
	Due                 *string             `json:"due" validate:"omitempty,date,date_gte_field=Start"`
	ExpensesTicket      *string             `json:"expenses_ticket" validate:"omitempty,max=100"`
	ExpensesFreight     *string             `json:"expenses_freight" validate:"omitempty,max=100"`
	ExpensesOthers      *string             `json:"expenses_others" validate:"omitempty,max=100"`
	ExpensesNonRecovery *string             `json:"expenses_non_recovery" validate:"omitempty,max=100"`
	ExpensesTotal       *string             `json:"expenses_total" validate:"omitempty,max=100"`
	BranchOutgoing      *string             `json:"branch_outgoing" validate:"omitempty,max=100"`
	BranchIncoming      *string             `json:"branch_incoming" validate:"omitempty,max=100"`
	VehicleList         *string             `json:"vehicle_list" validate:"omitempty"`
}
