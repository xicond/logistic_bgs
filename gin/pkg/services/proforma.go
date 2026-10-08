package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/models"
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

	// 1. Resolve Client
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

	// 2. Fetch Cargo Activities within due date range
	actQuery := s.dbInstance.DB.WithContext(ctx).Model(&models.Activity{}).
		Where("due_date >= ?", trimmedStart+" 00:00:00").
		Where("due_date <= ?", trimmedDue+" 23:59:59")

	if client != nil {
		actQuery = actQuery.Where("client_id = ? OR LOWER(client) = LOWER(?)", client.ClientID, client.Nama)
	} else if strings.TrimSpace(filter.ClientName) != "" {
		actQuery = actQuery.Where("LOWER(client) LIKE ?", "%"+strings.ToLower(strings.TrimSpace(filter.ClientName))+"%")
	}

	var activities []models.Activity
	if err := actQuery.Order("start_date ASC, instruction_no ASC, id ASC").Find(&activities).Error; err != nil {
		return nil, fmt.Errorf("failed to query cargo activities: %w", err)
	}

	if len(activities) == 0 {
		return nil, ErrProformaNoActivities
	}

	// If client wasn't resolved yet, try resolving from the first activity's client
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

	// Default fallback exchange rate determination: default 16500 if not specified
	defaultFallbackExchangeRate := filter.ExchangeRate
	if defaultFallbackExchangeRate <= 0 {
		defaultFallbackExchangeRate = 16500.0
	}

	// 3. Load Quotations for this Client
	var quotations []models.Quotation
	if client != nil {
		if err := s.dbInstance.DB.WithContext(ctx).
			Preload("Routes.PricingItems").
			Where("client_id = ? AND status != 'Rejected'", client.ClientID).
			Order("quotation_id DESC").
			Find(&quotations).Error; err != nil {
			return nil, fmt.Errorf("failed to fetch quotations: %w", err)
		}
	}

	// Flatten all available routes from quotations
	var allRoutes []models.QuotationRoute
	for _, q := range quotations {
		allRoutes = append(allRoutes, q.Routes...)
	}

	// 4. Determine currency presence across all activities and matching quotation routes/pricing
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

	// Determine if exchange rates need to be fetched (if USD items or bank notes exist)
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

	// 5. Eager load & prefetch all required exchange rates concurrently if needed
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
			_ = s.exchangeRateService.PrefetchRates(ctx, clientKurs, distinctDates)
		}
	}

	// 5. Calculate charges per Activity and collect distinct charge columns
	chargeColumnMap := make(map[string]models.ProformaChargeColumn)
	chargeColumnOrder := make([]string, 0, 16)
	rows := make([]models.ProformaActivityRow, 0, len(activities))
	warnings := make([]string, 0)

	// Eagerly resolve cached holiday map (YYYYMMDD set) for ultra-low latency holiday matrix calculations
	holidayMap, _ := GetHolidayDateMap(ctx, s.dbInstance)

	for _, act := range activities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		// Exchange rate per instruction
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

		// Determine chargeable weight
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

		// Determine row value in activeCurrency
		var value float64
		if activeCurrency == "USD" {
			value = act.ValueUSD
		} else {
			// activeCurrency == "IDR"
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
							rateVal := exRate.Rate
							if strings.EqualFold(cl.CurrencyCode, "JPY") && rateVal > 1000 {
								rateVal = rateVal / 100.0
							}
							totalValIDR += cl.Amount * rateVal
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

		charges := make(map[string]any)
		charges["currency"] = activeCurrency
		charges["value"] = value

		// Route Type classification
		shipmentLower := strings.ToLower(strings.TrimSpace(act.Shipment))
		var targetRouteType models.RouteType = models.RouteDomestic
		if strings.Contains(shipmentLower, "export") {
			targetRouteType = models.RouteExport
		} else if strings.Contains(shipmentLower, "import") {
			targetRouteType = models.RouteImport
		}

		// Find matched route
		matchedRoute := matchRoute(allRoutes, targetRouteType, act.FromLocation, act.ToLocation, client)
		matchedRouteName := ""
		insuranceDetails := make([]models.ProformaInsuranceDetail, 0)

		if matchedRoute != nil {
			matchedRouteName = matchedRoute.RouteName

			// Step 1: Pre-calculate Base Charge in activeCurrency
			var baseCharge float64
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

			for _, item := range matchedRoute.PricingItems {
				chargeName := strings.TrimSpace(item.ChargeName)
				if chargeName == "" {
					continue
				}
				matrix := item.ChargeMatrix
				var finalVal float64

				if isBankNotes && (matrix == models.ChargeMatrixPercentageBase || matrix == models.ChargeMatrixPerValue) && item.IsPercentage() {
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
									if strings.EqualFold(cl.CurrencyCode, "JPY") && exRateVal > 1000 {
										exRateVal = exRateVal / 100.0
									}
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

	// 5. Partition columns into ExcludeVAT (1.1%) and IncludeVAT (11%), preserving quotation SortOrder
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

	// 6. Aggregate row subtotals and column totals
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
			// USD
			rows[i].SubtotalExcludeVAT = math.Round(subEx*100) / 100
			rows[i].SubtotalIncludeVAT = math.Round(subInc*100) / 100
			rows[i].Total = math.Round((subEx+subInc)*100) / 100
			if defaultFallbackExchangeRate > 0 {
				rows[i].SubtotalExcludeVATIDR = math.Round(rows[i].SubtotalExcludeVAT * defaultFallbackExchangeRate)
				rows[i].SubtotalIncludeVATIDR = math.Round(rows[i].SubtotalIncludeVAT * defaultFallbackExchangeRate)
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
		if defaultFallbackExchangeRate > 0 {
			summary.TotalExcludeVATIDR = math.Round(summary.TotalExcludeVAT * defaultFallbackExchangeRate)
			summary.TotalIncludeVATIDR = math.Round(summary.TotalIncludeVAT * defaultFallbackExchangeRate)
			summary.GrandTotalIDR = summary.TotalExcludeVATIDR + summary.TotalIncludeVATIDR
		}
	}

	clientName := filter.ClientName
	var kursType models.KursType = models.KursKMK
	if client != nil {
		clientName = client.Nama
		kursType = client.Kurs
	}

	// Deduplicate warnings while preserving order
	dedupedWarnings := make([]string, 0, len(warnings))
	seenWarn := make(map[string]bool, len(warnings))
	for _, w := range warnings {
		if !seenWarn[w] {
			seenWarn[w] = true
			dedupedWarnings = append(dedupedWarnings, w)
		}
	}

	return &models.ProformaResult{
		Client:            client,
		ClientName:        clientName,
		StartDate:         trimmedStart,
		DueDate:           trimmedDue,
		ExchangeRate:      defaultFallbackExchangeRate,
		KursType:          kursType,
		Currency:          activeCurrency,
		ChargeColumns:     chargeColumns,
		ExcludeVATColumns: excludeVATCols,
		IncludeVATColumns: includeVATCols,
		Rows:              rows,
		Summary:           summary,
		Warnings:          dedupedWarnings,
		// TempTableName:     tempTableName, // plan to remove
	}, nil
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
		// Check tier bracket
		if item.MinValueTier != nil && weight < *item.MinValueTier {
			return false, 0
		}
		if item.MaxValueTier != nil && weight > *item.MaxValueTier {
			return false, 0
		}
		return true, weight * rate

	case models.ChargeMatrixPerAdditionalKg:
		if item.MinValueTier != nil && weight <= *item.MinValueTier {
			return true, 0
		}
		billableWeight := weight
		if item.MinValueTier != nil {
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
		// Check tier bracket against value
		if item.MinValueTier != nil && value < *item.MinValueTier {
			return false, 0
		}
		if item.MaxValueTier != nil && value > *item.MaxValueTier {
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
		if item.MinValueTier != nil && weight < *item.MinValueTier {
			return false, 0
		}
		if item.MaxValueTier != nil && weight > *item.MaxValueTier {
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

// getExchangeRate fetches daily exchange rate from exchange_rates table by kurs_type, currency_code, and date.
func (s *proformaServiceImpl) getExchangeRate(ctx context.Context, kursType models.KursType, currencyCode string, targetDate *time.Time) (*models.ExchangeRate, error) {
	return s.exchangeRateService.GetRate(ctx, kursType, currencyCode, targetDate)
}
