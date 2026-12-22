package services

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/database"

	"github.com/PuerkitoBio/goquery"
	"github.com/dgraph-io/ristretto"
)

// ExchangeRateService defines operations for querying, scraping, and managing currency exchange rates.
type ExchangeRateService interface {
	PreloadBatch(ctx context.Context, kurs models.KursType, minDate, maxDate *time.Time)
	GetRate(ctx context.Context, kursType models.KursType, currencyCode string, targetDate *time.Time) (*models.ExchangeRate, error)
	GetOrFetchAsync(ctx context.Context, kursType models.KursType, currencyCode string, targetDate *time.Time, fallbackRate float64) (float64, bool)
	PrefetchRates(ctx context.Context, kursType models.KursType, targetDates []time.Time) error
	ScrapeKMK(ctx context.Context, targetDate time.Time) ([]models.ExchangeRate, error)
	ScrapeJISDOR(ctx context.Context, targetDate time.Time) ([]models.ExchangeRate, error)
	SaveRates(ctx context.Context, rates []models.ExchangeRate) error
}

const (
	// maxRatesMapSize bounds the in-memory exact-date lookup map to prevent unbounded heap growth.
	maxRatesMapSize = 2000
	// maxHistoryPerSeries caps retained historical dates per (kursType, currency) series.
	maxHistoryPerSeries = 120
	// maxHistorySeries caps distinct (kursType, currency) history series held in RAM.
	maxHistorySeries = 64
)

type dateRate struct {
	date time.Time
	rate float64
}

type exchangeRateServiceImpl struct {
	dbInstance      *database.DBInstance
	httpClient      *http.Client
	inFlightScrapes sync.Map

	cacheMu sync.RWMutex
	cache   *ristretto.Cache
	rates   map[string]float64
	history map[string][]dateRate
}

// normalizeRateDate normalizes a timestamp to midnight UTC on its calendar date for consistent deduplication.
//
// Params:
//   - t: time.Time source timestamp.
//
// Returns:
//   - time.Time: UTC midnight timestamp.
func normalizeRateDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// rateHistoryKey builds the composite map key separating history timelines by kursType and normalized currency.
func rateHistoryKey(kurs models.KursType, curr string) string {
	return fmt.Sprintf("%s:%s", kurs, curr)
}

// upsertRateLocked inserts or updates a rate in the bounded exact-match scratch map.
// Caller must hold s.cacheMu write lock.
//
// Params:
//   - key: string composite cache key formatted as kurs:currency:YYYY-MM-DD.
//   - rate: float64 exchange rate value.
func (s *exchangeRateServiceImpl) upsertRateLocked(key string, rate float64) {
	if _, exists := s.rates[key]; !exists && len(s.rates) >= maxRatesMapSize {
		clear(s.rates)
	}
	s.rates[key] = rate
}

// upsertHistoryLocked deduplicates by normalized date and bounds chronological rate history per (kursType, currency).
// Caller must hold s.cacheMu write lock.
//
// Params:
//   - kurs: models.KursType normalized kurs type (kmk or jisdor).
//   - curr: string normalized ISO currency code.
//   - dt: time.Time rate validity timestamp.
//   - rate: float64 exchange rate value.
func (s *exchangeRateServiceImpl) upsertHistoryLocked(kurs models.KursType, curr string, dt time.Time, rate float64) {
	hKey := rateHistoryKey(kurs, curr)
	if _, exists := s.history[hKey]; !exists && len(s.history) >= maxHistorySeries {
		clear(s.history)
	}

	normDate := normalizeRateDate(dt)
	list := s.history[hKey]
	for i := len(list) - 1; i >= 0; i-- {
		if isSameDate(list[i].date, normDate) {
			list[i].rate = rate
			return
		}
	}

	list = append(list, dateRate{
		date: normDate,
		rate: rate,
	})
	if len(list) > 1 && list[len(list)-1].date.Before(list[len(list)-2].date) {
		sort.Slice(list, func(i, j int) bool {
			return list[i].date.Before(list[j].date)
		})
	}
	if len(list) > maxHistoryPerSeries {
		trimmed := make([]dateRate, maxHistoryPerSeries)
		copy(trimmed, list[len(list)-maxHistoryPerSeries:])
		list = trimmed
	}
	s.history[hKey] = list
}

// CacheStats returns the current entry counts in the exact-rate map, history map series,
// and total retained history points for observability and testing.
func (s *exchangeRateServiceImpl) CacheStats() (rateCount, historySeries, totalHistoryEntries int) {
	s.cacheMu.RLock()
	defer s.cacheMu.RUnlock()

	rateCount = len(s.rates)
	historySeries = len(s.history)
	for _, entries := range s.history {
		totalHistoryEntries += len(entries)
	}
	return rateCount, historySeries, totalHistoryEntries
}

// NewExchangeRateService creates a new instance of ExchangeRateService.
func NewExchangeRateService(dbInstance *database.DBInstance) ExchangeRateService {
	jar, _ := cookiejar.New(nil)
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: false,
		},
		DisableKeepAlives: false,
	}
	client := &http.Client{
		Jar:       jar,
		Transport: tr,
		Timeout:   25 * time.Second,
	}

	// Limit 2 bulan: NumCounters 30.000, MaxCost 5.000 (W-TinyLFU)
	rCache, _ := ristretto.NewCache(&ristretto.Config{
		NumCounters: 30000,
		MaxCost:     5000,
		BufferItems: 64,
	})

	return &exchangeRateServiceImpl{
		dbInstance: dbInstance,
		httpClient: client,
		cache:      rCache,
		rates:      make(map[string]float64, 64),
		history:    make(map[string][]dateRate, 16),
	}
}

// PreloadBatch loads all relevant exchange rates in a single SQL query and organizes them for in-memory retrieval.
func (s *exchangeRateServiceImpl) PreloadBatch(ctx context.Context, kurs models.KursType, minDate, maxDate *time.Time) {
	if minDate == nil || maxDate == nil {
		return
	}
	kursClean := models.KursType(strings.ToLower(strings.TrimSpace(string(kurs))))
	startBound := time.Date(minDate.Year(), minDate.Month(), minDate.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -35)
	endBound := time.Date(maxDate.Year(), maxDate.Month(), maxDate.Day(), 23, 59, 59, 999999999, time.UTC)

	var loadedRates []models.ExchangeRate
	err := s.dbInstance.DB.WithContext(ctx).Model(&models.ExchangeRate{}).
		Where("kurs_type = ? AND date_validity >= ? AND date_validity <= ?", kursClean, startBound, endBound).
		Order("date_validity ASC, id ASC").
		Find(&loadedRates).Error
	if err != nil || len(loadedRates) == 0 {
		return
	}

	s.cacheMu.Lock()
	for _, r := range loadedRates {
		curr := strings.ToUpper(strings.TrimSpace(r.CurrencyCode))
		if curr == "CNH" || curr == "CHY" {
			curr = "CNY"
		}
		dateStr := r.DateValidity.Format("2006-01-02")
		key := fmt.Sprintf("%s:%s:%s", kursClean, curr, dateStr)
		s.upsertRateLocked(key, r.Rate)
		if s.cache != nil {
			s.cache.SetWithTTL(key, r.Rate, 1, 48*time.Hour)
		}

		s.upsertHistoryLocked(kursClean, curr, r.DateValidity, r.Rate)
	}
	s.cacheMu.Unlock()

	if s.cache != nil {
		s.cache.Wait()
	}
}

// GetKMKPeriodBounds returns the Wednesday start and Tuesday end of the KMK tax week for the given date.
// KMK rates are effective weekly starting on Wednesday (00:00:00 UTC) and ending on Tuesday (23:59:59.999999999 UTC).
func GetKMKPeriodBounds(t time.Time) (time.Time, time.Time) {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	weekday := int(d.Weekday()) // Sunday = 0, Monday = 1, Tuesday = 2, Wednesday = 3, ...
	daysSinceWed := (weekday - int(time.Wednesday) + 7) % 7
	start := d.AddDate(0, 0, -daysSinceWed)
	end := time.Date(start.Year(), start.Month(), start.Day()+6, 23, 59, 59, 999999999, time.UTC)
	return start, end
}

// GetRate retrieves an exchange rate from in-memory cache/history or database matching kursType, currencyCode, and targetDate.
func (s *exchangeRateServiceImpl) GetRate(ctx context.Context, kursType models.KursType, currencyCode string, targetDate *time.Time) (*models.ExchangeRate, error) {
	if targetDate == nil {
		return nil, errors.New("targetDate is nil")
	}

	kursClean := models.KursType(strings.ToLower(strings.TrimSpace(string(kursType))))
	currClean := strings.ToUpper(strings.TrimSpace(currencyCode))
	if currClean == "CNH" || currClean == "CHY" {
		currClean = "CNY"
	}
	dateStr := targetDate.Format("2006-01-02")
	key := fmt.Sprintf("%s:%s:%s", kursClean, currClean, dateStr)

	normalizeRate := func(rate float64) float64 {
		if currClean == "JPY" && rate > 1000 {
			return rate / 100.0
		}
		return rate
	}

	// 1. Direct match in Ristretto (W-TinyLFU) cache or memoized map
	if s.cache != nil {
		if cVal, found := s.cache.Get(key); found && cVal != nil {
			if rateVal, isFloat := cVal.(float64); isFloat && rateVal > 0 {
				normVal := normalizeRate(rateVal)
				return &models.ExchangeRate{
					KursType:     kursType,
					CurrencyCode: currClean,
					Rate:         normVal,
					DateValidity: *targetDate,
				}, nil
			}
		}
	}

	s.cacheMu.RLock()
	val, ok := s.rates[key]
	s.cacheMu.RUnlock()

	if ok {
		if val <= 0 {
			return nil, errors.New("record not found (cached)")
		}
		normVal := normalizeRate(val)
		if normVal != val {
			s.cacheMu.Lock()
			s.upsertRateLocked(key, normVal)
			s.cacheMu.Unlock()
		}
		if s.cache != nil {
			s.cache.SetWithTTL(key, normVal, 1, 48*time.Hour)
		}
		return &models.ExchangeRate{
			KursType:     kursType,
			CurrencyCode: currClean,
			Rate:         normVal,
			DateValidity: *targetDate,
		}, nil
	}

	// 2. Search in preloaded history (scoped strictly by kursType + currency)
	s.cacheMu.RLock()
	historyList, hasHistory := s.history[rateHistoryKey(kursClean, currClean)]
	var bestRate float64
	var bestDate time.Time
	if hasHistory && len(historyList) > 0 {
		if kursClean == models.KursKMK {
			// For KMK, only accept a rate that falls within the exact KMK weekly cycle (Wednesday to Tuesday)
			kmkStart, kmkEnd := GetKMKPeriodBounds(*targetDate)
			for i := len(historyList) - 1; i >= 0; i-- {
				hDate := historyList[i].date
				if !hDate.Before(kmkStart) && !hDate.After(kmkEnd) {
					bestRate = historyList[i].rate
					bestDate = hDate
					break
				}
			}
		} else {
			targetEndOfDay := time.Date(targetDate.Year(), targetDate.Month(), targetDate.Day(), 23, 59, 59, 999999999, time.UTC)
			for i := len(historyList) - 1; i >= 0; i-- {
				if !historyList[i].date.After(targetEndOfDay) {
					bestRate = historyList[i].rate
					bestDate = historyList[i].date
					break
				}
			}
		}
	}
	s.cacheMu.RUnlock()

	if bestRate > 0 {
		normBestRate := normalizeRate(bestRate)
		s.cacheMu.Lock()
		s.upsertRateLocked(key, normBestRate)
		s.cacheMu.Unlock()
		if s.cache != nil {
			s.cache.SetWithTTL(key, normBestRate, 1, 48*time.Hour)
		}
		return &models.ExchangeRate{
			KursType:     kursType,
			CurrencyCode: currClean,
			Rate:         normBestRate,
			DateValidity: bestDate,
		}, nil
	}

	// 3. Fallback to SQL DB queries
	startOfDay := time.Date(targetDate.Year(), targetDate.Month(), targetDate.Day(), 0, 0, 0, 0, time.UTC)
	endOfDay := time.Date(targetDate.Year(), targetDate.Month(), targetDate.Day(), 23, 59, 59, 999999999, time.UTC)

	var exRate models.ExchangeRate
	// 3a. Exact day match
	err := s.dbInstance.DB.WithContext(ctx).
		Where("kurs_type = ? AND UPPER(currency_code) = ? AND date_validity >= ? AND date_validity <= ?",
			kursClean, currClean, startOfDay, endOfDay).
		First(&exRate).Error

	// 3b. Try latest date on or before targetDate (strict to current KMK period for KMK)
	if err != nil {
		if kursClean == models.KursKMK {
			kmkStart, kmkEnd := GetKMKPeriodBounds(*targetDate)
			err = s.dbInstance.DB.WithContext(ctx).
				Where("kurs_type = ? AND UPPER(currency_code) = ? AND date_validity >= ? AND date_validity <= ?",
					kursClean, currClean, kmkStart, kmkEnd).
				Order("date_validity DESC").
				First(&exRate).Error
		} else {
			err = s.dbInstance.DB.WithContext(ctx).
				Where("kurs_type = ? AND UPPER(currency_code) = ? AND date_validity <= ?",
					kursClean, currClean, endOfDay).
				Order("date_validity DESC").
				First(&exRate).Error
		}
	}

	if err == nil {
		exRate.CurrencyCode = currClean
		exRate.Rate = normalizeRate(exRate.Rate)
		s.cacheMu.Lock()
		s.upsertRateLocked(key, exRate.Rate)
		s.cacheMu.Unlock()
		if s.cache != nil {
			s.cache.SetWithTTL(key, exRate.Rate, 1, 48*time.Hour)
		}
		return &exRate, nil
	}

	// 4. Fallback: If requested kursType is KMK and currency is not quoted in KMK (e.g. AED, VND), check JISDOR (Bank Indonesia Kurs Transaksi)
	if kursClean == models.KursKMK {
		if biRate, errBI := s.GetRate(ctx, models.KursJisdor, currClean, targetDate); errBI == nil && biRate != nil && biRate.Rate > 0 {
			s.cacheMu.Lock()
			s.upsertRateLocked(key, biRate.Rate)
			s.cacheMu.Unlock()
			if s.cache != nil {
				s.cache.SetWithTTL(key, biRate.Rate, 1, 48*time.Hour)
			}
			return &models.ExchangeRate{
				KursType:     kursType,
				CurrencyCode: currClean,
				Rate:         biRate.Rate,
				DateValidity: biRate.DateValidity,
			}, nil
		}
	}

	return nil, err
}

// GetOrFetchAsync returns the exchange rate from DB if present. If not found and kursType is KMK or JISDOR,
// it launches an async goroutine to scrape the rate in the background and returns the fallback rate.
// Returns (rate, wasFoundInDB).
func (s *exchangeRateServiceImpl) GetOrFetchAsync(ctx context.Context, kursType models.KursType, currencyCode string, targetDate *time.Time, fallbackRate float64) (float64, bool) {
	if targetDate == nil {
		return fallbackRate, false
	}

	// 1. Check if rate is present in database
	if rateObj, err := s.GetRate(ctx, kursType, currencyCode, targetDate); err == nil && rateObj != nil && rateObj.Rate > 0 {
		return rateObj.Rate, true
	}

	// 2. If not found and kursType is KMK or JISDOR, trigger async background coroutine
	kursLower := strings.ToLower(string(kursType))
	if kursLower == string(models.KursKMK) || kursLower == string(models.KursJisdor) {
		dateStr := targetDate.Format("2006-01-02")
		scrapeKey := fmt.Sprintf("%s:%s", kursLower, dateStr)

		// Deduplicate concurrent scrape requests for same kurs and date
		if _, alreadyRunning := s.inFlightScrapes.LoadOrStore(scrapeKey, true); !alreadyRunning {
			dateVal := *targetDate
			go func() {
				defer s.inFlightScrapes.Delete(scrapeKey)
				bgCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
				defer cancel()

				var rates []models.ExchangeRate
				var scrapeErr error
				if kursLower == string(models.KursKMK) {
					rates, scrapeErr = s.ScrapeKMK(bgCtx, dateVal)
				} else {
					rates, scrapeErr = s.ScrapeJISDOR(bgCtx, dateVal)
				}

				if scrapeErr != nil {
					log.Printf("[ERROR] [ExchangeRateScraper] Background scrape failed for %s on %s: %v", kursLower, dateStr, scrapeErr)
					return
				}

				if len(rates) > 0 {
					if err := s.SaveRates(bgCtx, rates); err != nil {
						log.Printf("[ERROR] [ExchangeRateScraper] Failed to save scraped rates for %s on %s: %v", kursLower, dateStr, err)
					} else {
						log.Printf("[INFO] [ExchangeRateScraper] Successfully scraped and saved %d rates for %s on %s", len(rates), kursLower, dateStr)
					}
				}
			}()
		}
	}

	return fallbackRate, false
}

// PrefetchRates eagerly checks the database for all targetDates for kursType; for any dates missing,
// it scrapes them concurrently using goroutines, awaits completion with sync.WaitGroup,
// and saves the results into the database.
func (s *exchangeRateServiceImpl) PrefetchRates(ctx context.Context, kursType models.KursType, targetDates []time.Time) error {
	kursLower := strings.ToLower(string(kursType))
	if kursLower != string(models.KursKMK) && kursLower != string(models.KursJisdor) {
		return nil
	}

	kursClean := models.KursType(kursLower)

	// 1. Deduplicate targetDates by YYYY-MM-DD
	uniqueDateMap := make(map[string]time.Time)
	for _, d := range targetDates {
		dNorm := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
		uniqueDateMap[dNorm.Format("2006-01-02")] = dNorm
	}

	// 2. Identify which dates are missing from the exchange_rates table
	var missingDates []time.Time
	for _, dNorm := range uniqueDateMap {
		endOfDay := time.Date(dNorm.Year(), dNorm.Month(), dNorm.Day(), 23, 59, 59, 999999999, time.UTC)
		minDate := dNorm
		if kursClean == models.KursKMK {
			// KMK tax rates are weekly (Wednesday to Tuesday). Check only within the exact weekly period bounds.
			kmkStart, kmkEnd := GetKMKPeriodBounds(dNorm)
			minDate = kmkStart
			endOfDay = kmkEnd
		} else if kursClean == models.KursJisdor {
			// Adjust weekend dates to preceding Friday as Bank Indonesia publishes on business days
			for dNorm.Weekday() == time.Saturday || dNorm.Weekday() == time.Sunday {
				dNorm = dNorm.AddDate(0, 0, -1)
			}
			minDate = dNorm
			endOfDay = time.Date(dNorm.Year(), dNorm.Month(), dNorm.Day(), 23, 59, 59, 999999999, time.UTC)
		}

		var count int64
		if kursClean == models.KursJisdor {
			// For JISDOR Kurs Transaksi BI, ensure all 26 currencies are present.
			// If only USD was previously saved by the legacy scraper (count < 5), re-scrape to populate all currencies.
			_ = s.dbInstance.DB.WithContext(ctx).Model(&models.ExchangeRate{}).
				Where("kurs_type = ? AND date_validity >= ? AND date_validity <= ?",
					kursClean, minDate, endOfDay).
				Count(&count).Error
			if count < 5 {
				missingDates = append(missingDates, dNorm)
			}
		} else {
			_ = s.dbInstance.DB.WithContext(ctx).Model(&models.ExchangeRate{}).
				Where("kurs_type = ? AND UPPER(currency_code) = 'USD' AND date_validity >= ? AND date_validity <= ?",
					kursClean, minDate, endOfDay).
				Count(&count).Error
			if count == 0 {
				missingDates = append(missingDates, dNorm)
			}
		}
	}

	if len(missingDates) == 0 {
		return nil
	}

	// 3. Scrape missing dates concurrently with sync.WaitGroup
	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
	)
	recordErr := func(e error) {
		if e == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = e
		}
		errMu.Unlock()
	}

	scrapeTimeoutCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()

	for _, d := range missingDates {
		dateStr := d.Format("2006-01-02")
		scrapeKey := fmt.Sprintf("%s:%s", kursLower, dateStr)

		// Check if already in-flight
		if _, alreadyRunning := s.inFlightScrapes.LoadOrStore(scrapeKey, true); alreadyRunning {
			continue
		}

		wg.Add(1)
		go func(targetDate time.Time, key string) {
			defer wg.Done()
			defer s.inFlightScrapes.Delete(key)

			var rates []models.ExchangeRate
			var err error
			if kursLower == string(models.KursKMK) {
				rates, err = s.ScrapeKMK(scrapeTimeoutCtx, targetDate)
			} else {
				rates, err = s.ScrapeJISDOR(scrapeTimeoutCtx, targetDate)
			}

			if err != nil {
				log.Printf("[ERROR] [ExchangeRateScraper] Eager scrape failed for %s on %s: %v", kursLower, targetDate.Format("2006-01-02"), err)
				recordErr(err)
				return
			}

			if len(rates) > 0 {
				if saveErr := s.SaveRates(scrapeTimeoutCtx, rates); saveErr != nil {
					log.Printf("[ERROR] [ExchangeRateScraper] Failed to save eager scraped rates for %s on %s: %v", kursLower, targetDate.Format("2006-01-02"), saveErr)
					recordErr(fmt.Errorf("when saving currency rate (%s %s): %w", strings.ToUpper(kursLower), targetDate.Format("2006-01-02"), saveErr))
				} else {
					log.Printf("[INFO] [ExchangeRateScraper] Successfully eager-scraped and saved %d rates for %s on %s", len(rates), kursLower, targetDate.Format("2006-01-02"))
				}
			}
		}(d, scrapeKey)
	}

	wg.Wait()
	if firstErr != nil && (errors.Is(firstErr, context.DeadlineExceeded) || errors.Is(firstErr, context.Canceled) || scrapeTimeoutCtx.Err() != nil || ctx.Err() != nil) {
		return firstErr
	}
	return nil
}

// ScrapeKMK scrapes tax exchange rates from Kemenkeu portal for a given date.
// URL: https://fiskal.kemenkeu.go.id/informasi-publik/kurs-pajak?date=YYYY-MM-DD
func (s *exchangeRateServiceImpl) ScrapeKMK(ctx context.Context, targetDate time.Time) ([]models.ExchangeRate, error) {
	dateParam := targetDate.Format("2006-01-02")
	targetURL := fmt.Sprintf("https://fiskal.kemenkeu.go.id/informasi-publik/kurs-pajak?date=%s", dateParam)

	req, err := http.NewRequestWithContext(ctx, "GET", targetURL, nil)
	if err != nil {
		log.Printf("[ERROR] failed to create KMK request: %v", err)
		return nil, fmt.Errorf("failed to create KMK request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "id-ID,id;q=0.9,en-US;q=0.8,en;q=0.7")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		log.Printf("[ERROR] [ExchangeRate] KMK HTTP request failed: %v", err)
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return nil, fmt.Errorf("timeout: when get currency rate from %s: %w", targetURL, err)
		}
		return nil, fmt.Errorf("when get currency rate from %s: %w", targetURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("[ERROR] [ExchangeRate] KMK returned non-200 status: %d", resp.StatusCode)
		return nil, fmt.Errorf("KMK returned non-200 status: %d", resp.StatusCode)
	}

	return ParseKMKHTML(resp.Body, targetDate)
}

// ParseKMKHTML parses the Kemenkeu HTML document and extracts exchange rate records.
func ParseKMKHTML(r io.Reader, targetDate time.Time) ([]models.ExchangeRate, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		log.Printf("[ERROR] failed to parse KMK HTML: %v", err)
		return nil, fmt.Errorf("failed to parse KMK HTML: %w", err)
	}

	reCurrencyInParen := regexp.MustCompile(`\(([A-Z]{3})\)`)
	var results []models.ExchangeRate

	doc.Find("table.informasi-data-table tbody tr").Each(func(i int, sel *goquery.Selection) {
		tds := sel.Find("td")
		if tds.Length() < 3 {
			return
		}

		// Currency code extraction
		currencyCode := strings.TrimSpace(tds.Eq(1).Find(".visible-xs-inline").Text())
		if currencyCode == "" {
			fullText := tds.Eq(1).Text()
			match := reCurrencyInParen.FindStringSubmatch(fullText)
			if len(match) > 1 {
				currencyCode = match[1]
			}
		}
		currencyCode = strings.ToUpper(strings.TrimSpace(currencyCode))
		if currencyCode == "" {
			return
		}

		// Rate extraction (e.g. "17.722,00")
		rateText := strings.TrimSpace(tds.Eq(2).Find(".m-l-5").Text())
		if rateText == "" {
			rateText = strings.TrimSpace(tds.Eq(2).Text())
		}

		rate := parseIndonesianNumber(rateText)
		if rate > 0 {
			// In KMK tax table, JPY is quoted per 100 units (e.g. 11.076,53)
			if (strings.Contains(tds.Eq(1).Text(), "100") || currencyCode == "JPY") && rate > 500 {
				rate /= 100.0
			}
			results = append(results, models.ExchangeRate{
				KursType:     models.KursKMK,
				DateValidity: targetDate,
				Rate:         rate,
				CurrencyCode: currencyCode,
			})
		}
	})

	return results, nil
}

// ScrapeJISDOR scrapes Bank Indonesia's Kurs Transaksi / JISDOR rates using a multi-step request.
// URL: https://www.bi.go.id/id/statistik/informasi-kurs/transaksi-bi/Default.aspx
func (s *exchangeRateServiceImpl) ScrapeJISDOR(ctx context.Context, targetDate time.Time) ([]models.ExchangeRate, error) {
	jisdorURL := "https://www.bi.go.id/id/statistik/informasi-kurs/transaksi-bi/Default.aspx"

	// Bank Indonesia publishes on business days; adjust weekends to preceding Friday
	queryDate := targetDate
	for queryDate.Weekday() == time.Saturday || queryDate.Weekday() == time.Sunday {
		queryDate = queryDate.AddDate(0, 0, -1)
	}

	// Use an isolated cookie jar per scrape session to prevent ASP.NET session token collisions across concurrent goroutines
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar:       jar,
		Transport: s.httpClient.Transport,
		Timeout:   30 * time.Second,
	}

	// Step 1: Initial GET to obtain session cookies and ASP.NET state tokens (__VIEWSTATE, etc.)
	reqGet, err := http.NewRequestWithContext(ctx, "GET", jisdorURL, nil)
	if err != nil {
		log.Printf("[ERROR] failed to create JISDOR GET request: %v", err)
		return nil, fmt.Errorf("failed to create JISDOR GET request: %w", err)
	}
	reqGet.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	reqGet.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	reqGet.Header.Set("Accept-Language", "id-ID,id;q=0.9,en-US;q=0.8,en;q=0.7")

	respGet, err := client.Do(reqGet)
	if err != nil {
		log.Printf("[ERROR] [ExchangeRate] JISDOR GET request failed: %v", err)
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return nil, fmt.Errorf("timeout: when get currency rate from %s: %w", jisdorURL, err)
		}
		return nil, fmt.Errorf("when get currency rate from %s: %w", jisdorURL, err)
	}
	defer respGet.Body.Close()

	if respGet.StatusCode != http.StatusOK {
		log.Printf("[ERROR] [ExchangeRate] JISDOR GET returned non-200 status: %d", respGet.StatusCode)
		return nil, fmt.Errorf("JISDOR GET returned non-200 status: %d", respGet.StatusCode)
	}

	docGet, err := goquery.NewDocumentFromReader(respGet.Body)
	if err != nil {
		log.Printf("[ERROR] failed to parse JISDOR GET HTML: %v", err)
		return nil, fmt.Errorf("failed to parse JISDOR GET HTML: %w", err)
	}

	// Check if queryDate is already present in the default table
	initialRates := ParseJISDORHTML(docGet)
	for _, r := range initialRates {
		if isSameDate(r.DateValidity, queryDate) {
			var finalInitial []models.ExchangeRate
			for _, ir := range initialRates {
				ir.DateValidity = queryDate
				finalInitial = append(finalInitial, ir)
				if !isSameDate(queryDate, targetDate) {
					irTarget := ir
					irTarget.DateValidity = targetDate
					finalInitial = append(finalInitial, irTarget)
				}
			}
			return finalInitial, nil
		}
	}

	// Step 2: Prepare POST form payload with ASP.NET hidden fields and target date
	formData := url.Values{}
	docGet.Find("input[type=hidden]").Each(func(i int, sel *goquery.Selection) {
		name, exists := sel.Attr("name")
		if exists && name != "" {
			val, _ := sel.Attr("value")
			formData.Set(name, val)
		}
	})

	// Resolve input names dynamically for txtTanggal and btnSearch2
	txtTanggalName := "ctl00$ctl51$g_6c89d4ad_107f_437d_bd54_8fda17b556bf$ctl00$txtTanggal"
	btnSearchName := "ctl00$ctl51$g_6c89d4ad_107f_437d_bd54_8fda17b556bf$ctl00$btnSearch2"

	docGet.Find("input").Each(func(i int, sel *goquery.Selection) {
		id, _ := sel.Attr("id")
		name, _ := sel.Attr("name")
		if id == "txtTanggal" || strings.HasSuffix(id, "txtTanggal") {
			txtTanggalName = name
		} else if strings.Contains(id, "btnSearch2") {
			btnSearchName = name
		}
	})

	dateParam := queryDate.Format("02/01/2006")
	formData.Set(txtTanggalName, dateParam)
	formData.Set(btnSearchName, "Cari")

	reqPost, err := http.NewRequestWithContext(ctx, "POST", jisdorURL, strings.NewReader(formData.Encode()))
	if err != nil {
		log.Printf("[ERROR] failed to create JISDOR POST request: %v", err)
		return nil, fmt.Errorf("failed to create JISDOR POST request: %w", err)
	}
	reqPost.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqPost.Header.Set("Referer", jisdorURL)
	reqPost.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	respPost, err := client.Do(reqPost)
	if err != nil {
		log.Printf("[ERROR] [ExchangeRate] JISDOR POST request failed: %v", err)
		return nil, fmt.Errorf("JISDOR POST request failed: %w", err)
	}
	defer respPost.Body.Close()

	docPost, err := goquery.NewDocumentFromReader(respPost.Body)
	if err != nil {
		log.Printf("[ERROR] [ExchangeRate] Failed to parse JISDOR POST response: %v", err)
		return nil, fmt.Errorf("failed to parse JISDOR POST response: %w", err)
	}

	rates := ParseJISDORHTML(docPost)
	var finalRates []models.ExchangeRate
	for _, r := range rates {
		r.DateValidity = queryDate
		finalRates = append(finalRates, r)
		if !isSameDate(queryDate, targetDate) {
			rTarget := r
			rTarget.DateValidity = targetDate
			finalRates = append(finalRates, rTarget)
		}
	}
	return finalRates, nil
}

// ParseJISDORHTML parses the exchange rates table from Bank Indonesia's document.
// Supports both Bank Indonesia Kurs Transaksi table (#cek_operasi) and legacy JISDOR single-table (#tableData).
func ParseJISDORHTML(doc *goquery.Document) []models.ExchangeRate {
	var results []models.ExchangeRate

	// 1. Bank Indonesia Kurs Transaksi table (#cek_operasi)
	cekOperasi := doc.Find("#cek_operasi")
	if cekOperasi.Length() > 0 {
		var tableDate time.Time
		if txtVal, exists := doc.Find("#txtTanggal").Attr("value"); exists && strings.TrimSpace(txtVal) != "" {
			if t, err := parseIndonesianDate(txtVal); err == nil {
				tableDate = t
			}
		}
		if tableDate.IsZero() {
			doc.Find("span, div").Each(func(i int, s *goquery.Selection) {
				if !tableDate.IsZero() {
					return
				}
				txt := strings.TrimSpace(s.Text())
				if strings.Contains(txt, "Update Terakhir") {
					parts := strings.Split(txt, "Update Terakhir")
					if len(parts) > 1 {
						cleanDate := strings.TrimSpace(parts[1])
						if t, err := parseIndonesianDate(cleanDate); err == nil {
							tableDate = t
						}
					}
				}
			})
		}
		if tableDate.IsZero() {
			tableDate = time.Now().UTC()
		}
		tableDate = time.Date(tableDate.Year(), tableDate.Month(), tableDate.Day(), 0, 0, 0, 0, time.UTC)

		cekOperasi.Find("tbody tr.table-body-om").Each(func(i int, sel *goquery.Selection) {
			tds := sel.Find("td")
			if tds.Length() < 4 {
				return
			}
			currCode := strings.ToUpper(strings.TrimSpace(tds.Eq(0).Text()))
			if currCode == "" || len(currCode) > 5 {
				return
			}
			unit := parseIndonesianNumber(tds.Eq(1).Text())
			if unit <= 0 {
				unit = 1.0
			}
			jual := parseIndonesianNumber(tds.Eq(2).Text())
			beli := parseIndonesianNumber(tds.Eq(3).Text())

			var midRate float64
			if jual > 0 && beli > 0 {
				midRate = (jual + beli) / (2.0 * unit)
			} else if jual > 0 {
				midRate = jual / unit
			} else if beli > 0 {
				midRate = beli / unit
			}

			if midRate > 0 {
				results = append(results, models.ExchangeRate{
					KursType:     models.KursJisdor,
					DateValidity: tableDate,
					Rate:         midRate,
					CurrencyCode: currCode,
				})
			}
		})

		if len(results) > 0 {
			return results
		}
	}

	// 2. Legacy JISDOR single-table (#tableData)
	doc.Find("#tableData table tbody tr").Each(func(i int, sel *goquery.Selection) {
		tds := sel.Find("td")
		if tds.Length() < 2 {
			return
		}

		dateStr := strings.TrimSpace(tds.Eq(0).Text())
		rateStr := strings.TrimSpace(tds.Eq(1).Text())

		parsedDate, err := parseIndonesianDate(dateStr)
		if err != nil {
			return
		}

		rate := parseIndonesianNumber(rateStr)
		if rate > 0 {
			results = append(results, models.ExchangeRate{
				KursType:     models.KursJisdor,
				DateValidity: parsedDate,
				Rate:         rate,
				CurrencyCode: "USD",
			})
		}
	})
	return results
}

// SaveRates bulk saves or updates exchange rates in the database.
func (s *exchangeRateServiceImpl) SaveRates(ctx context.Context, rates []models.ExchangeRate) error {
	for _, rate := range rates {
		startOfDay := time.Date(rate.DateValidity.Year(), rate.DateValidity.Month(), rate.DateValidity.Day(), 0, 0, 0, 0, time.UTC)

		kursClean := models.KursType(strings.ToLower(strings.TrimSpace(string(rate.KursType))))
		currClean := strings.ToUpper(strings.TrimSpace(rate.CurrencyCode))

		var existing models.ExchangeRate
		findErr := s.dbInstance.DB.WithContext(ctx).
			Where("kurs_type = ? AND UPPER(currency_code) = ? AND date_validity = ?", kursClean, currClean, startOfDay).
			First(&existing).Error

		if findErr == nil && existing.ID > 0 {
			existing.Rate = rate.Rate
			existing.UpdatedAt = time.Now()
			_ = s.dbInstance.DB.WithContext(ctx).Model(&existing).Updates(map[string]interface{}{
				"rate":       rate.Rate,
				"updated_at": time.Now(),
			}).Error
		} else {
			toCreate := rate
			toCreate.ID = 0
			toCreate.KursType = kursClean
			toCreate.CurrencyCode = currClean
			toCreate.DateValidity = startOfDay
			toCreate.CreatedAt = time.Now()
			toCreate.UpdatedAt = time.Now()
			if createErr := s.dbInstance.DB.WithContext(ctx).Create(&toCreate).Error; createErr != nil {
				// In case of concurrent insert race condition, update the existing row
				_ = s.dbInstance.DB.WithContext(ctx).Model(&models.ExchangeRate{}).
					Where("kurs_type = ? AND UPPER(currency_code) = ? AND date_validity = ? AND deleted_at IS NULL",
						kursClean, currClean, startOfDay).
					Updates(map[string]interface{}{
						"rate":       rate.Rate,
						"updated_at": time.Now(),
					}).Error
			}
		}

		s.cacheMu.Lock()
		key := fmt.Sprintf("%s:%s:%s", kursClean, currClean, startOfDay.Format("2006-01-02"))
		s.upsertRateLocked(key, rate.Rate)
		s.upsertHistoryLocked(kursClean, currClean, startOfDay, rate.Rate)
		s.cacheMu.Unlock()
		if s.cache != nil {
			s.cache.SetWithTTL(key, rate.Rate, 1, 48*time.Hour)
		}
	}
	if s.cache != nil && len(rates) > 0 {
		s.cache.Wait()
	}
	return nil
}

// parseIndonesianNumber converts Indonesian currency/number strings (e.g. "17.722,00" or "Rp17.898,00") into float64.
func parseIndonesianNumber(raw string) float64 {
	clean := strings.TrimSpace(raw)
	clean = strings.ReplaceAll(clean, "Rp", "")
	clean = strings.ReplaceAll(clean, "rp", "")
	clean = strings.ReplaceAll(clean, " ", "")
	clean = strings.ReplaceAll(clean, ".", "")
	clean = strings.ReplaceAll(clean, ",", ".")
	num, err := strconv.ParseFloat(clean, 64)
	if err != nil {
		return 0
	}
	return num
}

// parseIndonesianDate parses dates in formats like "2 Oktober 2026", "02/10/2026", or "2026-10-02".
func parseIndonesianDate(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, errors.New("empty date")
	}

	// Try standard ISO
	if t, err := time.Parse("2006-01-02", trimmed); err == nil {
		return t, nil
	}
	// Try slash dd/mm/yyyy
	if t, err := time.Parse("02/01/2006", trimmed); err == nil {
		return t, nil
	}

	// Try Indonesian text: "2 Oktober 2026"
	parts := strings.Fields(trimmed)
	if len(parts) >= 3 {
		day, errDay := strconv.Atoi(parts[0])
		monthName := strings.ToLower(parts[1])
		year, errYear := strconv.Atoi(parts[2])

		monthMap := map[string]time.Month{
			"januari":   time.January,
			"februari":  time.February,
			"maret":     time.March,
			"april":     time.April,
			"mei":       time.May,
			"juni":      time.June,
			"juli":      time.July,
			"agustus":   time.August,
			"september": time.September,
			"oktober":   time.October,
			"november":  time.November,
			"desember":  time.December,
			"january":   time.January,
			"february":  time.February,
			"march":     time.March,
			"june":      time.June,
			"july":      time.July,
			"august":    time.August,
			"october":   time.October,
			"december":  time.December,
		}

		m, exists := monthMap[monthName]
		if errDay == nil && errYear == nil && exists {
			return time.Date(year, m, day, 0, 0, 0, 0, time.UTC), nil
		}
	}

	log.Printf("[ERROR] unrecognized date format: %s", raw)
	return time.Time{}, fmt.Errorf("unrecognized date format: %s", raw)
}

func isSameDate(t1, t2 time.Time) bool {
	return t1.Year() == t2.Year() && t1.Month() == t2.Month() && t1.Day() == t2.Day()
}
