package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/database"

	"github.com/xuri/excelize/v2"
)

var (
	// ErrProformaClientRequired indicates client criteria is missing.
	ErrProformaClientRequired = errors.New("client_id or client_name is required")
	// ErrProformaDateRequired indicates start_date and due_date are required.
	ErrProformaDateRequired = errors.New("start_date and due_date are required")
	// ErrProformaDateRangeExceeded indicates date range exceeds 31 days.
	ErrProformaDateRangeExceeded = errors.New("start_date and due_date range cannot exceed 31 days")
	// ErrProformaNoActivities indicates no activities matched the query filter.
	ErrProformaNoActivities = errors.New("no cargo activities found for the specified filter")
)

// ProformaService defines the contract for generating proforma invoices from cargo activities.
type ProformaService interface {
	Generate(ctx context.Context, filter models.ProformaFilter) (*models.ProformaResult, error)
	GenerateExcel(ctx context.Context, filter models.ProformaFilter) ([]byte, string, error)
	FilterBillTo(ctx context.Context, startDate, endDate string) ([]string, error)
	FilterClientsByBillTo(ctx context.Context, billTo1, startDate, endDate string) ([]models.BillToClientOption, error)
}

// proformaServiceImpl implements ProformaService using GORM and dynamic SQL temporary tables.
type proformaServiceImpl struct {
	dbInstance          *database.DBInstance
	exchangeRateService ExchangeRateService
	commRankMu          sync.RWMutex
	commRankCache       map[string]int
	commRankCachedAt    time.Time
}

// NewProformaService constructs a new ProformaService instance.
//
// Params:
//   - dbInstance: *database.DBInstance encapsulating the active database handle.
//
// Returns:
//   - ProformaService: initialized service instance.
func NewProformaService(dbInstance *database.DBInstance) ProformaService {
	return &proformaServiceImpl{
		dbInstance:          dbInstance,
		exchangeRateService: NewExchangeRateService(dbInstance),
	}
}

// getCommodityRankMap returns a cached lowercase commodity name -> rank ID map (2-minute TTL).
func (s *proformaServiceImpl) getCommodityRankMap(ctx context.Context) map[string]int {
	const ttl = 2 * time.Minute

	s.commRankMu.RLock()
	if s.commRankCache != nil && time.Since(s.commRankCachedAt) < ttl {
		cached := s.commRankCache
		s.commRankMu.RUnlock()
		return cached
	}
	s.commRankMu.RUnlock()

	var allCommodities []models.Commodity
	rankMap := make(map[string]int, 40)
	if err := s.dbInstance.DB.WithContext(ctx).Select("id", "nama").Order("id ASC").Find(&allCommodities).Error; err == nil {
		for _, comm := range allCommodities {
			cName := strings.ToLower(strings.TrimSpace(comm.Nama))
			if cName != "" && rankMap[cName] == 0 {
				rankMap[cName] = int(comm.ID)
			}
		}
		s.commRankMu.Lock()
		s.commRankCache = rankMap
		s.commRankCachedAt = time.Now()
		s.commRankMu.Unlock()
	}
	return rankMap
}

// Generate calculates dynamic proforma charges for all activities matching the filter,
// maps each activity to client quotation pricing items, groups charges horizontally by VAT category,
// and optionally stores the materialized matrix in a PostgreSQL temporary table.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - filter: models.ProformaFilter containing client selection and date ranges.
//
// Returns:
//   - *models.ProformaResult: complete structured proforma dataset with USD and IDR calculations.
//   - error: database or calculation error if any.
func (s *proformaServiceImpl) Generate(ctx context.Context, filter models.ProformaFilter) (*models.ProformaResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	trimmedStart := strings.TrimSpace(filter.StartDate)
	trimmedDue := strings.TrimSpace(filter.DueDate)
	if trimmedStart == "" || trimmedDue == "" {
		return nil, ErrProformaDateRequired
	}

	startParsed, errStart := time.Parse("2006-01-02", trimmedStart)
	dueParsed, errDue := time.Parse("2006-01-02", trimmedDue)
	if errStart != nil || errDue != nil {
		return nil, ErrProformaDateRequired
	}
	if dueParsed.After(startParsed.AddDate(0, 0, 31)) {
		return nil, ErrProformaDateRangeExceeded
	}

	// 1. Resolve Client and Activities
	client, activities, err := s.resolveClientAndActivities(ctx, filter)
	if err != nil {
		return nil, err
	}

	kursType := models.KursKMK
	if client != nil && client.Kurs != "" {
		kursType = client.Kurs
	}
	kursClean := strings.ToLower(strings.TrimSpace(string(kursType)))
	isKmkOrJisdor := kursClean == "kmk" || kursClean == "jisdor"

	fallbackExchangeRate := filter.ExchangeRate
	if isKmkOrJisdor {
		// Force fetch current_date (max end of period) from table/related KMK or JISDOR
		targetRateDate := dueParsed
		now := time.Now().UTC()
		nowDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		if nowDate.Before(targetRateDate) {
			targetRateDate = nowDate
		}

		exRate, errRate := s.exchangeRateService.GetRate(ctx, kursType, "USD", &targetRateDate)
		if errRate == nil && exRate != nil && exRate.Rate > 0 {
			fallbackExchangeRate = exRate.Rate
		} else {
			if prefetchErr := s.exchangeRateService.PrefetchRates(ctx, kursType, []time.Time{targetRateDate}); prefetchErr != nil && (errors.Is(prefetchErr, context.DeadlineExceeded) || errors.Is(prefetchErr, context.Canceled) || ctx.Err() != nil) {
				return nil, prefetchErr
			}
			exRate, _ = s.exchangeRateService.GetRate(ctx, kursType, "USD", &targetRateDate)
			if exRate != nil && exRate.Rate > 0 {
				fallbackExchangeRate = exRate.Rate
			}
		}
	}

	// 2. Query active (non-deleted) invoice details for all resolved activities
	actIDs := make([]uint, 0, len(activities))
	instructionNos := make([]string, 0, len(activities))
	for _, act := range activities {
		actIDs = append(actIDs, act.ID)
		if strings.TrimSpace(act.InstructionNo) != "" {
			instructionNos = append(instructionNos, strings.TrimSpace(act.InstructionNo))
		}
	}

	type invoicedDetailRecord struct {
		models.InvoiceDetail
		InvoiceNumber string `gorm:"column:inv_number"`
	}
	var activeInvoiceDetails []invoicedDetailRecord

	if len(actIDs) > 0 {
		q := s.dbInstance.DB.WithContext(ctx).Table("invoice_details").
			Select("invoice_details.*, invoices.invoice_number AS inv_number").
			Joins("INNER JOIN invoices ON invoices.id = invoice_details.invoice_id").
			Where("invoices.deleted_at IS NULL")

		if len(instructionNos) > 0 {
			q = q.Where("invoice_details.activity_id IN ? OR invoice_details.instruction_no IN ?", actIDs, instructionNos)
		} else {
			q = q.Where("invoice_details.activity_id IN ?", actIDs)
		}

		if err := q.Order("invoice_details.id DESC").Find(&activeInvoiceDetails).Error; err != nil {
			log.Printf("[WARN] failed to query active invoice details: %v", err)
		}
	}

	invoicedByActID := make(map[uint]*invoicedDetailRecord, len(activeInvoiceDetails))
	invoicedByInstruction := make(map[string]*invoicedDetailRecord, len(activeInvoiceDetails))
	for i := range activeInvoiceDetails {
		det := &activeInvoiceDetails[i]
		if det.ActivityID != nil && *det.ActivityID > 0 {
			if _, exists := invoicedByActID[*det.ActivityID]; !exists {
				invoicedByActID[*det.ActivityID] = det
			}
		}
		instClean := strings.TrimSpace(det.InstructionNo)
		if instClean != "" {
			if _, exists := invoicedByInstruction[instClean]; !exists {
				invoicedByInstruction[instClean] = det
			}
		}
	}

	var uninvoicedActivities []models.Activity
	var invoicedRows []models.ProformaActivityRow
	seenInvoicedInstruction := make(map[string]bool)

	for _, act := range activities {
		var matchedInv *invoicedDetailRecord
		if inv, ok := invoicedByActID[act.ID]; ok {
			matchedInv = inv
		} else if strings.TrimSpace(act.InstructionNo) != "" {
			if inv, ok := invoicedByInstruction[strings.TrimSpace(act.InstructionNo)]; ok {
				matchedInv = inv
			}
		}

		if matchedInv != nil {
			instClean := strings.TrimSpace(act.InstructionNo)
			if instClean != "" {
				if seenInvoicedInstruction[instClean] {
					continue // Deduplicate: no instruction yg sama
				}
				seenInvoicedInstruction[instClean] = true
			}

			var frozenCharges map[string]any
			if len(matchedInv.Charges) > 0 {
				_ = json.Unmarshal(matchedInv.Charges, &frozenCharges)
			}
			if frozenCharges == nil {
				frozenCharges = make(map[string]any)
			}

			var frozenIns []models.ProformaInsuranceDetail
			if len(matchedInv.InsuranceDetails) > 0 {
				_ = json.Unmarshal(matchedInv.InsuranceDetails, &frozenIns)
			}

			totalIDR := matchedInv.TotalIDR
			if matchedInv.Currency == "USD" && totalIDR == 0 && matchedInv.ExchangeRate > 0 {
				totalIDR = math.Round(matchedInv.Total * matchedInv.ExchangeRate)
			}

			subNoVATIDR := matchedInv.SubtotalNoVAT
			subVAT1_1IDR := matchedInv.SubtotalVAT1_1
			subVAT11IDR := matchedInv.SubtotalVAT11
			if matchedInv.Currency == "USD" && matchedInv.ExchangeRate > 0 {
				subNoVATIDR = math.Round(subNoVATIDR * matchedInv.ExchangeRate)
				subVAT1_1IDR = math.Round(subVAT1_1IDR * matchedInv.ExchangeRate)
				subVAT11IDR = math.Round(subVAT11IDR * matchedInv.ExchangeRate)
			}

			invCurrency := matchedInv.Currency
			if invCurrency == "" {
				invCurrency = "IDR"
			}

			invRow := models.ProformaActivityRow{
				ActivityID:            act.ID,
				InstructionNo:         act.InstructionNo,
				ORNumber:              act.ORNumber,
				Category:              act.Category,
				AWBSMU:                act.AWBSMU,
				AWBNotes:              act.AWBNotes,
				Client:                act.Client,
				ClientID:              act.ClientID,
				QuotationClientID:     act.QuotationClientID,
				FromLocation:          act.FromLocation,
				ToLocation:            act.ToLocation,
				FromAddress:           act.FromAddress,
				ToAddress:             act.ToAddress,
				FromPostCode:          act.FromPostCode,
				ToPostCode:            act.ToPostCode,
				Shipment:              act.Shipment,
				Method:                act.Method,
				StartDate:             act.StartDate,
				DueDate:               act.DueDate,
				WeightNetto:           matchedInv.WeightNetto,
				WeightGross:           matchedInv.WeightGross,
				ChargeableWeight:      matchedInv.ChargeableWeight,
				UoM:                   act.UoM,
				ValueUSD:              act.ValueUSD,
				CurAmount:             act.CurAmount,
				MatchedRouteName:      matchedInv.MatchedRouteName,
				IsExpiredRoute:        false,
				ExpiredWarning:        "",
				Currency:              invCurrency,
				Charges:               frozenCharges,
				SubtotalNoVAT:         matchedInv.SubtotalNoVAT,
				SubtotalVAT1_1:        matchedInv.SubtotalVAT1_1,
				SubtotalVAT11:         matchedInv.SubtotalVAT11,
				SubtotalExcludeVAT:    matchedInv.SubtotalVAT1_1,
				SubtotalIncludeVAT:    matchedInv.SubtotalVAT11,
				Total:                 matchedInv.Total,
				SubtotalNoVATIDR:      subNoVATIDR,
				SubtotalVAT1_1IDR:     subVAT1_1IDR,
				SubtotalVAT11IDR:      subVAT11IDR,
				SubtotalExcludeVATIDR: subVAT1_1IDR,
				SubtotalIncludeVATIDR: subVAT11IDR,
				TotalIDR:              totalIDR,
				InsuranceDetails:      frozenIns,
				IsInvoiced:            true,
				InvoiceID:             &matchedInv.InvoiceID,
				InvoiceNumber:         matchedInv.InvoiceNumber,
				InvoiceDetailID:       &matchedInv.ID,
			}
			invoicedRows = append(invoicedRows, invRow)
		} else {
			uninvoicedActivities = append(uninvoicedActivities, act)
		}
	}

	var activeCurrency string
	var rows []models.ProformaActivityRow
	chargeColumnMap := make(map[string]models.ProformaChargeColumn)
	chargeColumnOrder := make([]string, 0, 16)
	var warnings []string

	if len(uninvoicedActivities) > 0 {
		// 2b. Evaluate UoM anomalies (Dual-Hypothesis via bounded Ristretto baseline cache) and auto-resolve when safe
		uomLookup := GetUoMBaselineLookup(ctx, s.dbInstance.DB)
		var uomAnomalies map[uint]*UoMAnomalyResult
		uomAutoResolvedCount := 0
		for i := range uninvoicedActivities {
			if res := DetectActivityUoMAnomaly(uninvoicedActivities[i], uomLookup); res != nil && res.ShouldAutoResolve {
				if uomAnomalies == nil {
					uomAnomalies = make(map[uint]*UoMAnomalyResult)
				}
				uomAnomalies[uninvoicedActivities[i].ID] = res
				resolved := res.EffectiveUoM
				uninvoicedActivities[i].UoM = &resolved
				uomAutoResolvedCount++
			}
		}

		// 3. Load Quotations, determine active currency, pre-match routes via DB stored procedure, and resolve holiday map concurrently
		var holidayMap map[int]struct{}
		var wg sync.WaitGroup
		wg.Go(func() {
			holidayMap, _ = GetHolidayDateMap(ctx, s.dbInstance)
		})

		matchedRouteMap, expiredRouteMap, curr, needExchangeRate, expiredWarnings, err := s.resolveQuotationsAndCurrency(ctx, client, uninvoicedActivities)
		wg.Wait()
		if err != nil {
			return nil, err
		}
		activeCurrency = curr

		// Preload exchange rates in-memory for ultra-fast lookups and zero query redundancy
		if needExchangeRate && client != nil && len(uninvoicedActivities) > 0 {
			minDate, maxDate := findActivityDateBounds(uninvoicedActivities)
			s.exchangeRateService.PreloadBatch(ctx, client.Kurs, minDate, maxDate)
		}

	shipmentFilter := strings.ToLower(strings.TrimSpace(filter.Shipment))
	if shipmentFilter == "" {
		shipmentFilter = string(models.ShipmentDomestic)
	}

	// 4. Pre-calculate metrics and consolidate virtual base charge groups
	preCalcs, groupMap, calcWarnings := s.calculateVirtualBaseGroups(ctx, client, uninvoicedActivities, matchedRouteMap, expiredRouteMap, activeCurrency, needExchangeRate, fallbackExchangeRate, holidayMap, filter.ViewMode, shipmentFilter)
	warnings = append(warnings, calcWarnings...)
	warnings = append(warnings, expiredWarnings...)

	// 5. Generate activity rows with dynamic quotation charges
	uninvoicedRows, uColOrder, uColMap, bWarnings, err := s.buildActivityRows(ctx, client, preCalcs, groupMap, activeCurrency, holidayMap, warnings, filter.ViewMode, shipmentFilter)
		if err != nil {
			return nil, err
		}
		warnings = bWarnings
		if len(uomAnomalies) > 0 {
			for idx := range uninvoicedRows {
				if meta, ok := uomAnomalies[uninvoicedRows[idx].ActivityID]; ok && meta != nil {
					uninvoicedRows[idx].UoMWarning = meta.Warning
					if meta.ShouldAutoResolve {
						orig := meta.OriginalUoM
						uninvoicedRows[idx].OriginalUoM = &orig
					}
				}
			}
		}
		if uomAutoResolvedCount > 0 {
			warnings = append(warnings, fmt.Sprintf("Terdapat %d activity dengan penyesuaian UoM otomatis — periksa ikon peringatan di kolom berat.", uomAutoResolvedCount))
		}
		rows = uninvoicedRows
		chargeColumnOrder = uColOrder
		chargeColumnMap = uColMap
	} else if len(invoicedRows) > 0 {
		activeCurrency = invoicedRows[0].Currency
		if activeCurrency == "" {
			activeCurrency = "IDR"
		}
	}

	// Merge invoiced rows columns into chargeColumnMap and chargeColumnOrder
	for _, invRow := range invoicedRows {
		for cName := range invRow.Charges {
			if cName == "currency" || cName == "value" {
				continue
			}
			if _, exists := chargeColumnMap[cName]; !exists {
				chargeColumnOrder = append(chargeColumnOrder, cName)
				var vatStr *string
				if invRow.SubtotalVAT1_1 > 0 {
					v := string(models.VatType1_1)
					vatStr = &v
				} else if invRow.SubtotalVAT11 > 0 {
					v := string(models.VatType11)
					vatStr = &v
				}
				chargeColumnMap[cName] = models.ProformaChargeColumn{
					ChargeName:   cName,
					ChargeDenom:  invRow.Currency,
					IsIncludeVAT: vatStr,
					SortOrder:    len(chargeColumnOrder),
				}
			}
		}
	}

	// Combine all rows (uninvoiced + invoiced)
	allRows := make([]models.ProformaActivityRow, 0, len(rows)+len(invoicedRows))
	allRows = append(allRows, rows...)
	allRows = append(allRows, invoicedRows...)

	// Deterministic sort of combined rows
	sort.SliceStable(allRows, func(i, j int) bool {
		var dI, dJ time.Time
		if allRows[i].StartDate != nil {
			dI = *allRows[i].StartDate
		} else if allRows[i].DueDate != nil {
			dI = *allRows[i].DueDate
		}
		if allRows[j].StartDate != nil {
			dJ = *allRows[j].StartDate
		} else if allRows[j].DueDate != nil {
			dJ = *allRows[j].DueDate
		}
		if !dI.Equal(dJ) {
			return dI.Before(dJ)
		}
		if allRows[i].InstructionNo != allRows[j].InstructionNo {
			return allRows[i].InstructionNo < allRows[j].InstructionNo
		}
		return allRows[i].ActivityID < allRows[j].ActivityID
	})

	invoicedCount := len(invoicedRows)
	uninvoicedCount := len(allRows) - invoicedCount
	hasInvoiced := invoicedCount > 0

	// Apply filter.InvoiceStatus
	filterStatus := strings.ToLower(strings.TrimSpace(filter.InvoiceStatus))
	var finalRows []models.ProformaActivityRow
	if filterStatus == "uninvoiced" {
		finalRows = make([]models.ProformaActivityRow, 0, uninvoicedCount)
		for _, r := range allRows {
			if !r.IsInvoiced {
				finalRows = append(finalRows, r)
			}
		}
		if len(finalRows) == 0 && hasInvoiced {
			warnings = append(warnings, fmt.Sprintf("All %d activities in this period have already been invoiced.", invoicedCount))
		}
	} else if filterStatus == "invoiced" {
		finalRows = make([]models.ProformaActivityRow, 0, invoicedCount)
		for _, r := range allRows {
			if r.IsInvoiced {
				finalRows = append(finalRows, r)
			}
		}
	} else {
		finalRows = allRows
	}

	rows = finalRows

	// When no client filter (client_id or bill_to_1) is specified, condense all charges into exactly two columns:
	// 1. "Base Charge" (sum of chargeName like 'base%' or chargeName == 'charge')
	// 2. "Insurance" (sum of chargeName like '%insurance%')
	if (filter.ClientID == nil || *filter.ClientID == 0) && strings.TrimSpace(filter.BillTo1) == "" {
		isBaseCharge := func(name string) bool {
			lower := strings.ToLower(strings.TrimSpace(name))
			return strings.HasPrefix(lower, "base") || lower == "charge"
		}
		isInsuranceCharge := func(name string) bool {
			lower := strings.ToLower(strings.TrimSpace(name))
			return strings.Contains(lower, "insurance")
		}

		var baseVAT *string
		for _, cName := range chargeColumnOrder {
			if isBaseCharge(cName) {
				if col, exists := chargeColumnMap[cName]; exists && col.IsIncludeVAT != nil {
					baseVAT = col.IsIncludeVAT
					break
				}
			}
		}
		if baseVAT == nil {
			v := string(models.VatType1_1)
			baseVAT = &v
		}

		var foundInsuranceCol bool
		var insuranceVAT *string
		for _, cName := range chargeColumnOrder {
			if isInsuranceCharge(cName) {
				foundInsuranceCol = true
				if col, exists := chargeColumnMap[cName]; exists && col.IsIncludeVAT != nil {
					insuranceVAT = col.IsIncludeVAT
					break
				}
			}
		}
		if !foundInsuranceCol {
			v := string(models.VatType1_1)
			insuranceVAT = &v
		}

		for i := range rows {
			var baseTotal, insuranceTotal float64
			for cName, v := range rows[i].Charges {
				tot, _, _, _ := extractChargeValues(v)
				if isBaseCharge(cName) {
					baseTotal += tot
				} else if isInsuranceCharge(cName) {
					insuranceTotal += tot
				}
			}
			if activeCurrency == "IDR" {
				baseTotal = math.Round(baseTotal)
				insuranceTotal = math.Round(insuranceTotal)
			} else {
				baseTotal = math.Round(baseTotal*100.0) / 100.0
				insuranceTotal = math.Round(insuranceTotal*100.0) / 100.0
			}
			rows[i].Charges = map[string]any{
				"Base Charge": baseTotal,
				"Insurance":   insuranceTotal,
			}
		}

		chargeColumnOrder = []string{"Base Charge", "Insurance"}
		chargeColumnMap = map[string]models.ProformaChargeColumn{
			"Base Charge": {
				ChargeName:   "Base Charge",
				ChargeDenom:  activeCurrency,
				ChargeMatrix: string(models.ChargeMatrixPerShipment),
				IsIncludeVAT: baseVAT,
				SortOrder:    1,
			},
			"Insurance": {
				ChargeName:   "Insurance",
				ChargeDenom:  activeCurrency,
				ChargeMatrix: string(models.ChargeMatrixPerValue),
				IsIncludeVAT: insuranceVAT,
				SortOrder:    2,
			},
		}
	}

	// 5. Partition columns and compute subtotals, column totals, and grand totals
	rows, chargeColumns, noVATCols, vat1_1Cols, vat11Cols, summary := calculateProformaSummary(rows, chargeColumnMap, chargeColumnOrder, activeCurrency, fallbackExchangeRate)

	// Deduplicate warnings while preserving order
	dedupedWarnings := make([]string, 0, len(warnings))
	seenWarn := make(map[string]bool, len(warnings))
	for _, w := range warnings {
		if !seenWarn[w] {
			seenWarn[w] = true
			dedupedWarnings = append(dedupedWarnings, w)
		}
	}

	clientName := filter.ClientName
	if strings.TrimSpace(filter.BillTo1) != "" {
		clientName = strings.TrimSpace(filter.BillTo1)
	} else if client != nil {
		if strings.TrimSpace(client.BillToName) != "" {
			clientName = client.BillToName
		} else {
			clientName = client.Nama
		}
	}

	resShipment := strings.ToLower(strings.TrimSpace(filter.Shipment))
	if resShipment == "" {
		resShipment = string(models.ShipmentDomestic)
	}

	return &models.ProformaResult{
		Client:             client,
		ClientName:         clientName,
		Shipment:           resShipment,
		StartDate:          trimmedStart,
		DueDate:            trimmedDue,
		ExchangeRate:       fallbackExchangeRate,
		CurrencyRate:       fallbackExchangeRate,
		KursType:           kursType,
		Currency:           activeCurrency,
		ViewMode:           filter.ViewMode,
		ChargeColumns:      chargeColumns,
		NoVATColumns:       noVATCols,
		VAT11Columns:       vat1_1Cols,
		VATStandardColumns: vat11Cols,
		ExcludeVATColumns:  vat1_1Cols,
		IncludeVATColumns:  vat11Cols,
		Rows:               rows,
		Summary:            summary,
		Warnings:           dedupedWarnings,
		HasInvoiced:        hasInvoiced,
		InvoicedCount:      invoicedCount,
		UninvoicedCount:    uninvoicedCount,
	}, nil
}

// resolveClientAndActivities resolves the client entity and retrieves cargo activities sorted chronologically.
func (s *proformaServiceImpl) resolveClientAndActivities(ctx context.Context, filter models.ProformaFilter) (*models.Client, []models.Activity, error) {
	trimmedStart := strings.TrimSpace(filter.StartDate)
	trimmedDue := strings.TrimSpace(filter.DueDate)

	var client *models.Client
	if filter.ClientID != nil && *filter.ClientID > 0 {
		var c models.Client
		if err := s.dbInstance.DB.WithContext(ctx).Preload("Shipments").First(&c, *filter.ClientID).Error; err == nil {
			client = &c
		}
	}
	if client == nil && strings.TrimSpace(filter.ClientName) != "" {
		var c models.Client
		if err := s.dbInstance.DB.WithContext(ctx).Preload("Shipments").
			Where("LOWER(nama) = LOWER(?)", strings.TrimSpace(filter.ClientName)).
			First(&c).Error; err == nil {
			client = &c
		}
	}

	shipmentFilter := strings.ToLower(strings.TrimSpace(filter.Shipment))
	if shipmentFilter == "" {
		shipmentFilter = "domestic"
	}

	actQuery := s.dbInstance.DB.WithContext(ctx).Model(&models.Activity{}).
		Where("due_date >= ?", trimmedStart+" 00:00:00").
		Where("due_date <= ?", trimmedDue+" 23:59:59")

	if shipmentFilter == "domestic" {
		actQuery = actQuery.Where("LOWER(COALESCE(shipment, '')) IN ('domestic', '')")
	} else {
		actQuery = actQuery.Where("LOWER(COALESCE(shipment, '')) = ?", shipmentFilter)
	}

	if len(filter.Commodity) > 0 {
		lowerCommodities := make([]string, 0, len(filter.Commodity))
		for _, comm := range filter.Commodity {
			if trimmed := strings.ToLower(strings.TrimSpace(comm)); trimmed != "" {
				lowerCommodities = append(lowerCommodities, trimmed)
			}
		}
		if len(lowerCommodities) > 0 {
			actQuery = actQuery.Where("LOWER(TRIM(COALESCE(category, ''))) IN ?", lowerCommodities)
		}
	}

	if strings.TrimSpace(filter.BillTo1) != "" {
		actQuery = actQuery.Where("LOWER(TRIM(bill_to1)) = LOWER(?)", strings.TrimSpace(filter.BillTo1))
		if client != nil {
			actQuery = actQuery.Where("quotation_client_id = ? OR client_id = ? OR LOWER(client) = LOWER(?)", client.ClientID, client.ClientID, client.Nama)
		}
	} else if client != nil {
		actQuery = actQuery.Where("quotation_client_id = ? OR client_id = ? OR LOWER(client) = LOWER(?)", client.ClientID, client.ClientID, client.Nama)
	} else if strings.TrimSpace(filter.ClientName) != "" {
		actQuery = actQuery.Where("LOWER(client) LIKE ?", "%"+strings.ToLower(strings.TrimSpace(filter.ClientName))+"%")
	}

	if len(filter.ActivityIDs) > 0 {
		actQuery = actQuery.Where("id IN ?", filter.ActivityIDs)
	}

	var activities []models.Activity
	if err := actQuery.Order("COALESCE(start_date, due_date) ASC, start_date ASC, instruction_no ASC, id ASC").Find(&activities).Error; err != nil {
		log.Printf("[ERROR] failed to query cargo activities: %v", err)
		return nil, nil, fmt.Errorf("failed to query cargo activities: %w", err)
	}

	if len(activities) == 0 {
		return nil, nil, ErrProformaNoActivities
	}

	// Deterministic sort by StartDate ASC (fallback to DueDate if StartDate is nil), then ClientID, FromLocation, instruction_no, id.
	// Precompute sort keys once in O(N) to avoid O(N log N) string allocations inside the comparator.
	type activitySortKey struct {
		date     time.Time
		clientID uint
		fromLoc  string
		idx      int
	}
	sortKeys := make([]activitySortKey, len(activities))
	for i := range activities {
		var d time.Time
		if activities[i].StartDate != nil {
			d = *activities[i].StartDate
		} else if activities[i].DueDate != nil {
			d = *activities[i].DueDate
		}
		var cid uint
		if activities[i].ClientID != nil {
			cid = *activities[i].ClientID
		} else if activities[i].QuotationClientID != nil {
			cid = *activities[i].QuotationClientID
		}
		sortKeys[i] = activitySortKey{
			date:     d,
			clientID: cid,
			fromLoc:  strings.ToLower(strings.TrimSpace(activities[i].FromLocation)),
			idx:      i,
		}
	}
	sort.SliceStable(sortKeys, func(i, j int) bool {
		ki, kj := &sortKeys[i], &sortKeys[j]
		if !ki.date.Equal(kj.date) {
			return ki.date.Before(kj.date)
		}
		if ki.clientID != kj.clientID {
			return ki.clientID < kj.clientID
		}
		if ki.fromLoc != kj.fromLoc {
			return ki.fromLoc < kj.fromLoc
		}
		ai, aj := &activities[ki.idx], &activities[kj.idx]
		if ai.InstructionNo != aj.InstructionNo {
			return ai.InstructionNo < aj.InstructionNo
		}
		return ai.ID < aj.ID
	})
	sortedActivities := make([]models.Activity, len(activities))
	for i, k := range sortKeys {
		sortedActivities[i] = activities[k.idx]
	}
	activities = sortedActivities

	if client == nil && len(activities) > 0 {
		if activities[0].QuotationClientID != nil && *activities[0].QuotationClientID > 0 {
			var c models.Client
			if err := s.dbInstance.DB.WithContext(ctx).Preload("Shipments").First(&c, *activities[0].QuotationClientID).Error; err == nil {
				client = &c
			}
		} else if activities[0].ClientID != nil && *activities[0].ClientID > 0 {
			var c models.Client
			if err := s.dbInstance.DB.WithContext(ctx).Preload("Shipments").First(&c, *activities[0].ClientID).Error; err == nil {
				client = &c
			}
		} else if strings.TrimSpace(activities[0].Client) != "" {
			var c models.Client
			if err := s.dbInstance.DB.WithContext(ctx).Preload("Shipments").
				Where("LOWER(nama) = LOWER(?)", strings.TrimSpace(activities[0].Client)).
				First(&c).Error; err == nil {
				client = &c
			}
		}
	}

	return client, activities, nil
}

// FilterBillTo returns distinct non-empty bill_to1 values from activities within an optional due_date range.
func (s *proformaServiceImpl) FilterBillTo(ctx context.Context, startDate, endDate string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	query := s.dbInstance.DB.WithContext(ctx).Model(&models.Activity{}).
		Where("bill_to1 IS NOT NULL AND TRIM(bill_to1) <> ''")

	if trimmedStart := strings.TrimSpace(startDate); trimmedStart != "" {
		query = query.Where("due_date >= ?", trimmedStart+" 00:00:00")
	}
	if trimmedEnd := strings.TrimSpace(endDate); trimmedEnd != "" {
		query = query.Where("due_date <= ?", trimmedEnd+" 23:59:59")
	}

	var results []string
	if err := query.Distinct("TRIM(bill_to1)").Order("TRIM(bill_to1) ASC").Pluck("TRIM(bill_to1)", &results).Error; err != nil {
		log.Printf("[ERROR] failed to fetch distinct bill_to1 values: %v", err)
		return nil, fmt.Errorf("failed to fetch distinct bill_to1 values: %w", err)
	}
	return results, nil
}

// FilterClientsByBillTo returns distinct active clients (client_id, nama) linked to activities matching bill_to1 within an optional due_date range.
func (s *proformaServiceImpl) FilterClientsByBillTo(ctx context.Context, billTo1, startDate, endDate string) ([]models.BillToClientOption, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	trimmedBillTo := strings.TrimSpace(billTo1)
	if trimmedBillTo == "" {
		return []models.BillToClientOption{}, nil
	}

	var existsConds []string
	var existsArgs []interface{}

	existsConds = append(existsConds,
		"COALESCE(a.quotation_client_id, a.client_id) = c.client_id",
		"a.deleted_at IS NULL",
		"LOWER(TRIM(a.bill_to1)) = LOWER(?)",
	)
	existsArgs = append(existsArgs, trimmedBillTo)

	if trimmedStart := strings.TrimSpace(startDate); trimmedStart != "" {
		existsConds = append(existsConds, "a.due_date >= ?")
		existsArgs = append(existsArgs, trimmedStart+" 00:00:00")
	}
	if trimmedEnd := strings.TrimSpace(endDate); trimmedEnd != "" {
		existsConds = append(existsConds, "a.due_date <= ?")
		existsArgs = append(existsArgs, trimmedEnd+" 23:59:59")
	}

	existsClause := fmt.Sprintf("EXISTS (SELECT 1 FROM activities a WHERE %s)", strings.Join(existsConds, " AND "))

	query := s.dbInstance.DB.WithContext(ctx).
		Table("clients c").
		Select("c.client_id AS client_id, c.nama AS nama").
		Where("c.deleted_at IS NULL").
		Where(existsClause, existsArgs...)

	var results []models.BillToClientOption
	if err := query.Order("LOWER(c.nama) ASC").Scan(&results).Error; err != nil {
		log.Printf("[ERROR] failed to fetch distinct clients for bill_to1 %q: %v", trimmedBillTo, err)
		return nil, fmt.Errorf("failed to fetch distinct clients for bill_to1: %w", err)
	}
	return results, nil
}

// resolveQuotationsAndCurrency retrieves client quotation routes, pre-matches routes via database stored procedure,
// identifies the dominant active currency, and prefetches required exchange rates.
func (s *proformaServiceImpl) resolveQuotationsAndCurrency(ctx context.Context, client *models.Client, activities []models.Activity) (map[uint]*models.QuotationRoute, map[uint]*expiredRouteMeta, string, bool, []string, error) {
	// Lazy / On-query quotation auto-expiration
	// Fire-and-forget background expiration sweep (hit-and-run coroutine) so proforma reads never block on DB write locks
	AutoExpireQuotationsAsync(s.dbInstance.DB)

	var quotations []models.Quotation
	qQuery := s.dbInstance.DB.WithContext(ctx).
		Preload("Routes").
		Where("LOWER(status) IN ('accepted', 'expired', 'archived', 'archieved')")

	var clientIDs []uint
	var clientNames []string

	if client != nil {
		if client.ClientID > 0 {
			clientIDs = append(clientIDs, client.ClientID)
		}
		if trimmed := strings.TrimSpace(client.Nama); trimmed != "" {
			clientNames = append(clientNames, strings.ToLower(trimmed))
		}
	}

	for _, act := range activities {
		targetClientID := act.QuotationClientID
		if targetClientID == nil {
			targetClientID = act.ClientID
		}
		if targetClientID != nil && *targetClientID > 0 {
			found := false
			for _, id := range clientIDs {
				if id == *targetClientID {
					found = true
					break
				}
			}
			if !found {
				clientIDs = append(clientIDs, *targetClientID)
			}
		}
		if trimmed := strings.TrimSpace(act.Client); trimmed != "" {
			trimmedLower := strings.ToLower(trimmed)
			found := false
			for _, n := range clientNames {
				if n == trimmedLower {
					found = true
					break
				}
			}
			if !found {
				clientNames = append(clientNames, trimmedLower)
			}
		}
	}

	if len(clientIDs) > 0 && len(clientNames) > 0 {
		qQuery = qQuery.Where("client_id IN ? OR LOWER(client_name) IN ?", clientIDs, clientNames)
	} else if len(clientIDs) > 0 {
		qQuery = qQuery.Where("client_id IN ?", clientIDs)
	} else if len(clientNames) > 0 {
		qQuery = qQuery.Where("LOWER(client_name) IN ?", clientNames)
	}

	if len(clientIDs) > 0 || len(clientNames) > 0 {
		if err := qQuery.Order("accepted_date DESC NULLS LAST, quotation_id DESC").Find(&quotations).Error; err != nil {
			log.Printf("[ERROR] failed to fetch quotations: %v", err)
			return nil, nil, "", false, nil, fmt.Errorf("failed to fetch quotations: %w", err)
		}
	}

	// Single Source of Truth: resolve routes using PostgreSQL stored function or in-memory fallback
	matchedRouteMap, expiredRouteMap, expiredWarnings := s.matchActivitiesWithQuotationRoutes(ctx, quotations, activities, client)

	// Load PricingItems ONLY for matched routes (single batch query instead of preloading all quotation routes)
	matchedRoutesByID := make(map[uint]*models.QuotationRoute, len(matchedRouteMap))
	matchedRouteIDs := make([]uint, 0, len(matchedRouteMap))
	for _, r := range matchedRouteMap {
		if r != nil && r.RouteID > 0 {
			if _, seen := matchedRoutesByID[r.RouteID]; !seen {
				r.PricingItems = nil
				matchedRoutesByID[r.RouteID] = r
				matchedRouteIDs = append(matchedRouteIDs, r.RouteID)
			}
		}
	}
	if len(matchedRouteIDs) > 0 {
		var pricingItems []models.QuotationPricingItem
		if err := s.dbInstance.DB.WithContext(ctx).
			Where("route_id IN ?", matchedRouteIDs).
			Order("sort_order ASC, item_id ASC").
			Find(&pricingItems).Error; err != nil {
			log.Printf("[ERROR] failed to fetch matched route pricing items: %v", err)
			return nil, nil, "", false, nil, fmt.Errorf("failed to fetch matched route pricing items: %w", err)
		}
		for _, item := range pricingItems {
			if r, ok := matchedRoutesByID[item.RouteID]; ok && r != nil {
				r.PricingItems = append(r.PricingItems, item)
			}
		}
	}

	hasIDR := false
	hasUSD := false

currencyScanLoop:
	for _, act := range activities {
		categoryNormalized := strings.ToLower(strings.TrimSpace(act.Category))
		isBankNotes := categoryNormalized == "bank notes" || strings.Contains(categoryNormalized, "bank note")

		weightNet := act.WeightNetto
		weightGross := act.WeightGross
		if act.UoM != nil && (*act.UoM == models.ActivityUoMGram || strings.EqualFold(string(*act.UoM), "gram")) {
			weightNet /= 1000.0
			weightGross /= 1000.0
		}
		chargeableWeight := computeChargeableWeight(client, weightNet, weightGross, act.Shipment)

		matchedRoute := matchedRouteMap[act.ID]
		if matchedRoute != nil {
			for _, item := range matchedRoute.PricingItems {
				wForCalc := getEffectiveWeightForPerKg(item, matchedRoute.PricingItems, chargeableWeight)
				if item.MinValueTier != nil && *item.MinValueTier > 0 && wForCalc < *item.MinValueTier {
					continue
				}
				if item.MaxValueTier != nil && *item.MaxValueTier > 0 && wForCalc >= *item.MaxValueTier {
					continue
				}
				if item.ChargeDenom == models.ChargeDenomIDR {
					hasIDR = true
				} else if item.ChargeDenom == models.ChargeDenomUSD {
					hasUSD = true
				}
				// Bank Notes is forced to IDR only if there is a charge name containing "insurance"
				if isBankNotes && strings.Contains(strings.ToLower(item.ChargeName), "insurance") {
					hasIDR = true
				}
				if hasIDR && hasUSD {
					break currencyScanLoop
				}
			}
		}
		if hasIDR && hasUSD {
			break currencyScanLoop
		}
	}

	activeCurrency := "USD"
	if hasIDR {
		activeCurrency = "IDR"
	}

	needExchangeRate := hasUSD
	if !needExchangeRate {
		for _, act := range activities {
			catNorm := strings.ToLower(strings.TrimSpace(act.Category))
			isActBankNotes := catNorm == "bank notes" || strings.Contains(catNorm, "bank note")
			if isActBankNotes {
				matchedRoute := matchedRouteMap[act.ID]
				if matchedRoute != nil {
					for _, item := range matchedRoute.PricingItems {
						if strings.Contains(strings.ToLower(item.ChargeName), "insurance") {
							needExchangeRate = true
							break
						}
					}
				}
				if needExchangeRate {
					break
				}
			}
		}
	}
	if !needExchangeRate && hasIDR {
		for _, r := range matchedRouteMap {
			if r != nil {
				for _, item := range r.PricingItems {
					if item.IsPercentage() && (item.ChargeMatrix == models.ChargeMatrixPerShipment || item.ChargeMatrix == models.ChargeMatrixPerVaulting || item.ChargeMatrix == models.ChargeMatrixPerDay) {
						needExchangeRate = true
						break
					}
				}
			}
			if needExchangeRate {
				break
			}
		}
	}

	distinctDates := make([]time.Time, 0)
	dateSet := make(map[string]bool)
	for _, act := range activities {
		targetDate := act.StartDate
		if targetDate == nil {
			targetDate = act.DueDate
		}
		if targetDate != nil {
			dateKey := targetDate.Format("2006-01-02")
			if !dateSet[dateKey] {
				dateSet[dateKey] = true
				distinctDates = append(distinctDates, *targetDate)
			}
		}
	}

	if needExchangeRate && len(distinctDates) > 0 {
		clientKurs := models.KursKMK
		if client != nil && client.Kurs != "" {
			clientKurs = client.Kurs
		}
		kursLower := strings.ToLower(string(clientKurs))
		if kursLower == string(models.KursKMK) || kursLower == string(models.KursJisdor) {
			// Synchronously prefetch missing rates with a bounded timeout (up to 35s) so the proforma
			// calculation immediately has all scraped rates from Bank Indonesia / KMK without timing out.
			// If already cached in DB, PrefetchRates returns in < 1ms.
			prefetchCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
			prefetchErr := s.exchangeRateService.PrefetchRates(prefetchCtx, clientKurs, distinctDates)
			cancel()
			if prefetchErr != nil && (errors.Is(prefetchErr, context.DeadlineExceeded) || errors.Is(prefetchErr, context.Canceled) || ctx.Err() != nil) {
				return nil, nil, "", false, expiredWarnings, prefetchErr
			}
		}
	}

	return matchedRouteMap, expiredRouteMap, activeCurrency, needExchangeRate, expiredWarnings, nil
}

// expiredRouteMeta stores metadata for activities that matched an expired quotation route.
type expiredRouteMeta struct {
	RouteID     uint
	QuotationID uint
	QuotationNo string
	ValidityStr string
	Warning     string
}

var testRouteMatcherHook func(
	ctx context.Context,
	quotations []models.Quotation,
	activities []models.Activity,
	client *models.Client,
	routesByID map[uint]*models.QuotationRoute,
) (map[uint]*models.QuotationRoute, map[uint]*expiredRouteMeta, []string)

type routeMatchRow struct {
	ActivityID     uint  `gorm:"column:activity_id"`
	MatchedRouteID *uint `gorm:"column:matched_route_id"`
}

// isActivityWithinQuotationDateRange checks if an activity's start date (fallback due date)
// falls within the quotation's accepted_date ~ validity_date window.
// If status is 'Accepted' and validity_date is null, accepted_date is not binding.
func isActivityWithinQuotationDateRange(act models.Activity, q models.Quotation) bool {
	if strings.EqualFold(q.Status, models.QuotationStatusAccepted) && (q.ValidityDate == nil || q.ValidityDate.IsZero()) {
		return true
	}

	actDate := act.StartDate
	if actDate == nil {
		actDate = act.DueDate
	}
	if actDate == nil {
		return true // If activity has no date, treat as matchable
	}
	actDay := actDate.Format("2006-01-02")

	if q.AcceptedDate != nil {
		acceptedDay := q.AcceptedDate.Format("2006-01-02")
		if actDay < acceptedDay {
			return false
		}
	}

	if q.ValidityDate != nil && !q.ValidityDate.IsZero() {
		validityDay := q.ValidityDate.String()
		if len(validityDay) >= 10 {
			validityDay = validityDay[:10]
			if actDay > validityDay {
				return false
			}
		}
	}

	return true
}

// sortQuotationsByAcceptedDateDesc sorts quotations prioritizing latest accepted_date (DESC NULLS LAST),
// and highest quotation_id as tie-breaker.
func sortQuotationsByAcceptedDateDesc(quotations []models.Quotation) []models.Quotation {
	if len(quotations) <= 1 {
		return quotations
	}
	sorted := make([]models.Quotation, len(quotations))
	copy(sorted, quotations)
	sort.SliceStable(sorted, func(i, j int) bool {
		q1 := &sorted[i]
		q2 := &sorted[j]

		var t1, t2 time.Time
		if q1.AcceptedDate != nil {
			t1 = *q1.AcceptedDate
		}
		if q2.AcceptedDate != nil {
			t2 = *q2.AcceptedDate
		}
		if !t1.Equal(t2) {
			if !t1.IsZero() && !t2.IsZero() {
				return t1.After(t2)
			}
			return !t1.IsZero() // non-zero accepted_date takes precedence over zero/nil
		}
		return q1.QuotationID > q2.QuotationID
	})
	return sorted
}

// matchActivitiesWithQuotationRoutes resolves the matched quotation route for each activity.
// Centralizes route matching in PostgreSQL via match_quotation_routes_by_activity_ids (Single Source of Truth).
func (s *proformaServiceImpl) matchActivitiesWithQuotationRoutes(
	ctx context.Context,
	quotations []models.Quotation,
	activities []models.Activity,
	client *models.Client,
) (map[uint]*models.QuotationRoute, map[uint]*expiredRouteMeta, []string) {
	matchedMap := make(map[uint]*models.QuotationRoute, len(activities))
	expiredMap := make(map[uint]*expiredRouteMeta)
	var warnings []string
	if len(activities) == 0 || len(quotations) == 0 {
		return matchedMap, expiredMap, warnings
	}

	quotations = sortQuotationsByAcceptedDateDesc(quotations)

	routesByID := make(map[uint]*models.QuotationRoute)
	quotationByRouteID := make(map[uint]*models.Quotation)
	for i := range quotations {
		for j := range quotations[i].Routes {
			r := &quotations[i].Routes[j]
			routesByID[r.RouteID] = r
			quotationByRouteID[r.RouteID] = &quotations[i]
		}
	}
	if len(routesByID) == 0 {
		return matchedMap, expiredMap, warnings
	}

	// In SQLite unit tests (proforma_sqlite_matcher_test.go), allow test mock matcher
	if testRouteMatcherHook != nil && s.dbInstance != nil && s.dbInstance.DB != nil && s.dbInstance.DB.Name() == "sqlite" {
		return testRouteMatcherHook(ctx, quotations, activities, client, routesByID)
	}

	// Phase 1: Normal route matching strictly within accepted_date ~ validity_date window
	for _, q := range quotations {
		if q.QuotationID == 0 {
			continue
		}
		// Only include activities that match this quotation's commodity, date range, and are not yet matched
		var matchedActIDs []int64
		for _, act := range activities {
			if matchedMap[act.ID] == nil && isCommodityMatch(q.Commodity, act.Category) && isActivityWithinQuotationDateRange(act, q) {
				matchedActIDs = append(matchedActIDs, int64(act.ID))
			}
		}
		if len(matchedActIDs) == 0 {
			continue
		}
		actIDsStr := formatBigintArray(matchedActIDs)

		var rows []routeMatchRow
		if err := s.dbInstance.DB.WithContext(ctx).Raw(
			"SELECT activity_id, matched_route_id FROM match_quotation_routes_by_activity_ids(?, ?::BIGINT[], FALSE)",
			q.QuotationID, actIDsStr,
		).Scan(&rows).Error; err != nil {
			log.Printf("[ERROR] match_quotation_routes_by_activity_ids failed for quotation %d: %v", q.QuotationID, err)
		} else {
			for _, r := range rows {
				if r.MatchedRouteID != nil && matchedMap[r.ActivityID] == nil {
					if matchedR, ok := routesByID[*r.MatchedRouteID]; ok {
						matchedMap[r.ActivityID] = matchedR
					}
				}
			}
		}
	}

	// Phase 2: For activities that did not match any active date quotation, search for matching From - To route in expired quotations
	var unmatchedActIDs []int64
	unmatchedActMap := make(map[uint]models.Activity)
	for _, act := range activities {
		if matchedMap[act.ID] == nil {
			unmatchedActIDs = append(unmatchedActIDs, int64(act.ID))
			unmatchedActMap[act.ID] = act
		}
	}

	if len(unmatchedActIDs) > 0 {
		for _, q := range quotations {
			if q.QuotationID == 0 {
				continue
			}
			var candidateActIDs []int64
			for _, actID := range unmatchedActIDs {
				if matchedMap[uint(actID)] == nil {
					act := unmatchedActMap[uint(actID)]
					if isCommodityMatch(q.Commodity, act.Category) {
						candidateActIDs = append(candidateActIDs, actID)
					}
				}
			}
			if len(candidateActIDs) == 0 {
				continue
			}
			candIDsStr := formatBigintArray(candidateActIDs)

			var rows []routeMatchRow
			if err := s.dbInstance.DB.WithContext(ctx).Raw(
				"SELECT activity_id, matched_route_id FROM match_quotation_routes_by_activity_ids(?, ?::BIGINT[], TRUE)",
				q.QuotationID, candIDsStr,
			).Scan(&rows).Error; err == nil {
				for _, r := range rows {
					if r.MatchedRouteID != nil && matchedMap[r.ActivityID] == nil {
						if matchedR, ok := routesByID[*r.MatchedRouteID]; ok {
							matchedMap[r.ActivityID] = matchedR
							act := unmatchedActMap[r.ActivityID]

							actDate := act.StartDate
							if actDate == nil {
								actDate = act.DueDate
							}
							actDay := ""
							if actDate != nil {
								actDay = actDate.Format("2006-01-02")
							}

							validityStr := "no validity date"
							validityDay := ""
							if q.ValidityDate != nil && !q.ValidityDate.IsZero() {
								validityStr = q.ValidityDate.String()
								if len(validityStr) >= 10 {
									validityDay = validityStr[:10]
								}
							}

							isExpired := models.IsExpiredQuotationStatus(q.Status) || models.IsArchivedQuotationStatus(q.Status)
							if !isExpired && validityDay != "" && actDay != "" && actDay > validityDay {
								isExpired = true
							}

							// PENDING: maybe need move to pl/sql match_quotation_routes_by_activity_ids
							// accepted_date : actDay < acceptedDay
							// if !isExpired && q.AcceptedDate != nil && !q.AcceptedDate.IsZero() && actDay != "" {
							// 	acceptedDay := q.AcceptedDate.Format("2006-01-02")
							// 	if actDay < acceptedDay {
							// 		isExpired = true
							// 	}
							// }

							if isExpired {
								warnMsg := fmt.Sprintf("Activity %s (%s -> %s): Quotation %s has expired (Validity: %s). Pricing is displayed for reference only; cannot be selected for invoice.", act.InstructionNo, act.FromLocation, act.ToLocation, q.QuotationNo, validityStr)
								expiredMap[r.ActivityID] = &expiredRouteMeta{
									RouteID:     matchedR.RouteID,
									QuotationID: q.QuotationID,
									QuotationNo: q.QuotationNo,
									ValidityStr: validityStr,
									Warning:     warnMsg,
								}
								warnings = append(warnings, warnMsg)
							}
						}
					}
				}
			}
		}
	}

	return matchedMap, expiredMap, warnings
}

// isCommodityMatch checks if quotation commodity array matches the activity category.
// Enforces strict exact match (case-insensitive & trimmed), auto comma/semicolon/slash separation, and Bank Notes/Valas aliases.
func isCommodityMatch(qCommodity models.StringArray, actCategory string) bool {
	a := strings.ToLower(strings.TrimSpace(actCategory))
	if a == "" {
		return true
	}
	if len(qCommodity) == 0 {
		return false
	}
	isBankNotes := func(s string) bool {
		return s == "valas" || s == "bank notes" || s == "bank note" || s == "cash"
	}

	splitParts := func(s string) []string {
		var res []string
		for _, part := range strings.Split(strings.ReplaceAll(s, ";", ","), ",") {
			p := strings.TrimSpace(part)
			if p != "" {
				res = append(res, p)
			}
		}
		return res
	}

	aParts := splitParts(a)
	qParts := make([]string, 0, len(qCommodity))
	for _, item := range qCommodity {
		qLower := strings.ToLower(strings.TrimSpace(item))
		if qLower == "" {
			continue
		}
		if qLower == a || (isBankNotes(qLower) && isBankNotes(a)) {
			return true
		}
		qParts = append(qParts, splitParts(qLower)...)
	}

	for _, qp := range qParts {
		if qp == a || (isBankNotes(qp) && isBankNotes(a)) {
			return true
		}
		for _, ap := range aParts {
			if qp == ap || (isBankNotes(qp) && isBankNotes(ap)) {
				return true
			}
		}
		// Slash separation if not whole match (e.g. "Gold / Silver", preserving "bag / pouch")
		if strings.Contains(qp, "/") && qp != "bag / pouch" {
			for _, sub := range strings.Split(qp, "/") {
				sub = strings.TrimSpace(sub)
				if sub != "" {
					if sub == a || (isBankNotes(sub) && isBankNotes(a)) {
						return true
					}
					for _, ap := range aParts {
						if sub == ap || (isBankNotes(sub) && isBankNotes(ap)) {
							return true
						}
					}
				}
			}
		}
	}

	return false
}

func formatBigintArray(ids []int64) string {
	if len(ids) == 0 {
		return "{}"
	}
	var sb strings.Builder
	sb.WriteByte('{')
	for i, id := range ids {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.FormatInt(id, 10))
	}
	sb.WriteByte('}')
	return sb.String()
}

func findActivityDateBounds(activities []models.Activity) (*time.Time, *time.Time) {
	var minDate, maxDate *time.Time
	for _, act := range activities {
		d := act.StartDate
		if d == nil {
			d = act.DueDate
		}
		if d != nil {
			if minDate == nil || d.Before(*minDate) {
				t := *d
				minDate = &t
			}
			if maxDate == nil || d.After(*maxDate) {
				t := *d
				maxDate = &t
			}
		}
	}
	return minDate, maxDate
}

// isGoldOrSilver returns true if commodity starts with Gold or Silver (case-insensitive).
func isGoldOrSilver(commodity string) bool {
	cLower := strings.ToLower(strings.TrimSpace(commodity))
	return strings.HasPrefix(cLower, "gold") || strings.HasPrefix(cLower, "silver")
}

// calculateVirtualBaseGroups pre-evaluates metric snapshots per activity and consolidates virtual base charge groups.
func (s *proformaServiceImpl) calculateVirtualBaseGroups(
	ctx context.Context,
	client *models.Client,
	activities []models.Activity,
	matchedRouteMap map[uint]*models.QuotationRoute,
	expiredRouteMap map[uint]*expiredRouteMeta,
	activeCurrency string,
	needExchangeRate bool,
	defaultFallbackExchangeRate float64,
	holidayMap map[int]struct{},
	viewMode string,
	shipmentOpt ...string,
) ([]activityPreCalc, map[string]*virtualBaseGroup, []string) {
	shipment := string(models.ShipmentDomestic)
	if len(shipmentOpt) > 0 && strings.TrimSpace(shipmentOpt[0]) != "" {
		shipment = shipmentOpt[0]
	}
	clientCfg := resolveClientShipment(client, shipment)
	warnings := make([]string, 0)
	preCalcs := make([]activityPreCalc, len(activities))
	groupMap := make(map[string]*virtualBaseGroup)

	for i, act := range activities {
		exchangeRate := defaultFallbackExchangeRate
		actRateDate := act.StartDate
		if actRateDate == nil {
			actRateDate = act.DueDate
		}
		if needExchangeRate && client != nil {
			kursLower := strings.ToLower(string(client.Kurs))
			if kursLower == string(models.KursKMK) || kursLower == string(models.KursJisdor) {
				rateObj, err := s.exchangeRateService.GetRate(ctx, client.Kurs, "USD", actRateDate)
				if err == nil && rateObj != nil && rateObj.Rate > 0 {
					exchangeRate = rateObj.Rate
				} else {
					dateStr := "unknown date"
					if actRateDate != nil {
						dateStr = actRateDate.Format("2006-01-02")
					}
					warnings = append(warnings, fmt.Sprintf("Instruction %s: Kurs %s untuk tanggal %s tidak ditemukan di database. Menggunakan kurs fallback Rp %.2f.",
						act.InstructionNo, strings.ToUpper(string(client.Kurs)), dateStr, exchangeRate))
				}
			}
		}

		weightNet := act.WeightNetto
		weightGross := act.WeightGross
		if act.UoM != nil && (*act.UoM == models.ActivityUoMGram || strings.EqualFold(string(*act.UoM), "gram")) {
			weightNet /= 1000.0
			weightGross /= 1000.0
		}
		chargeableWeight := computeChargeableWeight(client, weightNet, weightGross, act.Shipment)
		weightNet = roundUpDecimals(weightNet, 3)
		weightGross = roundUpDecimals(weightGross, 3)

		categoryNormalized := strings.ToLower(strings.TrimSpace(act.Category))
		isBankNotes := categoryNormalized == "bank notes" || strings.Contains(categoryNormalized, "bank note")

		clientKurs := models.KursKMK
		if client != nil && client.Kurs != "" {
			clientKurs = client.Kurs
		}

		isIDRView := strings.EqualFold(viewMode, "idr") || ((viewMode == "" || strings.EqualFold(viewMode, "both")) && activeCurrency == "IDR")

		var value float64
		if activeCurrency == "USD" {
			if isBankNotes && act.ValueUSD == 0 && act.CurAmount != "" {
				value = s.getActivityValueUSD(ctx, &act, isBankNotes, exchangeRate, clientKurs, actRateDate)
			} else {
				value = act.ValueUSD
			}
		} else {
			if isBankNotes {
				curLines := parseCurAmountLines(act.CurAmount)
				var totalValIDR float64
				for _, cl := range curLines {
					if strings.EqualFold(cl.CurrencyCode, "IDR") {
						totalValIDR += cl.Amount
					} else {
						exRate, err := s.exchangeRateService.GetRate(ctx, clientKurs, cl.CurrencyCode, actRateDate)
						if err == nil && exRate != nil && exRate.Rate > 0 {
							totalValIDR += cl.Amount * exRate.Rate
						} else {
							totalValIDR += cl.Amount * exchangeRate
						}
					}
				}
				if totalValIDR == 0 && act.ValueUSD > 0 {
					totalValIDR = math.Round(act.ValueUSD * exchangeRate)
				}
				value = totalValIDR
			} else {
				curLines := parseCurAmountLines(act.CurAmount)
				isGoldSilver := isGoldOrSilver(act.Category)
				if isGoldSilver && isIDRView && len(curLines) == 1 && strings.EqualFold(curLines[0].CurrencyCode, "USD") {
					// Single-line USD in cur_amount for Gold/Silver in IDR view mode: ignore currency, treat as IDR directly
					value = curLines[0].Amount
				} else if act.CurAmount != "" && strings.Contains(strings.ToUpper(act.CurAmount), "IDR") {
					var idrSum float64
					for _, cl := range curLines {
						if strings.EqualFold(cl.CurrencyCode, "IDR") {
							idrSum += cl.Amount
						}
					}
					if idrSum > 0 {
						value = idrSum
					} else {
						value = math.Round(act.ValueUSD * exchangeRate)
					}
				} else {
					value = math.Round(act.ValueUSD * exchangeRate)
				}
			}
		}

		matchedRoute := matchedRouteMap[act.ID]

		fromLocClean := strings.TrimSpace(act.FromLocation)
		toLocClean := strings.TrimSpace(act.ToLocation)
		hasCombine := clientCfg != nil && clientCfg.InstCombine != nil && (*clientCfg.InstCombine == models.InstCombineSplitFlat || *clientCfg.InstCombine == models.InstCombineBaseAdditional)
		canGroup := hasCombine && fromLocClean != "" && toLocClean != "" && act.StartDate != nil && act.DueDate != nil && matchedRoute != nil

		groupKey := ""
		if canGroup {
			clientKey := ""
			if act.QuotationClientID != nil && *act.QuotationClientID > 0 {
				clientKey = fmt.Sprintf("ID:%d", *act.QuotationClientID)
			} else if act.ClientID != nil && *act.ClientID > 0 {
				clientKey = fmt.Sprintf("ID:%d", *act.ClientID)
			} else {
				clientKey = "NAME:" + strings.ToLower(strings.TrimSpace(act.Client))
			}
			startStr := act.StartDate.Format("2006-01-02")
			dueStr := act.DueDate.Format("2006-01-02")
			fromKey := strings.ToLower(fromLocClean)
			toKey := strings.ToLower(toLocClean)
			routeKey := fmt.Sprintf("%d:%s", matchedRoute.RouteID, strings.ToLower(strings.TrimSpace(matchedRoute.RouteName)))
			groupKey = fmt.Sprintf("%s|%s|%s|%s|%s|%s", clientKey, startStr, dueStr, fromKey, toKey, routeKey)

			grp, exists := groupMap[groupKey]
			if !exists {
				grp = &virtualBaseGroup{
					key:               groupKey,
					combineMode:       *clientCfg.InstCombine,
					startDate:         act.StartDate,
					dueDate:           act.DueDate,
					matchedRoute:      matchedRoute,
					exchangeRate:      exchangeRate,
					matchedPricingIdx: -1,
					activityIndices:   make([]int, 0, 4),
				}
				groupMap[groupKey] = grp
			}
			grp.count++
			grp.totalWeightNet += weightNet
			grp.totalWeightGross += weightGross
			rate := 32.151
			if clientCfg != nil && clientCfg.TroyounceRate != nil && *clientCfg.TroyounceRate > 0 {
				rate = *clientCfg.TroyounceRate
			}
			grp.totalTroyOunce += roundUpDecimals(weightNet*rate, 2)
			grp.totalValue += value
			grp.totalValueUSD += act.ValueUSD
			grp.activityIndices = append(grp.activityIndices, i)
		}

		var isExp bool
		var expWarn string
		if exp, ok := expiredRouteMap[act.ID]; ok && exp != nil {
			isExp = true
			expWarn = exp.Warning
		}

		preCalcs[i] = activityPreCalc{
			activity:         act,
			exchangeRate:     exchangeRate,
			actRateDate:      actRateDate,
			weightNet:        weightNet,
			weightGross:      weightGross,
			chargeableWeight: chargeableWeight,
			isBankNotes:      isBankNotes,
			value:            value,
			matchedRoute:     matchedRoute,
			canGroup:         canGroup,
			groupKey:         groupKey,
			isExpiredRoute:   isExp,
			expiredWarning:   expWarn,
		}
	}

	for _, grp := range groupMap {
		if grp.count <= 1 || grp.matchedRoute == nil {
			continue
		}

		grp.totalChargeableW = computeChargeableWeight(client, grp.totalWeightNet, grp.totalWeightGross, shipment)

		// Sort activity indices in the group by InstructionNo ASC, then ID ASC
		sort.SliceStable(grp.activityIndices, func(a, b int) bool {
			actA := preCalcs[grp.activityIndices[a]].activity
			actB := preCalcs[grp.activityIndices[b]].activity
			if actA.InstructionNo != actB.InstructionNo {
				return actA.InstructionNo < actB.InstructionNo
			}
			return actA.ID < actB.ID
		})

		firstActIdx := grp.activityIndices[0]
		firstAct := preCalcs[firstActIdx]

		if grp.combineMode == models.InstCombineSplitFlat {
			for idx, item := range grp.matchedRoute.PricingItems {
				cNameLower := strings.ToLower(strings.TrimSpace(item.ChargeName))
				isIns := strings.Contains(cNameLower, "insurance") || strings.Contains(cNameLower, "asuransi") || item.IsPercentage()
				if (strings.Contains(cNameLower, "base") || cNameLower == "charge" || item.ChargeMatrix == models.ChargeMatrixPerShipment) && !isIns {
					matches, bRate := calculatePricingItem(item, grp.totalChargeableW, grp.totalValue, 0, 0, grp.startDate, grp.dueDate, holidayMap, grp.matchedRoute.PricingItems)
					if matches {
						var bCharge float64
						if item.IsPercentage() {
							if activeCurrency == "USD" {
								bCharge = math.Round(bRate*100.0) / 100.0
							} else {
								bCharge = math.Round(bRate)
							}
						} else {
							if activeCurrency == "IDR" {
								if item.ChargeDenom == models.ChargeDenomUSD {
									bCharge = math.Round(bRate * grp.exchangeRate)
								} else {
									bCharge = math.Round(bRate)
								}
							} else {
								if item.ChargeDenom == models.ChargeDenomIDR && grp.exchangeRate > 0 {
									bCharge = math.Round((bRate/grp.exchangeRate)*100.0) / 100.0
								} else {
									bCharge = math.Round(bRate*100.0) / 100.0
								}
							}
						}

						grp.groupBaseCharge = bCharge
						grp.matchedPricingIdx = idx
						itemCopy := item
						grp.matchedPricingItem = &itemCopy

						allocated := bCharge / float64(grp.count)
						if activeCurrency == "IDR" {
							grp.allocatedBaseCharge = math.Round(allocated)
						} else {
							grp.allocatedBaseCharge = math.Round(allocated*100.0) / 100.0
						}

						for _, actIdx := range grp.activityIndices {
							preCalcs[actIdx].allocatedBaseCharge = grp.allocatedBaseCharge
						}
						break
					}
				}
			}
		} else if grp.combineMode == models.InstCombineBaseAdditional {
			// Find Base Charge item: evaluate against first instruction (or group total if first alone didn't match)
			for idx, item := range grp.matchedRoute.PricingItems {
				cNameLower := strings.ToLower(strings.TrimSpace(item.ChargeName))
				isIns := strings.Contains(cNameLower, "insurance") || strings.Contains(cNameLower, "asuransi") || item.IsPercentage()
				if (strings.Contains(cNameLower, "base") || cNameLower == "charge" || item.ChargeMatrix == models.ChargeMatrixPerShipment) && !isIns {
					matches, bRate := calculatePricingItem(item, firstAct.chargeableWeight, firstAct.value, 0, 0, grp.startDate, grp.dueDate, holidayMap, grp.matchedRoute.PricingItems)
					if !matches {
						matches, bRate = calculatePricingItem(item, grp.totalChargeableW, grp.totalValue, 0, 0, grp.startDate, grp.dueDate, holidayMap, grp.matchedRoute.PricingItems)
					}
					if matches {
						var bCharge float64
						if item.IsPercentage() {
							if activeCurrency == "USD" {
								bCharge = math.Round(bRate*100.0) / 100.0
							} else {
								bCharge = math.Round(bRate)
							}
						} else {
							if activeCurrency == "IDR" {
								if item.ChargeDenom == models.ChargeDenomUSD {
									bCharge = math.Round(bRate * grp.exchangeRate)
								} else {
									bCharge = math.Round(bRate)
								}
							} else {
								if item.ChargeDenom == models.ChargeDenomIDR && grp.exchangeRate > 0 {
									bCharge = math.Round((bRate/grp.exchangeRate)*100.0) / 100.0
								} else {
									bCharge = math.Round(bRate*100.0) / 100.0
								}
							}
						}

						grp.groupBaseCharge = bCharge
						grp.matchedPricingIdx = idx
						itemCopy := item
						grp.matchedPricingItem = &itemCopy

						// Base charge goes 100% to earliest instruction (firstActIdx)
						preCalcs[firstActIdx].allocatedBaseCharge = bCharge
						preCalcs[firstActIdx].isFirstInGroup = true

						for _, actIdx := range grp.activityIndices[1:] {
							preCalcs[actIdx].allocatedBaseCharge = 0.0
							preCalcs[actIdx].isFirstInGroup = false
						}
						break
					}
				}
			}

			// Determine base tier quota for per_additional_kg
			var baseTierQuota float64
			for _, item := range grp.matchedRoute.PricingItems {
				if item.ChargeMatrix == models.ChargeMatrixPerAdditionalKg {
					if item.MinValueTier != nil && *item.MinValueTier > 0 {
						baseTierQuota = *item.MinValueTier
					}
					break
				}
			}
			if baseTierQuota == 0 && grp.matchedPricingItem != nil && grp.matchedPricingItem.MaxValueTier != nil && *grp.matchedPricingItem.MaxValueTier > 0 {
				baseTierQuota = *grp.matchedPricingItem.MaxValueTier
			}

			// Sequentially absorb base tier quota across instructions sorted by InstructionNo ASC
			remainingQuota := baseTierQuota
			for _, actIdx := range grp.activityIndices {
				pre := &preCalcs[actIdx]
				pre.isGroupedBaseAdditional = true
				w := pre.chargeableWeight
				if remainingQuota > 0 {
					absorbed := math.Min(w, remainingQuota)
					remainingQuota -= absorbed
					wDec := 3
					if clientCfg != nil && clientCfg.WeightType == models.WeightTroyounce {
						wDec = 2
					}
					pre.billableAdditionalKg = roundUpDecimals(w-absorbed, wDec)
				} else {
					pre.billableAdditionalKg = w
				}
			}
		}
	}

	return preCalcs, groupMap, warnings
}

// getActivityValueUSD resolves the cargo value in USD.
// For Bank Notes, it converts cur_amount lines to USD.
// For other commodities, it uses act.ValueUSD (or converts IDR cur_amount to USD if ValueUSD is 0).
func (s *proformaServiceImpl) getActivityValueUSD(
	ctx context.Context,
	act *models.Activity,
	isBankNotes bool,
	usdExchangeRate float64,
	clientKurs models.KursType,
	actRateDate *time.Time,
) float64 {
	if isBankNotes {
		curLines := parseCurAmountLines(act.CurAmount)
		if len(curLines) > 0 {
			var totalUSD float64
			for _, cl := range curLines {
				if strings.EqualFold(cl.CurrencyCode, "USD") {
					totalUSD += cl.Amount
				} else if strings.EqualFold(cl.CurrencyCode, "IDR") {
					if usdExchangeRate > 0 {
						totalUSD += cl.Amount / usdExchangeRate
					}
				} else {
					exRate, err := s.exchangeRateService.GetRate(ctx, clientKurs, cl.CurrencyCode, actRateDate)
					if err == nil && exRate != nil && exRate.Rate > 0 && usdExchangeRate > 0 {
						totalUSD += (cl.Amount * exRate.Rate) / usdExchangeRate
					} else {
						totalUSD += cl.Amount
					}
				}
			}
			if totalUSD > 0 {
				return totalUSD
			}
		}
	}

	if act.ValueUSD > 0 {
		return act.ValueUSD
	}

	if act.CurAmount != "" && usdExchangeRate > 0 {
		curLines := parseCurAmountLines(act.CurAmount)
		isGoldSilver := isGoldOrSilver(act.Category)
		if isGoldSilver && len(curLines) == 1 && strings.EqualFold(curLines[0].CurrencyCode, "USD") {
			return curLines[0].Amount / usdExchangeRate
		}
		for _, cl := range curLines {
			if strings.EqualFold(cl.CurrencyCode, "USD") {
				return cl.Amount
			} else if strings.EqualFold(cl.CurrencyCode, "IDR") {
				return cl.Amount / usdExchangeRate
			}
		}
	}

	return 0.0
}

// resolvePerDayPercentageValue extracts the nominal value from act.CurAmount (or act.ValueUSD)
// prioritizing viewMode (USD vs IDR), and converting with clientKurs / exchange rate if needed.
func (s *proformaServiceImpl) resolvePerDayPercentageValue(
	ctx context.Context,
	act *models.Activity,
	viewMode string,
	activeCurrency string,
	clientKurs models.KursType,
	actRateDate *time.Time,
	usdExchangeRate float64,
) float64 {
	targetCurrency := "IDR"
	vmLower := strings.ToLower(strings.TrimSpace(viewMode))
	if vmLower == "usd" {
		targetCurrency = "USD"
	} else if vmLower == "idr" {
		targetCurrency = "IDR"
	} else if strings.EqualFold(activeCurrency, "USD") {
		targetCurrency = "USD"
	}

	curLines := parseCurAmountLines(act.CurAmount)

	// Resolve exchange rate for USD <-> IDR conversion
	exRate := usdExchangeRate
	if clientKurs != "" {
		if r, err := s.exchangeRateService.GetRate(ctx, clientKurs, "USD", actRateDate); err == nil && r != nil && r.Rate > 0 {
			exRate = r.Rate
		}
	}

	isGoldSilver := isGoldOrSilver(act.Category)
	isSingleLineUSD := len(curLines) == 1 && strings.EqualFold(curLines[0].CurrencyCode, "USD")

	if isGoldSilver && isSingleLineUSD {
		if targetCurrency == "IDR" {
			// Single-line USD in cur_amount for Gold/Silver in IDR view: ignore currency, take raw number as IDR
			return curLines[0].Amount
		} else {
			// In USD view, convert the IDR number to USD
			if exRate <= 0 {
				return 0
			}
			return curLines[0].Amount / exRate
		}
	}

	if targetCurrency == "USD" {
		for _, cl := range curLines {
			if strings.EqualFold(cl.CurrencyCode, "USD") && cl.Amount > 0 {
				return cl.Amount
			}
		}
		for _, cl := range curLines {
			if strings.EqualFold(cl.CurrencyCode, "IDR") && cl.Amount > 0 {
				return cl.Amount / exRate
			}
		}
		for _, cl := range curLines {
			if cl.Amount > 0 {
				if r, err := s.exchangeRateService.GetRate(ctx, clientKurs, cl.CurrencyCode, actRateDate); err == nil && r != nil && r.Rate > 0 {
					return (cl.Amount * r.Rate) / exRate
				}
			}
		}
		if act.ValueUSD > 0 {
			return act.ValueUSD
		}
	} else {
		// targetCurrency == "IDR"
		for _, cl := range curLines {
			if strings.EqualFold(cl.CurrencyCode, "IDR") && cl.Amount > 0 {
				return cl.Amount
			}
		}
		for _, cl := range curLines {
			if strings.EqualFold(cl.CurrencyCode, "USD") && cl.Amount > 0 {
				return cl.Amount * exRate
			}
		}
		for _, cl := range curLines {
			if cl.Amount > 0 {
				if r, err := s.exchangeRateService.GetRate(ctx, clientKurs, cl.CurrencyCode, actRateDate); err == nil && r != nil && r.Rate > 0 {
					return cl.Amount * r.Rate
				}
			}
		}
		if act.ValueUSD > 0 {
			return act.ValueUSD * exRate
		}
	}

	return 0.0
}

// buildActivityRows evaluates quotation pricing items across activities and generates detailed rows and insurance details.
func (s *proformaServiceImpl) buildActivityRows(
	ctx context.Context,
	client *models.Client,
	preCalcs []activityPreCalc,
	groupMap map[string]*virtualBaseGroup,
	activeCurrency string,
	holidayMap map[int]struct{},
	initialWarnings []string,
	viewModeOpt ...string,
) ([]models.ProformaActivityRow, []string, map[string]models.ProformaChargeColumn, []string, error) {
	viewMode := ""
	if len(viewModeOpt) > 0 {
		viewMode = viewModeOpt[0]
	}
	shipment := string(models.ShipmentDomestic)
	if len(viewModeOpt) > 1 && strings.TrimSpace(viewModeOpt[1]) != "" {
		shipment = viewModeOpt[1]
	}
	clientCfg := resolveClientShipment(client, shipment)
	warnings := initialWarnings
	chargeColumnMap := make(map[string]models.ProformaChargeColumn)
	chargeColumnOrder := make([]string, 0, 16)
	rows := make([]models.ProformaActivityRow, 0, len(preCalcs))

	// Track unique_trip_commodity_precedence clients and trip deduplication:
	// 1. Hand Carried:
	//    - Opening Charge: same (clientID, FromLocation, StartDate) -> only 1 Opening Charge
	//    - Closing Charge: same (clientID, ToLocation, DueDate) -> only 1 Closing Charge
	//    - Cross-month boundary: if StartDate already had an activity in prior period, Opening Charge is 0.
	// 2. Air Cargo:
	//    - Commodity Precedence: same (clientID, FromLocation, ToLocation, StartDate, DueDate) ->
	//      Sort by commodity precedence (id ASC from commodities table, e.g. Gold/Gold Coin < Silver).
	//      Only the earliest/highest precedence activity in the group retains Base Charge.
	//      All subsequent activities in the group get Base Charge = 0.
	uniqueTripClients := make(map[uint]bool)
	if client != nil && clientCfg != nil && clientCfg.InstCombine != nil && *clientCfg.InstCombine == models.InstCombineUniqueTripCommodityPrecedence {
		uniqueTripClients[client.ClientID] = true
	} else {
		var cIDs []uint
		seenCIDs := make(map[uint]bool)
		for _, pre := range preCalcs {
			cid := uint(0)
			if pre.activity.QuotationClientID != nil && *pre.activity.QuotationClientID > 0 {
				cid = *pre.activity.QuotationClientID
			} else if pre.activity.ClientID != nil && *pre.activity.ClientID > 0 {
				cid = *pre.activity.ClientID
			}
			if cid > 0 && !seenCIDs[cid] {
				seenCIDs[cid] = true
				cIDs = append(cIDs, cid)
			}
		}
		if len(cIDs) > 0 {
			var cls []models.Client
			if err := s.dbInstance.DB.WithContext(ctx).Preload("Shipments").Where("client_id IN ?", cIDs).Find(&cls).Error; err == nil {
				for i := range cls {
					cfg := resolveClientShipment(&cls[i], shipment)
					if cfg != nil && cfg.InstCombine != nil && *cfg.InstCombine == models.InstCombineUniqueTripCommodityPrecedence {
						uniqueTripClients[cls[i].ClientID] = true
					}
				}
			}
		}
	}

	alreadyOpenedInPriorPeriod := make(map[string]bool)
	airCargoSubsequentMap := make(map[uint]bool)

	if len(uniqueTripClients) > 0 {
		var minDueDate *time.Time
		for _, pre := range preCalcs {
			act := pre.activity
			cid := uint(0)
			if act.QuotationClientID != nil && *act.QuotationClientID > 0 {
				cid = *act.QuotationClientID
			} else if act.ClientID != nil && *act.ClientID > 0 {
				cid = *act.ClientID
			} else if client != nil {
				cid = client.ClientID
			}

			if uniqueTripClients[cid] && strings.EqualFold(strings.TrimSpace(act.Method), "hand carried") {
				if act.DueDate != nil {
					if minDueDate == nil || act.DueDate.Before(*minDueDate) {
						d := *act.DueDate
						minDueDate = &d
					}
				}
			}
		}

		if minDueDate != nil {
			targetCIDs := make([]uint, 0, len(uniqueTripClients))
			for cid := range uniqueTripClients {
				targetCIDs = append(targetCIDs, cid)
			}

			beginningOfDay := time.Date(minDueDate.Year(), minDueDate.Month(), minDueDate.Day(), 0, 0, 0, 0, minDueDate.Location())
			var priorActs []models.Activity
			err := s.dbInstance.DB.WithContext(ctx).
				Model(&models.Activity{}).
				Select("id", "quotation_client_id", "client_id", "from_location", "start_date", "due_date", "method").
				Where("LOWER(TRIM(method)) = 'hand carried'").
				Where("(quotation_client_id IN ? OR client_id IN ?)", targetCIDs, targetCIDs).
				Where("due_date < ?", beginningOfDay).
				Where("start_date IS NOT NULL").
				Find(&priorActs).Error

			if err == nil {
				for _, pa := range priorActs {
					if pa.StartDate == nil {
						continue
					}
					cid := uint(0)
					if pa.QuotationClientID != nil && *pa.QuotationClientID > 0 {
						cid = *pa.QuotationClientID
					} else if pa.ClientID != nil && *pa.ClientID > 0 {
						cid = *pa.ClientID
					}
					fromClean := strings.ToLower(strings.TrimSpace(pa.FromLocation))
					sDateStr := pa.StartDate.Format("2006-01-02")
					if cid > 0 && fromClean != "" {
						key := fmt.Sprintf("%d|%s|%s", cid, fromClean, sDateStr)
						alreadyOpenedInPriorPeriod[key] = true
					}
				}
			}
		}

		// Air Cargo Commodity Precedence:
		// Group by (clientID, from, to, startDate, dueDate) for Air Cargo activities
		commRankMap := s.getCommodityRankMap(ctx)

		type airCargoGroupItem struct {
			actID    uint
			rank     int
			orderIdx int
		}
		airCargoGroups := make(map[string][]airCargoGroupItem)

		for idx, pre := range preCalcs {
			act := pre.activity
			cid := uint(0)
			if act.QuotationClientID != nil && *act.QuotationClientID > 0 {
				cid = *act.QuotationClientID
			} else if act.ClientID != nil && *act.ClientID > 0 {
				cid = *act.ClientID
			} else if client != nil {
				cid = client.ClientID
			}

			isAir := strings.EqualFold(strings.TrimSpace(act.Method), "air cargo")
			if uniqueTripClients[cid] && isAir && act.StartDate != nil && act.DueDate != nil && strings.TrimSpace(act.FromLocation) != "" && strings.TrimSpace(act.ToLocation) != "" {
				fromClean := strings.ToLower(strings.TrimSpace(act.FromLocation))
				toClean := strings.ToLower(strings.TrimSpace(act.ToLocation))
				sDateStr := act.StartDate.Format("2006-01-02")
				dDateStr := act.DueDate.Format("2006-01-02")
				groupKey := fmt.Sprintf("%d|%s|%s|%s|%s", cid, fromClean, toClean, sDateStr, dDateStr)

				cCategory := strings.ToLower(strings.TrimSpace(act.Category))
				rank, found := commRankMap[cCategory]
				if !found {
					for name, r := range commRankMap {
						if strings.Contains(cCategory, name) || strings.Contains(name, cCategory) {
							rank = r
							found = true
							break
						}
					}
					if !found {
						rank = 999999
					}
				}

				airCargoGroups[groupKey] = append(airCargoGroups[groupKey], airCargoGroupItem{
					actID:    act.ID,
					rank:     rank,
					orderIdx: idx,
				})
			}
		}

		for _, items := range airCargoGroups {
			if len(items) > 1 {
				sort.SliceStable(items, func(i, j int) bool {
					if items[i].rank != items[j].rank {
						return items[i].rank < items[j].rank
					}
					return items[i].orderIdx < items[j].orderIdx
				})
				// items[0] is the winner that retains Base Charge.
				// items[1..] have Base Charge zeroed out!
				for i := 1; i < len(items); i++ {
					airCargoSubsequentMap[items[i].actID] = true
				}
			}
		}
	}

	seenOpeningTrips := make(map[string]bool)
	seenClosingTrips := make(map[string]bool)

	for _, pre := range preCalcs {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, nil, err
		}

		act := pre.activity
		cidForTrip := uint(0)
		if act.QuotationClientID != nil && *act.QuotationClientID > 0 {
			cidForTrip = *act.QuotationClientID
		} else if act.ClientID != nil && *act.ClientID > 0 {
			cidForTrip = *act.ClientID
		} else if client != nil {
			cidForTrip = client.ClientID
		}
		isUniqueTrip := uniqueTripClients[cidForTrip]
		isHandCarried := strings.EqualFold(strings.TrimSpace(act.Method), "hand carried")
		exchangeRate := pre.exchangeRate
		actRateDate := pre.actRateDate
		weightNet := pre.weightNet
		weightGross := pre.weightGross
		chargeableWeight := pre.chargeableWeight
		isBankNotes := pre.isBankNotes
		value := pre.value
		matchedRoute := pre.matchedRoute

		clientKurs := models.KursKMK
		if client != nil && client.Kurs != "" {
			clientKurs = client.Kurs
		}

		charges := make(map[string]any)
		charges["currency"] = activeCurrency
		charges["value"] = value

		matchedRouteName := ""
		var quotationID *uint
		var quotationRouteID *uint
		insuranceDetails := make([]models.ProformaInsuranceDetail, 0)

		hasPerDayPercentage := false
		var perDayPercentageVal float64

		if matchedRoute != nil {
			for _, pItem := range matchedRoute.PricingItems {
				if pItem.ChargeMatrix == models.ChargeMatrixPerDay && pItem.IsPercentage() {
					hasPerDayPercentage = true
					break
				}
			}
			if hasPerDayPercentage {
				perDayPercentageVal = s.resolvePerDayPercentageValue(ctx, &act, viewMode, activeCurrency, clientKurs, actRateDate, exchangeRate)
				isIDRView := strings.EqualFold(viewMode, "idr") || ((viewMode == "" || strings.EqualFold(viewMode, "both")) && activeCurrency == "IDR")
				if isIDRView && perDayPercentageVal > 0 {
					charges["value"] = perDayPercentageVal
				}
			}

			matchedRouteName = matchedRoute.RouteName
			if matchedRoute.QuotationID > 0 {
				qID := matchedRoute.QuotationID
				quotationID = &qID
			}
			if matchedRoute.RouteID > 0 {
				rID := matchedRoute.RouteID
				quotationRouteID = &rID
			}

			var baseCharge float64
			isGroupedBase := false
			var grp *virtualBaseGroup

			if pre.canGroup {
				if g, ok := groupMap[pre.groupKey]; ok && g.count > 1 {
					isGroupedBase = true
					grp = g
					baseCharge = pre.allocatedBaseCharge
				}
			}

			if !isGroupedBase {
				var maxBaseCharge float64
				for _, item := range matchedRoute.PricingItems {
					cNameLower := strings.ToLower(strings.TrimSpace(item.ChargeName))
					isIns := strings.Contains(cNameLower, "insurance") || strings.Contains(cNameLower, "asuransi") || item.IsPercentage()
					if (strings.Contains(cNameLower, "base") || cNameLower == "charge") && !isIns {
						matches, bRate := calculatePricingItem(item, chargeableWeight, value, 0, 0, act.StartDate, act.DueDate, holidayMap, matchedRoute.PricingItems)
						if matches {
							var bCharge float64
							if item.IsPercentage() {
								if activeCurrency == "USD" {
									bCharge = math.Round(bRate*100.0) / 100.0
								} else {
									bCharge = math.Round(bRate)
								}
							} else {
								if activeCurrency == "IDR" {
									if item.ChargeDenom == models.ChargeDenomUSD {
										bCharge = math.Round(bRate * exchangeRate)
									} else {
										bCharge = math.Round(bRate)
									}
								} else {
									if item.ChargeDenom == models.ChargeDenomIDR && exchangeRate > 0 {
										bCharge = math.Round((bRate/exchangeRate)*100.0) / 100.0
									} else {
										bCharge = math.Round(bRate*100.0) / 100.0
									}
								}
							}
							if bCharge > maxBaseCharge {
								maxBaseCharge = bCharge
							}
						}
					}
				}
				baseCharge = maxBaseCharge
			}

			if airCargoSubsequentMap[act.ID] {
				baseCharge = 0.0
			}

			var vaultingCharge float64
			for _, vItem := range matchedRoute.PricingItems {
				vcNameLower := strings.ToLower(strings.TrimSpace(vItem.ChargeName))
				isVaulting := ((strings.Contains(vcNameLower, "vault") || vItem.ChargeMatrix == models.ChargeMatrixPerNight || vItem.ChargeMatrix == models.ChargeMatrixPerNightD2) || matchedRoute.RouteType == models.RouteVaulting) && vItem.ChargeMatrix != models.ChargeMatrixPerVaulting
				if isVaulting {
					vValForCalc := value
					if vItem.ChargeMatrix == models.ChargeMatrixPerDay && vItem.IsPercentage() {
						if perDayPercentageVal > 0 {
							vValForCalc = perDayPercentageVal
						} else {
							vValForCalc = s.resolvePerDayPercentageValue(ctx, &act, viewMode, activeCurrency, clientKurs, actRateDate, exchangeRate)
						}
					}
					matches, vRate := calculatePricingItem(vItem, chargeableWeight, vValForCalc, baseCharge, 0, act.StartDate, act.DueDate, holidayMap, matchedRoute.PricingItems)
					if matches {
						var vVal float64
						if vItem.IsPercentage() {
							vVal = vRate
						} else {
							if activeCurrency == "IDR" && vItem.ChargeDenom == models.ChargeDenomUSD {
								if exchangeRate > 0 {
									vVal = vRate * exchangeRate
								}
							} else if activeCurrency == "USD" && vItem.ChargeDenom == models.ChargeDenomIDR {
								if exchangeRate > 0 {
									vVal = vRate / exchangeRate
								}
							} else {
								vVal = vRate
							}
						}
						if activeCurrency == "IDR" {
							vVal = math.Round(vVal)
						} else {
							vVal = math.Round(vVal*100.0) / 100.0
						}
						vaultingCharge += vVal
					}
				}
			}

			for idx, item := range matchedRoute.PricingItems {
				chargeName := strings.TrimSpace(item.ChargeName)
				if chargeName == "" {
					continue
				}
				matrix := item.ChargeMatrix
				var finalVal float64

				cNameLower := strings.ToLower(chargeName)
				isInsuranceItem := strings.Contains(cNameLower, "insurance") || strings.Contains(cNameLower, "asuransi")
				isBaseItem := (strings.Contains(cNameLower, "base") || cNameLower == "charge") && !isInsuranceItem

				if isGroupedBase && isBaseItem {
					if idx == grp.matchedPricingIdx {
						finalVal = pre.allocatedBaseCharge
					} else {
						finalVal = 0.0
					}
				} else if !isGroupedBase && isBaseItem {
					finalVal = baseCharge
				} else if isGroupedBase && pre.isGroupedBaseAdditional && matrix == models.ChargeMatrixPerAdditionalKg {
					rate := 0.0
					if item.RateAmount != nil {
						rate = *item.RateAmount
					}
					rawCharge := pre.billableAdditionalKg * rate
					if item.IsPercentage() {
						finalVal = rawCharge
					} else {
						if activeCurrency == "IDR" && item.ChargeDenom == models.ChargeDenomUSD {
							if exchangeRate > 0 {
								finalVal = rawCharge * exchangeRate
							} else {
								finalVal = 0.0
							}
						} else if activeCurrency == "USD" && item.ChargeDenom == models.ChargeDenomIDR {
							if exchangeRate > 0 {
								finalVal = rawCharge / exchangeRate
							} else {
								finalVal = 0.0
							}
						} else {
							finalVal = rawCharge
						}
					}
				} else if isInsuranceItem && isBankNotes && (matrix == models.ChargeMatrixPercentageBase || matrix == models.ChargeMatrixPerValue) && item.IsPercentage() {
					curLines := parseCurAmountLines(act.CurAmount)
					clientKurs := models.KursKMK
					if client != nil && client.Kurs != "" {
						clientKurs = client.Kurs
					}
					dateStr := ""
					if act.StartDate != nil {
						dateStr = act.StartDate.Format("2006-01-02")
					}

					insRate := 0.0
					if item.RateAmount != nil {
						insRate = *item.RateAmount
					}
					insFactor := insRate / 100.0

					var currentDetails []models.ProformaInsuranceDetail
					var totalInsIDR float64

					if len(curLines) > 0 {
						for _, cl := range curLines {
							var exRateVal float64
							var lineIDR float64

							if strings.EqualFold(cl.CurrencyCode, "IDR") {
								exRateVal = 1.0
								lineIDR = cl.Amount
							} else {
								exRate, err := s.exchangeRateService.GetRate(ctx, clientKurs, cl.CurrencyCode, actRateDate)
								if err == nil && exRate != nil && exRate.Rate > 0 {
									exRateVal = exRate.Rate
									lineIDR = cl.Amount * exRateVal
								} else {
									if strings.EqualFold(cl.CurrencyCode, "USD") && exchangeRate > 0 {
										exRateVal = exchangeRate
										lineIDR = cl.Amount * exRateVal
										warnings = append(warnings, fmt.Sprintf("Instruction %s: ExchangeRate for %s on %s (Kurs: %s) not found in table; fallback to filter rate Rp %.2f", act.InstructionNo, cl.CurrencyCode, dateStr, clientKurs, exchangeRate))
									} else {
										warnings = append(warnings, fmt.Sprintf("Instruction %s: ExchangeRate for currency %s on date %s (Kurs: %s) not found in exchange_rates table", act.InstructionNo, cl.CurrencyCode, dateStr, clientKurs))
									}
								}
							}

							lineInsIDR := math.Round(lineIDR * insFactor)
							totalInsIDR += lineInsIDR

							currentDetails = append(currentDetails, models.ProformaInsuranceDetail{
								CurrencyCode:       cl.CurrencyCode,
								Amount:             cl.Amount,
								ExchangeRate:       exRateVal,
								AmountIDR:          lineIDR,
								InsuranceRate:      insRate,
								InsuranceAmountIDR: lineInsIDR,
							})
						}
					} else if act.ValueUSD > 0 {
						exRateVal := exchangeRate
						lineIDR := act.ValueUSD * exRateVal
						lineInsIDR := math.Round(lineIDR * insFactor)
						totalInsIDR = lineInsIDR

						currentDetails = append(currentDetails, models.ProformaInsuranceDetail{
							CurrencyCode:       "USD",
							Amount:             act.ValueUSD,
							ExchangeRate:       exRateVal,
							AmountIDR:          lineIDR,
							InsuranceRate:      insRate,
							InsuranceAmountIDR: lineInsIDR,
						})
					}

					insuranceDetails = currentDetails
					finalVal = totalInsIDR
				} else {
					valForCalc := value
					if matrix == models.ChargeMatrixProgressiveValPerBase {
						if isGroupedBase && grp != nil {
							valForCalc = grp.totalValueUSD
						} else {
							valForCalc = act.ValueUSD
						}
					} else if (matrix == models.ChargeMatrixPerShipment || matrix == models.ChargeMatrixPerVaulting) && item.IsPercentage() {
						valForCalc = s.getActivityValueUSD(ctx, &act, isBankNotes, exchangeRate, clientKurs, actRateDate)
					} else if matrix == models.ChargeMatrixPerDay && item.IsPercentage() {
						if perDayPercentageVal > 0 {
							valForCalc = perDayPercentageVal
						} else {
							valForCalc = s.resolvePerDayPercentageValue(ctx, &act, viewMode, activeCurrency, clientKurs, actRateDate, exchangeRate)
						}
					}

					matches, rawCharge := calculatePricingItem(item, chargeableWeight, valForCalc, baseCharge, vaultingCharge, act.StartDate, act.DueDate, holidayMap, matchedRoute.PricingItems)
					if !matches {
						if _, exists := charges[chargeName]; !exists {
							charges[chargeName] = 0.0
						}
						continue
					}

					if (matrix == models.ChargeMatrixPerShipment || matrix == models.ChargeMatrixPerVaulting) && item.IsPercentage() {
						if activeCurrency == "IDR" {
							if exchangeRate > 0 {
								finalVal = rawCharge * exchangeRate
							} else {
								finalVal = rawCharge
							}
						} else {
							finalVal = rawCharge
						}
					} else if item.IsPercentage() || matrix == models.ChargeMatrixProgressiveValPerBase {
						finalVal = rawCharge
					} else {
						if activeCurrency == "IDR" && item.ChargeDenom == models.ChargeDenomUSD {
							if exchangeRate > 0 {
								finalVal = rawCharge * exchangeRate
							} else {
								finalVal = 0.0
							}
						} else if activeCurrency == "USD" && item.ChargeDenom == models.ChargeDenomIDR {
							if exchangeRate > 0 {
								finalVal = rawCharge / exchangeRate
							} else {
								finalVal = 0.0
							}
						} else {
							finalVal = rawCharge
						}
					}
				}

				if activeCurrency == "IDR" {
					finalVal = math.Round(finalVal)
				} else {
					finalVal = math.Round(finalVal*100.0) / 100.0
				}

				if isUniqueTrip && isHandCarried {
					cNameLower := strings.ToLower(chargeName)
					isInsurance := strings.Contains(cNameLower, "insurance") || strings.Contains(cNameLower, "asuransi") || item.IsPercentage()
					isOpenCharge := strings.Contains(cNameLower, "open") && !isInsurance
					isCloseCharge := strings.Contains(cNameLower, "clos") && !isInsurance

					if isOpenCharge && act.StartDate != nil && strings.TrimSpace(act.FromLocation) != "" {
						fromCleanTrip := strings.ToLower(strings.TrimSpace(act.FromLocation))
						startDateTrip := act.StartDate.Format("2006-01-02")
						openKey := fmt.Sprintf("%d|%s|%s", cidForTrip, fromCleanTrip, startDateTrip)

						if alreadyOpenedInPriorPeriod[openKey] || seenOpeningTrips[openKey] {
							finalVal = 0.0
						} else {
							seenOpeningTrips[openKey] = true
						}
					}

					if isCloseCharge && act.DueDate != nil && strings.TrimSpace(act.ToLocation) != "" {
						toCleanTrip := strings.ToLower(strings.TrimSpace(act.ToLocation))
						dueDateTrip := act.DueDate.Format("2006-01-02")
						closeKey := fmt.Sprintf("%d|%s|%s", cidForTrip, toCleanTrip, dueDateTrip)

						if seenClosingTrips[closeKey] {
							finalVal = 0.0
						} else {
							seenClosingTrips[closeKey] = true
						}
					}
				}

				if matrix == models.ChargeMatrixPerTrip {
					charges[chargeName] = map[string]float64{"Collect": finalVal, "Delivery": finalVal}
				} else if isBaseItem {
					charges[chargeName] = baseCharge
				} else if existingVal, ok := charges[chargeName].(float64); ok && existingVal > 0 {
					charges[chargeName] = existingVal + finalVal
				} else if finalVal > 0 || charges[chargeName] == nil {
					charges[chargeName] = finalVal
				}

				if _, exists := chargeColumnMap[chargeName]; !exists {
					var subCols []string
					if item.ChargeMatrix == models.ChargeMatrixPerTrip {
						subCols = []string{"Collect", "Delivery"}
					}
					var vatStr *string
					if item.IsIncludeVAT != nil {
						s := string(*item.IsIncludeVAT)
						vatStr = &s
					}
					chargeColumnMap[chargeName] = models.ProformaChargeColumn{
						ChargeName:   chargeName,
						ChargeDenom:  string(item.ChargeDenom),
						ChargeMatrix: string(item.ChargeMatrix),
						IsIncludeVAT: vatStr,
						SortOrder:    item.SortOrder,
						SubColumns:   subCols,
					}
					chargeColumnOrder = append(chargeColumnOrder, chargeName)
				}
			}
		}

		row := models.ProformaActivityRow{
			ActivityID:        act.ID,
			InstructionNo:     act.InstructionNo,
			ORNumber:          act.ORNumber,
			Category:          act.Category,
			AWBSMU:            act.AWBSMU,
			AWBNotes:          act.AWBNotes,
			Client:            act.Client,
			ClientID:          act.ClientID,
			QuotationClientID: act.QuotationClientID,
			FromLocation:      act.FromLocation,
			ToLocation:        act.ToLocation,
			FromAddress:       act.FromAddress,
			ToAddress:         act.ToAddress,
			FromPostCode:      act.FromPostCode,
			ToPostCode:        act.ToPostCode,
			Shipment:          act.Shipment,
			Method:            act.Method,
			StartDate:         act.StartDate,
			DueDate:           act.DueDate,
			WeightNetto:       weightNet,
			WeightGross:       weightGross,
			ChargeableWeight:  chargeableWeight,
			UoM:               act.UoM,
			ValueUSD:          act.ValueUSD,
			CurAmount:         act.CurAmount,
			QuotationID:       quotationID,
			QuotationRouteID:  quotationRouteID,
			MatchedRouteName:  matchedRouteName,
			IsExpiredRoute:    pre.isExpiredRoute,
			ExpiredWarning:    pre.expiredWarning,
			Currency:          activeCurrency,
			Charges:           charges,
			InsuranceDetails:  insuranceDetails,
		}

		rows = append(rows, row)
	}

	return rows, chargeColumnOrder, chargeColumnMap, warnings, nil
}

// extractChargeValues extracts scalar and split per-trip values from any charge field.
func extractChargeValues(v any) (total float64, collect float64, delivery float64, isTrip bool) {
	if v == nil {
		return 0, 0, 0, false
	}
	switch val := v.(type) {
	case float64:
		return val, 0, 0, false
	case int:
		return float64(val), 0, 0, false
	case map[string]float64:
		c := val["Collect"]
		d := val["Delivery"]
		return c + d, c, d, true
	case map[string]any:
		var c, d float64
		if cv, ok := val["Collect"].(float64); ok {
			c = cv
		}
		if dv, ok := val["Delivery"].(float64); ok {
			d = dv
		}
		return c + d, c, d, true
	default:
		return 0, 0, 0, false
	}
}

// calculateProformaSummary computes column totals, row subtotals, VAT partitions, and aggregated grand totals.
func calculateProformaSummary(
	rows []models.ProformaActivityRow,
	chargeColumnMap map[string]models.ProformaChargeColumn,
	chargeColumnOrder []string,
	activeCurrency string,
	fallbackExchangeRate float64,
) ([]models.ProformaActivityRow, []models.ProformaChargeColumn, []string, []string, []string, models.ProformaSummary) {
	sort.SliceStable(chargeColumnOrder, func(i, j int) bool {
		return chargeColumnMap[chargeColumnOrder[i]].SortOrder < chargeColumnMap[chargeColumnOrder[j]].SortOrder
	})

	noVATCols := make([]string, 0, len(chargeColumnOrder))
	vat1_1Cols := make([]string, 0, len(chargeColumnOrder))
	vat11Cols := make([]string, 0, len(chargeColumnOrder))

	for _, cName := range chargeColumnOrder {
		col := chargeColumnMap[cName]
		if col.IsIncludeVAT != nil && *col.IsIncludeVAT == string(models.VatType1_1) {
			vat1_1Cols = append(vat1_1Cols, cName)
		} else if col.IsIncludeVAT != nil && *col.IsIncludeVAT == string(models.VatType11) {
			vat11Cols = append(vat11Cols, cName)
		} else {
			noVATCols = append(noVATCols, cName)
		}
	}

	// Order columns grouped: VAT 1.1% first, then VAT 11%, then No VAT
	groupedColumnOrder := make([]string, 0, len(chargeColumnOrder))
	groupedColumnOrder = append(groupedColumnOrder, vat1_1Cols...)
	groupedColumnOrder = append(groupedColumnOrder, vat11Cols...)
	groupedColumnOrder = append(groupedColumnOrder, noVATCols...)

	chargeColumns := make([]models.ProformaChargeColumn, 0, len(groupedColumnOrder))
	for _, cName := range groupedColumnOrder {
		chargeColumns = append(chargeColumns, chargeColumnMap[cName])
	}

	colTotals := make(map[string]any)
	numTotals := make(map[string]float64)
	tripTotals := make(map[string]map[string]float64)
	var grandTotalNoVAT, grandTotal1_1, grandTotal11 float64

	for i := range rows {
		var subNoVAT, sub1_1, sub11 float64

		for _, col := range noVATCols {
			tot, c, d, isTrip := extractChargeValues(rows[i].Charges[col])
			subNoVAT += tot

			if isTrip {
				if tripTotals[col] == nil {
					tripTotals[col] = make(map[string]float64)
				}
				tripTotals[col]["Collect"] += c
				tripTotals[col]["Delivery"] += d
			} else {
				numTotals[col] += tot
			}
		}

		for _, col := range vat1_1Cols {
			tot, c, d, isTrip := extractChargeValues(rows[i].Charges[col])
			sub1_1 += tot

			if isTrip {
				if tripTotals[col] == nil {
					tripTotals[col] = make(map[string]float64)
				}
				tripTotals[col]["Collect"] += c
				tripTotals[col]["Delivery"] += d
			} else {
				numTotals[col] += tot
			}
		}

		for _, col := range vat11Cols {
			tot, c, d, isTrip := extractChargeValues(rows[i].Charges[col])
			sub11 += tot

			if isTrip {
				if tripTotals[col] == nil {
					tripTotals[col] = make(map[string]float64)
				}
				tripTotals[col]["Collect"] += c
				tripTotals[col]["Delivery"] += d
			} else {
				numTotals[col] += tot
			}
		}

		if activeCurrency == "IDR" {
			rows[i].SubtotalNoVAT = math.Round(subNoVAT)
			rows[i].SubtotalVAT1_1 = math.Round(sub1_1)
			rows[i].SubtotalVAT11 = math.Round(sub11)
			rows[i].SubtotalExcludeVAT = rows[i].SubtotalVAT1_1
			rows[i].SubtotalIncludeVAT = rows[i].SubtotalVAT11
			rows[i].Total = math.Round(subNoVAT + sub1_1 + sub11)

			rows[i].SubtotalNoVATIDR = rows[i].SubtotalNoVAT
			rows[i].SubtotalVAT1_1IDR = rows[i].SubtotalVAT1_1
			rows[i].SubtotalVAT11IDR = rows[i].SubtotalVAT11
			rows[i].SubtotalExcludeVATIDR = rows[i].SubtotalExcludeVAT
			rows[i].SubtotalIncludeVATIDR = rows[i].SubtotalIncludeVAT
			rows[i].TotalIDR = rows[i].Total
		} else {
			rows[i].SubtotalNoVAT = math.Round(subNoVAT*100) / 100
			rows[i].SubtotalVAT1_1 = math.Round(sub1_1*100) / 100
			rows[i].SubtotalVAT11 = math.Round(sub11*100) / 100
			rows[i].SubtotalExcludeVAT = rows[i].SubtotalVAT1_1
			rows[i].SubtotalIncludeVAT = rows[i].SubtotalVAT11
			rows[i].Total = math.Round((subNoVAT+sub1_1+sub11)*100) / 100

			if fallbackExchangeRate > 0 {
				rows[i].SubtotalNoVATIDR = math.Round(rows[i].SubtotalNoVAT * fallbackExchangeRate)
				rows[i].SubtotalVAT1_1IDR = math.Round(rows[i].SubtotalVAT1_1 * fallbackExchangeRate)
				rows[i].SubtotalVAT11IDR = math.Round(rows[i].SubtotalVAT11 * fallbackExchangeRate)
				rows[i].SubtotalExcludeVATIDR = rows[i].SubtotalVAT1_1IDR
				rows[i].SubtotalIncludeVATIDR = rows[i].SubtotalVAT11IDR
				rows[i].TotalIDR = rows[i].SubtotalNoVATIDR + rows[i].SubtotalVAT1_1IDR + rows[i].SubtotalVAT11IDR
			}
		}

		grandTotalNoVAT += rows[i].SubtotalNoVAT
		grandTotal1_1 += rows[i].SubtotalVAT1_1
		grandTotal11 += rows[i].SubtotalVAT11
	}

	for _, col := range groupedColumnOrder {
		if chargeColumnMap[col].ChargeMatrix == string(models.ChargeMatrixPerTrip) {
			if tripTotals[col] != nil {
				colTotals[col] = tripTotals[col]
			} else {
				colTotals[col] = map[string]float64{"Collect": 0, "Delivery": 0}
			}
		} else {
			if activeCurrency == "IDR" {
				colTotals[col] = roundDecimal(numTotals[col], 0)
			} else {
				colTotals[col] = roundDecimal(numTotals[col], 2)
			}
		}
	}

	summary := models.ProformaSummary{
		Currency:        activeCurrency,
		ColumnTotals:    colTotals,
		TotalNoVAT:      grandTotalNoVAT,
		TotalVAT1_1:     grandTotal1_1,
		TotalVAT11:      grandTotal11,
		TotalExcludeVAT: grandTotal1_1,
		TotalIncludeVAT: grandTotal11,
		GrandTotal:      grandTotalNoVAT + grandTotal1_1 + grandTotal11,
	}
	if activeCurrency == "IDR" {
		summary.TotalNoVAT = roundDecimal(summary.TotalNoVAT, 0)
		summary.TotalVAT1_1 = roundDecimal(summary.TotalVAT1_1, 0)
		summary.TotalVAT11 = roundDecimal(summary.TotalVAT11, 0)
		summary.TotalExcludeVAT = summary.TotalVAT1_1
		summary.TotalIncludeVAT = summary.TotalVAT11
		summary.GrandTotal = addRoundDecimal(0, summary.TotalNoVAT, summary.TotalVAT1_1, summary.TotalVAT11)

		summary.TotalNoVATIDR = summary.TotalNoVAT
		summary.TotalVAT1_1IDR = summary.TotalVAT1_1
		summary.TotalVAT11IDR = summary.TotalVAT11
		summary.TotalExcludeVATIDR = summary.TotalExcludeVAT
		summary.TotalIncludeVATIDR = summary.TotalIncludeVAT
		summary.GrandTotalIDR = summary.GrandTotal
	} else {
		summary.TotalNoVAT = roundDecimal(summary.TotalNoVAT, 2)
		summary.TotalVAT1_1 = roundDecimal(summary.TotalVAT1_1, 2)
		summary.TotalVAT11 = roundDecimal(summary.TotalVAT11, 2)
		summary.TotalExcludeVAT = summary.TotalVAT1_1
		summary.TotalIncludeVAT = summary.TotalVAT11
		summary.GrandTotal = addRoundDecimal(2, summary.TotalNoVAT, summary.TotalVAT1_1, summary.TotalVAT11)

		if fallbackExchangeRate > 0 {
			summary.TotalNoVATIDR = mulRoundDecimal(summary.TotalNoVAT, fallbackExchangeRate, 0)
			summary.TotalVAT1_1IDR = mulRoundDecimal(summary.TotalVAT1_1, fallbackExchangeRate, 0)
			summary.TotalVAT11IDR = mulRoundDecimal(summary.TotalVAT11, fallbackExchangeRate, 0)
			summary.TotalExcludeVATIDR = summary.TotalVAT1_1IDR
			summary.TotalIncludeVATIDR = summary.TotalVAT11IDR
			summary.GrandTotalIDR = addRoundDecimal(0, summary.TotalNoVATIDR, summary.TotalVAT1_1IDR, summary.TotalVAT11IDR)
		}
	}

	return rows, chargeColumns, noVATCols, vat1_1Cols, vat11Cols, summary
}

// countHolidays calculates the number of holiday days within [start, due] inclusive.
// A day is deemed a holiday if it falls on Saturday, Sunday, or is registered in holidayMap.
// Employs allocation-free integer arithmetic (YYYYMMDD) for O(1) lookups to minimize calculation latency.
func countHolidays(start, due *time.Time, holidayMap map[int]struct{}) float64 {
	if start == nil || due == nil || due.Before(*start) {
		return 0.0
	}
	holidays := 0.0
	curr := *start
	for !curr.After(*due) {
		if curr.Weekday() == time.Saturday || curr.Weekday() == time.Sunday {
			holidays += 1.0
		} else if len(holidayMap) > 0 {
			key := models.TimeToDateInt(curr)
			if _, ok := holidayMap[key]; ok {
				holidays += 1.0
			}
		}
		curr = curr.AddDate(0, 0, 1)
	}
	return holidays
}

// virtualBaseGroup tracks combined virtual metrics for instructions sharing the same client, dates, and locations.
type virtualBaseGroup struct {
	key                 string
	combineMode         models.InstCombineType
	count               int
	activityIndices     []int
	totalWeightNet      float64
	totalWeightGross    float64
	totalTroyOunce      float64
	totalChargeableW    float64
	totalValue          float64
	totalValueUSD       float64
	startDate           *time.Time
	dueDate             *time.Time
	matchedRoute        *models.QuotationRoute
	exchangeRate        float64
	groupBaseCharge     float64
	allocatedBaseCharge float64
	matchedPricingIdx   int
	matchedPricingItem  *models.QuotationPricingItem
}

// activityPreCalc stores pre-calculated metric snapshot per activity prior to row materialization.
type activityPreCalc struct {
	activity                models.Activity
	exchangeRate            float64
	actRateDate             *time.Time
	weightNet               float64
	weightGross             float64
	chargeableWeight        float64
	isBankNotes             bool
	value                   float64
	matchedRoute            *models.QuotationRoute
	canGroup                bool
	groupKey                string
	isFirstInGroup          bool
	allocatedBaseCharge     float64
	billableAdditionalKg    float64
	isGroupedBaseAdditional bool
	isExpiredRoute          bool
	expiredWarning          string
}

// CalculateProgressiveValTiers calculates Q (multiplier for 50% tier) and S (multiplier for 10% tier)
// based on shipment value and route category base limit (USD), exactly matching the SPK formula:
// - Excess = Value - Limit
// - If Excess <= 0: Q = 0, S = 0
// - Excess % of Limit: p = (Excess / Limit) * 100
// - If excess remainder falls within <= 50% of Limit, it contributes 1 to S (10% tier).
// - Each block falling within > 50% s.d. 100% multiples contributes 1 to Q (50% tier).
func CalculateProgressiveValTiers(valueUSD, limit float64) (int, int) {
	if limit <= 0 || valueUSD <= limit {
		return 0, 0
	}
	excess := valueUSD - limit
	if excess <= 0 {
		return 0, 0
	}

	ratio := excess / limit
	k := math.Floor(ratio)
	rem := excess - (k * limit)

	halfLimit := 0.5 * limit

	var q, s int
	if rem < 1e-6 {
		q = int(k)
		s = 0
	} else if rem <= halfLimit+1e-6 {
		q = int(k)
		s = 1
	} else {
		q = int(k) + 1
		s = 0
	}
	return q, s
}

// CalculateProgressiveItemMultiplier dynamically calculates the multiplier for a single pricing item
// under progressive_val_per_base. This enables arbitrary tiering (1 tier only, 2 tiers like BRI, or 3+ tiers).
// - limit: base threshold (from MinValueTier, e.g. 500,000 USD)
// - itemMaxTier: tier threshold / interval (from MaxValueTier, e.g. 500,000 for major, 250,000 for minor)
// - rate: the percentage rate of this item (e.g. 50, 10, 25)
// - allItemsInGroup: all pricing items in the same route with progressive_val_per_base
func CalculateProgressiveItemMultiplier(valueUSD, limit float64, item *models.QuotationPricingItem, allItemsInGroup []*models.QuotationPricingItem) float64 {
	if limit <= 0 || valueUSD <= limit {
		return 0
	}
	excess := valueUSD - limit
	if excess <= 0 {
		return 0
	}

	rate := 0.0
	if item.RateAmount != nil {
		rate = *item.RateAmount
	}
	cNameLower := strings.ToLower(item.ChargeName)

	// Case 1: If there's only 1 progressive item defined for the route (standalone single tier)
	if len(allItemsInGroup) <= 1 {
		// Interval is item.MaxValueTier if defined and > 0, otherwise defaults to limit
		interval := limit
		if item.MaxValueTier != nil && *item.MaxValueTier > 0 {
			if *item.MaxValueTier > limit {
				interval = *item.MaxValueTier - limit
			} else {
				interval = *item.MaxValueTier
			}
		}
		if interval <= 0 {
			interval = limit
		}
		return math.Ceil(excess / interval)
	}

	// Case 2: Multi-tier setup.
	// Check if this item is the "Major" tier (full block interval, e.g. 50%) or "Minor" tier (sub-block remainder, e.g. 10%)
	isMajor := false
	isMinor := false

	if item.MaxValueTier != nil && item.MinValueTier != nil && *item.MaxValueTier > 0 && *item.MinValueTier > 0 {
		if *item.MaxValueTier >= *item.MinValueTier {
			isMajor = true
		} else {
			isMinor = true
		}
	} else {
		// Fallback by rate or charge name
		if strings.Contains(cNameLower, "50") || math.Abs(rate-50.0) < 0.001 {
			isMajor = true
		} else if strings.Contains(cNameLower, "10") || math.Abs(rate-10.0) < 0.001 {
			isMinor = true
		}
	}

	// Calculate base multiples and remainder
	ratio := excess / limit
	k := math.Floor(ratio)
	rem := excess - (k * limit)

	// Threshold for minor vs major remainder (default 50% limit, or from minor item's MaxValueTier)
	minorThreshold := 0.5 * limit
	for _, it := range allItemsInGroup {
		if it.MaxValueTier != nil && it.MinValueTier != nil && *it.MaxValueTier < *it.MinValueTier && *it.MaxValueTier > 0 {
			minorThreshold = *it.MaxValueTier
			break
		}
	}

	if isMajor {
		// Major tier gets all full block multiples (k)
		// Plus 1 extra block if remainder exceeds the minor threshold
		if rem > minorThreshold+1e-6 {
			return k + 1
		}
		return k
	}

	if isMinor {
		// Minor tier gets 1 if remainder is between 0 and minorThreshold
		if rem > 1e-6 && rem <= minorThreshold+1e-6 {
			return 1
		}
		return 0
	}

	// If neither explicitly major nor minor, fallback to standard ceiling blocks
	interval := limit
	if item.MaxValueTier != nil && *item.MaxValueTier > 0 {
		interval = *item.MaxValueTier
	}
	return math.Ceil(excess / interval)
}

// roundUpDecimals rounds a positive float64 up (ceiling) to the specified number of decimal places,
// taking into account IEEE-754 floating-point inaccuracies.
func roundUpDecimals(val float64, decimals int) float64 {
	if val <= 0 {
		return 0
	}
	pow := math.Pow(10, float64(decimals))
	scaled := val * pow
	round := math.Round(scaled)
	if math.Abs(scaled-round) < 1e-8 {
		scaled = round
	}
	res := math.Ceil(scaled) / pow
	return math.Round(res*pow) / pow
}

// resolveClientShipment returns the ClientShipment config matching the given shipment type.
// If no exact match exists and the client has exactly one shipment config, it falls back to that config.
func resolveClientShipment(client *models.Client, shipment string) *models.ClientShipment {
	if client == nil || len(client.Shipments) == 0 {
		return nil
	}
	if st, ok := models.ParseShipmentType(shipment); ok {
		if cfg := client.ShipmentConfig(st); cfg != nil {
			return cfg
		}
	}
	if cfg := client.ShipmentConfig(models.ShipmentDomestic); cfg != nil {
		return cfg
	}
	return &client.Shipments[0]
}

// computeChargeableWeight resolves and rounds the chargeable weight based on client shipment WeightType:
// - TroyOunce: 2 decimal places rounded up (ceil)
// - Kg (Net/Gross/default): 3 decimal places rounded up (ceil)
func computeChargeableWeight(client *models.Client, weightNet, weightGross float64, shipmentOpt ...string) float64 {
	// Assert non-negative inputs
	if weightNet < 0 {
		weightNet = 0.0
	}
	if weightGross < 0 {
		weightGross = 0.0
	}

	shipment := string(models.ShipmentDomestic)
	if len(shipmentOpt) > 0 && strings.TrimSpace(shipmentOpt[0]) != "" {
		shipment = shipmentOpt[0]
	}
	cfg := resolveClientShipment(client, shipment)

	isTroy := cfg != nil && cfg.WeightType == models.WeightTroyounce
	var rawWeight float64

	if cfg != nil {
		switch cfg.WeightType {
		case models.WeightNet:
			rawWeight = weightNet
		case models.WeightGross:
			rawWeight = weightGross
		case models.WeightTroyounce:
			rate := 32.151
			if cfg.TroyounceRate != nil && *cfg.TroyounceRate > 0 {
				rate = *cfg.TroyounceRate
			}
			rawWeight = weightNet * rate
		}
	} else {
		rawWeight = weightGross
	}

	if rawWeight <= 0 {
		if weightGross > 0 {
			rawWeight = weightGross
		} else if weightNet > 0 {
			rawWeight = weightNet
		} else {
			rawWeight = 0.0
		}
		if isTroy && rawWeight > 0 {
			rate := 32.151
			if cfg != nil && cfg.TroyounceRate != nil && *cfg.TroyounceRate > 0 {
				rate = *cfg.TroyounceRate
			}
			rawWeight *= rate
		}
	}

	if rawWeight < 0 {
		rawWeight = 0.0
	}

	var res float64
	if isTroy {
		res = roundUpDecimals(rawWeight, 2)
	} else {
		res = roundUpDecimals(rawWeight, 3)
	}
	if res < 0 {
		return 0.0
	}
	return res
}

// getChargeFamily normalizes charge names so that related tiered items share the same family key.
// E.g. "Base price" -> "base price", "Airfreight 500Kgs-2000Kgs" -> "airfreight"
func getChargeFamily(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	for i, r := range n {
		if r >= '0' && r <= '9' {
			prefix := strings.TrimSpace(n[:i])
			if prefix != "" {
				return prefix
			}
			break
		}
	}
	return n
}

// getEffectiveWeightForPerKg calculates the effective chargeable weight for a per_kg pricing item.
// In logistics tariff matrices (e.g. 25-50 @ 500rb, 50-75 @ 475rb with minimum 25kg):
// Any weight below the minimum tier bracket of the charge family is rounded up to that minimum tier.
// For example: 10 kg with minimum 25 kg becomes 25 kg, matching the 25-50 tier and billed at 25 * 500rb.
func getEffectiveWeightForPerKg(item models.QuotationPricingItem, routeItems []models.QuotationPricingItem, rawWeight float64) float64 {
	if item.ChargeMatrix != models.ChargeMatrixPerKg {
		return rawWeight
	}

	// Find the minimum MinValueTier among all items of the same charge family on this route
	var minTier *float64
	targetFamily := getChargeFamily(item.ChargeName)

	for _, other := range routeItems {
		if other.ChargeMatrix != models.ChargeMatrixPerKg {
			continue
		}
		if getChargeFamily(other.ChargeName) == targetFamily && other.MinValueTier != nil && *other.MinValueTier > 0 {
			if minTier == nil || *other.MinValueTier < *minTier {
				val := *other.MinValueTier
				minTier = &val
			}
		}
	}

	// Fallback to item's own MinValueTier if no other items in routeItems
	if minTier == nil && item.MinValueTier != nil && *item.MinValueTier > 0 {
		minTier = item.MinValueTier
	}

	if minTier != nil && *minTier > 0 && rawWeight < *minTier {
		return *minTier
	}

	return rawWeight
}

// calculatePricingItem evaluates a pricing item against weight, declared nominal value, base charge, vaulting charge, and dates.
func calculatePricingItem(item models.QuotationPricingItem, weight, value, baseCharge, vaultingCharge float64, start, due *time.Time, holidayMap map[int]struct{}, routeItems ...[]models.QuotationPricingItem) (bool, float64) {
	hMap := holidayMap

	rate := 0.0
	if item.RateAmount != nil {
		rate = *item.RateAmount
	}

	var rItems []models.QuotationPricingItem
	if len(routeItems) > 0 {
		rItems = routeItems[0]
	}

	switch item.ChargeMatrix {
	case models.ChargeMatrixPerKg:
		billableWeight := getEffectiveWeightForPerKg(item, rItems, weight)
		// Check tier bracket: if null or <= 0, then it's not tiering (no boundary)
		if item.MinValueTier != nil && *item.MinValueTier > 0 && billableWeight < *item.MinValueTier {
			return false, 0
		}
		// Upper bound check: "25 - 50 (artinya 25 ~ sebelum 50)"
		if item.MaxValueTier != nil && *item.MaxValueTier > 0 && billableWeight >= *item.MaxValueTier {
			return false, 0
		}
		return true, billableWeight * rate

	case models.ChargeMatrixPerAdditionalKg:
		if item.MinValueTier != nil && *item.MinValueTier > 0 && weight <= *item.MinValueTier {
			return true, 0
		}
		billableWeight := weight
		if item.MinValueTier != nil && *item.MinValueTier > 0 {
			billableWeight = math.Max(0.0, weight-*item.MinValueTier)
		}
		return true, billableWeight * rate

	case models.ChargeMatrixPerExcessWeight:
		allowance := 0.0
		if value > 0 {
			allowance = (value * 14.0) / 1000000.0
		}
		billableWeight := math.Max(0.0, weight-allowance)
		return true, billableWeight * rate

	case models.ChargeMatrixProgressiveValPerBase:
		limit := 0.0
		if item.MinValueTier != nil && *item.MinValueTier > 0 {
			limit = *item.MinValueTier
		} else if item.MaxValueTier != nil && *item.MaxValueTier > 0 {
			limit = *item.MaxValueTier
		}
		if limit <= 0 || value <= limit {
			return true, 0
		}

		pct := rate / 100.0
		if !item.IsPercentage() && rate > 0 {
			pct = rate
		}
		if pct <= 0 {
			pct = 0.50
		}

		// Collect all progressive_val_per_base items in the route to dynamically detect single-tier vs multi-tier
		var progItems []*models.QuotationPricingItem
		for i := range rItems {
			if rItems[i].ChargeMatrix == models.ChargeMatrixProgressiveValPerBase {
				progItems = append(progItems, &rItems[i])
			}
		}

		blocks := CalculateProgressiveItemMultiplier(value, limit, &item, progItems)
		return true, blocks * pct * baseCharge

	case models.ChargeMatrixPerHolidayBase:
		holidays := countHolidays(start, due, hMap)
		factor := rate
		if item.IsPercentage() {
			factor = rate / 100.0
		}
		return true, holidays * factor * baseCharge

	case models.ChargeMatrixPercentageBase:
		factor := rate
		if item.IsPercentage() {
			factor = rate / 100.0
		}
		cNameLower := strings.ToLower(item.ChargeName)
		if strings.Contains(cNameLower, "insurance") || strings.Contains(cNameLower, "asuransi") {
			return true, factor * value
		}
		return true, factor * baseCharge

	case models.ChargeMatrixPerVaulting:
		hasVaulting := vaultingCharge > 0
		if !hasVaulting && start != nil && due != nil {
			y1, m1, d1 := start.Date()
			y2, m2, d2 := due.Date()
			if y2 > y1 || (y2 == y1 && m2 > m1) || (y2 == y1 && m2 == m1 && d2 > d1) {
				hasVaulting = true
			}
		}
		if !hasVaulting {
			return true, 0
		}
		if item.IsPercentage() {
			return true, value * (rate / 100.0)
		}
		return true, rate

	case models.ChargeMatrixPerValue:
		// Check tier bracket against value: if null or <= 0, then it's not tiering
		if item.MinValueTier != nil && *item.MinValueTier > 0 && value < *item.MinValueTier {
			return false, 0
		}
		if item.MaxValueTier != nil && *item.MaxValueTier > 0 && value > *item.MaxValueTier {
			return false, 0
		}
		if item.IsPercentage() {
			return true, value * (rate / 100.0)
		}
		return true, rate

	case models.ChargeMatrixPerDay:
		days := 0.0
		if start != nil && due != nil && !due.Before(*start) {
			days = math.Round(due.Sub(*start).Hours() / 24.0)
		}
		if item.IsPercentage() {
			if days <= 0 {
				return true, 0
			}
			return true, days * value * (rate / 100.0)
		}
		if days < 1.0 {
			days = 1.0
		}
		return true, days * rate

	case models.ChargeMatrixPerNight:
		nights := 0.0
		if start != nil && due != nil && !due.Before(*start) {
			nights = math.Round(due.Sub(*start).Hours() / 24.0)
		}
		return true, nights * rate

	case models.ChargeMatrixPerNightD2:
		nights := 0.0
		if start != nil && due != nil && !due.Before(*start) {
			rawNights := math.Round(due.Sub(*start).Hours() / 24.0)
			nights = math.Max(0.0, rawNights-1.0)
		}
		return true, nights * rate

	case models.ChargeMatrixPerTrip:
		if item.IsPercentage() {
			return true, value * (rate / 100.0)
		}
		return true, rate

	case models.ChargeMatrixPerHoliday:
		holidays := countHolidays(start, due, hMap)
		return true, holidays * rate

	case models.ChargeMatrixPerMonth:
		months := 1.0
		if start != nil && due != nil && !due.Before(*start) {
			days := due.Sub(*start).Hours() / 24.0
			months = math.Ceil(days / 30.0)
			if months < 1.0 {
				months = 1.0
			}
		}
		return true, months * rate

	case models.ChargeMatrixPerShipment:
		// Check tier bracket: if null or <= 0, then it's not tiering (no boundary)
		if item.MinValueTier != nil && *item.MinValueTier > 0 && weight < *item.MinValueTier {
			return false, 0
		}
		if item.MaxValueTier != nil && *item.MaxValueTier > 0 && weight > *item.MaxValueTier {
			return false, 0
		}
		if item.IsPercentage() {
			return true, value * (rate / 100.0)
		}
		return true, rate

	default:
		if item.IsPercentage() {
			return true, value * (rate / 100.0)
		}
		return true, rate
	}
}

// createPostgresTempTable materializes the calculated proforma rows into a PostgreSQL session temporary table.
// func (s *proformaServiceImpl) createPostgresTempTable(ctx context.Context, tableName string, rows []models.ProformaActivityRow) error {
// 	createSQL := fmt.Sprintf(`CREATE TEMP TABLE IF NOT EXISTS %s (
// 		activity_id bigint,
// 		instruction_no varchar(255),
// 		or_number text,
// 		client varchar(255),
// 		from_location varchar(100),
// 		to_location varchar(100),
// 		chargeable_weight numeric(15,2),
// 		value_usd numeric(18,2),
// 		subtotal_exclude_vat_usd numeric(18,2),
// 		subtotal_include_vat_usd numeric(18,2),
// 		total_usd numeric(18,2),
// 		subtotal_exclude_vat_idr numeric(18,2),
// 		subtotal_include_vat_idr numeric(18,2),
// 		total_idr numeric(18,2)
// 	);`, tableName)

// 	if err := s.dbInstance.DB.WithContext(ctx).Exec(createSQL).Error; err != nil {
// 		return err
// 	}

// 	for _, r := range rows {
// 		insertSQL := fmt.Sprintf(`INSERT INTO %s (
// 			activity_id, instruction_no, or_number, client, from_location, to_location,
// 			chargeable_weight, value_usd, subtotal_exclude_vat_usd, subtotal_include_vat_usd, total_usd,
// 			subtotal_exclude_vat_idr, subtotal_include_vat_idr, total_idr
// 		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`, tableName)

// 		_ = s.dbInstance.DB.WithContext(ctx).Exec(insertSQL,
// 			r.ActivityID, r.InstructionNo, r.ORNumber, r.Client, r.FromLocation, r.ToLocation,
// 			r.ChargeableWeight, r.ValueUSD, r.SubtotalExcludeVATUSD, r.SubtotalIncludeVATUSD, r.TotalUSD,
// 			r.SubtotalExcludeVATIDR, r.SubtotalIncludeVATIDR, r.TotalIDR,
// 		)
// 	}

// 	return nil
// }

// CurrencyAmountLine represents an individual foreign currency amount parsed from cur_amount.
type CurrencyAmountLine struct {
	CurrencyCode string
	Amount       float64
}

// parseCurAmountLines explodes multiline cur_amount text and extracts CurrencyCode and numerical amount.
// Example input format:
// AUD             260,000
// CNY             395,000
// EUR              19,000
// JPY          12,000,000
// SGD             860,000
// THB              46,000
// USD             650,000
func parseCurAmountLines(curAmountStr string) []CurrencyAmountLine {
	var lines []CurrencyAmountLine
	if strings.TrimSpace(curAmountStr) == "" {
		return lines
	}
	rawLines := strings.Split(curAmountStr, "\n")
	for _, l := range rawLines {
		trimmed := strings.TrimSpace(l)
		if trimmed == "" {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) >= 2 {
			code := strings.ToUpper(strings.Trim(fields[0], " :\t"))
			if code == "CNH" || code == "CHY" {
				code = "CNY"
			}
			rawNum := strings.Join(fields[1:], "")
			rawNum = strings.ReplaceAll(rawNum, ",", "")
			rawNum = strings.ReplaceAll(rawNum, " ", "")
			if amt, err := strconv.ParseFloat(rawNum, 64); err == nil && amt > 0 {
				lines = append(lines, CurrencyAmountLine{
					CurrencyCode: code,
					Amount:       amt,
				})
			}
		}
	}
	return lines
}

var nonAlphaNumRegex = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// sanitizeFilename strips illegal filesystem characters from a name.
func sanitizeFilename(name string) string {
	cleaned := nonAlphaNumRegex.ReplaceAllString(name, "_")
	cleaned = strings.Trim(cleaned, "_")
	if cleaned == "" {
		return "Report"
	}
	return cleaned
}

// formatNumberSep formats a float64 into thousands-separated string representation.
func formatNumberSep(num float64, decimals int) string {
	parts := strings.Split(fmt.Sprintf("%.*f", decimals, num), ".")
	intPart := parts[0]
	var sign string
	if strings.HasPrefix(intPart, "-") {
		sign = "-"
		intPart = intPart[1:]
	}
	var res strings.Builder
	l := len(intPart)
	for i, r := range intPart {
		if i > 0 && (l-i)%3 == 0 {
			res.WriteRune(',')
		}
		res.WriteRune(r)
	}
	if len(parts) > 1 && decimals > 0 {
		return sign + res.String() + "." + parts[1]
	}
	return sign + res.String()
}

// formatDateRange formats nullable start and due dates into YYYY-MM-DD - YYYY-MM-DD.
func formatDateRange(start, due *time.Time) string {
	if start == nil && due == nil {
		return "-"
	}
	if start != nil && due != nil {
		return fmt.Sprintf("%s - %s", start.Format("2006-01-02"), due.Format("2006-01-02"))
	}
	if start != nil {
		return start.Format("2006-01-02")
	}
	return due.Format("2006-01-02")
}

// isTripCol checks if a given charge column uses per_trip matrix or has subcolumns.
func isTripCol(result *models.ProformaResult, colName string) bool {
	for _, c := range result.ChargeColumns {
		if c.ChargeName == colName {
			return c.ChargeMatrix == string(models.ChargeMatrixPerTrip) || len(c.SubColumns) > 0
		}
	}
	return false
}

// hasTripCol checks if any dynamic charge column in the proforma result is a trip column.
func hasTripCol(result *models.ProformaResult) bool {
	for _, c := range result.ChargeColumns {
		if c.ChargeMatrix == string(models.ChargeMatrixPerTrip) || len(c.SubColumns) > 0 {
			return true
		}
	}
	return false
}

func getChargeTripVal(chargeObj any, subCol string) float64 {
	if chargeObj == nil {
		return 0
	}
	switch v := chargeObj.(type) {
	case map[string]float64:
		return v[subCol]
	case map[string]any:
		if num, ok := v[subCol].(float64); ok {
			return num
		}
		if num, ok := v[subCol].(int); ok {
			return float64(num)
		}
	}
	return 0
}

func getScalarChargeVal(chargeObj any) float64 {
	if chargeObj == nil {
		return 0
	}
	switch v := chargeObj.(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case map[string]float64:
		return v["Collect"] + v["Delivery"]
	case map[string]any:
		var sum float64
		if c, ok := v["Collect"].(float64); ok {
			sum += c
		}
		if d, ok := v["Delivery"].(float64); ok {
			sum += d
		}
		return sum
	}
	return 0
}

// GenerateExcel builds a fully-styled, grouped Excel report matching the ProformaInvoice table view.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - filter: models.ProformaFilter containing client selection and date ranges.
//
// Returns:
//   - []byte: raw .xlsx workbook bytes.
//   - string: attachment filename.
//   - error: calculation or generation error if any.
func (s *proformaServiceImpl) GenerateExcel(ctx context.Context, filter models.ProformaFilter) ([]byte, string, error) {
	result, err := s.Generate(ctx, filter)
	if err != nil {
		return nil, "", err
	}

	f := excelize.NewFile()
	defer func() {
		_ = f.Close()
	}()

	sheet := "Proforma Invoice"
	f.SetSheetName("Sheet1", sheet)

	// 1. Setup styles
	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 15, Color: "1E293B"},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})

	metaStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: "475569"},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})

	borderThin := []excelize.Border{
		{Type: "left", Color: "CBD5E1", Style: 1},
		{Type: "top", Color: "CBD5E1", Style: 1},
		{Type: "bottom", Color: "CBD5E1", Style: 1},
		{Type: "right", Color: "CBD5E1", Style: 1},
	}

	superActivityStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"334155"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "FFFFFF"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})

	superNoVatStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"475569"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "FFFFFF"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})

	superVat1_1Style, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D97706"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "FFFFFF"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})

	superVat11Style, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"0D9488"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "FFFFFF"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})

	superTotalStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"4F46E5"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "FFFFFF"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})

	headerActivityStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"E2E8F0"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "1E293B"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})

	headerNoVatStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F1F5F9"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "334155"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})

	headerVat1_1Style, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FEF3C7"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "92400E"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})

	headerVat11Style, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"CCFBF1"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "0F766E"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})

	headerTotalStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"EEF2FF"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "3730A3"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})

	cellTextLeft, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Font:      &excelize.Font{Size: 10, Color: "0F172A"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})

	cellTextCenter, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Font:      &excelize.Font{Size: 10, Color: "0F172A"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})

	numFmtUSD := "#,##0.00;(#,##0.00);\"-\""
	cellNumberUSD, _ := f.NewStyle(&excelize.Style{
		Border:       borderThin,
		Font:         &excelize.Font{Size: 10, Color: "0F172A"},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		CustomNumFmt: &numFmtUSD,
	})

	numFmtWeight := "#,##0.###;(#,##0.###);\"-\""
	resultCfg := resolveClientShipment(result.Client, result.Shipment)
	if resultCfg != nil && resultCfg.WeightType == models.WeightTroyounce {
		numFmtWeight = "#,##0.00;(#,##0.00);\"-\""
	}
	cellWeightStyle, _ := f.NewStyle(&excelize.Style{
		Border:       borderThin,
		Font:         &excelize.Font{Size: 10, Color: "0F172A"},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		CustomNumFmt: &numFmtWeight,
	})

	cellNumberUSDBold, _ := f.NewStyle(&excelize.Style{
		Border:       borderThin,
		Font:         &excelize.Font{Bold: true, Size: 10, Color: "0F172A"},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		CustomNumFmt: &numFmtUSD,
	})

	numFmtIDR := "#,##0;(#,##0);\"-\""
	cellNumberIDR, _ := f.NewStyle(&excelize.Style{
		Border:       borderThin,
		Font:         &excelize.Font{Size: 10, Color: "0F172A"},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		CustomNumFmt: &numFmtIDR,
	})

	cellNumberIDRBold, _ := f.NewStyle(&excelize.Style{
		Border:       borderThin,
		Font:         &excelize.Font{Bold: true, Size: 10, Color: "0F172A"},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		CustomNumFmt: &numFmtIDR,
	})

	footerLabelStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "1E293B"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F8FAFC"}, Pattern: 1},
	})

	footerVat1_1LabelStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "D97706"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFFBEB"}, Pattern: 1},
	})

	footerVat11LabelStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "0D9488"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F0FDFA"}, Pattern: 1},
	})

	footerTotalLabelStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "2563EB"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"EFF6FF"}, Pattern: 1},
	})

	footerIDRLabelStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "059669"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"ECFDF5"}, Pattern: 1},
	})

	borderDoubleBottom := []excelize.Border{
		{Type: "left", Color: "CBD5E1", Style: 1},
		{Type: "top", Color: "CBD5E1", Style: 1},
		{Type: "bottom", Color: "0F172A", Style: 6},
		{Type: "right", Color: "CBD5E1", Style: 1},
	}

	footerGrandTotalUSDStyle, _ := f.NewStyle(&excelize.Style{
		Border:       borderDoubleBottom,
		Font:         &excelize.Font{Bold: true, Size: 10, Color: "1E3A8A"},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Fill:         excelize.Fill{Type: "pattern", Color: []string{"EFF6FF"}, Pattern: 1},
		CustomNumFmt: &numFmtUSD,
	})

	footerGrandTotalIDRStyle, _ := f.NewStyle(&excelize.Style{
		Border:       borderDoubleBottom,
		Font:         &excelize.Font{Bold: true, Size: 10, Color: "065F46"},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Fill:         excelize.Fill{Type: "pattern", Color: []string{"ECFDF5"}, Pattern: 1},
		CustomNumFmt: &numFmtIDR,
	})

	// 2. Expand columns (handle per_trip with Collect/Delivery)
	type proformaExcelColumn struct {
		chargeName string
		subColName string
		vatType    string // "none", "1_1", "11"
		isTrip     bool
	}
	var expandedCols []proformaExcelColumn
	for _, cName := range result.VAT11Columns {
		if isTripCol(result, cName) {
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "Collect", vatType: "1_1", isTrip: true})
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "Delivery", vatType: "1_1", isTrip: true})
		} else {
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "", vatType: "1_1", isTrip: false})
		}
	}
	for _, cName := range result.VATStandardColumns {
		if isTripCol(result, cName) {
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "Collect", vatType: "11", isTrip: true})
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "Delivery", vatType: "11", isTrip: true})
		} else {
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "", vatType: "11", isTrip: false})
		}
	}
	for _, cName := range result.NoVATColumns {
		if isTripCol(result, cName) {
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "Collect", vatType: "none", isTrip: true})
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "Delivery", vatType: "none", isTrip: true})
		} else {
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "", vatType: "none", isTrip: false})
		}
	}

	numNoVatCols := 0
	numVat1_1Cols := 0
	numVat11Cols := 0
	for _, c := range expandedCols {
		switch c.vatType {
		case "none":
			numNoVatCols++
		case "1_1":
			numVat1_1Cols++
		case "11":
			numVat11Cols++
		}
	}

	totalCols := 8 + len(expandedCols) + 1
	totalColIndex := totalCols

	startVat1_1Col := 9
	endVat1_1Col := startVat1_1Col + numVat1_1Cols - 1
	startVat11Col := startVat1_1Col + numVat1_1Cols
	endVat11Col := startVat11Col + numVat11Cols - 1
	startNoVatCol := startVat11Col + numVat11Cols
	endNoVatCol := startNoVatCol + numNoVatCols - 1

	hasVAT1_1 := len(result.VAT11Columns) > 0
	hasVAT11 := len(result.VATStandardColumns) > 0
	hasAnyVAT := hasVAT1_1 || hasVAT11
	hasTrip := hasTripCol(result)
	hasVATGrouping := hasAnyVAT || (numNoVatCols > 0 && (numVat1_1Cols > 0 || numVat11Cols > 0))

	// 3. Write Title & Meta header
	_ = f.SetRowHeight(sheet, 1, 26)
	_ = f.SetCellValue(sheet, "A1", "PROFORMA INVOICE")
	_ = f.SetCellStyle(sheet, "A1", "A1", titleStyle)

	_ = f.SetRowHeight(sheet, 2, 20)
	metaText := fmt.Sprintf("Client: %s   |   Period: %s to %s   |   Currency: %s",
		result.ClientName, result.StartDate, result.DueDate, result.Currency)
	if result.Currency == "USD" && result.ExchangeRate > 0 {
		metaText += fmt.Sprintf("   |   Kurs: Rp %s", formatNumberSep(result.ExchangeRate, 0))
	}
	_ = f.SetCellValue(sheet, "A2", metaText)
	_ = f.SetCellStyle(sheet, "A2", "A2", metaStyle)

	// 4. Construct Table Headers starting at Row 4
	var dataStartRow int
	_ = f.SetRowHeight(sheet, 4, 24)

	weightHeader := "Weight (Kg)"
	if resultCfg != nil && resultCfg.WeightType == models.WeightTroyounce {
		weightHeader = "Weight (Tr.Oz)"
	}

	if hasVATGrouping {
		// Super Header (Row 4)
		_ = f.MergeCell(sheet, "A4", "H4")
		_ = f.SetCellValue(sheet, "A4", "CARGO ACTIVITY DETAILS")
		_ = f.SetCellStyle(sheet, "A4", "H4", superActivityStyle)

		if numVat1_1Cols > 0 {
			c1, _ := excelize.CoordinatesToCellName(startVat1_1Col, 4)
			c2, _ := excelize.CoordinatesToCellName(endVat1_1Col, 4)
			_ = f.MergeCell(sheet, c1, c2)
			_ = f.SetCellValue(sheet, c1, "INVOICE (VAT 1,1%)")
			_ = f.SetCellStyle(sheet, c1, c2, superVat1_1Style)
		}

		if numVat11Cols > 0 {
			c1, _ := excelize.CoordinatesToCellName(startVat11Col, 4)
			c2, _ := excelize.CoordinatesToCellName(endVat11Col, 4)
			_ = f.MergeCell(sheet, c1, c2)
			_ = f.SetCellValue(sheet, c1, "INVOICE (VAT 11%)")
			_ = f.SetCellStyle(sheet, c1, c2, superVat11Style)
		}

		if numNoVatCols > 0 {
			c1, _ := excelize.CoordinatesToCellName(startNoVatCol, 4)
			c2, _ := excelize.CoordinatesToCellName(endNoVatCol, 4)
			_ = f.MergeCell(sheet, c1, c2)
			_ = f.SetCellValue(sheet, c1, "INVOICE (Non VAT)")
			_ = f.SetCellStyle(sheet, c1, c2, superNoVatStyle)
		}

		totC, _ := excelize.CoordinatesToCellName(totalColIndex, 4)
		_ = f.SetCellValue(sheet, totC, "TOTAL")
		_ = f.SetCellStyle(sheet, totC, totC, superTotalStyle)

		_ = f.SetRowHeight(sheet, 5, 24)

		if hasTrip {
			_ = f.SetRowHeight(sheet, 6, 20)
			dataStartRow = 7

			// Activity columns 1..8 merged vertically rows 5 to 6
			colNames := []string{"No.", "Instruction No.", "OR Number", "Commodity", "Route (From -> To)", "Date Trip", weightHeader, fmt.Sprintf("Value (%s)", result.Currency)}
			for i := 1; i <= 8; i++ {
				c1, _ := excelize.CoordinatesToCellName(i, 5)
				c2, _ := excelize.CoordinatesToCellName(i, 6)
				_ = f.MergeCell(sheet, c1, c2)
				_ = f.SetCellValue(sheet, c1, colNames[i-1])
				_ = f.SetCellStyle(sheet, c1, c2, headerActivityStyle)
			}

			// Render Charge columns with respective header style
			currCol := 9
			renderGroupHeader := func(cols []string, headerStyle int) {
				for _, colName := range cols {
					if isTripCol(result, colName) {
						c1, _ := excelize.CoordinatesToCellName(currCol, 5)
						c2, _ := excelize.CoordinatesToCellName(currCol+1, 5)
						_ = f.MergeCell(sheet, c1, c2)
						_ = f.SetCellValue(sheet, c1, colName)
						_ = f.SetCellStyle(sheet, c1, c2, headerStyle)

						sub1, _ := excelize.CoordinatesToCellName(currCol, 6)
						sub2, _ := excelize.CoordinatesToCellName(currCol+1, 6)
						_ = f.SetCellValue(sheet, sub1, "Collect")
						_ = f.SetCellValue(sheet, sub2, "Delivery")
						_ = f.SetCellStyle(sheet, sub1, sub1, headerStyle)
						_ = f.SetCellStyle(sheet, sub2, sub2, headerStyle)
						currCol += 2
					} else {
						c1, _ := excelize.CoordinatesToCellName(currCol, 5)
						c2, _ := excelize.CoordinatesToCellName(currCol, 6)
						_ = f.MergeCell(sheet, c1, c2)
						_ = f.SetCellValue(sheet, c1, colName)
						_ = f.SetCellStyle(sheet, c1, c2, headerStyle)
						currCol++
					}
				}
			}

			renderGroupHeader(result.VAT11Columns, headerVat1_1Style)
			renderGroupHeader(result.VATStandardColumns, headerVat11Style)
			renderGroupHeader(result.NoVATColumns, headerNoVatStyle)

			// Total column merged vertically rows 5 to 6
			tot1, _ := excelize.CoordinatesToCellName(totalColIndex, 5)
			tot2, _ := excelize.CoordinatesToCellName(totalColIndex, 6)
			_ = f.MergeCell(sheet, tot1, tot2)
			_ = f.SetCellValue(sheet, tot1, fmt.Sprintf("TOTAL (%s)", result.Currency))
			_ = f.SetCellStyle(sheet, tot1, tot2, headerTotalStyle)

		} else {
			dataStartRow = 6

			colNames := []string{"No.", "Instruction No.", "OR Number", "Commodity", "Route (From -> To)", "Date Trip", weightHeader, fmt.Sprintf("Value (%s)", result.Currency)}
			for i := 1; i <= 8; i++ {
				c, _ := excelize.CoordinatesToCellName(i, 5)
				_ = f.SetCellValue(sheet, c, colNames[i-1])
				_ = f.SetCellStyle(sheet, c, c, headerActivityStyle)
			}

			currCol := 9
			for _, colName := range result.VAT11Columns {
				c, _ := excelize.CoordinatesToCellName(currCol, 5)
				_ = f.SetCellValue(sheet, c, colName)
				_ = f.SetCellStyle(sheet, c, c, headerVat1_1Style)
				currCol++
			}
			for _, colName := range result.VATStandardColumns {
				c, _ := excelize.CoordinatesToCellName(currCol, 5)
				_ = f.SetCellValue(sheet, c, colName)
				_ = f.SetCellStyle(sheet, c, c, headerVat11Style)
				currCol++
			}
			for _, colName := range result.NoVATColumns {
				c, _ := excelize.CoordinatesToCellName(currCol, 5)
				_ = f.SetCellValue(sheet, c, colName)
				_ = f.SetCellStyle(sheet, c, c, headerNoVatStyle)
				currCol++
			}

			tot, _ := excelize.CoordinatesToCellName(totalColIndex, 5)
			_ = f.SetCellValue(sheet, tot, fmt.Sprintf("TOTAL (%s)", result.Currency))
			_ = f.SetCellStyle(sheet, tot, tot, headerTotalStyle)
		}

	} else {
		// Single Header row
		dataStartRow = 5
		colNames := []string{"No.", "Instruction No.", "OR Number", "Commodity", "Route (From -> To)", "Date Trip", weightHeader, fmt.Sprintf("Value (%s)", result.Currency)}
		for i := 1; i <= 8; i++ {
			c, _ := excelize.CoordinatesToCellName(i, 4)
			_ = f.SetCellValue(sheet, c, colNames[i-1])
			_ = f.SetCellStyle(sheet, c, c, headerActivityStyle)
		}
		currCol := 9
		for _, expCol := range expandedCols {
			c, _ := excelize.CoordinatesToCellName(currCol, 4)
			label := expCol.chargeName
			if expCol.subColName != "" {
				label = fmt.Sprintf("%s (%s)", expCol.chargeName, expCol.subColName)
			}
			_ = f.SetCellValue(sheet, c, label)
			_ = f.SetCellStyle(sheet, c, c, headerNoVatStyle)
			currCol++
		}
		tot, _ := excelize.CoordinatesToCellName(totalColIndex, 4)
		_ = f.SetCellValue(sheet, tot, fmt.Sprintf("TOTAL (%s)", result.Currency))
		_ = f.SetCellStyle(sheet, tot, tot, headerTotalStyle)
	}

	// 5. Populate Data Rows
	for idx, row := range result.Rows {
		currentRow := dataStartRow + idx
		_ = f.SetRowHeight(sheet, currentRow, 20)

		cSeq, _ := excelize.CoordinatesToCellName(1, currentRow)
		_ = f.SetCellValue(sheet, cSeq, idx+1)
		_ = f.SetCellStyle(sheet, cSeq, cSeq, cellTextCenter)

		cInst, _ := excelize.CoordinatesToCellName(2, currentRow)
		_ = f.SetCellValue(sheet, cInst, row.InstructionNo)
		_ = f.SetCellStyle(sheet, cInst, cInst, cellTextLeft)

		cOR, _ := excelize.CoordinatesToCellName(3, currentRow)
		orVal := row.ORNumber
		if orVal == "" {
			orVal = "-"
		}
		_ = f.SetCellValue(sheet, cOR, orVal)
		_ = f.SetCellStyle(sheet, cOR, cOR, cellTextCenter)

		cCommodity, _ := excelize.CoordinatesToCellName(4, currentRow)
		commVal := row.Category
		if commVal == "" {
			commVal = "-"
		}
		_ = f.SetCellValue(sheet, cCommodity, commVal)
		_ = f.SetCellStyle(sheet, cCommodity, cCommodity, cellTextCenter)

		cRoute, _ := excelize.CoordinatesToCellName(5, currentRow)
		_ = f.SetCellValue(sheet, cRoute, fmt.Sprintf("%s -> %s", row.FromLocation, row.ToLocation))
		_ = f.SetCellStyle(sheet, cRoute, cRoute, cellTextCenter)

		cDates, _ := excelize.CoordinatesToCellName(6, currentRow)
		_ = f.SetCellValue(sheet, cDates, formatDateRange(row.StartDate, row.DueDate))
		_ = f.SetCellStyle(sheet, cDates, cDates, cellTextCenter)

		cWeight, _ := excelize.CoordinatesToCellName(7, currentRow)
		_ = f.SetCellValue(sheet, cWeight, row.ChargeableWeight)
		_ = f.SetCellStyle(sheet, cWeight, cWeight, cellWeightStyle)

		cVal, _ := excelize.CoordinatesToCellName(8, currentRow)
		var valNum float64
		if v, ok := row.Charges["value"].(float64); ok && v > 0 {
			valNum = v
		} else if result.Currency == "USD" {
			valNum = row.ValueUSD
		} else {
			valNum = row.ValueUSD * result.ExchangeRate
		}
		_ = f.SetCellValue(sheet, cVal, valNum)
		if result.Currency == "USD" {
			_ = f.SetCellStyle(sheet, cVal, cVal, cellNumberUSD)
		} else {
			_ = f.SetCellStyle(sheet, cVal, cVal, cellNumberIDR)
		}

		// Dynamic Charge Columns
		for colIdx, expCol := range expandedCols {
			cellCol := 9 + colIdx
			cCharge, _ := excelize.CoordinatesToCellName(cellCol, currentRow)
			var chargeVal float64
			if expCol.isTrip {
				chargeVal = getChargeTripVal(row.Charges[expCol.chargeName], expCol.subColName)
			} else {
				chargeVal = getScalarChargeVal(row.Charges[expCol.chargeName])
			}
			_ = f.SetCellValue(sheet, cCharge, chargeVal)
			if result.Currency == "USD" {
				_ = f.SetCellStyle(sheet, cCharge, cCharge, cellNumberUSD)
			} else {
				_ = f.SetCellStyle(sheet, cCharge, cCharge, cellNumberIDR)
			}
		}

		// Row Total Column
		cTot, _ := excelize.CoordinatesToCellName(totalColIndex, currentRow)
		if len(expandedCols) > 0 {
			firstChargeCol, _ := excelize.ColumnNumberToName(9)
			lastChargeCol, _ := excelize.ColumnNumberToName(8 + len(expandedCols))
			rowSumFormula := fmt.Sprintf("SUM(%s%d:%s%d)", firstChargeCol, currentRow, lastChargeCol, currentRow)
			if result.Currency == "USD" {
				rowSumFormula = fmt.Sprintf("ROUND(%s,2)", rowSumFormula)
			}
			_ = f.SetCellFormula(sheet, cTot, rowSumFormula)
		} else {
			_ = f.SetCellValue(sheet, cTot, row.Total)
		}
		if result.Currency == "USD" {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberUSDBold)
		} else {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberIDRBold)
		}
	}

	// 6. Populate Footer Rows using Excel formulas
	colLetter := func(colNum int) string {
		name, _ := excelize.ColumnNumberToName(colNum)
		return name
	}
	totColL := colLetter(totalColIndex)
	hasDataRows := len(result.Rows) > 0
	lastDataRow := dataStartRow + len(result.Rows) - 1
	currentFooterRow := lastDataRow + 1

	// Footer Row 1: SubTotal (or Total if !hasAnyVAT)
	subtotalRow := currentFooterRow
	var cStart, cEnd, cLabel, cTot string
	_ = f.SetRowHeight(sheet, currentFooterRow, 22)
	cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
	cEnd, _ = excelize.CoordinatesToCellName(7, currentFooterRow)
	_ = f.MergeCell(sheet, cStart, cEnd)
	_ = f.SetCellStyle(sheet, cStart, cEnd, footerLabelStyle)

	cLabel, _ = excelize.CoordinatesToCellName(8, currentFooterRow)
	subtotalLabel := fmt.Sprintf("Total (%s)", result.Currency)
	if hasAnyVAT {
		subtotalLabel = fmt.Sprintf("SubTotal (%s)", result.Currency)
	}
	_ = f.SetCellValue(sheet, cLabel, subtotalLabel)
	_ = f.SetCellStyle(sheet, cLabel, cLabel, footerLabelStyle)

	var fb strings.Builder
	fb.Grow(48)
	buildSumFormula := func(c1 string, r1 int, c2 string, r2 int, round2 bool) string {
		fb.Reset()
		if round2 {
			fb.WriteString("ROUND(")
		}
		fb.WriteString("SUM(")
		fb.WriteString(c1)
		fb.WriteString(strconv.Itoa(r1))
		fb.WriteByte(':')
		fb.WriteString(c2)
		fb.WriteString(strconv.Itoa(r2))
		fb.WriteByte(')')
		if round2 {
			fb.WriteString(",2)")
		}
		return fb.String()
	}
	buildVatFormula := func(fn, col string, row int, rate string) string {
		fb.Reset()
		fb.WriteString(fn)
		fb.WriteByte('(')
		fb.WriteString(col)
		fb.WriteString(strconv.Itoa(row))
		fb.WriteByte('*')
		fb.WriteString(rate)
		fb.WriteByte(')')
		return fb.String()
	}

	for colIdx := range expandedCols {
		cellCol := 9 + colIdx
		cL := colLetter(cellCol)
		cTotCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
		if hasDataRows {
			_ = f.SetCellFormula(sheet, cTotCell, buildSumFormula(cL, dataStartRow, cL, lastDataRow, result.Currency == "USD"))
		} else {
			_ = f.SetCellValue(sheet, cTotCell, 0)
		}
		if result.Currency == "USD" {
			_ = f.SetCellStyle(sheet, cTotCell, cTotCell, cellNumberUSDBold)
		} else {
			_ = f.SetCellStyle(sheet, cTotCell, cTotCell, cellNumberIDRBold)
		}
	}

	cGrandTot, _ := excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
	if len(expandedCols) > 0 {
		firstChargeL := colLetter(9)
		lastChargeL := colLetter(8 + len(expandedCols))
		_ = f.SetCellFormula(sheet, cGrandTot, buildSumFormula(firstChargeL, subtotalRow, lastChargeL, subtotalRow, result.Currency == "USD"))
	} else if hasDataRows {
		_ = f.SetCellFormula(sheet, cGrandTot, buildSumFormula(totColL, dataStartRow, totColL, lastDataRow, false))
	} else {
		_ = f.SetCellValue(sheet, cGrandTot, 0)
	}
	if !hasAnyVAT && result.Currency != "USD" {
		_ = f.SetCellStyle(sheet, cGrandTot, cGrandTot, footerGrandTotalIDRStyle)
	} else if !hasAnyVAT && result.Currency == "USD" {
		_ = f.SetCellStyle(sheet, cGrandTot, cGrandTot, footerGrandTotalUSDStyle)
	} else if result.Currency == "USD" {
		_ = f.SetCellStyle(sheet, cGrandTot, cGrandTot, cellNumberUSDBold)
	} else {
		_ = f.SetCellStyle(sheet, cGrandTot, cGrandTot, cellNumberIDRBold)
	}
	currentFooterRow++

	// Footer Rows: If VAT 1.1% exists
	var vat1_1Row int
	if hasVAT1_1 {
		vat1_1Row = currentFooterRow
		_ = f.SetRowHeight(sheet, currentFooterRow, 22)
		cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
		cEnd, _ = excelize.CoordinatesToCellName(7, currentFooterRow)
		_ = f.MergeCell(sheet, cStart, cEnd)
		_ = f.SetCellStyle(sheet, cStart, cEnd, footerVat1_1LabelStyle)

		cLabel, _ = excelize.CoordinatesToCellName(8, currentFooterRow)
		_ = f.SetCellValue(sheet, cLabel, fmt.Sprintf("VAT 1.1%% (%s)", result.Currency))
		_ = f.SetCellStyle(sheet, cLabel, cLabel, footerVat1_1LabelStyle)

		for colIdx, expCol := range expandedCols {
			cellCol := 9 + colIdx
			cL := colLetter(cellCol)
			cCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
			if expCol.vatType == "1_1" {
				if result.Currency == "USD" {
					_ = f.SetCellFormula(sheet, cCell, buildVatFormula("ROUND", cL, subtotalRow, "0.011,2"))
					_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberUSDBold)
				} else {
					_ = f.SetCellFormula(sheet, cCell, buildVatFormula("CEILING", cL, subtotalRow, "0.011,1"))
					_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberIDRBold)
				}
			} else {
				_ = f.SetCellValue(sheet, cCell, "-")
				_ = f.SetCellStyle(sheet, cCell, cCell, cellTextCenter)
			}
		}

		cTot, _ = excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
		if numVat1_1Cols > 0 {
			startV1L := colLetter(startVat1_1Col)
			endV1L := colLetter(endVat1_1Col)
			var totVatFormula string
			if result.Currency == "USD" {
				totVatFormula = fmt.Sprintf("ROUND(SUM(%s%d:%s%d)*0.011,2)", startV1L, subtotalRow, endV1L, subtotalRow)
			} else {
				totVatFormula = fmt.Sprintf("CEILING(SUM(%s%d:%s%d)*0.011,1)", startV1L, subtotalRow, endV1L, subtotalRow)
			}
			_ = f.SetCellFormula(sheet, cTot, totVatFormula)
		} else {
			_ = f.SetCellValue(sheet, cTot, 0)
		}
		if result.Currency == "USD" {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberUSDBold)
		} else {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberIDRBold)
		}
		currentFooterRow++
	}

	// Footer Rows: If VAT 11% exists
	var vat11Row int
	if hasVAT11 {
		vat11Row = currentFooterRow
		_ = f.SetRowHeight(sheet, currentFooterRow, 22)
		cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
		cEnd, _ = excelize.CoordinatesToCellName(7, currentFooterRow)
		_ = f.MergeCell(sheet, cStart, cEnd)
		_ = f.SetCellStyle(sheet, cStart, cEnd, footerVat11LabelStyle)

		cLabel, _ = excelize.CoordinatesToCellName(8, currentFooterRow)
		_ = f.SetCellValue(sheet, cLabel, fmt.Sprintf("VAT 11%% (%s)", result.Currency))
		_ = f.SetCellStyle(sheet, cLabel, cLabel, footerVat11LabelStyle)

		for colIdx, expCol := range expandedCols {
			cellCol := 9 + colIdx
			cL := colLetter(cellCol)
			cCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
			if expCol.vatType == "11" {
				var vatFormula string
				if result.Currency == "USD" {
					vatFormula = fmt.Sprintf("ROUND(%s%d*0.11,2)", cL, subtotalRow)
				} else {
					vatFormula = fmt.Sprintf("CEILING(%s%d*0.11,1)", cL, subtotalRow)
				}
				_ = f.SetCellFormula(sheet, cCell, vatFormula)
				if result.Currency == "USD" {
					_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberUSDBold)
				} else {
					_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberIDRBold)
				}
			} else {
				_ = f.SetCellValue(sheet, cCell, "-")
				_ = f.SetCellStyle(sheet, cCell, cCell, cellTextCenter)
			}
		}

		cTot, _ = excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
		if numVat11Cols > 0 {
			startV11L := colLetter(startVat11Col)
			endV11L := colLetter(endVat11Col)
			var totVatFormula string
			if result.Currency == "USD" {
				totVatFormula = fmt.Sprintf("ROUND(SUM(%s%d:%s%d)*0.11,2)", startV11L, subtotalRow, endV11L, subtotalRow)
			} else {
				totVatFormula = fmt.Sprintf("CEILING(SUM(%s%d:%s%d)*0.11,1)", startV11L, subtotalRow, endV11L, subtotalRow)
			}
			_ = f.SetCellFormula(sheet, cTot, totVatFormula)
		} else {
			_ = f.SetCellValue(sheet, cTot, 0)
		}
		if result.Currency == "USD" {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberUSDBold)
		} else {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberIDRBold)
		}
		currentFooterRow++
	}

	// Footer: Final Total row (when any VAT exists)
	if hasAnyVAT {
		_ = f.SetRowHeight(sheet, currentFooterRow, 22)
		cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
		cEnd, _ = excelize.CoordinatesToCellName(7, currentFooterRow)
		_ = f.MergeCell(sheet, cStart, cEnd)
		_ = f.SetCellStyle(sheet, cStart, cEnd, footerTotalLabelStyle)

		cLabel, _ = excelize.CoordinatesToCellName(8, currentFooterRow)
		_ = f.SetCellValue(sheet, cLabel, fmt.Sprintf("Total (%s)", result.Currency))
		_ = f.SetCellStyle(sheet, cLabel, cLabel, footerTotalLabelStyle)

		for colIdx, expCol := range expandedCols {
			cellCol := 9 + colIdx
			cL := colLetter(cellCol)
			cCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
			var colFormula string
			switch expCol.vatType {
			case "1_1":
				colFormula = fmt.Sprintf("%s%d+%s%d", cL, subtotalRow, cL, vat1_1Row)
			case "11":
				colFormula = fmt.Sprintf("%s%d+%s%d", cL, subtotalRow, cL, vat11Row)
			default:
				colFormula = fmt.Sprintf("%s%d", cL, subtotalRow)
			}
			if result.Currency == "USD" && (expCol.vatType == "1_1" || expCol.vatType == "11") {
				colFormula = fmt.Sprintf("ROUND(%s,2)", colFormula)
			}
			_ = f.SetCellFormula(sheet, cCell, colFormula)
			if result.Currency == "USD" {
				_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberUSDBold)
			} else {
				_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberIDRBold)
			}
		}

		totParts := []string{fmt.Sprintf("%s%d", totColL, subtotalRow)}
		if hasVAT1_1 {
			totParts = append(totParts, fmt.Sprintf("%s%d", totColL, vat1_1Row))
		}
		if hasVAT11 {
			totParts = append(totParts, fmt.Sprintf("%s%d", totColL, vat11Row))
		}
		finalTotFormula := strings.Join(totParts, "+")
		if result.Currency == "USD" {
			finalTotFormula = fmt.Sprintf("ROUND(%s,2)", finalTotFormula)
		}
		cTot, _ = excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
		_ = f.SetCellFormula(sheet, cTot, finalTotFormula)
		if result.Currency == "USD" {
			_ = f.SetCellStyle(sheet, cTot, cTot, footerGrandTotalUSDStyle)
		} else {
			_ = f.SetCellStyle(sheet, cTot, cTot, footerGrandTotalIDRStyle)
		}
		currentFooterRow++
	}

	// Footer: Converted IDR (when currency == "USD")
	if result.Currency == "USD" {
		// SubTotal (IDR) with Kurs reference cell in column G (col 7)
		subtotalIDRRow := currentFooterRow
		rateRef := fmt.Sprintf("$G$%d", subtotalIDRRow)

		_ = f.SetRowHeight(sheet, currentFooterRow, 22)
		cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
		cEnd, _ = excelize.CoordinatesToCellName(5, currentFooterRow)
		_ = f.MergeCell(sheet, cStart, cEnd)
		_ = f.SetCellStyle(sheet, cStart, cEnd, footerIDRLabelStyle)

		cRateLabel, _ := excelize.CoordinatesToCellName(6, currentFooterRow)
		_ = f.SetCellValue(sheet, cRateLabel, "Kurs (IDR)")
		_ = f.SetCellStyle(sheet, cRateLabel, cRateLabel, footerIDRLabelStyle)

		cRateVal, _ := excelize.CoordinatesToCellName(7, currentFooterRow)
		_ = f.SetCellValue(sheet, cRateVal, result.ExchangeRate)
		_ = f.SetCellStyle(sheet, cRateVal, cRateVal, cellNumberIDRBold)

		cLabel, _ = excelize.CoordinatesToCellName(8, currentFooterRow)
		subIDRLabel := "Total (IDR)"
		if hasAnyVAT {
			subIDRLabel = "SubTotal (IDR)"
		}
		_ = f.SetCellValue(sheet, cLabel, subIDRLabel)
		_ = f.SetCellStyle(sheet, cLabel, cLabel, footerIDRLabelStyle)

		for colIdx := range expandedCols {
			cellCol := 9 + colIdx
			cL := colLetter(cellCol)
			cCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
			fb.Reset()
			fb.WriteString("ROUND(")
			fb.WriteString(cL)
			fb.WriteString(strconv.Itoa(subtotalRow))
			fb.WriteByte('*')
			fb.WriteString(rateRef)
			fb.WriteString(",0)")
			_ = f.SetCellFormula(sheet, cCell, fb.String())
			_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberIDRBold)
		}

		cTot, _ := excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
		_ = f.SetCellFormula(sheet, cTot, fmt.Sprintf("ROUND(%s%d*%s,0)", totColL, subtotalRow, rateRef))
		if !hasAnyVAT {
			_ = f.SetCellStyle(sheet, cTot, cTot, footerGrandTotalIDRStyle)
		} else {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberIDRBold)
		}
		currentFooterRow++

		var vat1_1IDRRow int
		if hasVAT1_1 {
			// VAT 1.1% (IDR)
			vat1_1IDRRow = currentFooterRow
			_ = f.SetRowHeight(sheet, currentFooterRow, 22)
			cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
			cEnd, _ = excelize.CoordinatesToCellName(7, currentFooterRow)
			_ = f.MergeCell(sheet, cStart, cEnd)
			_ = f.SetCellStyle(sheet, cStart, cEnd, footerVat1_1LabelStyle)

			cLabel, _ = excelize.CoordinatesToCellName(8, currentFooterRow)
			_ = f.SetCellValue(sheet, cLabel, "VAT 1.1% (IDR)")
			_ = f.SetCellStyle(sheet, cLabel, cLabel, footerVat1_1LabelStyle)

			for colIdx, expCol := range expandedCols {
				cellCol := 9 + colIdx
				cL := colLetter(cellCol)
				cCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
				if expCol.vatType == "1_1" {
					_ = f.SetCellFormula(sheet, cCell, buildVatFormula("CEILING", cL, subtotalIDRRow, "0.011,1"))
					_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberIDRBold)
				} else {
					_ = f.SetCellValue(sheet, cCell, "-")
					_ = f.SetCellStyle(sheet, cCell, cCell, cellTextCenter)
				}
			}

			cTot, _ = excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
			if numVat1_1Cols > 0 {
				startV1L := colLetter(startVat1_1Col)
				endV1L := colLetter(endVat1_1Col)
				_ = f.SetCellFormula(sheet, cTot, fmt.Sprintf("CEILING(ROUND(SUM(%s%d:%s%d)*%s,0)*0.011,1)", startV1L, subtotalRow, endV1L, subtotalRow, rateRef))
			} else {
				_ = f.SetCellValue(sheet, cTot, 0)
			}
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberIDRBold)
			currentFooterRow++
		}

		var vat11IDRRow int
		if hasVAT11 {
			// VAT 11% (IDR)
			vat11IDRRow = currentFooterRow
			_ = f.SetRowHeight(sheet, currentFooterRow, 22)
			cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
			cEnd, _ = excelize.CoordinatesToCellName(7, currentFooterRow)
			_ = f.MergeCell(sheet, cStart, cEnd)
			_ = f.SetCellStyle(sheet, cStart, cEnd, footerVat11LabelStyle)

			cLabel, _ = excelize.CoordinatesToCellName(8, currentFooterRow)
			_ = f.SetCellValue(sheet, cLabel, "VAT 11% (IDR)")
			_ = f.SetCellStyle(sheet, cLabel, cLabel, footerVat11LabelStyle)

			for colIdx, expCol := range expandedCols {
				cellCol := 9 + colIdx
				cL := colLetter(cellCol)
				cCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
				if expCol.vatType == "11" {
					_ = f.SetCellFormula(sheet, cCell, buildVatFormula("CEILING", cL, subtotalIDRRow, "0.11,1"))
					_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberIDRBold)
				} else {
					_ = f.SetCellValue(sheet, cCell, "-")
					_ = f.SetCellStyle(sheet, cCell, cCell, cellTextCenter)
				}
			}

			cTot, _ = excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
			if numVat11Cols > 0 {
				startV11L := colLetter(startVat11Col)
				endV11L := colLetter(endVat11Col)
				_ = f.SetCellFormula(sheet, cTot, fmt.Sprintf("CEILING(ROUND(SUM(%s%d:%s%d)*%s,0)*0.11,1)", startV11L, subtotalRow, endV11L, subtotalRow, rateRef))
			} else {
				_ = f.SetCellValue(sheet, cTot, 0)
			}
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberIDRBold)
			currentFooterRow++
		}

		if hasAnyVAT {
			// Total (IDR)
			_ = f.SetRowHeight(sheet, currentFooterRow, 22)
			cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
			cEnd, _ = excelize.CoordinatesToCellName(7, currentFooterRow)
			_ = f.MergeCell(sheet, cStart, cEnd)
			_ = f.SetCellStyle(sheet, cStart, cEnd, footerTotalLabelStyle)

			cLabel, _ = excelize.CoordinatesToCellName(8, currentFooterRow)
			_ = f.SetCellValue(sheet, cLabel, "Total (IDR)")
			_ = f.SetCellStyle(sheet, cLabel, cLabel, footerTotalLabelStyle)

			for colIdx, expCol := range expandedCols {
				cellCol := 9 + colIdx
				cL := colLetter(cellCol)
				cCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
				fb.Reset()
				fb.WriteString(cL)
				fb.WriteString(strconv.Itoa(subtotalIDRRow))
				switch expCol.vatType {
				case "1_1":
					fb.WriteByte('+')
					fb.WriteString(cL)
					fb.WriteString(strconv.Itoa(vat1_1IDRRow))
				case "11":
					fb.WriteByte('+')
					fb.WriteString(cL)
					fb.WriteString(strconv.Itoa(vat11IDRRow))
				}
				_ = f.SetCellFormula(sheet, cCell, fb.String())
				_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberIDRBold)
			}

			totIDRParts := []string{fmt.Sprintf("%s%d", totColL, subtotalIDRRow)}
			if hasVAT1_1 {
				totIDRParts = append(totIDRParts, fmt.Sprintf("%s%d", totColL, vat1_1IDRRow))
			}
			if hasVAT11 {
				totIDRParts = append(totIDRParts, fmt.Sprintf("%s%d", totColL, vat11IDRRow))
			}
			cTot, _ = excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
			_ = f.SetCellFormula(sheet, cTot, strings.Join(totIDRParts, "+"))
			_ = f.SetCellStyle(sheet, cTot, cTot, footerGrandTotalIDRStyle)
		}
	}

	// 7. Auto-fit column widths
	colWidths := map[int]float64{
		1: 6,
		2: 22,
		3: 16,
		4: 18,
		5: 22,
		6: 24,
		7: 15,
		8: 18,
	}
	for colIdx, expCol := range expandedCols {
		cellCol := 9 + colIdx
		if expCol.isTrip {
			colWidths[cellCol] = 14
		} else {
			w := float64(len(expCol.chargeName) + 4)
			if w < 16 {
				w = 16
			}
			colWidths[cellCol] = w
		}
	}
	colWidths[totalColIndex] = 20

	for colNum := 1; colNum <= totalCols; colNum++ {
		colLetter, colErr := excelize.ColumnNumberToName(colNum)
		if colErr == nil {
			width := colWidths[colNum]
			if width < 10 {
				width = 10
			}
			_ = f.SetColWidth(sheet, colLetter, colLetter, width)
		}
	}

	// 8. Serialize workbook
	buf, err := f.WriteToBuffer()
	if err != nil {
		log.Printf("[ERROR] [Proforma] Failed to serialize proforma excel workbook: %v", err)
		return nil, "", fmt.Errorf("failed to serialize proforma excel workbook: %w", err)
	}

	clientSlug := sanitizeFilename(result.ClientName)
	filename := fmt.Sprintf("Proforma_Invoice_%s_%s_to_%s.xlsx", clientSlug, result.StartDate, result.DueDate)

	return buf.Bytes(), filename, nil
}
