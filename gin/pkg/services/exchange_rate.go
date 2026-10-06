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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/models"
)

// ExchangeRateService defines operations for querying, scraping, and managing currency exchange rates.
type ExchangeRateService interface {
	GetRate(ctx context.Context, kursType models.KursType, currencyCode string, targetDate *time.Time) (*models.ExchangeRate, error)
	GetOrFetchAsync(ctx context.Context, kursType models.KursType, currencyCode string, targetDate *time.Time, fallbackRate float64) (float64, bool)
	PrefetchRates(ctx context.Context, kursType models.KursType, targetDates []time.Time) error
	ScrapeKMK(ctx context.Context, targetDate time.Time) ([]models.ExchangeRate, error)
	ScrapeJISDOR(ctx context.Context, targetDate time.Time) ([]models.ExchangeRate, error)
	SaveRates(ctx context.Context, rates []models.ExchangeRate) error
}

type exchangeRateServiceImpl struct {
	dbInstance      *database.DBInstance
	httpClient      *http.Client
	inFlightScrapes sync.Map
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
	return &exchangeRateServiceImpl{
		dbInstance: dbInstance,
		httpClient: client,
	}
}

// GetRate retrieves an exchange rate from the database matching kursType, currencyCode, and targetDate.
func (s *exchangeRateServiceImpl) GetRate(ctx context.Context, kursType models.KursType, currencyCode string, targetDate *time.Time) (*models.ExchangeRate, error) {
	if targetDate == nil {
		return nil, errors.New("targetDate is nil")
	}
	startOfDay := time.Date(targetDate.Year(), targetDate.Month(), targetDate.Day(), 0, 0, 0, 0, time.UTC)
	endOfDay := time.Date(targetDate.Year(), targetDate.Month(), targetDate.Day(), 23, 59, 59, 999999999, time.UTC)

	kursClean := models.KursType(strings.ToLower(strings.TrimSpace(string(kursType))))
	currClean := strings.ToUpper(strings.TrimSpace(currencyCode))

	var exRate models.ExchangeRate
	// 1. Try exact day match
	err := s.dbInstance.DB.WithContext(ctx).
		Where("kurs_type = ? AND UPPER(currency_code) = ? AND date_validity >= ? AND date_validity <= ?",
			kursClean, currClean, startOfDay, endOfDay).
		First(&exRate).Error
	if err == nil {
		return &exRate, nil
	}

	// 2. Try latest date on or before targetDate
	err = s.dbInstance.DB.WithContext(ctx).
		Where("kurs_type = ? AND UPPER(currency_code) = ? AND date_validity <= ?",
			kursClean, currClean, endOfDay).
		Order("date_validity DESC").
		First(&exRate).Error
	if err == nil {
		return &exRate, nil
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
					log.Printf("[ExchangeRateScraper] Background scrape failed for %s on %s: %v", kursLower, dateStr, scrapeErr)
					return
				}

				if len(rates) > 0 {
					if err := s.SaveRates(bgCtx, rates); err != nil {
						log.Printf("[ExchangeRateScraper] Failed to save scraped rates for %s on %s: %v", kursLower, dateStr, err)
					} else {
						log.Printf("[ExchangeRateScraper] Successfully scraped and saved %d rates for %s on %s", len(rates), kursLower, dateStr)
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
		startOfDay := dNorm
		endOfDay := time.Date(dNorm.Year(), dNorm.Month(), dNorm.Day(), 23, 59, 59, 999999999, time.UTC)

		var count int64
		_ = s.dbInstance.DB.WithContext(ctx).Model(&models.ExchangeRate{}).
			Where("kurs_type = ? AND UPPER(currency_code) = 'USD' AND date_validity >= ? AND date_validity <= ?",
				kursClean, startOfDay, endOfDay).
			Count(&count).Error

		if count == 0 {
			missingDates = append(missingDates, dNorm)
		}
	}

	if len(missingDates) == 0 {
		return nil
	}

	// 3. Scrape missing dates concurrently with sync.WaitGroup
	var wg sync.WaitGroup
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
				log.Printf("[ExchangeRateScraper] Eager scrape failed for %s on %s: %v", kursLower, targetDate.Format("2006-01-02"), err)
				return
			}

			if len(rates) > 0 {
				if saveErr := s.SaveRates(scrapeTimeoutCtx, rates); saveErr != nil {
					log.Printf("[ExchangeRateScraper] Failed to save eager scraped rates for %s on %s: %v", kursLower, targetDate.Format("2006-01-02"), saveErr)
				} else {
					log.Printf("[ExchangeRateScraper] Successfully eager-scraped and saved %d rates for %s on %s", len(rates), kursLower, targetDate.Format("2006-01-02"))
				}
			}
		}(d, scrapeKey)
	}

	wg.Wait()
	return nil
}

// ScrapeKMK scrapes tax exchange rates from Kemenkeu portal for a given date.
// URL: https://fiskal.kemenkeu.go.id/informasi-publik/kurs-pajak?date=YYYY-MM-DD
func (s *exchangeRateServiceImpl) ScrapeKMK(ctx context.Context, targetDate time.Time) ([]models.ExchangeRate, error) {
	dateParam := targetDate.Format("2006-01-02")
	targetURL := fmt.Sprintf("https://fiskal.kemenkeu.go.id/informasi-publik/kurs-pajak?date=%s", dateParam)

	req, err := http.NewRequestWithContext(ctx, "GET", targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create KMK request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "id-ID,id;q=0.9,en-US;q=0.8,en;q=0.7")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("KMK HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("KMK returned non-200 status: %d", resp.StatusCode)
	}

	return ParseKMKHTML(resp.Body, targetDate)
}

// ParseKMKHTML parses the Kemenkeu HTML document and extracts exchange rate records.
func ParseKMKHTML(r io.Reader, targetDate time.Time) ([]models.ExchangeRate, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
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
				rate = rate / 100.0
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

// ScrapeJISDOR scrapes the Jakarta Interbank Spot Dollar Rate from Bank Indonesia using a multi-step request.
// URL: https://www.bi.go.id/id/statistik/informasi-kurs/jisdor/default.aspx
func (s *exchangeRateServiceImpl) ScrapeJISDOR(ctx context.Context, targetDate time.Time) ([]models.ExchangeRate, error) {
	jisdorURL := "https://www.bi.go.id/id/statistik/informasi-kurs/jisdor/default.aspx"

	// Step 1: Initial GET to obtain session cookies and ASP.NET state tokens (__VIEWSTATE, etc.)
	reqGet, err := http.NewRequestWithContext(ctx, "GET", jisdorURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create JISDOR GET request: %w", err)
	}
	reqGet.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	reqGet.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	reqGet.Header.Set("Accept-Language", "id-ID,id;q=0.9,en-US;q=0.8,en;q=0.7")

	respGet, err := s.httpClient.Do(reqGet)
	if err != nil {
		return nil, fmt.Errorf("JISDOR GET request failed: %w", err)
	}
	defer respGet.Body.Close()

	if respGet.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("JISDOR GET returned non-200 status: %d", respGet.StatusCode)
	}

	docGet, err := goquery.NewDocumentFromReader(respGet.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to parse JISDOR GET HTML: %w", err)
	}

	// Check if targetDate is already present in the default table
	initialRates := ParseJISDORHTML(docGet)
	for _, r := range initialRates {
		if isSameDate(r.DateValidity, targetDate) {
			return initialRates, nil
		}
	}

	// Step 2: Prepare POST form payload with ASP.NET hidden fields and date range
	formData := url.Values{}
	docGet.Find("input[type=hidden]").Each(func(i int, sel *goquery.Selection) {
		name, exists := sel.Attr("name")
		if exists && name != "" {
			val, _ := sel.Attr("value")
			formData.Set(name, val)
		}
	})

	// Resolve input names dynamically
	fromInputName := "ctl00$ctl54$g_f51e6b6d_47c5_4ff4_8105_27cbd1a2f52d$ctl00$TextBoxFrom"
	toInputName := "ctl00$ctl54$g_f51e6b6d_47c5_4ff4_8105_27cbd1a2f52d$ctl00$TextBoxDateTo"
	btnName := "ctl00$ctl54$g_f51e6b6d_47c5_4ff4_8105_27cbd1a2f52d$ctl00$ButtonCari"

	docGet.Find("input").Each(func(i int, sel *goquery.Selection) {
		id, _ := sel.Attr("id")
		name, _ := sel.Attr("name")
		if id == "TextBoxFrom" {
			fromInputName = name
		} else if id == "TextBoxDateTo" {
			toInputName = name
		} else if strings.Contains(id, "ButtonCari") {
			btnName = name
		}
	})

	// Query a 14-day window around target date to ensure weekend/holiday coverage
	fromParam := targetDate.AddDate(0, 0, -7).Format("02/01/2006")
	toParam := targetDate.AddDate(0, 0, 7).Format("02/01/2006")

	formData.Set(fromInputName, fromParam)
	formData.Set(toInputName, toParam)
	formData.Set(btnName, "Cari")

	reqPost, err := http.NewRequestWithContext(ctx, "POST", jisdorURL, strings.NewReader(formData.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create JISDOR POST request: %w", err)
	}
	reqPost.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqPost.Header.Set("Referer", jisdorURL)
	reqPost.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	respPost, err := s.httpClient.Do(reqPost)
	if err != nil {
		return nil, fmt.Errorf("JISDOR POST request failed: %w", err)
	}
	defer respPost.Body.Close()

	docPost, err := goquery.NewDocumentFromReader(respPost.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to parse JISDOR POST response: %w", err)
	}

	return ParseJISDORHTML(docPost), nil
}

// ParseJISDORHTML parses the JISDOR table from Bank Indonesia's document.
func ParseJISDORHTML(doc *goquery.Document) []models.ExchangeRate {
	var results []models.ExchangeRate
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
		endOfDay := time.Date(rate.DateValidity.Year(), rate.DateValidity.Month(), rate.DateValidity.Day(), 23, 59, 59, 999999999, time.UTC)

		kursClean := models.KursType(strings.ToLower(strings.TrimSpace(string(rate.KursType))))
		currClean := strings.ToUpper(strings.TrimSpace(rate.CurrencyCode))

		var existing models.ExchangeRate
		err := s.dbInstance.DB.WithContext(ctx).
			Where("kurs_type = ? AND UPPER(currency_code) = ? AND date_validity >= ? AND date_validity <= ?",
				kursClean, currClean, startOfDay, endOfDay).
			First(&existing).Error

		if err != nil {
			// Record doesn't exist, create it in exchange_rates table
			toCreate := rate
			toCreate.ID = 0
			toCreate.KursType = kursClean
			toCreate.CurrencyCode = currClean
			toCreate.DateValidity = startOfDay
			toCreate.CreatedAt = time.Now()
			toCreate.UpdatedAt = time.Now()
			if createErr := s.dbInstance.DB.WithContext(ctx).Create(&toCreate).Error; createErr != nil {
				log.Printf("[ExchangeRate] Failed to create rate: %v", createErr)
			}
		} else {
			// Record already exists, update rate and timestamp
			existing.Rate = rate.Rate
			existing.UpdatedAt = time.Now()
			_ = s.dbInstance.DB.WithContext(ctx).Save(&existing).Error
		}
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
		}

		m, exists := monthMap[monthName]
		if errDay == nil && errYear == nil && exists {
			return time.Date(year, m, day, 0, 0, 0, 0, time.UTC), nil
		}
	}

	return time.Time{}, fmt.Errorf("unrecognized date format: %s", raw)
}

func isSameDate(t1, t2 time.Time) bool {
	return t1.Year() == t2.Year() && t1.Month() == t2.Month() && t1.Day() == t2.Day()
}
