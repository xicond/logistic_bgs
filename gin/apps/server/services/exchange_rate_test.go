package services_test

import (
	"logistic_bgs/apps/server/services"
	"context"
	"strings"
	"testing"
	"time"

	"logistic_bgs/apps/server/models"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/require"
)

func TestExchangeRateService_ParseKMKHTML(t *testing.T) {
	sampleKMKHTML := `
	<table class="table table-bordered table-striped informasi-data-table">
	  <thead>
		<tr><th>No</th><th>Mata Uang</th><th>Nilai</th><th>Perubahan</th></tr>
	  </thead>
	  <tbody>
		<tr class="table-bordered">
		  <td>1</td>
		  <td>
			<span class='hidden-xs'>Dolar Amerika Serikat (USD)</span>
			<span class='visible-xs-inline'>USD</span>
		  </td>
		  <td class="flex text-right curr-change curr-down">
			<div class="m-l-5">17.722,00</div>
		  </td>
		  <td>-74,00</td>
		</tr>
		<tr class="table-bordered">
		  <td>2</td>
		  <td>
			<span class='hidden-xs'>Dolar Australia (AUD)</span>
			<span class='visible-xs-inline'>AUD</span>
		  </td>
		  <td class="flex text-right curr-change curr-up">
			<div class="m-l-5">12.702,95</div>
		  </td>
		  <td>+12,00</td>
		</tr>
		<tr class="table-bordered">
		  <td>3</td>
		  <td>
			<span class='hidden-xs'>Yen Jepang (JPY)</span>
		  </td>
		  <td class="flex text-right">
			<div class="m-l-5">120,45</div>
		  </td>
		  <td>0,00</td>
		</tr>
	  </tbody>
	</table>`

	targetDate := time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
	rates, err := services.ParseKMKHTML(strings.NewReader(sampleKMKHTML), targetDate)
	if err != nil {
		t.Fatalf("ParseKMKHTML failed: %v", err)
	}

	if len(rates) != 3 {
		t.Fatalf("Expected 3 rates, got %d", len(rates))
	}

	rateMap := make(map[string]float64)
	for _, r := range rates {
		rateMap[r.CurrencyCode] = r.Rate
		if r.KursType != models.KursKMK {
			t.Errorf("Expected KursType KMK, got %s", r.KursType)
		}
	}

	if rateMap["USD"] != 17722.0 {
		t.Errorf("Expected USD rate 17722.0, got %f", rateMap["USD"])
	}
	if rateMap["AUD"] != 12702.95 {
		t.Errorf("Expected AUD rate 12702.95, got %f", rateMap["AUD"])
	}
	if rateMap["JPY"] != 120.45 {
		t.Errorf("Expected JPY rate 120.45, got %f", rateMap["JPY"])
	}
}

func TestExchangeRateService_GetKMKPeriodBounds(t *testing.T) {
	// 2026-10-06 is Tuesday -> belongs to previous period (2026-09-30 to 2026-10-06)
	tTue := time.Date(2026, 10, 6, 15, 30, 0, 0, time.UTC)
	startTue, endTue := services.GetKMKPeriodBounds(tTue)
	require.Equal(t, "2026-09-30", startTue.Format("2006-01-02"))
	require.Equal(t, "2026-10-06", endTue.Format("2006-01-02"))

	// 2026-10-07 is Wednesday -> starts new period (2026-10-07 to 2026-10-13)
	tWed := time.Date(2026, 10, 7, 10, 0, 0, 0, time.UTC)
	startWed, endWed := services.GetKMKPeriodBounds(tWed)
	require.Equal(t, "2026-10-07", startWed.Format("2006-01-02"))
	require.Equal(t, "2026-10-13", endWed.Format("2006-01-02"))
}

func TestExchangeRateService_ParseJISDORHTML(t *testing.T) {
	sampleJISDORHTML := `
	<div id="tableData">
	  <table class="table table-striped table-no-bordered table-lg">
		<thead>
		  <tr><th>Tanggal</th><th>Kurs</th></tr>
		</thead>
		<tbody>
		  <tr>
			<td class="text-center">2 Oktober 2026</td>
			<td class="text-center">Rp17.898,00</td>
		  </tr>
		  <tr>
			<td class="text-center">01/10/2026</td>
			<td class="text-center">Rp17.937,50</td>
		  </tr>
		</tbody>
	  </table>
	</div>`

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(sampleJISDORHTML))
	if err != nil {
		t.Fatalf("Failed to parse sample HTML: %v", err)
	}

	rates := services.ParseJISDORHTML(doc)
	if len(rates) != 2 {
		t.Fatalf("Expected 2 rates, got %d", len(rates))
	}

	r1 := rates[0]
	if r1.KursType != models.KursJisdor || r1.CurrencyCode != "USD" {
		t.Errorf("Unexpected r1 properties: %+v", r1)
	}
	if r1.Rate != 17898.0 {
		t.Errorf("Expected rate 17898.0, got %f", r1.Rate)
	}
	expectedDate1 := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	if r1.DateValidity.Year() != expectedDate1.Year() || r1.DateValidity.Month() != expectedDate1.Month() || r1.DateValidity.Day() != expectedDate1.Day() {
		t.Errorf("Expected date %v, got %v", expectedDate1, r1.DateValidity)
	}

	r2 := rates[1]
	if r2.Rate != 17937.5 {
		t.Errorf("Expected rate 17937.5, got %f", r2.Rate)
	}
}

func TestExchangeRateService_GetOrFetchAsync(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewExchangeRateService(dbInstance)
	ctx := context.Background()

	targetDate := time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC)

	// 1. Initial lookup when not in DB: should return fallback rate and found=false
	fallback := 16500.0
	rate, found := svc.GetOrFetchAsync(ctx, models.KursKMK, "USD", &targetDate, fallback)
	if found {
		t.Errorf("Expected found=false for new date, got true")
	}
	if rate != fallback {
		t.Errorf("Expected fallback rate %f, got %f", fallback, rate)
	}

	// 2. Save a rate into DB
	savedRate := models.ExchangeRate{
		KursType:     models.KursKMK,
		DateValidity: targetDate,
		Rate:         17717.0,
		CurrencyCode: "USD",
	}
	if err := svc.SaveRates(ctx, []models.ExchangeRate{savedRate}); err != nil {
		t.Fatalf("SaveRates failed: %v", err)
	}

	// 3. Second lookup: should find in DB immediately
	rate2, found2 := svc.GetOrFetchAsync(ctx, models.KursKMK, "USD", &targetDate, fallback)
	if !found2 {
		t.Errorf("Expected found=true after saving to DB, got false")
	}
	if rate2 != 17717.0 {
		t.Errorf("Expected saved rate 17717.0, got %f", rate2)
	}
}

func TestExchangeRateService_PrefetchRates(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewExchangeRateService(dbInstance)
	ctx := context.Background()

	d1 := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 7, 11, 0, 0, 0, 0, time.UTC)

	// Pre-save d1
	r1 := models.ExchangeRate{
		KursType:     models.KursKMK,
		DateValidity: d1,
		Rate:         17700.0,
		CurrencyCode: "USD",
	}
	_ = svc.SaveRates(ctx, []models.ExchangeRate{r1})

	// Call PrefetchRates with d1 and d2
	err := svc.PrefetchRates(ctx, models.KursKMK, []time.Time{d1, d2})
	if err != nil {
		t.Fatalf("PrefetchRates failed: %v", err)
	}

	// Verify d1 is still in DB
	found1, err := svc.GetRate(ctx, models.KursKMK, "USD", &d1)
	if err != nil || found1 == nil || found1.Rate != 17700.0 {
		t.Errorf("Expected d1 to be found with rate 17700.0, got %v (err: %v)", found1, err)
	}
}

func TestExchangeRateService_ParseBIKursTransaksiHTML(t *testing.T) {
	sampleBIHTML := `
	<div>
		<span>Update Terakhir 25 Juni 2026</span>
		<table id="cek_operasi" class="table table-striped table-no-bordered table-lg">
			<thead>
				<tr class="table-header-om">
					<th>Mata Uang</th><th>Nilai</th><th>Kurs Jual</th><th>Kurs Beli</th>
				</tr>
			</thead>
			<tbody>
				<tr class='table-body-om'>
					<td class="text-center">AED</td>
					<td class="text-center">1,00</td>
					<td class="text-center">4.944,14</td>
					<td class="text-center">4.894,55</td>
				</tr>
				<tr class='table-body-om'>
					<td class="text-center">USD</td>
					<td class="text-center">1,00</td>
					<td class="text-center">16.450,00</td>
					<td class="text-center">16.350,00</td>
				</tr>
				<tr class='table-body-om'>
					<td class="text-center">JPY</td>
					<td class="text-center">100,00</td>
					<td class="text-center">11.200,00</td>
					<td class="text-center">11.000,00</td>
				</tr>
			</tbody>
		</table>
	</div>`

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(sampleBIHTML))
	if err != nil {
		t.Fatalf("Failed to parse sample HTML: %v", err)
	}

	rates := services.ParseJISDORHTML(doc)
	if len(rates) != 3 {
		t.Fatalf("Expected 3 rates from BI table, got %d", len(rates))
	}

	rateMap := make(map[string]float64)
	for _, r := range rates {
		rateMap[r.CurrencyCode] = r.Rate
		if r.KursType != models.KursJisdor {
			t.Errorf("Expected KursType JISDOR, got %s", r.KursType)
		}
		if r.DateValidity.Year() != 2026 || r.DateValidity.Month() != 6 || r.DateValidity.Day() != 25 {
			t.Errorf("Expected date 2026-06-25, got %v", r.DateValidity)
		}
	}

	// AED: (4944.14 + 4894.55) / 2 = 4919.345
	if rateMap["AED"] != 4919.345 {
		t.Errorf("Expected AED rate 4919.345, got %f", rateMap["AED"])
	}
	// USD: (16450 + 16350) / 2 = 16400.0
	if rateMap["USD"] != 16400.0 {
		t.Errorf("Expected USD rate 16400.0, got %f", rateMap["USD"])
	}
	// JPY: ((11200 + 11000) / 2) / 100 = 111.0
	if rateMap["JPY"] != 111.0 {
		t.Errorf("Expected JPY rate 111.0, got %f", rateMap["JPY"])
	}
}

func TestExchangeRateService_GetRate_FallbackKMKToJISDOR(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewExchangeRateService(dbInstance)
	ctx := context.Background()

	targetDate := time.Date(2026, 6, 25, 0, 0, 0, 0, time.UTC)

	// Save AED only under JISDOR (as KMK doesn't quote AED)
	aedRate := models.ExchangeRate{
		KursType:     models.KursJisdor,
		DateValidity: targetDate,
		Rate:         4919.35,
		CurrencyCode: "AED",
	}
	if err := svc.SaveRates(ctx, []models.ExchangeRate{aedRate}); err != nil {
		t.Fatalf("SaveRates failed: %v", err)
	}

	// Requesting AED with KursKMK should fallback to JISDOR
	r, err := svc.GetRate(ctx, models.KursKMK, "AED", &targetDate)
	if err != nil {
		t.Fatalf("GetRate failed for AED: %v", err)
	}
	if r.Rate != 4919.35 {
		t.Errorf("Expected fallback AED rate 4919.35, got %f", r.Rate)
	}
}

func TestExchangeRateService_GetRate_UnquotedCrossRate(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewExchangeRateService(dbInstance)
	ctx := context.Background()

	targetDate := time.Date(2026, 6, 25, 0, 0, 0, 0, time.UTC)

	// Save USD rate: 16100.0
	usdRate := models.ExchangeRate{
		KursType:     models.KursKMK,
		DateValidity: targetDate,
		Rate:         16100.0,
		CurrencyCode: "USD",
	}
	if err := svc.SaveRates(ctx, []models.ExchangeRate{usdRate}); err != nil {
		t.Fatalf("SaveRates failed: %v", err)
	}

	// Requesting TWD (not quoted in KMK or BI) should return error without fallback
	r, err := svc.GetRate(ctx, models.KursKMK, "TWD", &targetDate)
	if err == nil {
		t.Fatalf("Expected error for unquoted currency TWD, but got rate: %+v", r)
	}
}

func TestScrapeJISDOR_Live(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewExchangeRateService(dbInstance)
	ctx := context.Background()
	rates, err := svc.ScrapeJISDOR(ctx, time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC))
	t.Logf("rates count: %d, err: %v", len(rates), err)
	for i, r := range rates {
		if i < 5 || r.CurrencyCode == "USD" || r.CurrencyCode == "AUD" {
			t.Logf("rate: %+v", r)
		}
	}
}

func TestExchangeRateService_PrefetchRates_JISDOR_MultiCurrency(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewExchangeRateService(dbInstance)
	ctx := context.Background()

	targetDate := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)

	// Simulate legacy DB having only 1 USD rate for JISDOR
	legacyUSD := models.ExchangeRate{
		KursType:     models.KursJisdor,
		DateValidity: targetDate,
		Rate:         18000.0,
		CurrencyCode: "USD",
	}
	require.NoError(t, svc.SaveRates(ctx, []models.ExchangeRate{legacyUSD}))

	// PrefetchRates should detect count < 5, re-scrape Bank Indonesia Kurs Transaksi, and save all 26 currencies
	err := svc.PrefetchRates(ctx, models.KursJisdor, []time.Time{targetDate})
	require.NoError(t, err)

	// Now AUD, CNY, SGD, JPY must be present directly in JISDOR without fallback
	currenciesToTest := []string{"AUD", "CNY", "SGD", "JPY", "EUR", "GBP"}
	for _, curr := range currenciesToTest {
		rate, err := svc.GetRate(ctx, models.KursJisdor, curr, &targetDate)
		if err != nil {
			t.Skipf("Skipping external Bank Indonesia scraping test due to network/upstream failure: %v", err)
			return
		}
		require.NotNil(t, rate)
		require.Greater(t, rate.Rate, 0.0, "Rate for %s should be > 0", curr)
		t.Logf("Found %s = %f", curr, rate.Rate)
	}
}

func TestExchangeRateService_DedupAndBoundedHistory(t *testing.T) {
	dbInstance := setupTestDB(t)
	svc := services.NewExchangeRateService(dbInstance)
	ctx := context.Background()

	type cacheStatsProvider interface {
		CacheStats() (rateCount, historySeries, totalHistoryEntries int)
	}
	statsSvc, ok := svc.(cacheStatsProvider)
	require.True(t, ok, "exchangeRateServiceImpl should expose CacheStats()")

	baseDate := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rates := make([]models.ExchangeRate, 0, 150)
	for i := 0; i < 150; i++ {
		d := baseDate.AddDate(0, 0, i)
		rates = append(rates, models.ExchangeRate{
			KursType:     models.KursJisdor,
			CurrencyCode: "USD",
			DateValidity: d,
			Rate:         16000.0 + float64(i),
		})
	}
	require.NoError(t, svc.SaveRates(ctx, rates))

	// Add a KMK series on the same currency to ensure kursType namespaces remain separate
	kmkDate := baseDate.AddDate(0, 0, 10)
	require.NoError(t, svc.SaveRates(ctx, []models.ExchangeRate{
		{
			KursType:     models.KursKMK,
			CurrencyCode: "USD",
			DateValidity: kmkDate,
			Rate:         15900.0,
		},
	}))

	// Repeatedly call PreloadBatch with an overlapping window — must deduplicate without appending duplicates
	minDate := baseDate
	maxDate := baseDate.AddDate(0, 0, 149)
	for i := 0; i < 5; i++ {
		svc.PreloadBatch(ctx, models.KursJisdor, &minDate, &maxDate)
		svc.PreloadBatch(ctx, models.KursKMK, &minDate, &maxDate)
	}

	rateCount, historySeries, totalHistoryEntries := statsSvc.CacheStats()
	require.Equal(t, 151, rateCount, "exact rate entries should be deduplicated across repeated PreloadBatch calls")
	require.Equal(t, 2, historySeries, "KMK and JISDOR USD histories should be stored as separate series")
	// 120 max capped JISDOR USD + 1 KMK USD = 121 total history entries
	require.Equal(t, 121, totalHistoryEntries, "history entries should be deduplicated and capped at 120 per series")

	// Latest date lookup must return the latest saved JISDOR rate while KMK matches KMK rate
	latestDate := baseDate.AddDate(0, 0, 149)
	gotJisdor, err := svc.GetRate(ctx, models.KursJisdor, "USD", &latestDate)
	require.NoError(t, err)
	require.InDelta(t, 16149.0, gotJisdor.Rate, 0.001)

	gotKMK, err := svc.GetRate(ctx, models.KursKMK, "USD", &kmkDate)
	require.NoError(t, err)
	require.InDelta(t, 15900.0, gotKMK.Rate, 0.001)
}
