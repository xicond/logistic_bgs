package services_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/services"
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
