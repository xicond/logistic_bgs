package e2e

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/apps/server/models"
	"logistic_bgs/apps/server/services"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func floatPtr(f float64) *float64 {
	return &f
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

// getPostgresTestDB connects to the running PostgreSQL container instance.
// If PostgreSQL is not reachable, the test is skipped cleanly.
func getPostgresTestDB(t *testing.T) *database.DBInstance {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "postgres"
	if host := os.Getenv("DB_HOST"); host != "" {
		cfg.DBHost = host
	} else {
		cfg.DBHost = "localhost"
	}
	cfg.DBPort = "5432"
	cfg.DBUser = "postgres"
	cfg.DBPassword = "postgres"
	cfg.DBName = "logistic_bgs"
	cfg.DBSSLMode = "disable connect_timeout=2"

	conn, err := net.DialTimeout("tcp", net.JoinHostPort(cfg.DBHost, cfg.DBPort), 500*time.Millisecond)
	if err != nil {
		t.Skipf("Skipping PostgreSQL E2E test (PostgreSQL not reachable at %s:%s): %v", cfg.DBHost, cfg.DBPort, err)
		return nil
	}
	_ = conn.Close()

	dbInst, err := database.Connect(cfg)
	if err != nil {
		t.Skipf("Skipping PostgreSQL E2E test (PostgreSQL not reachable at localhost:5432): %v", err)
		return nil
	}
	return dbInst
}

// TestPostgreSql_IsCityMatchFunction verifies the is_city_match stored function in PostgreSQL.
func TestPostgreSql_IsCityMatchFunction(t *testing.T) {
	dbInst := getPostgresTestDB(t)

	testCases := []struct {
		city1    string
		city2    string
		expected bool
	}{
		{"Jakarta", "Jakarta", true},
		{"surabaya", "SURABAYA", true},
		{" Jakarta ", "jakarta", true},
		{"Jakarta", "Surabaya", false},

		// Slash delimiter split matches
		{"Jakarta/Surabaya", "Jakarta", true},
		{"Jakarta/Surabaya", "Surabaya", true},
		{"Surabaya", "Jakarta/Surabaya", true},
		{"Bandung", "Jakarta/Surabaya", false},

		// Jabodetabek, Jadetabek, Jabotabek regional alias matching (bi-directional)
		{"Jabodetabek", "Bogor", true},
		{"Depok", "jabodetabek", true},
		{"Jadetabek", "Depok", true},
		{"Jadetabek", "Bogor", false},
		{"Jabotabek", "Bogor", true},
		{"Jabotabek", "Depok", false},

		// Ideal strict condition: no other ad-hoc prefix / region matching
		{"Semarang Pandanaran", "Semarang", false},
		{"Bandung Raya", "Cimahi", false},
	}

	for _, tc := range testCases {
		var matched bool
		err := dbInst.DB.Raw("SELECT is_city_match(?, ?)", tc.city1, tc.city2).Scan(&matched).Error
		require.NoError(t, err, "Failed to execute is_city_match(%s, %s)", tc.city1, tc.city2)
		assert.Equal(t, tc.expected, matched, "is_city_match(%s, %s)", tc.city1, tc.city2)
	}
}

// TestPostgreSql_MatchQuotationRoutesByActivityIDs tests the stored procedure directly against PostgreSQL.
func TestPostgreSql_MatchQuotationRoutesByActivityIDs(t *testing.T) {
	dbInst := getPostgresTestDB(t)
	ctx := context.Background()

	// 1. Create a test client
	clientName := fmt.Sprintf("E2E_Client_%d", time.Now().UnixNano())
	testClient := models.Client{
		Nama:       clientName,
		Shipments:  []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
		Kurs:       models.KursKMK,
	}
	require.NoError(t, dbInst.DB.WithContext(ctx).Create(&testClient).Error)
	defer dbInst.DB.Exec("DELETE FROM clients WHERE client_id = ?", testClient.ClientID)

	// 2. Create a test quotation with routes testing precedence and regional aliases
	testQuotation := models.Quotation{
		ClientID:       &testClient.ClientID,
		ClientName:     clientName,
		QuotationNo:    fmt.Sprintf("Q-E2E-%d", time.Now().UnixNano()),
		ShippingMethod: "AIR FREIGHT",
		Commodity:      models.StringArray{"GENERAL"},
		Status:         "Accepted",
		Routes: []models.QuotationRoute{
			{
				RouteName:      "R1: PostCode to PostCode (Jakarta - Surabaya)",
				RouteType:      models.RouteDomestic,
				OriginPostCode: "10110",
				DestPostCode:   "60111",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Freight",
						ChargeMatrix: models.ChargeMatrixPerShipment,
						ChargeDenom:  models.ChargeDenomIDR,
						RateAmount:   floatPtr(150000),
					},
				},
			},
			{
				RouteName:       "R2: OriginPost to DestName (Jakarta - Surabaya)",
				RouteType:       models.RouteDomestic,
				OriginPostCode:  "10110",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Freight",
						ChargeMatrix: models.ChargeMatrixPerShipment,
						ChargeDenom:  models.ChargeDenomIDR,
						RateAmount:   floatPtr(200000),
					},
				},
			},
			{
				RouteName:    "R3: OriginName(Jabodetabek) to DestPostCode (60111)",
				RouteType:    models.RouteDomestic,
				OriginName:   "Jakarta/Bogor",
				DestPostCode: "60111",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Freight",
						ChargeMatrix: models.ChargeMatrixPerShipment,
						ChargeDenom:  models.ChargeDenomIDR,
						RateAmount:   floatPtr(250000),
					},
				},
			},
			{
				RouteName:       "R4: OriginName(Jabodetabek) to DestinationName(Surabaya)",
				RouteType:       models.RouteDomestic,
				OriginName:      "Jakarta/Bekasi",
				DestinationName: "Surabaya",
				PricingItems: []models.QuotationPricingItem{
					{
						ChargeName:   "Base Freight",
						ChargeMatrix: models.ChargeMatrixPerShipment,
						ChargeDenom:  models.ChargeDenomIDR,
						RateAmount:   floatPtr(300000),
					},
				},
			},
		},
	}
	require.NoError(t, dbInst.DB.WithContext(ctx).Create(&testQuotation).Error)
	defer func() {
		dbInst.DB.Exec("DELETE FROM quotation_pricing_items WHERE route_id IN (SELECT route_id FROM quotation_routes WHERE quotation_id = ?)", testQuotation.QuotationID)
		dbInst.DB.Exec("DELETE FROM quotation_routes WHERE quotation_id = ?", testQuotation.QuotationID)
		dbInst.DB.Exec("DELETE FROM quotations WHERE quotation_id = ?", testQuotation.QuotationID)
	}()

	// 3. Create test activities
	fromPost := "10110"
	toPost := "60111"
	actDate := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)

	activities := []models.Activity{
		// Act 1: Matches R1 (Precedence 1: Post-Post)
		{
			ClientID:          &testClient.ClientID,
			QuotationClientID: &testClient.ClientID,
			Client:            clientName,
			InstructionNo:     fmt.Sprintf("INS-E2E-1-%d", time.Now().UnixNano()),
			Category:          "GENERAL",
			FromLocation:      "Jakarta",
			ToLocation:        "Surabaya",
			FromPostCode:      &fromPost,
			ToPostCode:        &toPost,
			Shipment:          "Domestic",
			StartDate:         &actDate,
			DueDate:           &actDate,
			WeightGross:       50.0,
		},
		// Act 2: Matches R3 via Regional Alias 'Bogor' in Jabodetabek (Precedence 3: Name-Post)
		{
			ClientID:          &testClient.ClientID,
			QuotationClientID: &testClient.ClientID,
			Client:            clientName,
			InstructionNo:     fmt.Sprintf("INS-E2E-2-%d", time.Now().UnixNano()),
			Category:          "GENERAL",
			FromLocation:      "Bogor",
			ToLocation:        "Surabaya",
			FromPostCode:      nil, // No from postcode, so Post-Post and Post-Name fail
			ToPostCode:        &toPost,
			Shipment:          "Domestic",
			StartDate:         &actDate,
			DueDate:           &actDate,
			WeightGross:       50.0,
		},
		// Act 3: Matches R4 via Regional Alias 'Bekasi' in Jabodetabek (Precedence 4: Name-Name)
		{
			ClientID:          &testClient.ClientID,
			QuotationClientID: &testClient.ClientID,
			Client:            clientName,
			InstructionNo:     fmt.Sprintf("INS-E2E-3-%d", time.Now().UnixNano()),
			Category:          "GENERAL",
			FromLocation:      "Bekasi",
			ToLocation:        "Surabaya",
			FromPostCode:      nil,
			ToPostCode:        nil,
			Shipment:          "Domestic",
			StartDate:         &actDate,
			DueDate:       &actDate,
			WeightGross:   50.0,
		},
	}
	require.NoError(t, dbInst.DB.WithContext(ctx).Create(&activities).Error)
	defer func() {
		for _, a := range activities {
			dbInst.DB.Exec("DELETE FROM activities WHERE id = ?", a.ID)
		}
	}()

	// 4. Test the Stored Procedure directly in PostgreSQL
	actIDs := []int64{int64(activities[0].ID), int64(activities[1].ID), int64(activities[2].ID)}
	type SPResult struct {
		ActivityID        int64  `gorm:"column:activity_id"`
		InstructionNo     string `gorm:"column:instruction_no"`
		MatchedRouteID    int64  `gorm:"column:matched_route_id"`
		RouteName         string `gorm:"column:route_name"`
		MatchedPrecedence int    `gorm:"column:matched_precedence"`
		PrecedenceDesc    string `gorm:"column:precedence_desc"`
	}

	var spRows []SPResult
	actIDsStr := formatBigintArray(actIDs)
	err := dbInst.DB.WithContext(ctx).Raw(
		"SELECT activity_id, instruction_no, matched_route_id, route_name, matched_precedence, precedence_desc FROM match_quotation_routes_by_activity_ids(?, ?::BIGINT[])",
		testQuotation.QuotationID, actIDsStr,
	).Scan(&spRows).Error
	require.NoError(t, err, "Failed to execute match_quotation_routes_by_activity_ids")
	require.Len(t, spRows, 3, "Expected 3 matched results from stored procedure")

	// Verify Activity 1 matched R1 (Precedence 1)
	assert.Equal(t, int64(activities[0].ID), spRows[0].ActivityID)
	assert.Equal(t, int64(testQuotation.Routes[0].RouteID), spRows[0].MatchedRouteID)
	assert.Equal(t, 1, spRows[0].MatchedPrecedence)

	// Verify Activity 2 matched R3 (Precedence 5: Name to Postcode with slash delimiter)
	assert.Equal(t, int64(activities[1].ID), spRows[1].ActivityID)
	assert.Equal(t, int64(testQuotation.Routes[2].RouteID), spRows[1].MatchedRouteID)
	assert.Equal(t, 5, spRows[1].MatchedPrecedence)

	// Verify Activity 3 matched R4 (Precedence 7: Name to Name with slash delimiter)
	assert.Equal(t, int64(activities[2].ID), spRows[2].ActivityID)
	assert.Equal(t, int64(testQuotation.Routes[3].RouteID), spRows[2].MatchedRouteID)
	assert.Equal(t, 7, spRows[2].MatchedPrecedence)

	// 5. Run full ProformaService.Generate against the live PostgreSQL database
	proformaService := services.NewProformaService(dbInst)

	proformaRes, err := proformaService.Generate(ctx, models.ProformaFilter{
		ClientID:  &testClient.ClientID,
		StartDate: "2026-10-01",
		DueDate:   "2026-10-31",
	})
	require.NoError(t, err, "ProformaService.Generate failed against PostgreSQL")
	require.NotNil(t, proformaRes)
	require.Len(t, proformaRes.Rows, 3)

	// Verify mapped route names in the generated proforma result
	assert.Equal(t, testQuotation.Routes[0].RouteName, proformaRes.Rows[0].MatchedRouteName)
	assert.Equal(t, testQuotation.Routes[2].RouteName, proformaRes.Rows[1].MatchedRouteName)
	assert.Equal(t, testQuotation.Routes[3].RouteName, proformaRes.Rows[2].MatchedRouteName)
}

func TestPostgreSql_FreeportInsurance(t *testing.T) {
	dbInst := getPostgresTestDB(t)
	if dbInst == nil {
		t.Skip("PostgreSQL not reachable")
	}
	ctx := context.Background()
	svc := services.NewProformaService(dbInst)
	clientID := uint(46)
	res, err := svc.Generate(ctx, models.ProformaFilter{
		ClientID:  &clientID,
		StartDate: "2026-07-01",
		DueDate:   "2026-07-31",
	})
	require.NoError(t, err)
	t.Logf("Currency: %s, ExchangeRate: %f", res.Currency, res.ExchangeRate)
	for _, r := range res.Rows {
		t.Logf("Act: %s, Category: %s, Route: %s, ValueUSD: %f, CurAmount: %s, Charges: %+v",
			r.InstructionNo, r.Category, r.MatchedRouteName, r.ValueUSD, r.CurAmount, r.Charges)
	}
}

func TestPostgreSql_MatchQuotationRoutes_AWBPrefixCarrier(t *testing.T) {
	dbInst := getPostgresTestDB(t)
	if dbInst == nil {
		t.Skip("PostgreSQL not reachable, skipping live E2E test")
	}

	ctx := context.Background()

	// 1. Create test client
	clientName := fmt.Sprintf("PT AWB Carrier Test %d", time.Now().UnixNano())
	testClient := models.Client{
		Nama:       clientName,
		Kurs:       models.KursKMK,
		Shipments:  []models.ClientShipment{{Shipment: models.ShipmentDomestic, WeightType: models.WeightGross}},
	}
	require.NoError(t, dbInst.DB.WithContext(ctx).Create(&testClient).Error)
	defer dbInst.DB.Exec("DELETE FROM clients WHERE client_id = ?", testClient.ClientID)

	acceptedOlder := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	acceptedNewer := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	// 2. Create primary quotation with SQ, GA, CX, EK, and Air Cargo (no TK)
	qMain := models.Quotation{
		ClientID:       &testClient.ClientID,
		ClientName:     clientName,
		QuotationNo:    fmt.Sprintf("Q-AWB-MAIN-%d", time.Now().UnixNano()),
		ShippingMethod: "AIR FREIGHT",
		Commodity:      models.StringArray{"Gold Bars"},
		Status:         "Accepted",
		AcceptedDate:   &acceptedNewer,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Singapore (SQ)",
				RouteType:       models.RouteExport,
				CarrierCode:     "SQ",
				OriginName:      "Jakarta",
				DestinationName: "Singapore",
				PricingItems: []models.QuotationPricingItem{
					{ChargeName: "Base", ChargeMatrix: models.ChargeMatrixPerShipment, ChargeDenom: models.ChargeDenomUSD, RateAmount: floatPtr(100)},
				},
			},
			{
				RouteName:       "Jakarta - Singapore (Air Cargo)",
				RouteType:       models.RouteExport,
				CarrierCode:     "Air Cargo",
				OriginName:      "Jakarta",
				DestinationName: "Singapore",
				PricingItems: []models.QuotationPricingItem{
					{ChargeName: "Base", ChargeMatrix: models.ChargeMatrixPerShipment, ChargeDenom: models.ChargeDenomUSD, RateAmount: floatPtr(200)},
				},
			},
			{
				RouteName:       "Jakarta - Singapore (GA)",
				RouteType:       models.RouteExport,
				CarrierCode:     "GA",
				OriginName:      "Jakarta",
				DestinationName: "Singapore",
				PricingItems: []models.QuotationPricingItem{
					{ChargeName: "Base", ChargeMatrix: models.ChargeMatrixPerShipment, ChargeDenom: models.ChargeDenomUSD, RateAmount: floatPtr(300)},
				},
			},
			{
				RouteName:       "Jakarta - Singapore (CX)",
				RouteType:       models.RouteExport,
				CarrierCode:     "CX",
				OriginName:      "Jakarta",
				DestinationName: "Singapore",
				PricingItems: []models.QuotationPricingItem{
					{ChargeName: "Base", ChargeMatrix: models.ChargeMatrixPerShipment, ChargeDenom: models.ChargeDenomUSD, RateAmount: floatPtr(400)},
				},
			},
			{
				RouteName:       "Jakarta - Singapore (EK)",
				RouteType:       models.RouteExport,
				CarrierCode:     "EK",
				OriginName:      "Jakarta",
				DestinationName: "Singapore",
				PricingItems: []models.QuotationPricingItem{
					{ChargeName: "Base", ChargeMatrix: models.ChargeMatrixPerShipment, ChargeDenom: models.ChargeDenomUSD, RateAmount: floatPtr(500)},
				},
			},
		},
	}
	require.NoError(t, dbInst.DB.WithContext(ctx).Create(&qMain).Error)
	defer func() {
		dbInst.DB.Exec("DELETE FROM quotation_pricing_items WHERE route_id IN (SELECT route_id FROM quotation_routes WHERE quotation_id = ?)", qMain.QuotationID)
		dbInst.DB.Exec("DELETE FROM quotation_routes WHERE quotation_id = ?", qMain.QuotationID)
		dbInst.DB.Exec("DELETE FROM quotations WHERE quotation_id = ?", qMain.QuotationID)
	}()

	// Older quotation that has TK (to verify latest accepted_date quotation still wins via method fallback)
	qOlder := models.Quotation{
		ClientID:       &testClient.ClientID,
		ClientName:     clientName,
		QuotationNo:    fmt.Sprintf("Q-AWB-OLD-%d", time.Now().UnixNano()),
		ShippingMethod: "AIR FREIGHT",
		Commodity:      models.StringArray{"Gold Bars"},
		Status:         "Accepted",
		AcceptedDate:   &acceptedOlder,
		Routes: []models.QuotationRoute{
			{
				RouteName:       "Jakarta - Singapore (TK Old)",
				RouteType:       models.RouteExport,
				CarrierCode:     "TK",
				OriginName:      "Jakarta",
				DestinationName: "Singapore",
				PricingItems: []models.QuotationPricingItem{
					{ChargeName: "Base", ChargeMatrix: models.ChargeMatrixPerShipment, ChargeDenom: models.ChargeDenomUSD, RateAmount: floatPtr(999)},
				},
			},
		},
	}
	require.NoError(t, dbInst.DB.WithContext(ctx).Create(&qOlder).Error)
	defer func() {
		dbInst.DB.Exec("DELETE FROM quotation_pricing_items WHERE route_id IN (SELECT route_id FROM quotation_routes WHERE quotation_id = ?)", qOlder.QuotationID)
		dbInst.DB.Exec("DELETE FROM quotation_routes WHERE quotation_id = ?", qOlder.QuotationID)
		dbInst.DB.Exec("DELETE FROM quotations WHERE quotation_id = ?", qOlder.QuotationID)
	}()

	actDate := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	ts := time.Now().UnixNano()
	activities := []models.Activity{
		{ClientID: &testClient.ClientID, QuotationClientID: &testClient.ClientID, Client: clientName, InstructionNo: fmt.Sprintf("AWB-618-%d", ts), Category: "Gold Bars", FromLocation: "Jakarta", ToLocation: "Singapore", Shipment: "Export", Method: "Air Cargo", AWBSMU: "618-11112222", StartDate: &actDate, DueDate: &actDate, WeightGross: 10},
		{ClientID: &testClient.ClientID, QuotationClientID: &testClient.ClientID, Client: clientName, InstructionNo: fmt.Sprintf("AWB-126-%d", ts), Category: "Gold Bars", FromLocation: "Jakarta", ToLocation: "Singapore", Shipment: "Export", Method: "Air Cargo", AWBSMU: "126-11112222", StartDate: &actDate, DueDate: &actDate, WeightGross: 10},
		{ClientID: &testClient.ClientID, QuotationClientID: &testClient.ClientID, Client: clientName, InstructionNo: fmt.Sprintf("AWB-888-%d", ts), Category: "Gold Bars", FromLocation: "Jakarta", ToLocation: "Singapore", Shipment: "Export", Method: "Air Cargo", AWBSMU: "888-11112222", StartDate: &actDate, DueDate: &actDate, WeightGross: 10},
		{ClientID: &testClient.ClientID, QuotationClientID: &testClient.ClientID, Client: clientName, InstructionNo: fmt.Sprintf("AWB-160-%d", ts), Category: "Gold Bars", FromLocation: "Jakarta", ToLocation: "Singapore", Shipment: "Export", Method: "Air Cargo", AWBSMU: "160-11112222", StartDate: &actDate, DueDate: &actDate, WeightGross: 10},
		{ClientID: &testClient.ClientID, QuotationClientID: &testClient.ClientID, Client: clientName, InstructionNo: fmt.Sprintf("AWB-176-%d", ts), Category: "Gold Bars", FromLocation: "Jakarta", ToLocation: "Singapore", Shipment: "Export", Method: "Air Cargo", AWBSMU: "176-11112222", StartDate: &actDate, DueDate: &actDate, WeightGross: 10},
		// 235 -> TK not in qMain, so qMain rematches using activities.method ('Air Cargo') and latest accepted_date wins
		{ClientID: &testClient.ClientID, QuotationClientID: &testClient.ClientID, Client: clientName, InstructionNo: fmt.Sprintf("AWB-235-%d", ts), Category: "Gold Bars", FromLocation: "Jakarta", ToLocation: "Singapore", Shipment: "Export", Method: "Air Cargo", AWBSMU: "235-11112222", StartDate: &actDate, DueDate: &actDate, WeightGross: 10},
		// Multi-AWB string where second AWB is 618
		{ClientID: &testClient.ClientID, QuotationClientID: &testClient.ClientID, Client: clientName, InstructionNo: fmt.Sprintf("AWB-MULTI-%d", ts), Category: "Gold Bars", FromLocation: "Jakarta", ToLocation: "Singapore", Shipment: "Export", Method: "Air Cargo", AWBSMU: "095-99999999, 618-56964154", StartDate: &actDate, DueDate: &actDate, WeightGross: 10},
	}
	require.NoError(t, dbInst.DB.WithContext(ctx).Create(&activities).Error)
	defer func() {
		for _, a := range activities {
			dbInst.DB.Exec("DELETE FROM activities WHERE id = ?", a.ID)
		}
	}()

	// Verify stored procedure directly on qMain
	actIDs := make([]int64, len(activities))
	for i, a := range activities {
		actIDs[i] = int64(a.ID)
	}
	type spRow struct {
		ActivityID     int64  `gorm:"column:activity_id"`
		MatchedRouteID int64  `gorm:"column:matched_route_id"`
		RouteName      string `gorm:"column:route_name"`
	}
	var spRows []spRow
	err := dbInst.DB.WithContext(ctx).Raw(
		"SELECT activity_id, matched_route_id, route_name FROM match_quotation_routes_by_activity_ids(?, ?::BIGINT[], FALSE)",
		qMain.QuotationID, formatBigintArray(actIDs),
	).Scan(&spRows).Error
	require.NoError(t, err)
	require.Len(t, spRows, 7)

	assert.Equal(t, "Jakarta - Singapore (SQ)", spRows[0].RouteName)
	assert.Equal(t, "Jakarta - Singapore (GA)", spRows[1].RouteName)
	assert.Equal(t, "Jakarta - Singapore (GA)", spRows[2].RouteName)
	assert.Equal(t, "Jakarta - Singapore (CX)", spRows[3].RouteName)
	assert.Equal(t, "Jakarta - Singapore (EK)", spRows[4].RouteName)
	assert.Equal(t, "Jakarta - Singapore (Air Cargo)", spRows[5].RouteName)
	assert.Equal(t, "Jakarta - Singapore (SQ)", spRows[6].RouteName)

	// Verify full ProformaService.Generate respects latest accepted_date
	proformaSvc := services.NewProformaService(dbInst)
	res, err := proformaSvc.Generate(ctx, models.ProformaFilter{
		ClientID:  &testClient.ClientID,
		StartDate: "2026-10-01",
		DueDate:   "2026-10-31",
		Shipment:  "export",
	})
	require.NoError(t, err)
	require.Len(t, res.Rows, 7)
	rowByInst := make(map[string]string, len(res.Rows))
	for _, r := range res.Rows {
		rowByInst[r.InstructionNo] = r.MatchedRouteName
	}
	assert.Equal(t, "Jakarta - Singapore (SQ)", rowByInst[activities[0].InstructionNo])
	assert.Equal(t, "Jakarta - Singapore (GA)", rowByInst[activities[1].InstructionNo])
	assert.Equal(t, "Jakarta - Singapore (GA)", rowByInst[activities[2].InstructionNo])
	assert.Equal(t, "Jakarta - Singapore (CX)", rowByInst[activities[3].InstructionNo])
	assert.Equal(t, "Jakarta - Singapore (EK)", rowByInst[activities[4].InstructionNo])
	assert.Equal(t, "Jakarta - Singapore (Air Cargo)", rowByInst[activities[5].InstructionNo])
	assert.Equal(t, "Jakarta - Singapore (SQ)", rowByInst[activities[6].InstructionNo])
}
