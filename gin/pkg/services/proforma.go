package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/models"

	"github.com/xuri/excelize/v2"
)

var (
	// ErrProformaClientRequired indicates client criteria is missing.
	ErrProformaClientRequired = errors.New("client_id or client_name is required")
	// ErrProformaDateRequired indicates start_date and due_date are required.
	ErrProformaDateRequired = errors.New("start_date and due_date are required")
	// ErrProformaNoActivities indicates no activities matched the query filter.
	ErrProformaNoActivities = errors.New("no cargo activities found for the specified filter")
)

// ProformaService defines the contract for generating proforma invoices from cargo activities.
type ProformaService interface {
	Generate(ctx context.Context, filter models.ProformaFilter) (*models.ProformaResult, error)
	GenerateExcel(ctx context.Context, filter models.ProformaFilter) ([]byte, string, error)
}

// proformaServiceImpl implements ProformaService using GORM and dynamic SQL temporary tables.
type proformaServiceImpl struct {
	dbInstance          *database.DBInstance
	exchangeRateService ExchangeRateService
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

	// 1. Resolve Client and Activities
	client, activities, err := s.resolveClientAndActivities(ctx, filter)
	if err != nil {
		return nil, err
	}

	fallbackExchangeRate := filter.ExchangeRate
	if fallbackExchangeRate <= 0 {
		fallbackExchangeRate = 16500.0
	}

	// 2. Load Quotations, determine active currency, and prefetch exchange rates
	allRoutes, activeCurrency, needExchangeRate, err := s.resolveQuotationsAndCurrency(ctx, client, activities)
	if err != nil {
		return nil, err
	}

	// Preload exchange rates in-memory for ultra-fast lookups and zero query redundancy
	if needExchangeRate && client != nil && len(activities) > 0 {
		minDate, maxDate := findActivityDateBounds(activities)
		s.exchangeRateService.PreloadBatch(ctx, client.Kurs, minDate, maxDate)
	}

	// Eagerly resolve cached holiday map (YYYYMMDD set) for ultra-low latency holiday matrix calculations
	holidayMap, _ := GetHolidayDateMap(ctx, s.dbInstance)

	// 3. Pre-calculate metrics and consolidate virtual base charge groups
	preCalcs, groupMap, warnings := s.calculateVirtualBaseGroups(ctx, client, activities, allRoutes, activeCurrency, needExchangeRate, fallbackExchangeRate, holidayMap)

	// 4. Generate activity rows with dynamic quotation charges
	rows, chargeColumnOrder, chargeColumnMap, warnings, err := s.buildActivityRows(ctx, client, preCalcs, groupMap, activeCurrency, holidayMap, warnings)
	if err != nil {
		return nil, err
	}

	// 5. Partition columns and compute subtotals, column totals, and grand totals
	rows, chargeColumns, excludeVATCols, includeVATCols, summary := calculateProformaSummary(rows, chargeColumnMap, chargeColumnOrder, activeCurrency, fallbackExchangeRate)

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
	var kursType models.KursType = models.KursKMK
	if client != nil {
		clientName = client.Nama
		kursType = client.Kurs
	}

	return &models.ProformaResult{
		Client:            client,
		ClientName:        clientName,
		StartDate:         trimmedStart,
		DueDate:           trimmedDue,
		ExchangeRate:      fallbackExchangeRate,
		KursType:          kursType,
		Currency:          activeCurrency,
		ChargeColumns:     chargeColumns,
		ExcludeVATColumns: excludeVATCols,
		IncludeVATColumns: includeVATCols,
		Rows:              rows,
		Summary:           summary,
		Warnings:          dedupedWarnings,
	}, nil
}

// resolveClientAndActivities resolves the client entity and retrieves cargo activities sorted chronologically.
func (s *proformaServiceImpl) resolveClientAndActivities(ctx context.Context, filter models.ProformaFilter) (*models.Client, []models.Activity, error) {
	trimmedStart := strings.TrimSpace(filter.StartDate)
	trimmedDue := strings.TrimSpace(filter.DueDate)

	var client *models.Client
	if filter.ClientID != nil && *filter.ClientID > 0 {
		var c models.Client
		if err := s.dbInstance.DB.WithContext(ctx).First(&c, *filter.ClientID).Error; err == nil {
			client = &c
		}
	}
	if client == nil && strings.TrimSpace(filter.ClientName) != "" {
		var c models.Client
		if err := s.dbInstance.DB.WithContext(ctx).
			Where("LOWER(nama) = LOWER(?)", strings.TrimSpace(filter.ClientName)).
			First(&c).Error; err == nil {
			client = &c
		}
	}

	actQuery := s.dbInstance.DB.WithContext(ctx).Model(&models.Activity{}).
		Where("due_date >= ?", trimmedStart+" 00:00:00").
		Where("due_date <= ?", trimmedDue+" 23:59:59").
		Where("LOWER(COALESCE(shipment, '')) <> 'import'")

	if client != nil {
		actQuery = actQuery.Where("client_id = ? OR LOWER(client) = LOWER(?)", client.ClientID, client.Nama)
	} else if strings.TrimSpace(filter.ClientName) != "" {
		actQuery = actQuery.Where("LOWER(client) LIKE ?", "%"+strings.ToLower(strings.TrimSpace(filter.ClientName))+"%")
	}

	var activities []models.Activity
	if err := actQuery.Order("COALESCE(start_date, due_date) ASC, start_date ASC, instruction_no ASC, id ASC").Find(&activities).Error; err != nil {
		return nil, nil, fmt.Errorf("failed to query cargo activities: %w", err)
	}

	// Exclude import activities (shipment containing 'import' or international origins like Singapore)
	filtered := make([]models.Activity, 0, len(activities))
	for _, act := range activities {
		shipmentLower := strings.ToLower(strings.TrimSpace(act.Shipment))
		fromLower := strings.ToLower(strings.TrimSpace(act.FromLocation))
		if strings.Contains(shipmentLower, "import") || strings.Contains(fromLower, "singapore") {
			continue
		}
		filtered = append(filtered, act)
	}
	activities = filtered

	if len(activities) == 0 {
		return nil, nil, ErrProformaNoActivities
	}

	// Deterministic sort by StartDate ASC (fallback to DueDate if StartDate is nil), then instruction_no, then id
	sort.SliceStable(activities, func(i, j int) bool {
		var dI, dJ time.Time
		if activities[i].StartDate != nil {
			dI = *activities[i].StartDate
		} else if activities[i].DueDate != nil {
			dI = *activities[i].DueDate
		}
		if activities[j].StartDate != nil {
			dJ = *activities[j].StartDate
		} else if activities[j].DueDate != nil {
			dJ = *activities[j].DueDate
		}
		if !dI.Equal(dJ) {
			return dI.Before(dJ)
		}
		if activities[i].InstructionNo != activities[j].InstructionNo {
			return activities[i].InstructionNo < activities[j].InstructionNo
		}
		return activities[i].ID < activities[j].ID
	})

	if client == nil && len(activities) > 0 {
		if activities[0].ClientID != nil && *activities[0].ClientID > 0 {
			var c models.Client
			if err := s.dbInstance.DB.WithContext(ctx).First(&c, *activities[0].ClientID).Error; err == nil {
				client = &c
			}
		} else if strings.TrimSpace(activities[0].Client) != "" {
			var c models.Client
			if err := s.dbInstance.DB.WithContext(ctx).
				Where("LOWER(nama) = LOWER(?)", strings.TrimSpace(activities[0].Client)).
				First(&c).Error; err == nil {
				client = &c
			}
		}
	}

	return client, activities, nil
}

// resolveQuotationsAndCurrency retrieves client quotation routes, identifies the dominant active currency, and prefetches required exchange rates.
func (s *proformaServiceImpl) resolveQuotationsAndCurrency(ctx context.Context, client *models.Client, activities []models.Activity) ([]models.QuotationRoute, string, bool, error) {
	var quotations []models.Quotation
	qQuery := s.dbInstance.DB.WithContext(ctx).
		Preload("Routes.PricingItems").
		Where("status != 'Rejected'")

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
		if act.ClientID != nil && *act.ClientID > 0 {
			found := false
			for _, id := range clientIDs {
				if id == *act.ClientID {
					found = true
					break
				}
			}
			if !found {
				clientIDs = append(clientIDs, *act.ClientID)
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
		if err := qQuery.Order("quotation_id DESC").Find(&quotations).Error; err != nil {
			return nil, "", false, fmt.Errorf("failed to fetch quotations: %w", err)
		}
	}

	var allRoutes []models.QuotationRoute
	for _, q := range quotations {
		allRoutes = append(allRoutes, q.Routes...)
	}

	hasIDR := false
	hasUSD := false

currencyScanLoop:
	for _, act := range activities {
		categoryNormalized := strings.ToLower(strings.TrimSpace(act.Category))
		isBankNotes := categoryNormalized == "bank notes" || strings.Contains(categoryNormalized, "bank note")
		if isBankNotes {
			hasIDR = true
		}

		weightNet := act.WeightNetto
		weightGross := act.WeightGross
		if act.UoM != nil && (*act.UoM == models.ActivityUoMGram || strings.EqualFold(string(*act.UoM), "gram")) {
			weightNet = weightNet / 1000.0
			weightGross = weightGross / 1000.0
		}
		chargeableWeight := weightGross
		if client != nil {
			switch client.WeightType {
			case models.WeightNet:
				chargeableWeight = weightNet
			case models.WeightGross:
				chargeableWeight = weightGross
			case models.WeightTryounce:
				if troyNum, err := strconv.ParseFloat(strings.TrimSpace(act.TroyOunce), 64); err == nil && troyNum > 0 {
					chargeableWeight = troyNum
				} else {
					chargeableWeight = weightNet
				}
			}
		}
		if chargeableWeight <= 0 {
			if weightGross > 0 {
				chargeableWeight = weightGross
			} else {
				chargeableWeight = weightNet
			}
		}

		shipmentLower := strings.ToLower(strings.TrimSpace(act.Shipment))
		var targetRouteType models.RouteType = models.RouteDomestic
		if strings.Contains(shipmentLower, "export") {
			targetRouteType = models.RouteExport
		} else if strings.Contains(shipmentLower, "import") {
			targetRouteType = models.RouteImport
		}

		matchedRoute := matchRoute(allRoutes, targetRouteType, act.FromLocation, act.ToLocation, client)
		if matchedRoute != nil {
			for _, item := range matchedRoute.PricingItems {
				if item.MinValueTier != nil && chargeableWeight < *item.MinValueTier {
					continue
				}
				if item.MaxValueTier != nil && chargeableWeight > *item.MaxValueTier {
					continue
				}
				if item.ChargeDenom == models.ChargeDenomIDR {
					hasIDR = true
				} else if item.ChargeDenom == models.ChargeDenomUSD {
					hasUSD = true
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
			if catNorm == "bank notes" || strings.Contains(catNorm, "bank note") {
				needExchangeRate = true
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
			// Prefetch in background goroutine to eliminate live blocking latency (never block user HTTP requests)
			go func() {
				bgCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
				defer cancel()
				_ = s.exchangeRateService.PrefetchRates(bgCtx, clientKurs, distinctDates)
			}()
		}
	}

	return allRoutes, activeCurrency, needExchangeRate, nil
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

// calculateVirtualBaseGroups pre-evaluates metric snapshots per activity and consolidates virtual base charge groups.
func (s *proformaServiceImpl) calculateVirtualBaseGroups(
	ctx context.Context,
	client *models.Client,
	activities []models.Activity,
	allRoutes []models.QuotationRoute,
	activeCurrency string,
	needExchangeRate bool,
	defaultFallbackExchangeRate float64,
	holidayMap map[int]struct{},
) ([]activityPreCalc, map[string]*virtualBaseGroup, []string) {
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
			weightNet = weightNet / 1000.0
			weightGross = weightGross / 1000.0
		}
		chargeableWeight := weightGross
		if client != nil {
			switch client.WeightType {
			case models.WeightNet:
				chargeableWeight = weightNet
			case models.WeightGross:
				chargeableWeight = weightGross
			case models.WeightTryounce:
				if troyNum, err := strconv.ParseFloat(strings.TrimSpace(act.TroyOunce), 64); err == nil && troyNum > 0 {
					chargeableWeight = troyNum
				} else {
					chargeableWeight = weightNet
				}
			}
		}
		if chargeableWeight <= 0 {
			if weightGross > 0 {
				chargeableWeight = weightGross
			} else {
				chargeableWeight = weightNet
			}
		}

		categoryNormalized := strings.ToLower(strings.TrimSpace(act.Category))
		isBankNotes := categoryNormalized == "bank notes" || strings.Contains(categoryNormalized, "bank note")

		var value float64
		if activeCurrency == "USD" {
			value = act.ValueUSD
		} else {
			if isBankNotes {
				curLines := parseCurAmountLines(act.CurAmount)
				var totalValIDR float64
				clientKurs := models.KursKMK
				if client != nil && client.Kurs != "" {
					clientKurs = client.Kurs
				}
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
				if act.CurAmount != "" && strings.Contains(strings.ToUpper(act.CurAmount), "IDR") {
					curLines := parseCurAmountLines(act.CurAmount)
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

		shipmentLower := strings.ToLower(strings.TrimSpace(act.Shipment))
		var targetRouteType models.RouteType = models.RouteDomestic
		if strings.Contains(shipmentLower, "export") {
			targetRouteType = models.RouteExport
		} else if strings.Contains(shipmentLower, "import") {
			targetRouteType = models.RouteImport
		}

		matchedRoute := matchRoute(allRoutes, targetRouteType, act.FromLocation, act.ToLocation, client)

		fromAddrClean := strings.TrimSpace(act.FromAddress)
		toAddrClean := strings.TrimSpace(act.ToAddress)
		canGroup := fromAddrClean != "" && toAddrClean != "" && act.StartDate != nil && act.DueDate != nil && matchedRoute != nil

		groupKey := ""
		if canGroup {
			clientKey := ""
			if act.ClientID != nil && *act.ClientID > 0 {
				clientKey = fmt.Sprintf("ID:%d", *act.ClientID)
			} else {
				clientKey = "NAME:" + strings.ToLower(strings.TrimSpace(act.Client))
			}
			startStr := act.StartDate.Format("2006-01-02")
			dueStr := act.DueDate.Format("2006-01-02")
			fromKey := strings.ToLower(fromAddrClean)
			toKey := strings.ToLower(toAddrClean)
			routeKey := fmt.Sprintf("%d:%s", matchedRoute.RouteID, strings.ToLower(strings.TrimSpace(matchedRoute.RouteName)))
			groupKey = fmt.Sprintf("%s|%s|%s|%s|%s|%s", clientKey, startStr, dueStr, fromKey, toKey, routeKey)

			grp, exists := groupMap[groupKey]
			if !exists {
				grp = &virtualBaseGroup{
					key:               groupKey,
					startDate:         act.StartDate,
					dueDate:           act.DueDate,
					matchedRoute:      matchedRoute,
					exchangeRate:      exchangeRate,
					matchedPricingIdx: -1,
				}
				groupMap[groupKey] = grp
			}
			grp.count++
			grp.totalWeightNet += weightNet
			grp.totalWeightGross += weightGross
			if troyNum, err := strconv.ParseFloat(strings.TrimSpace(act.TroyOunce), 64); err == nil && troyNum > 0 {
				grp.totalTroyOunce += troyNum
			} else {
				grp.totalTroyOunce += weightNet
			}
			grp.totalValue += value
			grp.totalValueUSD += act.ValueUSD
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
		}
	}

	for _, grp := range groupMap {
		if grp.count <= 1 || grp.matchedRoute == nil {
			continue
		}

		grpChargeableW := grp.totalWeightGross
		if client != nil {
			switch client.WeightType {
			case models.WeightNet:
				grpChargeableW = grp.totalWeightNet
			case models.WeightGross:
				grpChargeableW = grp.totalWeightGross
			case models.WeightTryounce:
				grpChargeableW = grp.totalTroyOunce
			}
		}
		if grpChargeableW <= 0 {
			if grp.totalWeightGross > 0 {
				grpChargeableW = grp.totalWeightGross
			} else {
				grpChargeableW = grp.totalWeightNet
			}
		}
		grp.totalChargeableW = grpChargeableW

		for idx, item := range grp.matchedRoute.PricingItems {
			cNameLower := strings.ToLower(strings.TrimSpace(item.ChargeName))
			if strings.Contains(cNameLower, "base") || item.ChargeMatrix == models.ChargeMatrixPerShipment {
				matches, bRate := calculatePricingItem(item, grp.totalChargeableW, grp.totalValue, 0, grp.startDate, grp.dueDate, holidayMap)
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
					break
				}
			}
		}
	}

	return preCalcs, groupMap, warnings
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
) ([]models.ProformaActivityRow, []string, map[string]models.ProformaChargeColumn, []string, error) {
	warnings := initialWarnings
	chargeColumnMap := make(map[string]models.ProformaChargeColumn)
	chargeColumnOrder := make([]string, 0, 16)
	rows := make([]models.ProformaActivityRow, 0, len(preCalcs))

	for _, pre := range preCalcs {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, nil, err
		}

		act := pre.activity
		exchangeRate := pre.exchangeRate
		actRateDate := pre.actRateDate
		weightNet := pre.weightNet
		weightGross := pre.weightGross
		chargeableWeight := pre.chargeableWeight
		isBankNotes := pre.isBankNotes
		value := pre.value
		matchedRoute := pre.matchedRoute

		charges := make(map[string]any)
		charges["currency"] = activeCurrency
		charges["value"] = value

		matchedRouteName := ""
		insuranceDetails := make([]models.ProformaInsuranceDetail, 0)

		if matchedRoute != nil {
			matchedRouteName = matchedRoute.RouteName

			var baseCharge float64
			isGroupedBase := false
			var grp *virtualBaseGroup

			if pre.canGroup {
				if g, ok := groupMap[pre.groupKey]; ok && g.count > 1 {
					isGroupedBase = true
					grp = g
					baseCharge = g.allocatedBaseCharge
				}
			}

			if !isGroupedBase {
				for _, item := range matchedRoute.PricingItems {
					cNameLower := strings.ToLower(strings.TrimSpace(item.ChargeName))
					if strings.Contains(cNameLower, "base") || item.ChargeMatrix == models.ChargeMatrixPerShipment {
						matches, bRate := calculatePricingItem(item, chargeableWeight, value, 0, act.StartDate, act.DueDate, holidayMap)
						if matches {
							if item.IsPercentage() {
								if activeCurrency == "USD" {
									baseCharge = math.Round(bRate*100.0) / 100.0
								} else {
									baseCharge = math.Round(bRate)
								}
							} else {
								if activeCurrency == "IDR" {
									if item.ChargeDenom == models.ChargeDenomUSD {
										baseCharge = math.Round(bRate * exchangeRate)
									} else {
										baseCharge = math.Round(bRate)
									}
								} else {
									if item.ChargeDenom == models.ChargeDenomIDR && exchangeRate > 0 {
										baseCharge = math.Round((bRate/exchangeRate)*100.0) / 100.0
									} else {
										baseCharge = math.Round(bRate*100.0) / 100.0
									}
								}
							}
							break
						}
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
				isBaseItem := strings.Contains(cNameLower, "base") || item.ChargeMatrix == models.ChargeMatrixPerShipment

				if isGroupedBase && isBaseItem {
					if idx == grp.matchedPricingIdx {
						finalVal = grp.allocatedBaseCharge
					} else {
						finalVal = 0.0
					}
				} else if isBankNotes && (matrix == models.ChargeMatrixPercentageBase || matrix == models.ChargeMatrixPerValue) && item.IsPercentage() {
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
					matches, rawCharge := calculatePricingItem(item, chargeableWeight, value, baseCharge, act.StartDate, act.DueDate, holidayMap)
					if !matches {
						if _, exists := charges[chargeName]; !exists {
							charges[chargeName] = 0.0
						}
						continue
					}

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
				}

				if activeCurrency == "IDR" {
					finalVal = math.Round(finalVal)
				} else {
					finalVal = math.Round(finalVal*100.0) / 100.0
				}

				if matrix == models.ChargeMatrixPerTrip {
					charges[chargeName] = map[string]float64{"Collect": finalVal, "Delivery": finalVal}
				} else {
					if finalVal > 0 || charges[chargeName] == nil {
						charges[chargeName] = finalVal
					}
				}

				if _, exists := chargeColumnMap[chargeName]; !exists {
					var subCols []string
					if item.ChargeMatrix == models.ChargeMatrixPerTrip {
						subCols = []string{"Collect", "Delivery"}
					}
					chargeColumnMap[chargeName] = models.ProformaChargeColumn{
						ChargeName:   chargeName,
						ChargeDenom:  string(item.ChargeDenom),
						ChargeMatrix: string(item.ChargeMatrix),
						IsIncludeVAT: item.IsIncludeVAT,
						SortOrder:    item.SortOrder,
						SubColumns:   subCols,
					}
					chargeColumnOrder = append(chargeColumnOrder, chargeName)
				}
			}
		}

		row := models.ProformaActivityRow{
			ActivityID:       act.ID,
			InstructionNo:    act.InstructionNo,
			ORNumber:         act.ORNumber,
			AWBSMU:           act.AWBSMU,
			Client:           act.Client,
			ClientID:         act.ClientID,
			FromLocation:     act.FromLocation,
			ToLocation:       act.ToLocation,
			FromAddress:      act.FromAddress,
			ToAddress:        act.ToAddress,
			Shipment:         act.Shipment,
			Method:           act.Method,
			StartDate:        act.StartDate,
			DueDate:          act.DueDate,
			WeightNetto:      weightNet,
			WeightGross:      weightGross,
			ChargeableWeight: chargeableWeight,
			UoM:              act.UoM,
			ValueUSD:         act.ValueUSD,
			CurAmount:        act.CurAmount,
			MatchedRouteName: matchedRouteName,
			Currency:         activeCurrency,
			Charges:          charges,
			InsuranceDetails: insuranceDetails,
		}

		rows = append(rows, row)
	}

	return rows, chargeColumnOrder, chargeColumnMap, warnings, nil
}

// calculateProformaSummary computes column totals, row subtotals, VAT partitions, and aggregated grand totals.
func calculateProformaSummary(
	rows []models.ProformaActivityRow,
	chargeColumnMap map[string]models.ProformaChargeColumn,
	chargeColumnOrder []string,
	activeCurrency string,
	fallbackExchangeRate float64,
) ([]models.ProformaActivityRow, []models.ProformaChargeColumn, []string, []string, models.ProformaSummary) {
	sort.SliceStable(chargeColumnOrder, func(i, j int) bool {
		return chargeColumnMap[chargeColumnOrder[i]].SortOrder < chargeColumnMap[chargeColumnOrder[j]].SortOrder
	})

	excludeVATCols := make([]string, 0, len(chargeColumnOrder))
	includeVATCols := make([]string, 0, len(chargeColumnOrder))
	chargeColumns := make([]models.ProformaChargeColumn, 0, len(chargeColumnOrder))

	for _, cName := range chargeColumnOrder {
		col := chargeColumnMap[cName]
		chargeColumns = append(chargeColumns, col)
		if col.IsIncludeVAT {
			includeVATCols = append(includeVATCols, cName)
		} else {
			excludeVATCols = append(excludeVATCols, cName)
		}
	}

	colTotals := make(map[string]any)
	numTotals := make(map[string]float64)
	tripTotals := make(map[string]map[string]float64)
	var grandTotalExclude, grandTotalInclude float64

	getChargeValues := func(v any) (total float64, collect float64, delivery float64, isTrip bool) {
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

	for i := range rows {
		var subEx, subInc float64

		for _, col := range excludeVATCols {
			tot, c, d, isTrip := getChargeValues(rows[i].Charges[col])
			subEx += tot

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

		for _, col := range includeVATCols {
			tot, c, d, isTrip := getChargeValues(rows[i].Charges[col])
			subInc += tot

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
			rows[i].SubtotalExcludeVAT = math.Round(subEx)
			rows[i].SubtotalIncludeVAT = math.Round(subInc)
			rows[i].Total = math.Round(subEx + subInc)
			rows[i].SubtotalExcludeVATIDR = rows[i].SubtotalExcludeVAT
			rows[i].SubtotalIncludeVATIDR = rows[i].SubtotalIncludeVAT
			rows[i].TotalIDR = rows[i].Total
		} else {
			rows[i].SubtotalExcludeVAT = math.Round(subEx*100) / 100
			rows[i].SubtotalIncludeVAT = math.Round(subInc*100) / 100
			rows[i].Total = math.Round((subEx+subInc)*100) / 100
			if fallbackExchangeRate > 0 {
				rows[i].SubtotalExcludeVATIDR = math.Round(rows[i].SubtotalExcludeVAT * fallbackExchangeRate)
				rows[i].SubtotalIncludeVATIDR = math.Round(rows[i].SubtotalIncludeVAT * fallbackExchangeRate)
				rows[i].TotalIDR = rows[i].SubtotalExcludeVATIDR + rows[i].SubtotalIncludeVATIDR
			}
		}

		grandTotalExclude += rows[i].SubtotalExcludeVAT
		grandTotalInclude += rows[i].SubtotalIncludeVAT
	}

	for _, col := range chargeColumnOrder {
		if chargeColumnMap[col].ChargeMatrix == string(models.ChargeMatrixPerTrip) {
			if tripTotals[col] != nil {
				colTotals[col] = tripTotals[col]
			} else {
				colTotals[col] = map[string]float64{"Collect": 0, "Delivery": 0}
			}
		} else {
			if activeCurrency == "IDR" {
				colTotals[col] = math.Round(numTotals[col])
			} else {
				colTotals[col] = math.Round(numTotals[col]*100) / 100
			}
		}
	}

	summary := models.ProformaSummary{
		Currency:        activeCurrency,
		ColumnTotals:    colTotals,
		TotalExcludeVAT: grandTotalExclude,
		TotalIncludeVAT: grandTotalInclude,
		GrandTotal:      grandTotalExclude + grandTotalInclude,
	}
	if activeCurrency == "IDR" {
		summary.TotalExcludeVAT = math.Round(summary.TotalExcludeVAT)
		summary.TotalIncludeVAT = math.Round(summary.TotalIncludeVAT)
		summary.GrandTotal = math.Round(summary.GrandTotal)
		summary.TotalExcludeVATIDR = summary.TotalExcludeVAT
		summary.TotalIncludeVATIDR = summary.TotalIncludeVAT
		summary.GrandTotalIDR = summary.GrandTotal
	} else {
		summary.TotalExcludeVAT = math.Round(summary.TotalExcludeVAT*100) / 100
		summary.TotalIncludeVAT = math.Round(summary.TotalIncludeVAT*100) / 100
		summary.GrandTotal = math.Round(summary.GrandTotal*100) / 100
		if fallbackExchangeRate > 0 {
			summary.TotalExcludeVATIDR = math.Round(summary.TotalExcludeVAT * fallbackExchangeRate)
			summary.TotalIncludeVATIDR = math.Round(summary.TotalIncludeVAT * fallbackExchangeRate)
			summary.GrandTotalIDR = summary.TotalExcludeVATIDR + summary.TotalIncludeVATIDR
		}
	}

	return rows, chargeColumns, excludeVATCols, includeVATCols, summary
}

// matchRoute searches among candidate routes for one matching the target route type,
// origin/destination locations, and carrier constraints.
func matchRoute(routes []models.QuotationRoute, rType models.RouteType, from, to string, client *models.Client) *models.QuotationRoute {
	trimmedFrom := strings.TrimSpace(from)
	trimmedTo := strings.TrimSpace(to)

	// Pass 1: exact RouteType, OriginName and DestinationName
	for i := range routes {
		r := &routes[i]
		if r.RouteType != rType {
			continue
		}

		if rType == models.RouteExport && client != nil && client.CarrierCode != nil && *client.CarrierCode != "" {
			if !strings.EqualFold(strings.TrimSpace(r.CarrierCode), strings.TrimSpace(*client.CarrierCode)) {
				continue
			}
		}

		if strings.EqualFold(strings.TrimSpace(r.OriginName), trimmedFrom) &&
			strings.EqualFold(strings.TrimSpace(r.DestinationName), trimmedTo) {
			return r
		}
	}

	// Pass 2: for domestic, retry with empty OriginName and DestinationName (fallback/default route)
	if rType == models.RouteDomestic {
		for i := range routes {
			r := &routes[i]
			if r.RouteType == models.RouteDomestic {
				if strings.TrimSpace(r.OriginName) == "" && strings.TrimSpace(r.DestinationName) == "" {
					return r
				}
			}
		}
	}

	return nil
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

// virtualBaseGroup tracks combined virtual metrics for instructions sharing the same client, dates, route, and addresses.
type virtualBaseGroup struct {
	key                 string
	count               int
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
	activity         models.Activity
	exchangeRate     float64
	actRateDate      *time.Time
	weightNet        float64
	weightGross      float64
	chargeableWeight float64
	isBankNotes      bool
	value            float64
	matchedRoute     *models.QuotationRoute
	canGroup         bool
	groupKey         string
}

// calculatePricingItem evaluates a pricing item against weight, declared nominal value, base charge, and dates.
func calculatePricingItem(item models.QuotationPricingItem, weight, value, baseCharge float64, start, due *time.Time, holidayMap ...map[int]struct{}) (bool, float64) {
	var hMap map[int]struct{}
	if len(holidayMap) > 0 {
		hMap = holidayMap[0]
	}

	rate := 0.0
	if item.RateAmount != nil {
		rate = *item.RateAmount
	}

	switch item.ChargeMatrix {
	case models.ChargeMatrixPerKg:
		// Check tier bracket: if null or <= 0, then it's not tiering (no boundary)
		if item.MinValueTier != nil && *item.MinValueTier > 0 && weight < *item.MinValueTier {
			return false, 0
		}
		if item.MaxValueTier != nil && *item.MaxValueTier > 0 && weight > *item.MaxValueTier {
			return false, 0
		}
		return true, weight * rate

	case models.ChargeMatrixPerAdditionalKg:
		if item.MinValueTier != nil && *item.MinValueTier > 0 && weight <= *item.MinValueTier {
			return true, 0
		}
		billableWeight := weight
		if item.MinValueTier != nil && *item.MinValueTier > 0 {
			billableWeight = math.Max(0.0, weight-*item.MinValueTier)
		}
		return true, billableWeight * rate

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
		days := 1.0
		if start != nil && due != nil && !due.Before(*start) {
			days = math.Max(1.0, math.Round(due.Sub(*start).Hours()/24.0))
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
			if baseCharge > 0 {
				return true, baseCharge * (rate / 100.0)
			}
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
			code := strings.ToUpper(strings.TrimSpace(fields[0]))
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

type proformaExcelColumn struct {
	chargeName string
	subColName string // "Collect", "Delivery", or ""
	isExclude  bool
	isInclude  bool
	isTrip     bool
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

func getColVat(result *models.ProformaResult, colName string, subCol string) float64 {
	rawVal := result.Summary.ColumnTotals[colName]
	var colVal float64
	if subCol != "" {
		colVal = getChargeTripVal(rawVal, subCol)
	} else {
		colVal = getScalarChargeVal(rawVal)
	}
	if result.Currency == "USD" {
		return math.Round(colVal*0.011*100) / 100
	}
	return math.Ceil(colVal * 0.011)
}

func getColTotal(result *models.ProformaResult, colName string, subCol string) float64 {
	rawVal := result.Summary.ColumnTotals[colName]
	var colVal float64
	if subCol != "" {
		colVal = getChargeTripVal(rawVal, subCol)
	} else {
		colVal = getScalarChargeVal(rawVal)
	}
	vat := getColVat(result, colName, subCol)
	if result.Currency == "USD" {
		return math.Round((colVal+vat)*100) / 100
	}
	return colVal + vat
}

func getColSubtotalIDR(result *models.ProformaResult, colName string, subCol string) float64 {
	rate := result.ExchangeRate
	rawVal := result.Summary.ColumnTotals[colName]
	var colVal float64
	if subCol != "" {
		colVal = getChargeTripVal(rawVal, subCol)
	} else {
		colVal = getScalarChargeVal(rawVal)
	}
	return math.Round(colVal * rate)
}

func getColVatIDR(result *models.ProformaResult, colName string, subCol string) float64 {
	subIDR := getColSubtotalIDR(result, colName, subCol)
	return math.Ceil(subIDR * 0.011)
}

func getColTotalIDR(result *models.ProformaResult, colName string, subCol string) float64 {
	return getColSubtotalIDR(result, colName, subCol) + getColVatIDR(result, colName, subCol)
}

func computeVatAmount(result *models.ProformaResult) float64 {
	var sum float64
	for _, col := range result.ExcludeVATColumns {
		if isTripCol(result, col) {
			sum += getColVat(result, col, "Collect") + getColVat(result, col, "Delivery")
		} else {
			sum += getColVat(result, col, "")
		}
	}
	if result.Currency == "USD" {
		return math.Round(sum*100) / 100
	}
	return math.Ceil(sum)
}

func computeVatInIDR(result *models.ProformaResult) float64 {
	var sum float64
	for _, col := range result.ExcludeVATColumns {
		if isTripCol(result, col) {
			sum += getColVatIDR(result, col, "Collect") + getColVatIDR(result, col, "Delivery")
		} else {
			sum += getColVatIDR(result, col, "")
		}
	}
	return sum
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

	superExcludeStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"D97706"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "FFFFFF"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})

	superIncludeStyle, _ := f.NewStyle(&excelize.Style{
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

	headerExcludeStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FEF3C7"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "92400E"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})

	headerIncludeStyle, _ := f.NewStyle(&excelize.Style{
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

	footerVatLabelStyle, _ := f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "D97706"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFFBEB"}, Pattern: 1},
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
	var expandedCols []proformaExcelColumn
	for _, cName := range result.ExcludeVATColumns {
		if isTripCol(result, cName) {
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "Collect", isExclude: true, isTrip: true})
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "Delivery", isExclude: true, isTrip: true})
		} else {
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "", isExclude: true, isTrip: false})
		}
	}
	for _, cName := range result.IncludeVATColumns {
		if isTripCol(result, cName) {
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "Collect", isInclude: true, isTrip: true})
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "Delivery", isInclude: true, isTrip: true})
		} else {
			expandedCols = append(expandedCols, proformaExcelColumn{chargeName: cName, subColName: "", isInclude: true, isTrip: false})
		}
	}

	totalCols := 7 + len(expandedCols) + 1
	totalColIndex := totalCols

	// Calculate Exclude and Include ranges
	numExcludeCols := 0
	for _, c := range expandedCols {
		if c.isExclude {
			numExcludeCols++
		}
	}
	numIncludeCols := len(expandedCols) - numExcludeCols

	startExcludeCol := 8
	endExcludeCol := startExcludeCol + numExcludeCols - 1
	startIncludeCol := startExcludeCol + numExcludeCols
	endIncludeCol := startIncludeCol + numIncludeCols - 1

	hasTrip := hasTripCol(result)
	hasVATGrouping := len(result.ExcludeVATColumns) > 0 || len(result.IncludeVATColumns) > 0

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

	if hasVATGrouping {
		// Super Header (Row 4)
		_ = f.MergeCell(sheet, "A4", "G4")
		_ = f.SetCellValue(sheet, "A4", "CARGO ACTIVITY DETAILS")
		_ = f.SetCellStyle(sheet, "A4", "G4", superActivityStyle)

		if numExcludeCols > 0 {
			c1, _ := excelize.CoordinatesToCellName(startExcludeCol, 4)
			c2, _ := excelize.CoordinatesToCellName(endExcludeCol, 4)
			_ = f.MergeCell(sheet, c1, c2)
			_ = f.SetCellValue(sheet, c1, "INVOICE (exclude 1,1% VAT)")
			_ = f.SetCellStyle(sheet, c1, c2, superExcludeStyle)
		}

		if numIncludeCols > 0 {
			c1, _ := excelize.CoordinatesToCellName(startIncludeCol, 4)
			c2, _ := excelize.CoordinatesToCellName(endIncludeCol, 4)
			_ = f.MergeCell(sheet, c1, c2)
			_ = f.SetCellValue(sheet, c1, "INVOICE (include 1,1% VAT)")
			_ = f.SetCellStyle(sheet, c1, c2, superIncludeStyle)
		}

		totC, _ := excelize.CoordinatesToCellName(totalColIndex, 4)
		_ = f.SetCellValue(sheet, totC, "TOTAL")
		_ = f.SetCellStyle(sheet, totC, totC, superTotalStyle)

		_ = f.SetRowHeight(sheet, 5, 24)

		if hasTrip {
			_ = f.SetRowHeight(sheet, 6, 20)
			dataStartRow = 7

			// Activity columns 1..7 merged vertically rows 5 to 6
			colNames := []string{"No.", "Instruction No.", "OR Number", "Route (From -> To)", "Date Trip", "Weight (Kg)", fmt.Sprintf("Value (%s)", result.Currency)}
			for i := 1; i <= 7; i++ {
				c1, _ := excelize.CoordinatesToCellName(i, 5)
				c2, _ := excelize.CoordinatesToCellName(i, 6)
				_ = f.MergeCell(sheet, c1, c2)
				_ = f.SetCellValue(sheet, c1, colNames[i-1])
				_ = f.SetCellStyle(sheet, c1, c2, headerActivityStyle)
			}

			// Charge columns
			currCol := 8
			for _, colName := range result.ExcludeVATColumns {
				if isTripCol(result, colName) {
					c1, _ := excelize.CoordinatesToCellName(currCol, 5)
					c2, _ := excelize.CoordinatesToCellName(currCol+1, 5)
					_ = f.MergeCell(sheet, c1, c2)
					_ = f.SetCellValue(sheet, c1, colName)
					_ = f.SetCellStyle(sheet, c1, c2, headerExcludeStyle)

					sub1, _ := excelize.CoordinatesToCellName(currCol, 6)
					sub2, _ := excelize.CoordinatesToCellName(currCol+1, 6)
					_ = f.SetCellValue(sheet, sub1, "Collect")
					_ = f.SetCellValue(sheet, sub2, "Delivery")
					_ = f.SetCellStyle(sheet, sub1, sub1, headerExcludeStyle)
					_ = f.SetCellStyle(sheet, sub2, sub2, headerExcludeStyle)
					currCol += 2
				} else {
					c1, _ := excelize.CoordinatesToCellName(currCol, 5)
					c2, _ := excelize.CoordinatesToCellName(currCol, 6)
					_ = f.MergeCell(sheet, c1, c2)
					_ = f.SetCellValue(sheet, c1, colName)
					_ = f.SetCellStyle(sheet, c1, c2, headerExcludeStyle)
					currCol++
				}
			}

			for _, colName := range result.IncludeVATColumns {
				if isTripCol(result, colName) {
					c1, _ := excelize.CoordinatesToCellName(currCol, 5)
					c2, _ := excelize.CoordinatesToCellName(currCol+1, 5)
					_ = f.MergeCell(sheet, c1, c2)
					_ = f.SetCellValue(sheet, c1, colName)
					_ = f.SetCellStyle(sheet, c1, c2, headerIncludeStyle)

					sub1, _ := excelize.CoordinatesToCellName(currCol, 6)
					sub2, _ := excelize.CoordinatesToCellName(currCol+1, 6)
					_ = f.SetCellValue(sheet, sub1, "Collect")
					_ = f.SetCellValue(sheet, sub2, "Delivery")
					_ = f.SetCellStyle(sheet, sub1, sub1, headerIncludeStyle)
					_ = f.SetCellStyle(sheet, sub2, sub2, headerIncludeStyle)
					currCol += 2
				} else {
					c1, _ := excelize.CoordinatesToCellName(currCol, 5)
					c2, _ := excelize.CoordinatesToCellName(currCol, 6)
					_ = f.MergeCell(sheet, c1, c2)
					_ = f.SetCellValue(sheet, c1, colName)
					_ = f.SetCellStyle(sheet, c1, c2, headerIncludeStyle)
					currCol++
				}
			}

			// Total column merged vertically rows 5 to 6
			tot1, _ := excelize.CoordinatesToCellName(totalColIndex, 5)
			tot2, _ := excelize.CoordinatesToCellName(totalColIndex, 6)
			_ = f.MergeCell(sheet, tot1, tot2)
			_ = f.SetCellValue(sheet, tot1, fmt.Sprintf("TOTAL (%s)", result.Currency))
			_ = f.SetCellStyle(sheet, tot1, tot2, headerTotalStyle)

		} else {
			dataStartRow = 6

			colNames := []string{"No.", "Instruction No.", "OR Number", "Route (From -> To)", "Date Trip", "Weight (Kg)", fmt.Sprintf("Value (%s)", result.Currency)}
			for i := 1; i <= 7; i++ {
				c, _ := excelize.CoordinatesToCellName(i, 5)
				_ = f.SetCellValue(sheet, c, colNames[i-1])
				_ = f.SetCellStyle(sheet, c, c, headerActivityStyle)
			}

			currCol := 8
			for _, colName := range result.ExcludeVATColumns {
				c, _ := excelize.CoordinatesToCellName(currCol, 5)
				_ = f.SetCellValue(sheet, c, colName)
				_ = f.SetCellStyle(sheet, c, c, headerExcludeStyle)
				currCol++
			}
			for _, colName := range result.IncludeVATColumns {
				c, _ := excelize.CoordinatesToCellName(currCol, 5)
				_ = f.SetCellValue(sheet, c, colName)
				_ = f.SetCellStyle(sheet, c, c, headerIncludeStyle)
				currCol++
			}

			tot, _ := excelize.CoordinatesToCellName(totalColIndex, 5)
			_ = f.SetCellValue(sheet, tot, fmt.Sprintf("TOTAL (%s)", result.Currency))
			_ = f.SetCellStyle(sheet, tot, tot, headerTotalStyle)
		}

	} else {
		// Single Header row
		dataStartRow = 5
		colNames := []string{"No.", "Instruction No.", "OR Number", "Route (From -> To)", "Date Trip", "Weight (Kg)", fmt.Sprintf("Value (%s)", result.Currency)}
		for i := 1; i <= 7; i++ {
			c, _ := excelize.CoordinatesToCellName(i, 4)
			_ = f.SetCellValue(sheet, c, colNames[i-1])
			_ = f.SetCellStyle(sheet, c, c, headerActivityStyle)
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

		cRoute, _ := excelize.CoordinatesToCellName(4, currentRow)
		_ = f.SetCellValue(sheet, cRoute, fmt.Sprintf("%s -> %s", row.FromLocation, row.ToLocation))
		_ = f.SetCellStyle(sheet, cRoute, cRoute, cellTextCenter)

		cDates, _ := excelize.CoordinatesToCellName(5, currentRow)
		_ = f.SetCellValue(sheet, cDates, formatDateRange(row.StartDate, row.DueDate))
		_ = f.SetCellStyle(sheet, cDates, cDates, cellTextCenter)

		cWeight, _ := excelize.CoordinatesToCellName(6, currentRow)
		_ = f.SetCellValue(sheet, cWeight, row.ChargeableWeight)
		_ = f.SetCellStyle(sheet, cWeight, cWeight, cellNumberUSD)

		cVal, _ := excelize.CoordinatesToCellName(7, currentRow)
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
			cellCol := 8 + colIdx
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
		_ = f.SetCellValue(sheet, cTot, row.Total)
		if result.Currency == "USD" {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberUSDBold)
		} else {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberIDRBold)
		}
	}

	// 6. Populate Footer Rows
	lastDataRow := dataStartRow + len(result.Rows) - 1
	currentFooterRow := lastDataRow + 1
	hasExcludeVAT := len(result.ExcludeVATColumns) > 0

	// Footer Row 1: SubTotal (or Total if !hasExcludeVAT)
	_ = f.SetRowHeight(sheet, currentFooterRow, 22)
	cStart, _ := excelize.CoordinatesToCellName(1, currentFooterRow)
	cEnd, _ := excelize.CoordinatesToCellName(6, currentFooterRow)
	_ = f.MergeCell(sheet, cStart, cEnd)
	_ = f.SetCellStyle(sheet, cStart, cEnd, footerLabelStyle)

	cLabel, _ := excelize.CoordinatesToCellName(7, currentFooterRow)
	subtotalLabel := fmt.Sprintf("Total (%s)", result.Currency)
	if hasExcludeVAT {
		subtotalLabel = fmt.Sprintf("SubTotal (%s)", result.Currency)
	}
	_ = f.SetCellValue(sheet, cLabel, subtotalLabel)
	_ = f.SetCellStyle(sheet, cLabel, cLabel, footerLabelStyle)

	for colIdx, expCol := range expandedCols {
		cellCol := 8 + colIdx
		cTot, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
		var colTotal float64
		if expCol.isTrip {
			colTotal = getChargeTripVal(result.Summary.ColumnTotals[expCol.chargeName], expCol.subColName)
		} else {
			colTotal = getScalarChargeVal(result.Summary.ColumnTotals[expCol.chargeName])
		}
		_ = f.SetCellValue(sheet, cTot, colTotal)
		if result.Currency == "USD" {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberUSDBold)
		} else {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberIDRBold)
		}
	}

	cGrandTot, _ := excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
	_ = f.SetCellValue(sheet, cGrandTot, result.Summary.GrandTotal)
	if !hasExcludeVAT && result.Currency != "USD" {
		_ = f.SetCellStyle(sheet, cGrandTot, cGrandTot, footerGrandTotalIDRStyle)
	} else if !hasExcludeVAT && result.Currency == "USD" {
		_ = f.SetCellStyle(sheet, cGrandTot, cGrandTot, footerGrandTotalUSDStyle)
	} else if result.Currency == "USD" {
		_ = f.SetCellStyle(sheet, cGrandTot, cGrandTot, cellNumberUSDBold)
	} else {
		_ = f.SetCellStyle(sheet, cGrandTot, cGrandTot, cellNumberIDRBold)
	}
	currentFooterRow++

	// Footer Rows 2 & 3: VAT 1.1% & Total (when hasExcludeVAT)
	vatAmount := computeVatAmount(result)
	if hasExcludeVAT {
		// VAT 1.1%
		_ = f.SetRowHeight(sheet, currentFooterRow, 22)
		cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
		cEnd, _ = excelize.CoordinatesToCellName(6, currentFooterRow)
		_ = f.MergeCell(sheet, cStart, cEnd)
		_ = f.SetCellStyle(sheet, cStart, cEnd, footerVatLabelStyle)

		cLabel, _ = excelize.CoordinatesToCellName(7, currentFooterRow)
		_ = f.SetCellValue(sheet, cLabel, fmt.Sprintf("VAT 1.1%% (%s)", result.Currency))
		_ = f.SetCellStyle(sheet, cLabel, cLabel, footerVatLabelStyle)

		for colIdx, expCol := range expandedCols {
			cellCol := 8 + colIdx
			cCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
			if expCol.isExclude {
				vat := getColVat(result, expCol.chargeName, expCol.subColName)
				_ = f.SetCellValue(sheet, cCell, vat)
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

		cTot, _ := excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
		_ = f.SetCellValue(sheet, cTot, vatAmount)
		if result.Currency == "USD" {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberUSDBold)
		} else {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberIDRBold)
		}
		currentFooterRow++

		// Total (active currency)
		_ = f.SetRowHeight(sheet, currentFooterRow, 22)
		cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
		cEnd, _ = excelize.CoordinatesToCellName(6, currentFooterRow)
		_ = f.MergeCell(sheet, cStart, cEnd)
		_ = f.SetCellStyle(sheet, cStart, cEnd, footerTotalLabelStyle)

		cLabel, _ = excelize.CoordinatesToCellName(7, currentFooterRow)
		_ = f.SetCellValue(sheet, cLabel, fmt.Sprintf("Total (%s)", result.Currency))
		_ = f.SetCellStyle(sheet, cLabel, cLabel, footerTotalLabelStyle)

		for colIdx, expCol := range expandedCols {
			cellCol := 8 + colIdx
			cCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
			var colTot float64
			if expCol.isExclude {
				colTot = getColTotal(result, expCol.chargeName, expCol.subColName)
			} else {
				if expCol.isTrip {
					colTot = getChargeTripVal(result.Summary.ColumnTotals[expCol.chargeName], expCol.subColName)
				} else {
					colTot = getScalarChargeVal(result.Summary.ColumnTotals[expCol.chargeName])
				}
			}
			_ = f.SetCellValue(sheet, cCell, colTot)
			if result.Currency == "USD" {
				_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberUSDBold)
			} else {
				_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberIDRBold)
			}
		}

		finalTotal := result.Summary.GrandTotal + vatAmount
		if result.Currency == "USD" {
			finalTotal = math.Round((result.Summary.GrandTotal+vatAmount)*100) / 100
		}
		cTot, _ = excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
		_ = f.SetCellValue(sheet, cTot, finalTotal)
		if result.Currency == "USD" {
			_ = f.SetCellStyle(sheet, cTot, cTot, footerGrandTotalUSDStyle)
		} else {
			_ = f.SetCellStyle(sheet, cTot, cTot, footerGrandTotalIDRStyle)
		}
		currentFooterRow++
	}

	// Footer: Converted IDR (when currency == "USD")
	if result.Currency == "USD" {
		// SubTotal (IDR)
		_ = f.SetRowHeight(sheet, currentFooterRow, 22)
		cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
		cEnd, _ = excelize.CoordinatesToCellName(6, currentFooterRow)
		_ = f.MergeCell(sheet, cStart, cEnd)
		_ = f.SetCellStyle(sheet, cStart, cEnd, footerIDRLabelStyle)

		cLabel, _ = excelize.CoordinatesToCellName(7, currentFooterRow)
		_ = f.SetCellValue(sheet, cLabel, fmt.Sprintf("SubTotal (IDR @ Rp %s)", formatNumberSep(result.ExchangeRate, 0)))
		_ = f.SetCellStyle(sheet, cLabel, cLabel, footerIDRLabelStyle)

		for colIdx, expCol := range expandedCols {
			cellCol := 8 + colIdx
			cCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
			subIDR := getColSubtotalIDR(result, expCol.chargeName, expCol.subColName)
			_ = f.SetCellValue(sheet, cCell, subIDR)
			_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberIDRBold)
		}

		subtotalIDR := math.Round(result.Summary.GrandTotal * result.ExchangeRate)
		if result.Summary.GrandTotalIDR > 0 {
			subtotalIDR = result.Summary.GrandTotalIDR
		}
		cTot, _ := excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
		_ = f.SetCellValue(sheet, cTot, subtotalIDR)
		if !hasExcludeVAT {
			_ = f.SetCellStyle(sheet, cTot, cTot, footerGrandTotalIDRStyle)
		} else {
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberIDRBold)
		}
		currentFooterRow++

		if hasExcludeVAT {
			// VAT 1.1% (IDR)
			_ = f.SetRowHeight(sheet, currentFooterRow, 22)
			cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
			cEnd, _ = excelize.CoordinatesToCellName(6, currentFooterRow)
			_ = f.MergeCell(sheet, cStart, cEnd)
			_ = f.SetCellStyle(sheet, cStart, cEnd, footerVatLabelStyle)

			cLabel, _ = excelize.CoordinatesToCellName(7, currentFooterRow)
			_ = f.SetCellValue(sheet, cLabel, "VAT 1.1% (IDR)")
			_ = f.SetCellStyle(sheet, cLabel, cLabel, footerVatLabelStyle)

			for colIdx, expCol := range expandedCols {
				cellCol := 8 + colIdx
				cCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
				if expCol.isExclude {
					vatIDR := getColVatIDR(result, expCol.chargeName, expCol.subColName)
					_ = f.SetCellValue(sheet, cCell, vatIDR)
					_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberIDRBold)
				} else {
					_ = f.SetCellValue(sheet, cCell, "-")
					_ = f.SetCellStyle(sheet, cCell, cCell, cellTextCenter)
				}
			}

			vatInIDR := computeVatInIDR(result)
			cTot, _ = excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
			_ = f.SetCellValue(sheet, cTot, vatInIDR)
			_ = f.SetCellStyle(sheet, cTot, cTot, cellNumberIDRBold)
			currentFooterRow++

			// Total (IDR)
			_ = f.SetRowHeight(sheet, currentFooterRow, 22)
			cStart, _ = excelize.CoordinatesToCellName(1, currentFooterRow)
			cEnd, _ = excelize.CoordinatesToCellName(6, currentFooterRow)
			_ = f.MergeCell(sheet, cStart, cEnd)
			_ = f.SetCellStyle(sheet, cStart, cEnd, footerTotalLabelStyle)

			cLabel, _ = excelize.CoordinatesToCellName(7, currentFooterRow)
			_ = f.SetCellValue(sheet, cLabel, "Total (IDR)")
			_ = f.SetCellStyle(sheet, cLabel, cLabel, footerTotalLabelStyle)

			for colIdx, expCol := range expandedCols {
				cellCol := 8 + colIdx
				cCell, _ := excelize.CoordinatesToCellName(cellCol, currentFooterRow)
				var totIDR float64
				if expCol.isExclude {
					totIDR = getColTotalIDR(result, expCol.chargeName, expCol.subColName)
				} else {
					totIDR = getColSubtotalIDR(result, expCol.chargeName, expCol.subColName)
				}
				_ = f.SetCellValue(sheet, cCell, totIDR)
				_ = f.SetCellStyle(sheet, cCell, cCell, cellNumberIDRBold)
			}

			finalTotalIDR := subtotalIDR + vatInIDR
			cTot, _ = excelize.CoordinatesToCellName(totalColIndex, currentFooterRow)
			_ = f.SetCellValue(sheet, cTot, finalTotalIDR)
			_ = f.SetCellStyle(sheet, cTot, cTot, footerGrandTotalIDRStyle)
			currentFooterRow++
		}
	}

	// 7. Auto-fit column widths
	colWidths := map[int]float64{
		1: 6,
		2: 22,
		3: 16,
		4: 22,
		5: 24,
		6: 15,
		7: 18,
	}
	for colIdx, expCol := range expandedCols {
		cellCol := 8 + colIdx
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
		return nil, "", fmt.Errorf("failed to serialize proforma excel workbook: %w", err)
	}

	clientSlug := sanitizeFilename(result.ClientName)
	filename := fmt.Sprintf("Proforma_Invoice_%s_%s_to_%s.xlsx", clientSlug, result.StartDate, result.DueDate)

	return buf.Bytes(), filename, nil
}
