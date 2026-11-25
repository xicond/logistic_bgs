package models

// RBAC Permission Slugs for Server Resources
const (
	PermClientRead   = "client:read"
	PermClientWrite  = "client:write"
	PermClientDelete = "client:delete"
	PermClientAll    = "client:all"

	PermActivityRead   = "activity:read"
	PermActivityWrite  = "activity:write"
	PermActivityDelete = "activity:delete"
	PermActivityAll    = "activity:all"

	PermQuotationRead   = "quotation:read"
	PermQuotationWrite  = "quotation:write"
	PermQuotationDelete = "quotation:delete"
	PermQuotationImport = "quotation:import"
	PermQuotationAdmin  = "quotation:admin"
	PermQuotationAll    = "quotation:all"

	PermProformaRead     = "proforma:read"
	PermProformaGenerate = "proforma:generate"
	PermProformaAll      = "proforma:all"

	PermInvoiceRead   = "invoice:read"
	PermInvoiceWrite  = "invoice:write"
	PermInvoiceDelete = "invoice:delete"
	PermInvoiceAll    = "invoice:all"

	PermAll = "*"
)
