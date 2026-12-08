package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"logistic_bgs/pkg/database"
	"logistic_bgs/apps/server/dtos"
	"logistic_bgs/apps/server/models"

	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var (
	// ErrInvoiceNumberExists indicates an active invoice already has this invoice number.
	ErrInvoiceNumberExists = errors.New("invoice number already exists")
	// ErrInvoiceNotFound indicates requested invoice does not exist or was deleted.
	ErrInvoiceNotFound = errors.New("invoice not found")
	// ErrInvoiceNoActivities indicates no valid activities selected for invoice.
	ErrInvoiceNoActivities = errors.New("at least one cargo activity must be selected for the invoice")
	// ErrInvoiceNegativeGrandTotal indicates invoice grand total evaluates to a negative number.
	ErrInvoiceNegativeGrandTotal = errors.New("invoice grand total must be strictly non-negative")
)

// InvoiceService defines operations for creating, listing, viewing, and deleting frozen invoices.
type InvoiceService interface {
	GenerateFromProforma(ctx context.Context, req dtos.GenerateInvoiceRequest, username string) (*models.Invoice, error)
	List(ctx context.Context, filter dtos.InvoiceFilter) (*models.InvoicePagination, error)
	GetByID(ctx context.Context, id uint) (*models.Invoice, error)
	Delete(ctx context.Context, id uint, username string) error
}

// invoiceServiceImpl implements InvoiceService using GORM transactions and ProformaService.
type invoiceServiceImpl struct {
	dbInstance      *database.DBInstance
	proformaService ProformaService
}

// NewInvoiceService constructs a new InvoiceService instance.
//
// Params:
//   - dbInstance: *database.DBInstance encapsulating active database handle.
//   - proformaService: ProformaService for calculating dynamic pricing matrix.
//
// Returns:
//   - InvoiceService: initialized invoice service.
func NewInvoiceService(dbInstance *database.DBInstance, proformaService ProformaService) InvoiceService {
	return &invoiceServiceImpl{
		dbInstance:      dbInstance,
		proformaService: proformaService,
	}
}

// GenerateFromProforma freezes the computed proforma pricing for selected activities into permanent
// "invoices" and "invoice_details" database records within an atomic transaction.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - req: dtos.GenerateInvoiceRequest containing invoice number, period, client, and selected activity IDs.
//   - username: string identifier of the authenticated user performing the generation.
//
// Returns:
//   - *models.Invoice: newly created and persisted frozen invoice header with itemized details.
//   - error: validation, duplicate invoice number, or database transaction error.
func (s *invoiceServiceImpl) GenerateFromProforma(ctx context.Context, req dtos.GenerateInvoiceRequest, username string) (*models.Invoice, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	cleanNumber := strings.TrimSpace(req.InvoiceNumber)
	if cleanNumber == "" {
		return nil, errors.New("invoice number is required")
	}

	cleanPeriod := strings.TrimSpace(req.Period)
	if cleanPeriod == "" {
		return nil, errors.New("period is required (e.g. Juni 2026)")
	}

	if len(req.ActivityIDs) == 0 {
		return nil, ErrInvoiceNoActivities
	}

	// 1. Verify unique invoice number among active (non-deleted) records
	var existingCount int64
	if err := s.dbInstance.DB.WithContext(ctx).Model(&models.Invoice{}).
		Where("LOWER(invoice_number) = LOWER(?)", cleanNumber).
		Count(&existingCount).Error; err != nil {
		log.Printf("[ERROR] failed to verify invoice number uniqueness: %v", err)
		return nil, fmt.Errorf("failed to verify invoice number uniqueness: %w", err)
	}
	if existingCount > 0 {
		return nil, ErrInvoiceNumberExists
	}

	// 2. Generate single-source-of-truth proforma results strictly filtered to selected activity IDs
	proformaClientName := ""
	if req.ClientName != nil {
		proformaClientName = strings.TrimSpace(*req.ClientName)
	}

	proformaFilter := models.ProformaFilter{
		ClientID:     req.ClientID,
		ClientName:   proformaClientName,
		BillTo1:      req.BillTo1,
		StartDate:    strings.TrimSpace(req.StartDate),
		DueDate:      strings.TrimSpace(req.DueDate),
		Shipment:     strings.TrimSpace(req.Shipment),
		ExchangeRate: req.ExchangeRate,
		ActivityIDs:  req.ActivityIDs,
	}

	proformaResult, err := s.proformaService.Generate(ctx, proformaFilter)
	if err != nil {
		log.Printf("[ERROR] failed to compute proforma calculations for invoice: %v", err)
		return nil, fmt.Errorf("failed to compute proforma calculations for invoice: %w", err)
	}

	if len(proformaResult.Rows) == 0 {
		return nil, ErrInvoiceNoActivities
	}

	for _, row := range proformaResult.Rows {
		if row.IsExpiredRoute {
			log.Printf("[ERROR] cannot create invoice with expired quotation route: activity %s", row.InstructionNo)
			return nil, fmt.Errorf("activity %s cannot be invoiced because its quotation route is expired", row.InstructionNo)
		}
		if row.IsInvoiced {
			log.Printf("[ERROR] cannot create invoice: activity %s is already invoiced in %s", row.InstructionNo, row.InvoiceNumber)
			return nil, fmt.Errorf("activity %s is already included in active invoice %s", row.InstructionNo, row.InvoiceNumber)
		}
	}

	// Verify directly in database that none of the selected activity IDs are already in a non-deleted invoice
	var conflictingInstruction string
	s.dbInstance.DB.WithContext(ctx).Table("invoice_details").
		Joins("INNER JOIN invoices ON invoices.id = invoice_details.invoice_id").
		Where("invoices.deleted_at IS NULL").
		Where("invoice_details.activity_id IN ?", req.ActivityIDs).
		Select("invoice_details.instruction_no").
		Limit(1).
		Pluck("invoice_details.instruction_no", &conflictingInstruction)

	if conflictingInstruction != "" {
		log.Printf("[ERROR] cannot generate invoice: activity with instruction %s is already invoiced", conflictingInstruction)
		return nil, fmt.Errorf("activity %s is already included in an active invoice", conflictingInstruction)
	}

	// 3. Query the original Activity records to copy operational details into InvoiceDetail
	var originalActivities []models.Activity
	if err := s.dbInstance.DB.WithContext(ctx).
		Where("id IN ?", req.ActivityIDs).
		Find(&originalActivities).Error; err != nil {
		log.Printf("[ERROR] failed to fetch cargo activities for invoice details: %v", err)
		return nil, fmt.Errorf("failed to fetch cargo activities for invoice details: %w", err)
	}

	activityMap := make(map[uint]models.Activity, len(originalActivities))
	for _, act := range originalActivities {
		activityMap[act.ID] = act
	}

	// 4. Calculate exact VAT amounts and final total using shopspring/decimal
	isUSD := proformaResult.Currency == "USD"
	vat1_1Dec := decimal.Zero
	vat11Dec := decimal.Zero
	for _, col := range proformaResult.VAT11Columns {
		vat1_1Dec = vat1_1Dec.Add(calculateColumnVATDecimal(proformaResult.Summary.ColumnTotals[col], decimalVATRate1_1))
	}
	for _, col := range proformaResult.VATStandardColumns {
		vat11Dec = vat11Dec.Add(calculateColumnVATDecimal(proformaResult.Summary.ColumnTotals[col], decimalVATRate11))
	}

	if isUSD {
		vat1_1Dec = vat1_1Dec.Round(2)
		vat11Dec = vat11Dec.Round(2)
	} else {
		vat1_1Dec = vat1_1Dec.Ceil()
		vat11Dec = vat11Dec.Ceil()
	}

	totalVATDec := vat1_1Dec.Add(vat11Dec)
	subtotalBaseDec := decimal.NewFromFloat(proformaResult.Summary.GrandTotal)
	grandTotalDec := subtotalBaseDec.Add(totalVATDec)
	if isUSD {
		grandTotalDec = grandTotalDec.Round(2)
	}

	vat1_1Amount := vat1_1Dec.InexactFloat64()
	vat11Amount := vat11Dec.InexactFloat64()
	totalVAT := totalVATDec.InexactFloat64()
	subtotalBase := subtotalBaseDec.InexactFloat64()
	grandTotal := grandTotalDec.InexactFloat64()

	// Calculate converted IDR totals if currency is USD
	var subtotalNoVATIDR, subtotalVAT1_1IDR, subtotalVAT11IDR, grandTotalIDR float64
	if isUSD {
		rateDec := decimal.NewFromFloat(proformaResult.ExchangeRate)
		subtotalNoVATIDRDec := decimal.NewFromFloat(proformaResult.Summary.TotalNoVAT).Mul(rateDec).Round(0)
		subtotalVAT1_1IDRDec := decimal.NewFromFloat(proformaResult.Summary.TotalVAT1_1).Mul(rateDec).Round(0)
		subtotalVAT11IDRDec := decimal.NewFromFloat(proformaResult.Summary.TotalVAT11).Mul(rateDec).Round(0)

		vat1_1IDRDec := subtotalVAT1_1IDRDec.Mul(decimalVATRate1_1).Ceil()
		vat11IDRDec := subtotalVAT11IDRDec.Mul(decimalVATRate11).Ceil()
		grandTotalIDRDec := subtotalNoVATIDRDec.
			Add(subtotalVAT1_1IDRDec).
			Add(subtotalVAT11IDRDec).
			Add(vat1_1IDRDec).
			Add(vat11IDRDec)

		subtotalNoVATIDR = subtotalNoVATIDRDec.InexactFloat64()
		subtotalVAT1_1IDR = subtotalVAT1_1IDRDec.InexactFloat64()
		subtotalVAT11IDR = subtotalVAT11IDRDec.InexactFloat64()
		grandTotalIDR = grandTotalIDRDec.InexactFloat64()
	} else {
		subtotalNoVATIDR = proformaResult.Summary.TotalNoVAT
		subtotalVAT1_1IDR = proformaResult.Summary.TotalVAT1_1
		subtotalVAT11IDR = proformaResult.Summary.TotalVAT11
		grandTotalIDR = grandTotal
	}

	// Assert that GrandTotal and GrandTotalIDR are strictly >= 0
	if grandTotal < 0 || grandTotalIDR < 0 {
		log.Printf("[ERROR] cannot generate invoice: grand total must be strictly >= 0 (grandTotal=%f, grandTotalIDR=%f)", grandTotal, grandTotalIDR)
		return nil, ErrInvoiceNegativeGrandTotal
	}

	// Serialize footer charges payload
	footerCharges := map[string]any{
		"column_totals":        proformaResult.Summary.ColumnTotals,
		"total_no_vat":         proformaResult.Summary.TotalNoVAT,
		"total_vat_1_1":        proformaResult.Summary.TotalVAT1_1,
		"total_vat_11":         proformaResult.Summary.TotalVAT11,
		"subtotal":             subtotalBase,
		"vat_1_1_amount":       vat1_1Amount,
		"vat_11_amount":        vat11Amount,
		"total_vat":            totalVAT,
		"grand_total":          grandTotal,
		"currency":             proformaResult.Currency,
		"charge_columns":       proformaResult.ChargeColumns,
		"no_vat_columns":       proformaResult.NoVATColumns,
		"vat_1_1_columns":      proformaResult.VAT11Columns,
		"vat_11_columns":       proformaResult.VATStandardColumns,
		"subtotal_no_vat_idr":  subtotalNoVATIDR,
		"subtotal_vat_1_1_idr": subtotalVAT1_1IDR,
		"subtotal_vat_11_idr":  subtotalVAT11IDR,
		"grand_total_idr":      grandTotalIDR,
		"exchange_rate":        proformaResult.ExchangeRate,
		"kurs_type":            string(proformaResult.KursType),
	}

	footerJSONBytes, err := json.Marshal(footerCharges)
	if err != nil {
		log.Printf("[ERROR] failed to marshal footer charges: %v", err)
		return nil, fmt.Errorf("failed to marshal footer charges: %w", err)
	}

	var parsedStart, parsedDue *time.Time
	if t, err := time.Parse("2006-01-02", proformaResult.StartDate); err == nil {
		parsedStart = &t
	}
	if t, err := time.Parse("2006-01-02", proformaResult.DueDate); err == nil {
		parsedDue = &t
	}

	var modBy *string
	if strings.TrimSpace(username) != "" {
		u := strings.TrimSpace(username)
		modBy = &u
	}

	billTo := strings.TrimSpace(req.BillTo)
	if billTo == "" {
		billTo = strings.TrimSpace(req.BillTo1)
	}
	if billTo == "" && proformaFilter.BillTo1 != "" {
		billTo = strings.TrimSpace(proformaFilter.BillTo1)
	}

	var clientID = req.ClientID
	var clientName *string

	if req.ClientName != nil && strings.TrimSpace(*req.ClientName) != "" {
		trimmed := strings.TrimSpace(*req.ClientName)
		clientName = &trimmed
	}

	// If clientID is explicitly provided but clientName was not, resolve clientName from client record
	if clientID != nil && *clientID > 0 && clientName == nil {
		var c models.Client
		if err := s.dbInstance.DB.WithContext(ctx).First(&c, *clientID).Error; err == nil {
			clientName = &c.Nama
		}
	}

	var billToID = req.BillToID
	// If billTo was omitted but client was specified, default billTo to client
	if billTo == "" && clientName != nil && *clientName != "" {
		billTo = *clientName
		if billToID == nil {
			billToID = clientID
		}
	}

	if billToID == nil && billTo != "" {
		var matchedClient models.Client
		if err := s.dbInstance.DB.WithContext(ctx).
			Where("LOWER(TRIM(nama)) = LOWER(TRIM(?)) OR LOWER(TRIM(bill_to_name)) = LOWER(TRIM(?))", billTo, billTo).
			First(&matchedClient).Error; err == nil && matchedClient.ClientID > 0 {
			billToID = &matchedClient.ClientID
		}
	}

	// NOTE: By default from proforma, if no client was selected, client_id and client_name remain nil!
	// (Previously client_name & client_id were filled with bill_to & bill_to_id)

	invoice := models.Invoice{
		InvoiceNumber:     cleanNumber,
		Period:            cleanPeriod,
		ClientID:          clientID,
		ClientName:        clientName,
		BillToID:          billToID,
		BillTo:            billTo,
		StartDate:         parsedStart,
		DueDate:           parsedDue,
		Shipment:          req.Shipment,
		Currency:          proformaResult.Currency,
		ExchangeRate:      proformaResult.ExchangeRate,
		KursType:          string(proformaResult.KursType),
		Charges:           datatypes.JSON(footerJSONBytes),
		SubtotalNoVAT:     proformaResult.Summary.TotalNoVAT,
		SubtotalVAT1_1:    proformaResult.Summary.TotalVAT1_1,
		SubtotalVAT11:     proformaResult.Summary.TotalVAT11,
		TotalVAT:          totalVAT,
		GrandTotal:        grandTotal,
		SubtotalNoVATIDR:  subtotalNoVATIDR,
		SubtotalVAT1_1IDR: subtotalVAT1_1IDR,
		SubtotalVAT11IDR:  subtotalVAT11IDR,
		GrandTotalIDR:     grandTotalIDR,
		TotalActivities:   len(proformaResult.Rows),
		ModifiedBy:        modBy,
	}

	// 5. Execute atomic database transaction to insert Invoice and InvoiceDetails
	err = s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&invoice).Error; err != nil {
			log.Printf("[ERROR] failed to insert invoice header: %v", err)
			return fmt.Errorf("failed to insert invoice header: %w", err)
		}

		invoiceDetails := make([]models.InvoiceDetail, 0, len(proformaResult.Rows))
		for _, row := range proformaResult.Rows {
			origAct := activityMap[row.ActivityID]

			rowChargesBytes, mErr := json.Marshal(row.Charges)
			if mErr != nil {
				log.Printf("[ERROR] failed to marshal row charges for activity %d: %v", row.ActivityID, mErr)
				return fmt.Errorf("failed to marshal row charges for activity %d: %w", row.ActivityID, mErr)
			}

			var insBytes []byte
			if len(row.InsuranceDetails) > 0 {
				insBytes, _ = json.Marshal(row.InsuranceDetails)
			}

			// Determine VAT type classification
			vatType := "no_vat"
			hasVAT1_1 := row.SubtotalVAT1_1 > 0
			hasVAT11 := row.SubtotalVAT11 > 0
			hasNoVAT := row.SubtotalNoVAT > 0
			if (hasVAT1_1 && hasVAT11) || (hasNoVAT && (hasVAT1_1 || hasVAT11)) {
				vatType = "mixed"
			} else if hasVAT11 {
				vatType = "vat_11"
			} else if hasVAT1_1 {
				vatType = "vat_1_1"
			}

			actID := row.ActivityID
			detail := models.InvoiceDetail{
				InvoiceID:           invoice.ID,
				ActivityID:          &actID,
				ClientID:            origAct.ClientID,
				QuotationClientID:   origAct.QuotationClientID,
				Client:              origAct.Client,
				SubClient:           origAct.SubClient,
				Category:            origAct.Category,
				BillTo1:             origAct.BillTo1,
				BillTo2:             origAct.BillTo2,
				RefNo:               origAct.RefNo,
				FromLocation:        origAct.FromLocation,
				ToLocation:          origAct.ToLocation,
				FromAddress:         origAct.FromAddress,
				ToAddress:           origAct.ToAddress,
				FromPostCode:        origAct.FromPostCode,
				ToPostCode:          origAct.ToPostCode,
				Method:              origAct.Method,
				Shipment:            origAct.Shipment,
				ShipmentNo:          origAct.ShipmentNo,
				CashAdvanceNo:       origAct.CashAdvanceNo,
				ReqForm:             origAct.ReqForm,
				InstructionNo:       origAct.InstructionNo,
				ORNumber:            origAct.ORNumber,
				UoM:                 func() *models.ActivityUoM { if row.UoM != nil { return row.UoM }; return origAct.UoM }(),
				CrewsOutgoing:       origAct.CrewsOutgoing,
				CrewsIncoming:       origAct.CrewsIncoming,
				WeightNetto:         origAct.WeightNetto,
				WeightGross:         origAct.WeightGross,
				ChargeableWeight:    row.ChargeableWeight,
				Box:                 origAct.Box,
				CurAmount:           origAct.CurAmount,
				ValueUSD:            origAct.ValueUSD,
				MetalType:           origAct.MetalType,
				TroyOunce:           origAct.TroyOunce,
				MetalCur:            origAct.MetalCur,
				MetalPrice:          origAct.MetalPrice,
				MetalValueIDR:       origAct.MetalValueIDR,
				AWBSMU:              origAct.AWBSMU,
				StartDate:           origAct.StartDate,
				DueDate:             origAct.DueDate,
				ExpensesTicket:      origAct.ExpensesTicket,
				ExpensesFreight:     origAct.ExpensesFreight,
				ExpensesOthers:      origAct.ExpensesOthers,
				ExpensesNonRecovery: origAct.ExpensesNonRecovery,
				ExpensesTotal:       origAct.ExpensesTotal,
				BranchOutgoing:      origAct.BranchOutgoing,
				BranchIncoming:      origAct.BranchIncoming,
				VehicleList:         origAct.VehicleList,
				MatchedRouteName:    row.MatchedRouteName,
				QuotationID:         row.QuotationID,
				QuotationRouteID:    row.QuotationRouteID,

				Charges:          datatypes.JSON(rowChargesBytes),
				VATType:          vatType,
				Currency:         row.Currency,
				KursType:         string(proformaResult.KursType),
				ExchangeRate:     proformaResult.ExchangeRate,
				SubtotalNoVAT:    row.SubtotalNoVAT,
				SubtotalVAT1_1:   row.SubtotalVAT1_1,
				SubtotalVAT11:    row.SubtotalVAT11,
				Total:            row.Total,
				TotalIDR:         row.TotalIDR,
				InsuranceDetails: datatypes.JSON(insBytes),
				ModifiedBy:       modBy,
			}
			invoiceDetails = append(invoiceDetails, detail)
		}

		if err := tx.Create(&invoiceDetails).Error; err != nil {
			log.Printf("[ERROR] failed to insert invoice details: %v", err)
			return fmt.Errorf("failed to insert invoice details: %w", err)
		}

		invoice.Details = invoiceDetails
		return nil
	})

	if err != nil {
		return nil, err
	}

	return &invoice, nil
}

// List retrieves paginated invoices matching optional criteria such as invoice number, client, period, or dates.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - filter: dtos.InvoiceFilter containing pagination and search filters.
//
// Returns:
//   - *models.InvoicePagination: paginated invoice metadata and slice.
//   - error: database query error.
func (s *invoiceServiceImpl) List(ctx context.Context, filter dtos.InvoiceFilter) (*models.InvoicePagination, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	query := s.dbInstance.DB.WithContext(ctx).Model(&models.Invoice{})

	if num := strings.TrimSpace(filter.InvoiceNumber); num != "" {
		query = query.Where("LOWER(invoice_number) LIKE ?", "%"+strings.ToLower(num)+"%")
	}
	if client := strings.TrimSpace(filter.ClientName); client != "" {
		cPattern := "%" + strings.ToLower(client) + "%"
		query = query.Where("LOWER(client_name) LIKE ? OR LOWER(bill_to) LIKE ?", cPattern, cPattern)
	}
	if filter.ClientID != nil && *filter.ClientID > 0 {
		query = query.Where("client_id = ?", *filter.ClientID)
	}
	if filter.BillToID != nil && *filter.BillToID > 0 {
		query = query.Where("bill_to_id = ?", *filter.BillToID)
	}
	if billTo := strings.TrimSpace(filter.BillTo); billTo != "" {
		query = query.Where("LOWER(bill_to) LIKE ?", "%"+strings.ToLower(billTo)+"%")
	}
	if period := strings.TrimSpace(filter.Period); period != "" {
		query = query.Where("LOWER(period) LIKE ?", "%"+strings.ToLower(period)+"%")
	}
	if start := strings.TrimSpace(filter.StartDate); start != "" {
		query = query.Where("start_date >= ?", start)
	}
	if due := strings.TrimSpace(filter.DueDate); due != "" {
		query = query.Where("due_date <= ?", due)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		log.Printf("[ERROR] failed to count invoices: %v", err)
		return nil, fmt.Errorf("failed to count invoices: %w", err)
	}

	sortField := "id"
	switch strings.ToLower(filter.SortBy) {
	case "invoice_number":
		sortField = "invoice_number"
	case "period":
		sortField = "period"
	case "client_name":
		sortField = "client_name"
	case "grand_total":
		sortField = "grand_total"
	case "created_at":
		sortField = "created_at"
	}

	orderDir := "DESC"
	if strings.ToLower(filter.SortOrder) == "asc" {
		orderDir = "ASC"
	}

	var invoices []models.Invoice
	if err := query.Order(fmt.Sprintf("%s %s", sortField, orderDir)).
		Limit(limit).
		Offset(offset).
		Find(&invoices).Error; err != nil {
		log.Printf("[ERROR] failed to retrieve invoices: %v", err)
		return nil, fmt.Errorf("failed to retrieve invoices: %w", err)
	}

	return &models.InvoicePagination{
		Total: total,
		Page:  page,
		Limit: limit,
		Data:  invoices,
	}, nil
}

// GetByID retrieves a single invoice by primary key along with all frozen itemized details.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - id: uint invoice primary key.
//
// Returns:
//   - *models.Invoice: complete invoice record with preloaded details.
//   - error: ErrInvoiceNotFound if not found, or database query error.
func (s *invoiceServiceImpl) GetByID(ctx context.Context, id uint) (*models.Invoice, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var invoice models.Invoice
	if err := s.dbInstance.DB.WithContext(ctx).
		Preload("ClientDetail").
		Preload("BillToDetail").
		Preload("Details", func(db *gorm.DB) *gorm.DB {
			return db.Order("id ASC")
		}).
		First(&invoice, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvoiceNotFound
		}
		log.Printf("[ERROR] failed to retrieve invoice %d: %v", id, err)
		return nil, fmt.Errorf("failed to retrieve invoice %d: %w", id, err)
	}

	return &invoice, nil
}

// Delete performs a soft deletion on the invoice and cascading soft delete on its itemized details.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - id: uint invoice primary key.
//   - username: string identifier of user executing deletion.
//
// Returns:
//   - error: ErrInvoiceNotFound or database error.
func (s *invoiceServiceImpl) Delete(ctx context.Context, id uint, username string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	var invoice models.Invoice
	if err := s.dbInstance.DB.WithContext(ctx).First(&invoice, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvoiceNotFound
		}
		log.Printf("[ERROR] failed to find invoice to delete: %v", err)
		return fmt.Errorf("failed to find invoice to delete: %w", err)
	}

	return s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Cascade soft delete details
		if err := tx.Where("invoice_id = ?", id).Delete(&models.InvoiceDetail{}).Error; err != nil {
			log.Printf("[ERROR] failed to delete invoice details: %v", err)
			return fmt.Errorf("failed to delete invoice details: %w", err)
		}

		if strings.TrimSpace(username) != "" {
			u := strings.TrimSpace(username)
			_ = tx.Model(&invoice).Update("modified_by", u).Error
		}

		if err := tx.Delete(&invoice).Error; err != nil {
			log.Printf("[ERROR] failed to delete invoice header: %v", err)
			return fmt.Errorf("failed to delete invoice header: %w", err)
		}

		return nil
	})
}

// calculateColumnVATDecimal computes VAT for a scalar or trip-based charge total using exact decimal arithmetic.
func calculateColumnVATDecimal(val any, rate decimal.Decimal) decimal.Decimal {
	if val == nil {
		return decimal.Zero
	}
	switch v := val.(type) {
	case float64:
		return decimal.NewFromFloat(v).Mul(rate)
	case int:
		return decimal.NewFromInt(int64(v)).Mul(rate)
	case int64:
		return decimal.NewFromInt(v).Mul(rate)
	case map[string]float64:
		sum := decimal.Zero
		for _, subVal := range v {
			sum = sum.Add(decimal.NewFromFloat(subVal))
		}
		return sum.Mul(rate)
	case map[string]any:
		sum := decimal.Zero
		for _, subVal := range v {
			if f, ok := subVal.(float64); ok {
				sum = sum.Add(decimal.NewFromFloat(f))
			}
		}
		return sum.Mul(rate)
	default:
		return decimal.Zero
	}
}
