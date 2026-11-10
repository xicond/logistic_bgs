package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"regexp"
	"strings"
	"time"

	"logistic_bgs/pkg/models"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

// quotationExcelTableColumns defines standard column headers for the routes & pricing items table under the form block.
var quotationExcelTableColumns = []string{
	"Route Name",
	"Carrier Code",
	"Route Type",
	"Origin",
	"Destination",
	"Charge Name",
	"Min Tier",
	"Max Tier",
	"Rate Amount",
	"Currency / Denom",
	"Charge Matrix",
	"Include VAT",
}

// sanitizeExcelFilename removes unsafe filesystem characters from exported filenames.
func sanitizeExcelFilename(name string) string {
	reg := regexp.MustCompile(`[^a-zA-Z0-9_\-\.]+`)
	clean := reg.ReplaceAllString(strings.TrimSpace(name), "_")
	if clean == "" {
		return "export"
	}
	return clean
}

// buildQuotationExcelStyles initializes standard styles for quotation workbooks.
func buildQuotationExcelStyles(f *excelize.File) (headerStyle, titleBannerStyle, sectionBannerStyle, formLabelStyle, formValueStyle, cellTextLeft, cellTextCenter, cellNumber, cellPercent int, err error) {
	borderThin := []excelize.Border{
		{Type: "left", Color: "CBD5E1", Style: 1},
		{Type: "top", Color: "CBD5E1", Style: 1},
		{Type: "bottom", Color: "CBD5E1", Style: 1},
		{Type: "right", Color: "CBD5E1", Style: 1},
	}

	headerStyle, err = f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"1E293B"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "FFFFFF"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})
	if err != nil {
		return
	}

	titleBannerStyle, err = f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"0F172A"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 11, Color: "FFFFFF"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	if err != nil {
		return
	}

	sectionBannerStyle, err = f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"334155"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "FFFFFF"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
	})
	if err != nil {
		return
	}

	formLabelStyle, err = f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F1F5F9"}, Pattern: 1},
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "1E293B"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
	})
	if err != nil {
		return
	}

	formValueStyle, err = f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"FFFFFF"}, Pattern: 1},
		Font:      &excelize.Font{Size: 10, Color: "0F172A"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	if err != nil {
		return
	}

	cellTextLeft, err = f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Font:      &excelize.Font{Size: 10, Color: "0F172A"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
	})
	if err != nil {
		return
	}

	cellTextCenter, err = f.NewStyle(&excelize.Style{
		Border:    borderThin,
		Font:      &excelize.Font{Size: 10, Color: "0F172A"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	if err != nil {
		return
	}

	cellNumber, err = f.NewStyle(&excelize.Style{
		Border:       borderThin,
		Font:         &excelize.Font{Size: 10, Color: "0F172A"},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		CustomNumFmt: &[]string{"#,##0.00"}[0],
	})
	if err != nil {
		return
	}

	cellPercent, err = f.NewStyle(&excelize.Style{
		Border:       borderThin,
		Font:         &excelize.Font{Size: 10, Color: "0F172A"},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		CustomNumFmt: &[]string{"0.0000"}[0],
	})
	return
}

// setQuotationTableColumnWidths sets clean readable column widths for the table below the form.
func setQuotationTableColumnWidths(f *excelize.File, sheet string) {
	colWidths := map[string]float64{
		"A": 36, // Route Name (also accommodates Form labels like Quotation No)
		"B": 14, // Carrier Code
		"C": 14, // Route Type
		"D": 16, // Origin
		"E": 16, // Destination
		"F": 26, // Charge Name
		"G": 12, // Min Tier
		"H": 12, // Max Tier
		"I": 16, // Rate Amount
		"J": 16, // Currency / Denom
		"K": 22, // Charge Matrix
		"L": 14, // Include VAT
	}
	for col, width := range colWidths {
		_ = f.SetColWidth(sheet, col, col, width)
	}
}

// applyQuotationDataValidation applies Excel dropdown data validations to columns and form fields.
func applyQuotationDataValidation(f *excelize.File, sheet string, maxRow int) {
	if maxRow < 11 {
		maxRow = 100
	}

	// 1. Charge Matrix Dropdown (Column K: K11 to KmaxRow)
	dvMatrix := excelize.NewDataValidation(true)
	dvMatrix.Sqref = fmt.Sprintf("K11:K%d", maxRow)
	_ = dvMatrix.SetDropList([]string{
		"per_shipment",
		"per_kg",
		"per_additional_kg",
		"per_excess_weight",
		"progressive_val_per_base",
		"per_base",
		"per_vaulting",
		// "per_value", // hid
		"per_holiday",
		// "per_holiday_base", // hid
		"per_night",
		"per_night_d2",
		"per_trip",
		"per_month",
	})
	_ = f.AddDataValidation(sheet, dvMatrix)

	// 2. Currency / Denom Dropdown (Column J: J11 to JmaxRow)
	dvDenom := excelize.NewDataValidation(true)
	dvDenom.Sqref = fmt.Sprintf("J11:J%d", maxRow)
	_ = dvDenom.SetDropList([]string{"USD", "IDR", "Percent"})
	_ = f.AddDataValidation(sheet, dvDenom)

	// 3. Route Type Dropdown (Column C: C11 to CmaxRow)
	dvRoute := excelize.NewDataValidation(true)
	dvRoute.Sqref = fmt.Sprintf("C11:C%d", maxRow)
	_ = dvRoute.SetDropList([]string{"domestic", "export", "import", "vaulting"})
	_ = f.AddDataValidation(sheet, dvRoute)

	// 4. Include VAT Dropdown (Column L: L11 to LmaxRow)
	dvVAT := excelize.NewDataValidation(true)
	dvVAT.Sqref = fmt.Sprintf("L11:L%d", maxRow)
	_ = dvVAT.SetDropList([]string{"No VAT", "1.1%", "11%"})
	_ = f.AddDataValidation(sheet, dvVAT)

	// 5. Shipping Method Dropdown in Form Header (Cell B4:D4)
	dvShip := excelize.NewDataValidation(true)
	dvShip.Sqref = "B4:D4"
	_ = dvShip.SetDropList([]string{
		"Air Domestic",
		"Air International",
		"Cargo Domestic",
		"Cargo International",
		"Sea Domestic",
		"Sea International",
	})
	_ = f.AddDataValidation(sheet, dvShip)

	// 6. Commodity Dropdown in Form Header (Cell B5:D5)
	dvComm := excelize.NewDataValidation(true)
	dvComm.Sqref = "B5:D5"
	_ = dvComm.SetDropList([]string{
		"Silver",
		"Gold",
		"General Cargo",
		"Dore",
		"Jewelery",
		"Diamond",
		"Sapphire",
		"Document",
		"Security Items",
		"Crucible",
		"Slag/Sample",
		"Bag / Pouch",
		"Blue Box",
	})
	_ = f.AddDataValidation(sheet, dvComm)
}

// addQuotationInstructionsSheet appends an informative guide tab to the workbook.
func addQuotationInstructionsSheet(f *excelize.File, headerStyle, cellTextLeft int) {
	instSheet := "Instructions"
	_, _ = f.NewSheet(instSheet)
	_ = f.SetColWidth(instSheet, "A", "A", 24)
	_ = f.SetColWidth(instSheet, "B", "B", 60)

	_ = f.SetCellValue(instSheet, "A1", "Section / Field")
	_ = f.SetCellValue(instSheet, "B1", "Permitted Values / Notes")
	_ = f.SetCellStyle(instSheet, "A1", "B1", headerStyle)

	instructions := [][]string{
		{"Header Form (Rows 2-7)", "Quotation No, Client Name, Shipping Method, Commodity, Quotation Validity, Validity Date, and Note Reference are configured once at the top."},
		{"Status", "Automatically set to 'Draft' upon import."},
		{"Shipping Method", "Air Domestic, Air International, Cargo Domestic, Cargo International, Sea Domestic, Sea International"},
		{"Commodity", "Silver, Gold, General Cargo, Dore, Jewelery, Diamond, Sapphire, Document, Security Items, Crucible, Slag/Sample, Bag / Pouch, Blue Box"},
		{"Route Type", "domestic, export, import, vaulting"},
		{"Currency / Denom", "USD, IDR, Percent"},
		{"Charge Matrix", "Dropdown selectable: per_shipment, per_kg, per_additional_kg, per_value, per_holiday, per_holiday_base, per_night, per_night_d2, per_trip, per_month"},
		{"Include VAT", "No VAT, 1.1%, 11%"},
		{"Routes & Pricing Items", "Rows starting from Row 11 list pricing items for the quotation. Rows sharing the same Route Name are grouped under the same Route."},
		{"Client Matching", "Client Name is matched against registered clients. If not found, a null client ID is used with the provided client name."},
	}

	for idx, rowData := range instructions {
		r := idx + 2
		_ = f.SetCellValue(instSheet, fmt.Sprintf("A%d", r), rowData[0])
		_ = f.SetCellValue(instSheet, fmt.Sprintf("B%d", r), rowData[1])
		_ = f.SetCellStyle(instSheet, fmt.Sprintf("A%d", r), fmt.Sprintf("A%d", r), cellTextLeft)
		_ = f.SetCellStyle(instSheet, fmt.Sprintf("B%d", r), fmt.Sprintf("B%d", r), cellTextLeft)
	}
}

// GenerateExcelTemplate generates an Excel template with Vue QuotationManagement default values pre-filled in top form block.
func (s *quotationServiceImpl) GenerateExcelTemplate() ([]byte, string, error) {
	f := excelize.NewFile()
	defer func() {
		_ = f.Close()
	}()

	sheet := "Quotations"
	f.SetSheetName("Sheet1", sheet)

	headerStyle, titleBannerStyle, sectionBannerStyle, formLabelStyle, formValueStyle, cellTextLeft, cellTextCenter, cellNumber, cellPercent, err := buildQuotationExcelStyles(f)
	if err != nil {
		log.Printf("[ERROR] failed to build Excel styles: %v", err)
		return nil, "", fmt.Errorf("failed to build Excel styles: %w", err)
	}

	year := time.Now().Year()
	quoNo := fmt.Sprintf("BGS/QUO/%d/001", year)
	clientName := "PT Amman Mineral Nusa Tenggara"
	shippingMethod := "Air Domestic"
	commodity := "Silver"
	quotationValidity := "30 Days from issuance"
	validityDate := time.Now().AddDate(0, 1, 0).Format("2006-01-02")

	// 1. Write Header Form at Top (Rows 1 to 7)
	_ = f.SetRowHeight(sheet, 1, 26)
	_ = f.MergeCell(sheet, "A1", "L1")
	_ = f.SetCellValue(sheet, "A1", "QUOTATION INFORMATION")
	_ = f.SetCellStyle(sheet, "A1", "L1", titleBannerStyle)

	writeFormRow := func(row int, label, val string) {
		_ = f.SetRowHeight(sheet, row, 22)
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), label)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), formLabelStyle)

		_ = f.MergeCell(sheet, fmt.Sprintf("B%d", row), fmt.Sprintf("D%d", row))
		_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", row), val)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", row), fmt.Sprintf("D%d", row), formValueStyle)
	}

	writeFormRow(2, "Quotation No", quoNo)
	writeFormRow(3, "Client Name", clientName)
	writeFormRow(4, "Shipping Method", shippingMethod)
	writeFormRow(5, "Commodity", commodity)

	// Row 6: Quotation Validity (Col A: label, Col B: val) & Validity Date (Col C: label, Col D: val)
	_ = f.SetRowHeight(sheet, 6, 20)
	_ = f.SetCellValue(sheet, "A6", "Quotation Validity")
	_ = f.SetCellStyle(sheet, "A6", "A6", formLabelStyle)
	_ = f.SetCellValue(sheet, "B6", quotationValidity)
	_ = f.SetCellStyle(sheet, "B6", "B6", formValueStyle)
	_ = f.SetCellValue(sheet, "C6", "Validity Date")
	_ = f.SetCellStyle(sheet, "C6", "C6", formLabelStyle)
	_ = f.SetCellValue(sheet, "D6", validityDate)
	_ = f.SetCellStyle(sheet, "D6", "D6", formValueStyle)

	// Row 7: Note Reference (Col A: label, Col B-D: val)
	writeFormRow(7, "Note Reference", "")

	// Row 8: Blank Separator
	_ = f.SetRowHeight(sheet, 8, 12)

	// Row 9: Section Banner
	_ = f.SetRowHeight(sheet, 9, 24)
	_ = f.MergeCell(sheet, "A9", "L9")
	_ = f.SetCellValue(sheet, "A9", "ROUTES & PRICING ITEMS")
	_ = f.SetCellStyle(sheet, "A9", "L9", sectionBannerStyle)

	// Row 10: Table Column Headers
	_ = f.SetRowHeight(sheet, 10, 26)
	for colIdx, header := range quotationExcelTableColumns {
		cell, _ := excelize.CoordinatesToCellName(colIdx+1, 10)
		_ = f.SetCellValue(sheet, cell, header)
		_ = f.SetCellStyle(sheet, cell, cell, headerStyle)
	}

	// Default items matching Vue QuotationManagement
	routeName := "Shipment by Air (Seaplane + Garuda)"
	carrierCode := "GA"
	routeType := "domestic"
	originName := "Benete"
	destinationName := "Jakarta"

	defaultItems := []struct {
		chargeName   string
		minTier      string
		maxTier      string
		rateAmount   float64
		chargeDenom  string
		chargeMatrix string
		isIncludeVAT string
		isPercent    bool
	}{
		{"Base price", "", "", 3000.00, "USD", "per_shipment", "No", false},
		{"Airfreight", "", "", 10.55, "USD", "per_kg", "No", false},
		{"Insurance", "", "", 0.01, "Percent", "per_value", "No", true},
		{"Vaulting", "", "", 64.65, "USD", "per_night", "No", false},
		{"Additional Charge", "", "", 500.00, "USD", "per_shipment", "No", false},
	}

	startRow := 11
	endRow := startRow + len(defaultItems) - 1

	// Set Route values at the top cell of the merged group
	f.SetCellValue(sheet, fmt.Sprintf("A%d", startRow), routeName)
	f.SetCellValue(sheet, fmt.Sprintf("B%d", startRow), carrierCode)
	f.SetCellValue(sheet, fmt.Sprintf("C%d", startRow), routeType)
	f.SetCellValue(sheet, fmt.Sprintf("D%d", startRow), originName)
	f.SetCellValue(sheet, fmt.Sprintf("E%d", startRow), destinationName)

	// Merge identical route columns A to E with rowspan across pricing items
	if endRow > startRow {
		_ = f.MergeCell(sheet, fmt.Sprintf("A%d", startRow), fmt.Sprintf("A%d", endRow))
		_ = f.MergeCell(sheet, fmt.Sprintf("B%d", startRow), fmt.Sprintf("B%d", endRow))
		_ = f.MergeCell(sheet, fmt.Sprintf("C%d", startRow), fmt.Sprintf("C%d", endRow))
		_ = f.MergeCell(sheet, fmt.Sprintf("D%d", startRow), fmt.Sprintf("D%d", endRow))
		_ = f.MergeCell(sheet, fmt.Sprintf("E%d", startRow), fmt.Sprintf("E%d", endRow))
	}

	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", startRow), fmt.Sprintf("A%d", endRow), cellTextLeft)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", startRow), fmt.Sprintf("B%d", endRow), cellTextCenter)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("C%d", startRow), fmt.Sprintf("C%d", endRow), cellTextCenter)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("D%d", startRow), fmt.Sprintf("D%d", endRow), cellTextCenter)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("E%d", startRow), fmt.Sprintf("E%d", endRow), cellTextCenter)

	for i, item := range defaultItems {
		row := i + 11
		_ = f.SetRowHeight(sheet, row, 20)

		f.SetCellValue(sheet, fmt.Sprintf("F%d", row), item.chargeName)
		f.SetCellStyle(sheet, fmt.Sprintf("F%d", row), fmt.Sprintf("F%d", row), cellTextLeft)

		f.SetCellValue(sheet, fmt.Sprintf("G%d", row), item.minTier)
		f.SetCellStyle(sheet, fmt.Sprintf("G%d", row), fmt.Sprintf("G%d", row), cellTextCenter)

		f.SetCellValue(sheet, fmt.Sprintf("H%d", row), item.maxTier)
		f.SetCellStyle(sheet, fmt.Sprintf("H%d", row), fmt.Sprintf("H%d", row), cellTextCenter)

		f.SetCellValue(sheet, fmt.Sprintf("I%d", row), item.rateAmount)
		if item.isPercent {
			f.SetCellStyle(sheet, fmt.Sprintf("I%d", row), fmt.Sprintf("I%d", row), cellPercent)
		} else {
			f.SetCellStyle(sheet, fmt.Sprintf("I%d", row), fmt.Sprintf("I%d", row), cellNumber)
		}

		f.SetCellValue(sheet, fmt.Sprintf("J%d", row), item.chargeDenom)
		f.SetCellStyle(sheet, fmt.Sprintf("J%d", row), fmt.Sprintf("J%d", row), cellTextCenter)

		f.SetCellValue(sheet, fmt.Sprintf("K%d", row), item.chargeMatrix)
		f.SetCellStyle(sheet, fmt.Sprintf("K%d", row), fmt.Sprintf("K%d", row), cellTextCenter)

		f.SetCellValue(sheet, fmt.Sprintf("L%d", row), item.isIncludeVAT)
		f.SetCellStyle(sheet, fmt.Sprintf("L%d", row), fmt.Sprintf("L%d", row), cellTextCenter)
	}

	setQuotationTableColumnWidths(f, sheet)
	applyQuotationDataValidation(f, sheet, 10+len(defaultItems)+100)
	addQuotationInstructionsSheet(f, headerStyle, cellTextLeft)

	buf, err := f.WriteToBuffer()
	if err != nil {
		log.Printf("[ERROR] failed to serialize Excel template: %v", err)
		return nil, "", fmt.Errorf("failed to serialize Excel template: %w", err)
	}

	return buf.Bytes(), "quotation_template.xlsx", nil
}

// ExportExcel exports a specific quotation with its top form block, all routes, and pricing items breakdown into Excel.
func (s *quotationServiceImpl) ExportExcel(ctx context.Context, id uint) ([]byte, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}

	q, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, "", err
	}

	f := excelize.NewFile()
	defer func() {
		_ = f.Close()
	}()

	sheet := "Quotations"
	f.SetSheetName("Sheet1", sheet)

	headerStyle, titleBannerStyle, sectionBannerStyle, formLabelStyle, formValueStyle, cellTextLeft, cellTextCenter, cellNumber, cellPercent, err := buildQuotationExcelStyles(f)
	if err != nil {
		log.Printf("[ERROR] failed to build Excel styles: %v", err)
		return nil, "", fmt.Errorf("failed to build Excel styles: %w", err)
	}

	validityDateStr := ""
	if q.ValidityDate != nil {
		validityDateStr = q.ValidityDate.Format("2006-01-02")
	}

	// 1. Write Header Form at Top (Rows 1 to 7)
	_ = f.SetRowHeight(sheet, 1, 26)
	_ = f.MergeCell(sheet, "A1", "L1")
	_ = f.SetCellValue(sheet, "A1", "QUOTATION INFORMATION")
	_ = f.SetCellStyle(sheet, "A1", "L1", titleBannerStyle)

	writeFormRow := func(row int, label, val string) {
		_ = f.SetRowHeight(sheet, row, 22)
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), label)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), formLabelStyle)

		_ = f.MergeCell(sheet, fmt.Sprintf("B%d", row), fmt.Sprintf("D%d", row))
		_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", row), val)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", row), fmt.Sprintf("D%d", row), formValueStyle)
	}

	writeFormRow(2, "Quotation No", q.QuotationNo)
	writeFormRow(3, "Client Name", q.ClientName)
	writeFormRow(4, "Shipping Method", q.ShippingMethod)
	writeFormRow(5, "Commodity", q.Commodity)

	// Row 6: Quotation Validity & Validity Date
	_ = f.SetRowHeight(sheet, 6, 20)
	_ = f.SetCellValue(sheet, "A6", "Quotation Validity")
	_ = f.SetCellStyle(sheet, "A6", "A6", formLabelStyle)
	_ = f.SetCellValue(sheet, "B6", q.QuotationValidity)
	_ = f.SetCellStyle(sheet, "B6", "B6", formValueStyle)
	_ = f.SetCellValue(sheet, "C6", "Validity Date")
	_ = f.SetCellStyle(sheet, "C6", "C6", formLabelStyle)
	_ = f.SetCellValue(sheet, "D6", validityDateStr)
	_ = f.SetCellStyle(sheet, "D6", "D6", formValueStyle)

	// Row 7: Note Reference
	writeFormRow(7, "Note Reference", q.Remark)

	// Row 8: Blank
	_ = f.SetRowHeight(sheet, 8, 12)

	// Row 9: Section Banner
	_ = f.SetRowHeight(sheet, 9, 24)
	_ = f.MergeCell(sheet, "A9", "L9")
	_ = f.SetCellValue(sheet, "A9", "ROUTES & PRICING ITEMS")
	_ = f.SetCellStyle(sheet, "A9", "L9", sectionBannerStyle)

	// Row 10: Table Column Headers
	_ = f.SetRowHeight(sheet, 10, 26)
	for colIdx, header := range quotationExcelTableColumns {
		cell, _ := excelize.CoordinatesToCellName(colIdx+1, 10)
		_ = f.SetCellValue(sheet, cell, header)
		_ = f.SetCellStyle(sheet, cell, cell, headerStyle)
	}

	// 2. Write Routes and Pricing Items starting from Row 11
	type exportRouteGroup struct {
		routeName       string
		carrierCode     string
		routeType       string
		originName      string
		destinationName string
		items           []models.QuotationPricingItem
	}

	var groups []exportRouteGroup
	for _, route := range q.Routes {
		rType := string(route.RouteType)
		orig := route.OriginName
		if orig == "" {
			orig = route.OriginPostCode
		}
		dest := route.DestinationName
		if dest == "" {
			dest = route.DestPostCode
		}
		if len(groups) > 0 {
			last := &groups[len(groups)-1]
			if last.routeName == route.RouteName &&
				last.carrierCode == route.CarrierCode &&
				last.routeType == rType &&
				last.originName == orig &&
				last.destinationName == dest {
				last.items = append(last.items, route.PricingItems...)
				continue
			}
		}
		groups = append(groups, exportRouteGroup{
			routeName:       route.RouteName,
			carrierCode:     route.CarrierCode,
			routeType:       rType,
			originName:      orig,
			destinationName: dest,
			items:           append([]models.QuotationPricingItem(nil), route.PricingItems...),
		})
	}

	currentRow := 11
	for _, grp := range groups {
		itemCount := len(grp.items)
		if itemCount == 0 {
			r := currentRow
			_ = f.SetRowHeight(sheet, r, 20)

			f.SetCellValue(sheet, fmt.Sprintf("A%d", r), grp.routeName)
			f.SetCellStyle(sheet, fmt.Sprintf("A%d", r), fmt.Sprintf("A%d", r), cellTextLeft)

			f.SetCellValue(sheet, fmt.Sprintf("B%d", r), grp.carrierCode)
			f.SetCellStyle(sheet, fmt.Sprintf("B%d", r), fmt.Sprintf("B%d", r), cellTextCenter)

			f.SetCellValue(sheet, fmt.Sprintf("C%d", r), grp.routeType)
			f.SetCellStyle(sheet, fmt.Sprintf("C%d", r), fmt.Sprintf("C%d", r), cellTextCenter)

			f.SetCellValue(sheet, fmt.Sprintf("D%d", r), grp.originName)
			f.SetCellStyle(sheet, fmt.Sprintf("D%d", r), fmt.Sprintf("D%d", r), cellTextCenter)

			f.SetCellValue(sheet, fmt.Sprintf("E%d", r), grp.destinationName)
			f.SetCellStyle(sheet, fmt.Sprintf("E%d", r), fmt.Sprintf("E%d", r), cellTextCenter)

			for _, col := range []string{"F", "G", "H", "I", "J", "K", "L"} {
				f.SetCellValue(sheet, fmt.Sprintf("%s%d", col, r), "")
				f.SetCellStyle(sheet, fmt.Sprintf("%s%d", col, r), fmt.Sprintf("%s%d", col, r), cellTextLeft)
			}
			currentRow++
			continue
		}

		startRow := currentRow
		endRow := currentRow + itemCount - 1

		// Set Route values at the top cell of the merged group
		f.SetCellValue(sheet, fmt.Sprintf("A%d", startRow), grp.routeName)
		f.SetCellValue(sheet, fmt.Sprintf("B%d", startRow), grp.carrierCode)
		f.SetCellValue(sheet, fmt.Sprintf("C%d", startRow), grp.routeType)
		f.SetCellValue(sheet, fmt.Sprintf("D%d", startRow), grp.originName)
		f.SetCellValue(sheet, fmt.Sprintf("E%d", startRow), grp.destinationName)

		// Merge identical route columns A to E with rowspan across pricing items
		if endRow > startRow {
			_ = f.MergeCell(sheet, fmt.Sprintf("A%d", startRow), fmt.Sprintf("A%d", endRow))
			_ = f.MergeCell(sheet, fmt.Sprintf("B%d", startRow), fmt.Sprintf("B%d", endRow))
			_ = f.MergeCell(sheet, fmt.Sprintf("C%d", startRow), fmt.Sprintf("C%d", endRow))
			_ = f.MergeCell(sheet, fmt.Sprintf("D%d", startRow), fmt.Sprintf("D%d", endRow))
			_ = f.MergeCell(sheet, fmt.Sprintf("E%d", startRow), fmt.Sprintf("E%d", endRow))
		}

		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", startRow), fmt.Sprintf("A%d", endRow), cellTextLeft)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", startRow), fmt.Sprintf("B%d", endRow), cellTextCenter)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("C%d", startRow), fmt.Sprintf("C%d", endRow), cellTextCenter)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("D%d", startRow), fmt.Sprintf("D%d", endRow), cellTextCenter)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("E%d", startRow), fmt.Sprintf("E%d", endRow), cellTextCenter)

		for _, item := range grp.items {
			r := currentRow
			_ = f.SetRowHeight(sheet, r, 20)

			f.SetCellValue(sheet, fmt.Sprintf("F%d", r), item.ChargeName)
			f.SetCellStyle(sheet, fmt.Sprintf("F%d", r), fmt.Sprintf("F%d", r), cellTextLeft)

			if item.MinValueTier != nil {
				f.SetCellValue(sheet, fmt.Sprintf("G%d", r), *item.MinValueTier)
			} else {
				f.SetCellValue(sheet, fmt.Sprintf("G%d", r), "")
			}
			f.SetCellStyle(sheet, fmt.Sprintf("G%d", r), fmt.Sprintf("G%d", r), cellTextCenter)

			if item.MaxValueTier != nil {
				f.SetCellValue(sheet, fmt.Sprintf("H%d", r), *item.MaxValueTier)
			} else {
				f.SetCellValue(sheet, fmt.Sprintf("H%d", r), "")
			}
			f.SetCellStyle(sheet, fmt.Sprintf("H%d", r), fmt.Sprintf("H%d", r), cellTextCenter)

			if item.RateAmount != nil {
				f.SetCellValue(sheet, fmt.Sprintf("I%d", r), *item.RateAmount)
				if item.ChargeDenom == models.ChargeDenomPercent {
					f.SetCellStyle(sheet, fmt.Sprintf("I%d", r), fmt.Sprintf("I%d", r), cellPercent)
				} else {
					f.SetCellStyle(sheet, fmt.Sprintf("I%d", r), fmt.Sprintf("I%d", r), cellNumber)
				}
			} else {
				f.SetCellValue(sheet, fmt.Sprintf("I%d", r), "")
				f.SetCellStyle(sheet, fmt.Sprintf("I%d", r), fmt.Sprintf("I%d", r), cellNumber)
			}

			f.SetCellValue(sheet, fmt.Sprintf("J%d", r), string(item.ChargeDenom))
			f.SetCellStyle(sheet, fmt.Sprintf("J%d", r), fmt.Sprintf("J%d", r), cellTextCenter)

			f.SetCellValue(sheet, fmt.Sprintf("K%d", r), string(item.ChargeMatrix))
			f.SetCellStyle(sheet, fmt.Sprintf("K%d", r), fmt.Sprintf("K%d", r), cellTextCenter)

			vatStr := "No VAT"
			if item.IsIncludeVAT != nil {
				if *item.IsIncludeVAT == models.VatType1_1 {
					vatStr = "1.1%"
				} else if *item.IsIncludeVAT == models.VatType11 {
					vatStr = "11%"
				}
			}
			f.SetCellValue(sheet, fmt.Sprintf("L%d", r), vatStr)
			f.SetCellStyle(sheet, fmt.Sprintf("L%d", r), fmt.Sprintf("L%d", r), cellTextCenter)

			currentRow++
		}
	}

	setQuotationTableColumnWidths(f, sheet)
	applyQuotationDataValidation(f, sheet, currentRow+100)
	addQuotationInstructionsSheet(f, headerStyle, cellTextLeft)

	buf, err := f.WriteToBuffer()
	if err != nil {
		log.Printf("[ERROR] failed to serialize exported quotation Excel: %v", err)
		return nil, "", fmt.Errorf("failed to serialize exported quotation Excel: %w", err)
	}

	filename := fmt.Sprintf("Quotation_%s.xlsx", sanitizeExcelFilename(q.QuotationNo))
	return buf.Bytes(), filename, nil
}

// quotationRowData holds intermediate parsed values from an Excel row.
type quotationRowData struct {
	rowNum            int
	quotationNo       string
	clientName        string
	shippingMethod    string
	commodity         string
	quotationValidity string
	validityDate      string
	status            string // Always "Draft" upon import
	remark            string
	routeName         string
	carrierCode       string
	routeType         string
	originName        string
	destinationName   string
	chargeName        string
	minTier           string
	maxTier           string
	rateAmount        string
	chargeDenom       string
	chargeMatrix      string
	includeVAT        string
}

// normalizeQuotationDenom parses and normalizes charge denomination units.
func normalizeQuotationDenom(val string) models.ChargeDenom {
	trimmed := strings.ToUpper(strings.TrimSpace(val))
	switch trimmed {
	case "IDR", "RP", "RUPIAH":
		return models.ChargeDenomIDR
	case "PERCENT", "PERCENTAGE", "%":
		return models.ChargeDenomPercent
	case "USD", "$", "":
		return models.ChargeDenomUSD
	default:
		if models.IsValidChargeDenom(models.ChargeDenom(trimmed)) {
			return models.ChargeDenom(trimmed)
		}
		return models.ChargeDenomUSD
	}
}

// normalizeQuotationRouteType validates and normalizes route type.
func normalizeQuotationRouteType(val string) models.RouteType {
	trimmed := strings.ToLower(strings.TrimSpace(val))
	switch models.RouteType(trimmed) {
	case models.RouteDomestic, models.RouteExport, models.RouteImport, models.RouteVaulting:
		return models.RouteType(trimmed)
	default:
		return models.RouteDomestic
	}
}

// normalizeQuotationMatrix normalizes charge matrix enum strings.
func normalizeQuotationMatrix(val string) models.ChargeMatrix {
	clean := strings.ToLower(strings.TrimSpace(val))
	clean = strings.ReplaceAll(clean, " ", "_")
	clean = strings.ReplaceAll(clean, "-", "_")
	m := models.ChargeMatrix(clean)
	if models.IsValidChargeMatrix(m) {
		return m
	}
	switch clean {
	case "progressive_val_per_base", "progressive_val", "progressive_base", "progressive":
		return models.ChargeMatrixProgressiveValPerBase
	case "vaulting", "per_vaulting":
		return models.ChargeMatrixPerVaulting
	case "shipment", "flat":
		return models.ChargeMatrixPerShipment
	case "kg", "perkg", "weight":
		return models.ChargeMatrixPerKg
	case "value", "insurance":
		return models.ChargeMatrixPerValue
	case "night":
		return models.ChargeMatrixPerNight
	case "day":
		return models.ChargeMatrixPerDay
	case "trip":
		return models.ChargeMatrixPerTrip
	case "month":
		return models.ChargeMatrixPerMonth
	default:
		return models.ChargeMatrixPerShipment
	}
}

// parseQuotationVAT parses VAT representation into *models.VatType.
func parseQuotationVAT(val string) *models.VatType {
	v := strings.ToLower(strings.TrimSpace(val))
	switch v {
	case "1.1", "1.1%", "1,1", "1,1%", "1_1":
		res := models.VatType1_1
		return &res
	case "11", "11%":
		res := models.VatType11
		return &res
	case "no", "false", "0":
		// legacy: false migrated to 1_1
		res := models.VatType1_1
		return &res
	case "yes", "true", "1", "ya":
		// legacy: true migrated to null
		return nil
	default:
		return nil
	}
}

// parseQuotationSheetRows parses rows from a single sheet, supporting both Form-at-Top and flat legacy tables.
func parseQuotationSheetRows(sheetRows [][]string) []quotationRowData {
	if len(sheetRows) == 0 {
		return nil
	}

	getValueInRow := func(row []string, startCol int) string {
		for c := startCol; c < len(row); c++ {
			val := strings.TrimSpace(row[c])
			if val != "" {
				return val
			}
		}
		return ""
	}

	// 1. Detect if Form Header exists at the top (scan rows 0-9)
	var formQuoNo, formClientName, formShippingMethod, formCommodity, formQuotationValidity, formValidityDate, formRemark string
	var formFound bool

	for r := 0; r < len(sheetRows) && r < 10; r++ {
		row := sheetRows[r]
		for c := 0; c < len(row); c++ {
			cell := strings.ToLower(strings.TrimSpace(row[c]))
			cell = strings.TrimSuffix(cell, ":")
			switch {
			case cell == "quotation no" || cell == "quotation no." || cell == "quo no":
				formQuoNo = getValueInRow(row, c+1)
				formFound = true
			case cell == "client name" || cell == "customer name" || cell == "client" || cell == "customer":
				formClientName = getValueInRow(row, c+1)
				formFound = true
			case cell == "shipping method" || cell == "shipping mode":
				formShippingMethod = getValueInRow(row, c+1)
				formFound = true
			case cell == "commodity":
				formCommodity = getValueInRow(row, c+1)
				formFound = true
			case cell == "quotation validity" || (cell == "validity" && !strings.Contains(cell, "date")):
				formQuotationValidity = getValueInRow(row, c+1)
				formFound = true
			case cell == "validity date" || cell == "valid until":
				formValidityDate = getValueInRow(row, c+1)
				formFound = true
			case cell == "remark" || cell == "remarks" || cell == "note reference" || cell == "note":
				formRemark = getValueInRow(row, c+1)
				formFound = true
			}
		}
	}

	// 2. Parse Form-at-Top layout
	if formFound && (formQuoNo != "" || formClientName != "") {
		tableHeaderIdx := -1
		colMap := map[string]int{
			"route_name":    0,
			"carrier_code":  1,
			"route_type":    2,
			"origin":        3,
			"destination":   4,
			"charge_name":   5,
			"min_tier":      6,
			"max_tier":      7,
			"rate_amount":   8,
			"currency":      9,
			"charge_matrix": 10,
			"include_vat":   11,
		}

		for r := 0; r < len(sheetRows); r++ {
			row := sheetRows[r]
			matchedCount := 0
			foundRoute := false
			foundCharge := false
			tempMap := make(map[string]int)

			for cIdx, cell := range row {
				headerName := strings.ToLower(strings.TrimSpace(cell))
				headerName = strings.ReplaceAll(headerName, "_", " ")
				headerName = strings.ReplaceAll(headerName, "-", " ")

				switch {
				case strings.Contains(headerName, "route name") || (strings.Contains(headerName, "route") && !strings.Contains(headerName, "type") && !strings.Contains(headerName, "pricing")):
					tempMap["route_name"] = cIdx
					foundRoute = true
					matchedCount++
				case strings.Contains(headerName, "carrier"):
					tempMap["carrier_code"] = cIdx
					matchedCount++
				case strings.Contains(headerName, "route type"):
					tempMap["route_type"] = cIdx
					matchedCount++
				case strings.Contains(headerName, "origin") || strings.Contains(headerName, "from"):
					tempMap["origin"] = cIdx
					matchedCount++
				case strings.Contains(headerName, "destination") || strings.Contains(headerName, "to"):
					tempMap["destination"] = cIdx
					matchedCount++
				case strings.Contains(headerName, "charge name") || strings.Contains(headerName, "item name") || (strings.Contains(headerName, "charge") && !strings.Contains(headerName, "matrix")):
					tempMap["charge_name"] = cIdx
					foundCharge = true
					matchedCount++
				case strings.Contains(headerName, "min"):
					tempMap["min_tier"] = cIdx
					matchedCount++
				case strings.Contains(headerName, "max"):
					tempMap["max_tier"] = cIdx
					matchedCount++
				case strings.Contains(headerName, "rate") || strings.Contains(headerName, "amount") || strings.Contains(headerName, "price"):
					tempMap["rate_amount"] = cIdx
					matchedCount++
				case strings.Contains(headerName, "currency") || strings.Contains(headerName, "denom") || strings.Contains(headerName, "unit"):
					tempMap["currency"] = cIdx
					matchedCount++
				case strings.Contains(headerName, "matrix"):
					tempMap["charge_matrix"] = cIdx
					matchedCount++
				case strings.Contains(headerName, "vat"):
					tempMap["include_vat"] = cIdx
					matchedCount++
				}
			}

			if matchedCount >= 3 || (foundRoute && foundCharge) {
				tableHeaderIdx = r
				for k, v := range tempMap {
					colMap[k] = v
				}
				break
			}
		}

		startRow := 10
		if tableHeaderIdx >= 0 {
			startRow = tableHeaderIdx + 1
		}

		getData := func(row []string, key string) string {
			if idx, ok := colMap[key]; ok && idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
			return ""
		}

		var parsed []quotationRowData
		var lastRouteName, lastCarrierCode, lastRouteType, lastOrigin, lastDestination string
		for r := startRow; r < len(sheetRows); r++ {
			row := sheetRows[r]
			hasData := false
			for _, cell := range row {
				if strings.TrimSpace(cell) != "" {
					hasData = true
					break
				}
			}
			if !hasData {
				continue
			}

			curRouteName := getData(row, "route_name")
			curCarrierCode := getData(row, "carrier_code")
			curRouteType := getData(row, "route_type")
			curOrigin := getData(row, "origin")
			curDestination := getData(row, "destination")

			// Skip header row if encountered
			if strings.EqualFold(curRouteName, "route name") || strings.EqualFold(getData(row, "charge_name"), "charge name") {
				continue
			}

			if curRouteName != "" {
				lastRouteName = curRouteName
				lastCarrierCode = curCarrierCode
				lastRouteType = curRouteType
				lastOrigin = curOrigin
				lastDestination = curDestination
			} else if getData(row, "charge_name") != "" && lastRouteName != "" {
				// Merged row inheriting route metadata from above
				curRouteName = lastRouteName
				curCarrierCode = lastCarrierCode
				curRouteType = lastRouteType
				curOrigin = lastOrigin
				curDestination = lastDestination
			}

			parsed = append(parsed, quotationRowData{
				rowNum:            r + 1,
				quotationNo:       formQuoNo,
				clientName:        formClientName,
				shippingMethod:    formShippingMethod,
				commodity:         formCommodity,
				quotationValidity: formQuotationValidity,
				validityDate:      formValidityDate,
				status:            "Draft", // Status: auto draft upon import
				remark:            formRemark,
				routeName:         curRouteName,
				carrierCode:       curCarrierCode,
				routeType:         curRouteType,
				originName:        curOrigin,
				destinationName:   curDestination,
				chargeName:        getData(row, "charge_name"),
				minTier:           getData(row, "min_tier"),
				maxTier:           getData(row, "max_tier"),
				rateAmount:        getData(row, "rate_amount"),
				chargeDenom:       getData(row, "currency"),
				chargeMatrix:      getData(row, "charge_matrix"),
				includeVAT:        getData(row, "include_vat"),
			})
		}
		return parsed
	}

	// 3. Fallback: Flat Table layout (Legacy)
	colMap := map[string]int{
		"quotation_no":       0,
		"client_name":        1,
		"shipping_method":    2,
		"commodity":          3,
		"quotation_validity": 4,
		"validity_date":      5,
		"status":             6,
		"route_name":         7,
		"carrier_code":       8,
		"route_type":         9,
		"origin":             10,
		"destination":        11,
		"charge_name":        12,
		"min_tier":           13,
		"max_tier":           14,
		"rate_amount":        15,
		"currency":           16,
		"charge_matrix":      17,
		"include_vat":        18,
	}

	headerRowIdx := -1
	for rIdx := 0; rIdx < len(sheetRows) && rIdx < 10; rIdx++ {
		row := sheetRows[rIdx]
		matchedCount := 0
		tempMap := make(map[string]int)

		for cIdx, cell := range row {
			headerName := strings.ToLower(strings.TrimSpace(cell))
			headerName = strings.ReplaceAll(headerName, "_", " ")
			headerName = strings.ReplaceAll(headerName, "-", " ")

			switch {
			case strings.Contains(headerName, "quotation no") || strings.Contains(headerName, "quo no"):
				tempMap["quotation_no"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "client") || strings.Contains(headerName, "customer"):
				tempMap["client_name"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "shipping method") || strings.Contains(headerName, "method"):
				tempMap["shipping_method"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "commodity"):
				tempMap["commodity"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "validity date") || strings.Contains(headerName, "valid until"):
				tempMap["validity_date"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "validity"):
				tempMap["quotation_validity"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "status"):
				tempMap["status"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "route name") || (strings.Contains(headerName, "route") && !strings.Contains(headerName, "type")):
				tempMap["route_name"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "carrier"):
				tempMap["carrier_code"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "route type"):
				tempMap["route_type"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "origin") || strings.Contains(headerName, "from"):
				tempMap["origin"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "destination") || strings.Contains(headerName, "to"):
				tempMap["destination"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "charge name") || strings.Contains(headerName, "item name") || strings.Contains(headerName, "charge"):
				tempMap["charge_name"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "min"):
				tempMap["min_tier"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "max"):
				tempMap["max_tier"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "rate") || strings.Contains(headerName, "amount") || strings.Contains(headerName, "price"):
				tempMap["rate_amount"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "currency") || strings.Contains(headerName, "denom") || strings.Contains(headerName, "unit"):
				tempMap["currency"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "matrix"):
				tempMap["charge_matrix"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "vat"):
				tempMap["include_vat"] = cIdx
				matchedCount++
			case strings.Contains(headerName, "remark") || strings.Contains(headerName, "note"):
				tempMap["remark"] = cIdx
				matchedCount++
			}
		}

		if matchedCount >= 3 {
			headerRowIdx = rIdx
			for k, v := range tempMap {
				colMap[k] = v
			}
			break
		}
	}

	startRow := 1
	if headerRowIdx >= 0 {
		startRow = headerRowIdx + 1
	}

	getData := func(row []string, key string) string {
		if idx, ok := colMap[key]; ok && idx < len(row) {
			return strings.TrimSpace(row[idx])
		}
		return ""
	}

	var parsed []quotationRowData
	var lastRouteName, lastCarrierCode, lastRouteType, lastOrigin, lastDestination string
	for r := startRow; r < len(sheetRows); r++ {
		row := sheetRows[r]
		hasData := false
		for _, cell := range row {
			if strings.TrimSpace(cell) != "" {
				hasData = true
				break
			}
		}
		if !hasData {
			continue
		}

		curRouteName := getData(row, "route_name")
		curCarrierCode := getData(row, "carrier_code")
		curRouteType := getData(row, "route_type")
		curOrigin := getData(row, "origin")
		curDestination := getData(row, "destination")

		// Skip header row if encountered
		if strings.EqualFold(curRouteName, "route name") || strings.EqualFold(getData(row, "charge_name"), "charge name") {
			continue
		}

		if curRouteName != "" {
			lastRouteName = curRouteName
			lastCarrierCode = curCarrierCode
			lastRouteType = curRouteType
			lastOrigin = curOrigin
			lastDestination = curDestination
		} else if getData(row, "charge_name") != "" && lastRouteName != "" {
			curRouteName = lastRouteName
			curCarrierCode = lastCarrierCode
			curRouteType = lastRouteType
			curOrigin = lastOrigin
			curDestination = lastDestination
		}

		parsed = append(parsed, quotationRowData{
			rowNum:            r + 1,
			quotationNo:       getData(row, "quotation_no"),
			clientName:        getData(row, "client_name"),
			shippingMethod:    getData(row, "shipping_method"),
			commodity:         getData(row, "commodity"),
			quotationValidity: getData(row, "quotation_validity"),
			validityDate:      getData(row, "validity_date"),
			status:            "Draft", // Auto draft upon import
			remark:            getData(row, "remark"),
			routeName:         curRouteName,
			carrierCode:       curCarrierCode,
			routeType:         curRouteType,
			originName:        curOrigin,
			destinationName:   curDestination,
			chargeName:        getData(row, "charge_name"),
			minTier:           getData(row, "min_tier"),
			maxTier:           getData(row, "max_tier"),
			rateAmount:        getData(row, "rate_amount"),
			chargeDenom:       getData(row, "currency"),
			chargeMatrix:      getData(row, "charge_matrix"),
			includeVAT:        getData(row, "include_vat"),
		})
	}
	return parsed
}

// ImportExcel parses an uploaded Excel (.xlsx or .xls) file, maps routes and pricing items,
// and upserts quotations into the database.
func (s *quotationServiceImpl) ImportExcel(ctx context.Context, r io.Reader, filename string, importedBy string) (*models.QuotationImportResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	buf, err := io.ReadAll(r)
	if err != nil {
		log.Printf("[ERROR] [Quotation] Failed to read uploaded Excel file: %v", err)
		return nil, fmt.Errorf("failed to read uploaded file: %w", err)
	}

	// 1. Parse sheets from Excel workbook
	var parsedRows []quotationRowData

	xlFile, errXL := excelize.OpenReader(bytes.NewReader(buf))
	if errXL == nil {
		defer xlFile.Close()
		sheetList := xlFile.GetSheetList()
		for _, sheetName := range sheetList {
			if strings.EqualFold(sheetName, "Instructions") {
				continue
			}
			rows, errRows := xlFile.GetRows(sheetName)
			if errRows == nil && len(rows) > 0 {
				sheetParsed := parseQuotationSheetRows(rows)
				parsedRows = append(parsedRows, sheetParsed...)
			}
		}
	} else {
		// Fallback to legacy BIFF8 reader
		rawRows, errLegacy := ReadLegacyXLS(buf)
		if errLegacy != nil {
			log.Printf("[ERROR] [Quotation] Failed to parse Excel content: open error: %v, legacy error: %v", errXL, errLegacy)
			return nil, fmt.Errorf("failed to parse Excel content: %w", errLegacy)
		}
		parsedRows = parseQuotationSheetRows(rawRows)
	}

	if len(parsedRows) == 0 {
		return nil, errors.New("excel workbook contains no valid quotation data rows")
	}

	// 2. Pre-fetch clients for O(1) in-memory lookup cache
	var allClients []models.Client
	if err := s.dbInstance.DB.WithContext(ctx).Find(&allClients).Error; err != nil {
		log.Printf("[ERROR] [Quotation] Failed to fetch clients for lookup: %v", err)
		return nil, fmt.Errorf("failed to fetch clients for lookup: %w", err)
	}

	clientExactMap := make(map[string]*models.Client, len(allClients))
	clientNormMap := make(map[string]*models.Client, len(allClients))
	for i := range allClients {
		c := &allClients[i]
		clientExactMap[strings.ToLower(strings.TrimSpace(c.Nama))] = c
		norm := normalizeCompanyName(c.Nama)
		if norm != "" {
			clientNormMap[norm] = c
		}
	}

	matchClient := func(name string) *models.Client {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			return nil
		}
		if c, ok := clientExactMap[strings.ToLower(trimmed)]; ok {
			return c
		}
		if norm := normalizeCompanyName(trimmed); norm != "" {
			if c, ok := clientNormMap[norm]; ok {
				return c
			}
		}
		return nil
	}

	warnings := make([]models.QuotationImportWarning, 0)

	// 3. Group rows by Quotation No and Route Name
	type pendingQuotation struct {
		rowNum      int
		header      models.Quotation
		routesOrder []string
		routesMap   map[string]*models.QuotationRoute
	}

	var quotationsOrder []string
	quotationsMap := make(map[string]*pendingQuotation)

	var lastQuoNo string
	var currentQuoNo string
	var currentRouteKey string

	for _, item := range parsedRows {
		if item.quotationNo != "" {
			currentQuoNo = item.quotationNo
		}
		if currentQuoNo == "" {
			currentQuoNo = fmt.Sprintf("BGS/QUO/%d/%d", time.Now().Year(), item.rowNum)
		}
		if currentQuoNo != lastQuoNo {
			lastQuoNo = currentQuoNo
			currentRouteKey = ""
		}

		quo, exists := quotationsMap[currentQuoNo]
		if !exists {
			quotationsOrder = append(quotationsOrder, currentQuoNo)

			var vDate *models.DateOnly
			if item.validityDate != "" {
				d, errD := parseExcelDate(item.validityDate)
				if errD != nil && d == nil {
					warnings = append(warnings, models.QuotationImportWarning{
						Row:         item.rowNum,
						QuotationNo: currentQuoNo,
						Warning:     fmt.Sprintf("Invalid validity date '%s'", item.validityDate),
					})
				} else if d != nil {
					vDate = models.DateOnlyPtr(*d)
				}
			}

			// Status: Always "Draft" automatically upon import
			status := "Draft"

			method := strings.TrimSpace(item.shippingMethod)
			if method == "" {
				method = "Air Domestic"
			}

			commodity := strings.TrimSpace(item.commodity)
			if commodity == "" {
				commodity = "Silver"
			}

			clientRaw := strings.TrimSpace(item.clientName)
			var clientID *uint
			finalClientName := clientRaw

			if clientRaw != "" {
				if matched := matchClient(clientRaw); matched != nil {
					clientID = &matched.ClientID
					finalClientName = matched.Nama
				}
			}

			quo = &pendingQuotation{
				rowNum: item.rowNum,
				header: models.Quotation{
					ClientID:          clientID,
					ClientName:        finalClientName,
					QuotationNo:       currentQuoNo,
					ShippingMethod:    method,
					Commodity:         commodity,
					QuotationValidity: item.quotationValidity,
					ValidityDate:      vDate,
					Remark:            item.remark,
					Status:            status, // Auto draft
					CreatedBy:         importedBy,
					ModifiedBy:        importedBy,
				},
				routesOrder: make([]string, 0),
				routesMap:   make(map[string]*models.QuotationRoute),
			}
			quotationsMap[currentQuoNo] = quo
		}

		// Determine Route Key
		rName := strings.TrimSpace(item.routeName)
		cCode := strings.TrimSpace(item.carrierCode)
		if rName != "" {
			currentRouteKey = fmt.Sprintf("%s|%s", strings.ToLower(rName), strings.ToLower(cCode))
		}

		if currentRouteKey != "" {
			route, rExists := quo.routesMap[currentRouteKey]
			if !rExists {
				quo.routesOrder = append(quo.routesOrder, currentRouteKey)
				route = &models.QuotationRoute{
					RouteName:       rName,
					CarrierCode:     cCode,
					RouteType:       normalizeQuotationRouteType(item.routeType),
					OriginName:      item.originName,
					DestinationName: item.destinationName,
					SortOrder:       len(quo.routesOrder),
					PricingItems:    make([]models.QuotationPricingItem, 0),
				}
				route.Normalize()
				quo.routesMap[currentRouteKey] = route
			}

			chargeName := strings.TrimSpace(item.chargeName)
			if chargeName != "" {
				var minTier *float64
				if item.minTier != "" {
					val := parseFloat(item.minTier)
					if val < 0 {
						val = 0.0
					}
					minTier = &val
				}

				var maxTier *float64
				if item.maxTier != "" {
					val := parseFloat(item.maxTier)
					if val < 0 {
						val = 0.0
					}
					maxTier = &val
				}

				rate := parseFloat(item.rateAmount)
				if rate < 0 {
					rate = 0.0
				}
				denom := normalizeQuotationDenom(item.chargeDenom)
				matrix := normalizeQuotationMatrix(item.chargeMatrix)
				isVAT := parseQuotationVAT(item.includeVAT)

				route.PricingItems = append(route.PricingItems, models.QuotationPricingItem{
					ChargeName:   chargeName,
					MinValueTier: minTier,
					MaxValueTier: maxTier,
					RateAmount:   &rate,
					ChargeDenom:  denom,
					ChargeMatrix: matrix,
					IsIncludeVAT: isVAT,
					SortOrder:    len(route.PricingItems) + 1,
				})
			}
		}
	}

	// 4. Database upsert in transaction per quotation
	importedCount := 0
	importedIDs := make([]uint, 0, len(quotationsOrder))

	for _, quoNo := range quotationsOrder {
		quo := quotationsMap[quoNo]

		routes := make([]models.QuotationRoute, 0, len(quo.routesOrder))
		for _, rKey := range quo.routesOrder {
			r := quo.routesMap[rKey]
			r.Normalize()
			routes = append(routes, *r)
		}
		quo.header.Routes = routes

		err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var existing models.Quotation
			findQ := tx.Where("quotation_no = ?", quo.header.QuotationNo)
			if quo.header.ClientID != nil {
				findQ = findQ.Where("client_id = ?", *quo.header.ClientID)
			}
			errFind := findQ.First(&existing).Error

			if errFind == nil {
				// Locked status (Accepted, Rejected, Expired) cannot be overwritten via import
				if models.IsLockedQuotationStatus(existing.Status) {
					log.Printf("[ERROR] quotation '%s' is locked (%s) and cannot be modified by import", existing.QuotationNo, existing.Status)
					return fmt.Errorf("quotation '%s' is locked (%s) and cannot be modified by import", existing.QuotationNo, existing.Status)
				}
				// Issued status cannot have its routes/pricing replaced via import
				if models.IsIssuedQuotationStatus(existing.Status) {
					log.Printf("[ERROR] quotation '%s' is in Issued status; route and pricing structure cannot be replaced via import", existing.QuotationNo)
					return fmt.Errorf("quotation '%s' is in Issued status; route and pricing structure cannot be replaced via import", existing.QuotationNo)
				}

				// Update existing quotation header, enforcing Status = Draft upon import
				existing.ClientName = quo.header.ClientName
				existing.ClientID = quo.header.ClientID
				existing.ShippingMethod = quo.header.ShippingMethod
				existing.Commodity = quo.header.Commodity
				existing.QuotationValidity = quo.header.QuotationValidity
				existing.ValidityDate = quo.header.ValidityDate
				existing.Status = "Draft" // Auto draft upon import
				existing.ModifiedBy = importedBy

				if errSave := tx.Save(&existing).Error; errSave != nil {
					log.Printf("[ERROR] failed to update quotation header: %v", errSave)
					return fmt.Errorf("failed to update quotation header: %w", errSave)
				}

				// Hard delete old routes to avoid unique constraint collision
				_ = tx.Unscoped().Exec("DELETE FROM quotation_pricing_items WHERE route_id IN (SELECT route_id FROM quotation_routes WHERE quotation_id = ?)", existing.QuotationID).Error
				_ = tx.Unscoped().Exec("DELETE FROM quotation_routes WHERE quotation_id = ?", existing.QuotationID).Error

				// Insert updated routes and items
				for i := range routes {
					routes[i].QuotationID = existing.QuotationID
					if errCreateRoute := tx.Create(&routes[i]).Error; errCreateRoute != nil {
						log.Printf("[ERROR] failed to insert quotation route: %v", errCreateRoute)
						return fmt.Errorf("failed to insert quotation route: %w", errCreateRoute)
					}
				}

				importedIDs = append(importedIDs, existing.QuotationID)
				return nil
			}

			if errors.Is(errFind, gorm.ErrRecordNotFound) {
				// Ensure new quotation status is Draft
				quo.header.Status = "Draft"
				if errCreate := tx.Create(&quo.header).Error; errCreate != nil {
					log.Printf("[ERROR] failed to create new quotation: %v", errCreate)
					return fmt.Errorf("failed to create new quotation: %w", errCreate)
				}
				importedIDs = append(importedIDs, quo.header.QuotationID)
				return nil
			}

			return errFind
		})

		if err != nil {
			warnings = append(warnings, models.QuotationImportWarning{
				Row:         quo.rowNum,
				QuotationNo: quo.header.QuotationNo,
				Warning:     fmt.Sprintf("Failed to save quotation: %v", err),
			})
		} else {
			importedCount++
		}
	}

	return &models.QuotationImportResult{
		TotalRows:     len(parsedRows),
		ImportedCount: importedCount,
		ErrorCount:    len(warnings),
		Warnings:      warnings,
		QuotationIDs:  importedIDs,
	}, nil
}
