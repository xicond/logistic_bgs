package dtos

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
