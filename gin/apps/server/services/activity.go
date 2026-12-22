package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"logistic_bgs/apps/server/dtos"
	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/validator"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrActivityNotFound indicates the requested activity was not found in the database.
	ErrActivityNotFound = errors.New("activity not found")
	// ErrInvalidActivityData indicates invalid payload attributes.
	ErrInvalidActivityData = errors.New("invalid activity data")
	// ErrInstructionNoTaken indicates the instruction number already exists.
	ErrInstructionNoTaken = errors.New("instruction number already exists")

	reJeweleryCategory = regexp.MustCompile(`(?i)\bjewel(e)?ry\b`)
)

// NormalizeActivityCategory normalizes activity commodity/category spelling variants
// such as "Jewelery"/"Jewelry" and "Gold Jewelery"/"Gold Jewelry" to "Jewellery" and "Gold Jewellery".
//
// Params:
//   - raw: raw category string from API request or Excel import cell.
//
// Returns:
//   - string: normalized category string.
func NormalizeActivityCategory(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	return reJeweleryCategory.ReplaceAllString(trimmed, "Jewellery")
}

// ActivityService defines contract operations for managing cargo activity records and Excel imports.
type ActivityService interface {
	List(ctx context.Context, filter dtos.ActivityFilter) (*models.ActivityPagination, error)
	GetByID(ctx context.Context, id uint) (*models.Activity, error)
	Create(ctx context.Context, req *dtos.ActivityRequest, createdBy string) (*models.Activity, error)
	Update(ctx context.Context, id uint, req *dtos.ActivityRequest, modifiedBy string) (*models.Activity, error)
	Delete(ctx context.Context, id uint, deletedBy string) error
	ImportExcel(ctx context.Context, r io.Reader, filename string, importedBy string) (*models.ActivityImportResult, error)
}

// activityServiceImpl implements ActivityService using GORM and Excelize.
type activityServiceImpl struct {
	dbInstance *database.DBInstance
}

// knownRouteCities contains all logistics route locations, sorted by length descending for greedy matching.
var knownRouteCities = []string{
	"Pematang Siantar", "Tanjung Pinang", "Bandar Lampung", "Lubuk Linggau",
	"Kuala Tungkal", "Pangkal Pinang", "Rantau Prapat", "Tebing Tinggi",
	"Bukit Tinggi", "Lhokseumawe", "Banda Aceh", "Banjarbaru", "Banjarmasin",
	"Balikpapan", "Purwokerto", "Pekalongan", "Probolinggo", "Tasikmalaya",
	"Singkawang", "Samarinda", "Yogyakarta", "Pekanbaru", "Palembang",
	"Semarang", "Surabaya", "Denpasar", "Makassar", "Pontianak", "Sukabumi",
	"Gorontalo", "Bengkulu", "Kendari", "Manado", "Jakarta", "Bandung",
	"Cirebon", "Magelang", "Cilacap", "Jember", "Kediri", "Madiun", "Malang",
	"Pasuruan", "Sidoarjo", "Subang", "Kupang", "Mataram", "Ambon",
	"Jayapura", "Timika", "Cikarang", "Bekasi", "Tangerang", "Depok", "Bogor",
	"Batam", "Padang", "Medan", "Kudus", "Tegal", "Solo", "Bali", "Aceh",
	"Jambi", "Palu", "Sampit", "Benete", "Biak", "Tuban", "Karawang",
	"Klaten", "Lamongan", "Jombang", "Palopo", "Pemalang", "Gresik",
	"Banjarnegara", "Tabalong", "Cianjur", "Garut", "Indramayu", "Pati",
	"Lampung", "Siantar", "Makasar", "Dumai", "Duri", "Sei Panas",
	"Mendrisio", "Chennai", "Bangkok", "Nusa Tenggara Barat", "Riau",
	"Mojokerto", "Banyuwangi", "Sorong", "Bitung",
	"Tanjung Perak", "Jailolo", "Morotai", "Timika", "Nunukan",
	"Denpasar", "Pare Pare", "Sukoharjo", "Sukorejo",

	"Hong Kong", "Singapore", "Dubai", "Zurich", "New Delhi", "China",
	"Seoul", "Thailand", "India", "USA", "Italy", "Mexico", "France", "Japan", "Germany",
	"Vietnam", "Uni Emirat Arab", "Australia", "Switzerland", "London", "Czech Republic",
}

var districtCityMap = map[string]string{
	"Sydney":         "Australia",
	"Hong Kong":      "Hongkong",
	"Sibolga":        "Medan",
	"Kuta":           "Denpasar",
	"KLN":            "Kuala Lumpur",
	"UAE":            "Uni Emirat Arab",
	"Tokyo":          "Japan",
	"sunter":         "Jakarta",
	"podomoro":       "Jakarta",
	"pulogadung":     "Jakarta",
	"pulo gadung":    "Jakarta",
	"kebayoran":      "Jakarta",
	"soekarno-hatta": "Jakarta",
	"lebak bulus":    "Jakarta",
	"senayan":        "Jakarta",
	"kuningan":       "Jakarta",
	"pondok indah":   "Jakarta",
	"jak":            "Jakarta",
	"jak-sel":        "Jakarta",
	"jaksel":         "Jakarta",
	"jak-tim":        "Jakarta",
	"jaktim":         "Jakarta",
	"jak-bar":        "Jakarta",
	"jakbar":         "Jakarta",
	"jak-ut":         "Jakarta",
	"jakut":          "Jakarta",
	"jak-pus":        "Jakarta",
	"jakpus":         "Jakarta",
	"karawaci":       "Tangerang",
	"pte ltd":        "Singapore",
}

// FastDistrictRule binds a pre-lowercased substring prefilter with a precompiled
// word-boundary regular expression and canonical target city name.
type FastDistrictRule struct {
	LowerKey   string
	ParentCity string
	Re         *regexp.Regexp
}

type ruleSeed struct {
	key        string
	parentCity string
}

var (
	addressKeywordRegex    = regexp.MustCompile(`(?i)\b(jl|jln|jalan|kav|blok|no|lt|gedung|ruko|komp|komplek|kec|kab|kel|desa|kawasan|mall|boutique|butik|tower|building|branch|plaza|raya|timur|barat|selatan|utara|pusat|unit|suite)\b`)
	nonAlphaRegex          = regexp.MustCompile(`[^a-zA-Z\s]`)
	fiveDigitPostCodeRegex = regexp.MustCompile(`\b\d{5}\b`)
	commaDashSplitRegex    = regexp.MustCompile(`[,–—\-]`)
	cityTokenSplitRegex    = regexp.MustCompile(`[,–—\-\s]`)
	digitRegex             = regexp.MustCompile(`\d`)
	companyNormalizeRegex  = regexp.MustCompile(`\b(pt|tbk|cv|ltd|corp|inc|the|and)\b|[.,\/#!$%\^&\*;:{}=\-_` + "`" + `~()]`)

	cachedKnownRouteCityRules = buildKnownRouteCityRules(knownRouteCities)
	cachedDistrictCityRules   = buildDistrictCityRules(districtCityMap)
)

// buildFastRules deduplicates, sorts deterministically by descending key length (greedy match),
// and precompiles regex rules once at package initialization.
func buildFastRules(seeds []ruleSeed) []FastDistrictRule {
	seen := make(map[string]struct{}, len(seeds))
	deduped := make([]ruleSeed, 0, len(seeds))
	for _, seed := range seeds {
		key := strings.TrimSpace(seed.key)
		if key == "" {
			continue
		}
		lower := strings.ToLower(key)
		if _, exists := seen[lower]; exists {
			continue
		}
		seen[lower] = struct{}{}
		deduped = append(deduped, ruleSeed{
			key:        key,
			parentCity: seed.parentCity,
		})
	}

	sort.SliceStable(deduped, func(i, j int) bool {
		li, lj := len(deduped[i].key), len(deduped[j].key)
		if li != lj {
			return li > lj
		}
		return strings.ToLower(deduped[i].key) < strings.ToLower(deduped[j].key)
	})

	rules := make([]FastDistrictRule, 0, len(deduped))
	for _, s := range deduped {
		rules = append(rules, FastDistrictRule{
			LowerKey:   strings.ToLower(s.key),
			ParentCity: s.parentCity,
			Re:         regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(s.key) + `\b`),
		})
	}
	return rules
}

func buildKnownRouteCityRules(cities []string) []FastDistrictRule {
	seeds := make([]ruleSeed, 0, len(cities))
	for _, c := range cities {
		seeds = append(seeds, ruleSeed{key: c, parentCity: c})
	}
	return buildFastRules(seeds)
}

func buildDistrictCityRules(mapping map[string]string) []FastDistrictRule {
	seeds := make([]ruleSeed, 0, len(mapping))
	for district, parentCity := range mapping {
		seeds = append(seeds, ruleSeed{key: district, parentCity: parentCity})
	}
	return buildFastRules(seeds)
}

// ResolveCityFast checks precompiled word-boundary rules using a cheap case-insensitive
// substring prefilter before evaluating the regex. Returns city unchanged if already resolved.
//
// Params:
//   - city: string previously resolved city (short-circuits if non-empty).
//   - trimmed: string trimmed raw address input.
//   - rules: []FastDistrictRule cached precompiled rule list sorted longest-first.
//
// Returns:
//   - string: resolved canonical city name, or empty string if no rule matched.
func ResolveCityFast(city, trimmed string, rules []FastDistrictRule) string {
	if city != "" || trimmed == "" {
		return city
	}
	lowerTrimmed := strings.ToLower(trimmed)
	for i := range rules {
		// Fast prefilter: skip regex engine when the lowercase substring is absent.
		if !strings.Contains(lowerTrimmed, rules[i].LowerKey) {
			continue
		}
		if rules[i].Re != nil && rules[i].Re.MatchString(trimmed) {
			return rules[i].ParentCity
		}
	}
	return ""
}

// ExtractPostCode extracts the first 5-digit postal code found in a string.
// Returns a pointer to the extracted postal code, or nil if none found.
func ExtractPostCode(s string) *string {
	match := fiveDigitPostCodeRegex.FindString(s)
	if match != "" {
		res := strings.TrimSpace(match)
		return &res
	}
	return nil
}

// ExtractCityAndAddress automatically detects if a location value contains an address.
// If it is long (>20 chars) and contains non-alphabetic characters, or contains address keywords:
// - address receives the full original string
// - city receives the extracted city name (matched against known route cities for pricing lookup)
// If it is already just a city name, city receives the value and address remains empty.
func ExtractCityAndAddress(val string) (city string, address string) {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return "", ""
	}

	// Detect if it is an address:
	// 1. Long (> 20 chars) and contains non-alphabetic characters (numbers, punctuation, symbols)
	// 2. Contains address keywords (jl, kav, blok, no, lt, etc.)
	// 3. Very long (> 35 chars)
	isLongWithNonAlpha := len(trimmed) > 20 && nonAlphaRegex.MatchString(trimmed)
	hasKeywords := addressKeywordRegex.MatchString(trimmed)
	isVeryLong := len(trimmed) > 35

	if !isLongWithNonAlpha && !hasKeywords && !isVeryLong {
		// Just a simple city name
		return trimmed, ""
	}

	address = trimmed

	// 1. Match known route cities via precompiled & substring-prefiltered rules
	city = ResolveCityFast(city, trimmed, cachedKnownRouteCityRules)

	// 2. Match district/area keywords mapping to parent hub via cached rules
	city = ResolveCityFast(city, trimmed, cachedDistrictCityRules)

	// 3. Fallback: extract last segment after comma or dash if no known city matched
	if city == "" {
		parts := commaDashSplitRegex.Split(trimmed, -1)
		for i := len(parts) - 1; i >= 0; i-- {
			p := strings.TrimSpace(parts[i])
			// remove postal codes
			p = fiveDigitPostCodeRegex.ReplaceAllString(p, "")
			p = strings.TrimSpace(p)
			if p != "" && !digitRegex.MatchString(p) && len(p) < 30 {
				city = p
				break
			}
		}
	}

	// 4. Ensure city is never empty and never exceeds varchar(100)
	if city == "" {
		city = trimmed
	}
	if len(city) > 50 {
		parts := cityTokenSplitRegex.Split(city, -1)
		for i := len(parts) - 1; i >= 0; i-- {
			p := strings.TrimSpace(parts[i])
			if len(p) >= 3 && len(p) <= 30 && !digitRegex.MatchString(p) {
				city = p
				break
			}
		}
		if len(city) > 50 {
			city = validator.TruncateUTF8(city, 50)
		}
	}

	return city, address
}

// NewActivityService constructs a new ActivityService instance.
//
// Params:
//   - dbInstance: *database.DBInstance encapsulating the active database handle.
//
// Returns:
//   - ActivityService: initialized service instance.
func NewActivityService(dbInstance *database.DBInstance) ActivityService {
	if dbInstance != nil && dbInstance.DB != nil {
		RegisterGormCaches(dbInstance.DB)
	}
	return &activityServiceImpl{
		dbInstance: dbInstance,
	}
}

// normalizeCompanyName removes corporate prefixes/suffixes and punctuation to facilitate fuzzy matching.
func normalizeCompanyName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = companyNormalizeRegex.ReplaceAllString(s, " ")
	fields := strings.Fields(s)
	sort.Strings(fields)
	return strings.Join(fields, " ")
}

var brinksCHBillToRegex = regexp.MustCompile(`(?i)brink.*s\s+global\s+service.*-.*ch`)

// isBrinksCHBillTo checks if bill_to1 matches the Brink's Global Service - CH pattern
// corresponding to SQL LIKE 'Brink%s Global Service%-%CH'.
func isBrinksCHBillTo(billTo1 string) bool {
	return brinksCHBillToRegex.MatchString(strings.TrimSpace(billTo1))
}

// resolveQuotationClientFromSlice resolves the quotation client ID from a list of clients
// based on bill_to1 and clientName.
// Rules:
//   - If bill_to1 matches "Brink%s Global Service%-%CH": match clientName against clients.nama (fallback clients.bill_to_name if nama empty).
//   - Otherwise: match bill_to1 against clients.bill_to_name (fallback clients.nama if bill_to_name empty).
func resolveQuotationClientFromSlice(clients []*models.Client, billTo1, clientName string) *models.Client {
	isBrinks := isBrinksCHBillTo(billTo1)
	var searchTerm string
	if isBrinks {
		searchTerm = strings.TrimSpace(clientName)
	} else {
		searchTerm = strings.TrimSpace(billTo1)
	}
	if searchTerm == "" {
		return nil
	}

	getField := func(c *models.Client) string {
		if isBrinks {
			if n := strings.TrimSpace(c.Nama); n != "" {
				return n
			}
			return strings.TrimSpace(c.BillToName)
		}
		if b := strings.TrimSpace(c.BillToName); b != "" {
			return b
		}
		return strings.TrimSpace(c.Nama)
	}

	for _, c := range clients {
		if strings.EqualFold(getField(c), searchTerm) {
			return c
		}
	}

	normTarget := normalizeCompanyName(searchTerm)
	if normTarget != "" {
		for _, c := range clients {
			if normalizeCompanyName(getField(c)) == normTarget {
				return c
			}
		}
	}
	return nil
}

// resolveQuotationClientID resolves the quotation_client_id for an activity based on bill_to1 and clientName.
func (s *activityServiceImpl) resolveQuotationClientID(ctx context.Context, billTo1, clientName string) *uint {
	var clients []*models.Client
	if clientMap, err := getCachedClients(ctx, s.dbInstance.DB); err == nil && clientMap != nil {
		clients = make([]*models.Client, 0, len(clientMap))
		for _, c := range clientMap {
			clients = append(clients, c)
		}
	} else {
		var dbClients []models.Client
		if err := s.dbInstance.DB.WithContext(ctx).Find(&dbClients).Error; err == nil {
			clients = make([]*models.Client, len(dbClients))
			for i := range dbClients {
				clients[i] = &dbClients[i]
			}
		}
	}

	if matched := resolveQuotationClientFromSlice(clients, billTo1, clientName); matched != nil {
		id := matched.ClientID
		return &id
	}
	return nil
}

// matchClient looks up the clients table by exact match or normalized company name.
func (s *activityServiceImpl) matchClient(ctx context.Context, clientName string) (*models.Client, error) {
	trimmed := strings.TrimSpace(clientName)
	if trimmed == "" {
		return nil, nil
	}

	if clientMap, err := getCachedClients(ctx, s.dbInstance.DB); err == nil && clientMap != nil {
		for _, c := range clientMap {
			if strings.EqualFold(strings.TrimSpace(c.Nama), trimmed) {
				return c, nil
			}
		}

		normTarget := normalizeCompanyName(trimmed)
		if normTarget != "" {
			for _, c := range clientMap {
				if normalizeCompanyName(c.Nama) == normTarget {
					return c, nil
				}
			}
		}
		return nil, nil
	}

	var client models.Client
	// 1. Direct case-insensitive trimmed query
	if err := s.dbInstance.DB.WithContext(ctx).Where("LOWER(TRIM(nama)) = LOWER(?)", trimmed).First(&client).Error; err == nil {
		return &client, nil
	}

	// 2. Normalized match against all existing clients
	normTarget := normalizeCompanyName(trimmed)
	if normTarget != "" {
		var clients []models.Client
		if err := s.dbInstance.DB.WithContext(ctx).Find(&clients).Error; err == nil {
			for _, c := range clients {
				if normalizeCompanyName(c.Nama) == normTarget {
					return &c, nil
				}
			}
		}
	}

	return nil, nil
}

// parseExcelDate parses dates from either Excel serial numbers or standard date strings.
func parseExcelDate(val string) (*time.Time, error) {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil, nil
	}

	// Try numeric Excel serial date (e.g. 46216 or 46216.0)
	if num, err := strconv.ParseFloat(trimmed, 64); err == nil && num > 0 {
		// Excel 1900 date system begins at 1899-12-30 (due to 1900 leap year bug)
		days := math.Floor(num)
		excelEpoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
		res := excelEpoch.Add(time.Duration(days * float64(24*time.Hour)))
		return &res, nil
	}

	// Try common date string formats
	layouts := []string{
		"2006-01-02",
		"2006-01-02 15:04:05",
		"02/01/2006",
		"02-01-2006",
		"2006/01/02",
		"01/02/2006",
		time.RFC3339,
	}

	for _, layout := range layouts {
		if t, err := time.Parse(layout, trimmed); err == nil {
			res := t.UTC()
			return &res, nil
		}
	}

	log.Printf("[ERROR] unable to parse date: %s", val)
	return nil, fmt.Errorf("unable to parse date: %s", val)
}

// List queries activities with filters for client, instruction_no, or_number, start, due, from, to, and pagination.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - filter: dtos.ActivityFilter containing search/filter criteria.
//
// Returns:
//   - *models.ActivityPagination: paginated activity records and total count.
//   - error: database query error if any.
func (s *activityServiceImpl) List(ctx context.Context, filter dtos.ActivityFilter) (*models.ActivityPagination, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 || limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit

	query := s.dbInstance.DB.WithContext(ctx).Model(&models.Activity{})

	// Filter by client
	if filter.Client != "" {
		searchTerm := "%" + strings.ToLower(strings.TrimSpace(filter.Client)) + "%"
		query = query.Where("LOWER(client) LIKE ?", searchTerm)
	}

	// Filter by Instruction No.
	if filter.InstructionNo != "" {
		searchTerm := "%" + strings.ToLower(strings.TrimSpace(filter.InstructionNo)) + "%"
		query = query.Where("LOWER(instruction_no) LIKE ?", searchTerm)
	}

	// Filter by OR Number
	if filter.ORNumber != "" {
		searchTerm := "%" + strings.ToLower(strings.TrimSpace(filter.ORNumber)) + "%"
		query = query.Where("LOWER(or_number) LIKE ?", searchTerm)
	}

	// Filter by From Location
	if filter.From != "" {
		searchTerm := "%" + strings.ToLower(strings.TrimSpace(filter.From)) + "%"
		query = query.Where("LOWER(from_location) LIKE ?", searchTerm)
	}

	// Filter by To Location
	if filter.To != "" {
		searchTerm := "%" + strings.ToLower(strings.TrimSpace(filter.To)) + "%"
		query = query.Where("LOWER(to_location) LIKE ?", searchTerm)
	}

	// Filter by Start Date
	if filter.Start != "" {
		if startDate, err := parseExcelDate(filter.Start); err == nil && startDate != nil {
			query = query.Where("start_date >= ?", startDate.Format("2006-01-02")+" 00:00:00")
		} else {
			trimmed := strings.TrimSpace(filter.Start)
			if len(trimmed) == 10 {
				query = query.Where("start_date >= ?", trimmed+" 00:00:00")
			} else {
				query = query.Where("start_date >= ?", trimmed)
			}
		}
	}

	// Filter by Due Date
	if filter.Due != "" {
		if dueDate, err := parseExcelDate(filter.Due); err == nil && dueDate != nil {
			query = query.Where("due_date <= ?", dueDate.Format("2006-01-02")+" 23:59:59")
		} else {
			trimmed := strings.TrimSpace(filter.Due)
			if len(trimmed) == 10 {
				query = query.Where("due_date <= ?", trimmed+" 23:59:59")
			} else {
				query = query.Where("due_date <= ?", trimmed)
			}
		}
	}

	// Sort direction and column
	sortBy := "id"
	allowedSorts := map[string]string{
		"id":             "id",
		"client":         "client",
		"instruction_no": "instruction_no",
		"or_number":      "or_number",
		"start_date":     "start_date",
		"due_date":       "due_date",
		"from":           "from_location",
		"to":             "to_location",
		"from_post_code": "from_post_code",
		"to_post_code":   "to_post_code",
	}
	if col, ok := allowedSorts[filter.SortBy]; ok {
		sortBy = col
	}

	sortOrder := "DESC"
	if strings.ToUpper(filter.SortOrder) == "ASC" {
		sortOrder = "ASC"
	}

	// 1. Resolve Total Count: Check in-memory count cache first (TTL 90s)
	var total int64
	cacheKey := buildActivityCountCacheKey(filter)
	if cachedTotal, found := getCachedActivityCount(cacheKey); found {
		total = cachedTotal
	} else {
		countQuery := query.Session(&gorm.Session{})
		if err := countQuery.Count(&total).Error; err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) {
				return nil, err
			}
			log.Printf("[ERROR] failed to count activities: %v", err)
			return nil, fmt.Errorf("failed to count activities: %w", err)
		}
		setCachedActivityCount(cacheKey, total)
	}

	// 2. Fetch items using Deferred Join for ultra-fast deep pagination
	items := make([]models.Activity, 0, limit)
	if total > 0 && offset < int(total) {
		subQuery := query.Session(&gorm.Session{}).
			Select("id").
			Order(fmt.Sprintf("%s %s", sortBy, sortOrder)).
			Offset(offset).
			Limit(limit)

		findErr := s.dbInstance.DB.WithContext(ctx).
			Table("activities").
			Joins("JOIN (?) AS sub ON activities.id = sub.id", subQuery).
			Order(fmt.Sprintf("activities.%s %s", sortBy, sortOrder)).
			Find(&items).Error

		if findErr != nil {
			if ctx.Err() != nil || errors.Is(findErr, context.Canceled) {
				return nil, findErr
			}
			log.Printf("[ERROR] failed to query activities with deferred join: %v", findErr)
			return nil, fmt.Errorf("failed to query activities: %w", findErr)
		}

		// 3. Populate ClientDetail and QuotationClientDetail from in-memory Client cache (zero DB queries)
		if clientMap, cErr := getCachedClients(ctx, s.dbInstance.DB); cErr == nil && clientMap != nil {
			for i := range items {
				if items[i].ClientID != nil {
					if c, ok := clientMap[*items[i].ClientID]; ok {
						items[i].ClientDetail = c
					}
				}
				if items[i].QuotationClientID != nil {
					if qc, ok := clientMap[*items[i].QuotationClientID]; ok {
						items[i].QuotationClientDetail = qc
					}
				}
			}
		}
	}

	return &models.ActivityPagination{
		Total: total,
		Page:  page,
		Limit: limit,
		Data:  items,
	}, nil
}

// GetByID retrieves a single activity by primary key id.
func (s *activityServiceImpl) GetByID(ctx context.Context, id uint) (*models.Activity, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var act models.Activity
	if err := s.dbInstance.DB.WithContext(ctx).Preload("ClientDetail").Preload("QuotationClientDetail").First(&act, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrActivityNotFound
		}
		log.Printf("[ERROR] failed to get activity: %v", err)
		return nil, fmt.Errorf("failed to get activity: %w", err)
	}

	return &act, nil
}

func strVal(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Create inserts a new activity into the database.
// Performs client matching lookup; if matched, adopts client.Nama as Client and links ClientID.
func (s *activityServiceImpl) Create(ctx context.Context, req *dtos.ActivityRequest, createdBy string) (*models.Activity, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	trimmedInstructionNo := strings.TrimSpace(strVal(req.InstructionNo))
	if trimmedInstructionNo == "" {
		return nil, ErrInvalidActivityData
	}

	// Uniqueness check for Instruction No.
	var collision models.Activity
	if err := s.dbInstance.DB.WithContext(ctx).Where("instruction_no = ?", trimmedInstructionNo).First(&collision).Error; err == nil {
		return nil, ErrInstructionNoTaken
	}

	clientName := strings.TrimSpace(strVal(req.Client))
	var matchedClientID *uint
	// Lookup client (no auto-create)
	if req.ClientID != nil && *req.ClientID > 0 {
		var c models.Client
		if err := s.dbInstance.DB.WithContext(ctx).First(&c, "client_id = ?", *req.ClientID).Error; err == nil {
			matchedClientID = &c.ClientID
			clientName = c.Nama
		}
	} else {
		matchedClient, _ := s.matchClient(ctx, clientName)
		if matchedClient != nil {
			matchedClientID = &matchedClient.ClientID
			clientName = matchedClient.Nama
		}
	}

	var quotationClientID *uint
	if req.QuotationClientID != nil {
		if *req.QuotationClientID > 0 {
			var qc models.Client
			if err := s.dbInstance.DB.WithContext(ctx).First(&qc, "client_id = ?", *req.QuotationClientID).Error; err == nil {
				quotationClientID = &qc.ClientID
			}
		}
	} else {
		quotationClientID = s.resolveQuotationClientID(ctx, strVal(req.BillTo1), clientName)
	}

	var startDate, dueDate *time.Time
	if strVal(req.Start) != "" {
		startDate, _ = parseExcelDate(*req.Start)
	}
	if strVal(req.Due) != "" {
		dueDate, _ = parseExcelDate(*req.Due)
	}

	fromCity, fromAddr := ExtractCityAndAddress(strVal(req.FromLocation))
	if strVal(req.FromAddress) != "" {
		fromAddr = *req.FromAddress
	}
	toCity, toAddr := ExtractCityAndAddress(strVal(req.ToLocation))
	if strVal(req.ToAddress) != "" {
		toAddr = *req.ToAddress
	}

	var uom *models.ActivityUoM
	if req.UoM != nil && *req.UoM != "" {
		uom = req.UoM
	}

	fromPostCode := req.FromPostCode
	if fromPostCode == nil || *fromPostCode == "" {
		fromPostCode = ExtractPostCode(fromAddr)
		if fromPostCode == nil {
			fromPostCode = ExtractPostCode(strVal(req.FromLocation))
		}
	}
	toPostCode := req.ToPostCode
	if toPostCode == nil || *toPostCode == "" {
		toPostCode = ExtractPostCode(toAddr)
		if toPostCode == nil {
			toPostCode = ExtractPostCode(strVal(req.ToLocation))
		}
	}

	act := models.Activity{
		ClientID:            matchedClientID,
		QuotationClientID:   quotationClientID,
		Client:              clientName,
		SubClient:           strVal(req.SubClient),
		Category:            NormalizeActivityCategory(strVal(req.Category)),
		BillTo1:             strVal(req.BillTo1),
		BillTo2:             strVal(req.BillTo2),
		RefNo:               strVal(req.RefNo),
		FromLocation:        fromCity,
		ToLocation:          toCity,
		FromAddress:         fromAddr,
		ToAddress:           toAddr,
		FromPostCode:        fromPostCode,
		ToPostCode:          toPostCode,
		Method:              strVal(req.Method),
		Shipment:            strVal(req.Shipment),
		ShipmentNo:          strVal(req.ShipmentNo),
		CashAdvanceNo:       strVal(req.CashAdvanceNo),
		ReqForm:             strVal(req.ReqForm),
		InstructionNo:       trimmedInstructionNo,
		ORNumber:            strVal(req.ORNumber),
		UoM:                 uom,
		CrewsOutgoing:       strVal(req.CrewsOutgoing),
		CrewsIncoming:       strVal(req.CrewsIncoming),
		CurAmount:           strVal(req.CurAmount),
		MetalType:           strVal(req.MetalType),
		TroyOunce:           strVal(req.TroyOunce),
		MetalCur:            strVal(req.MetalCur),
		MetalPrice:          strVal(req.MetalPrice),
		MetalValueIDR:       strVal(req.MetalValueIDR),
		AWBSMU:              strVal(req.AWBSMU),
		StartDate:           startDate,
		DueDate:             dueDate,
		ExpensesTicket:      strVal(req.ExpensesTicket),
		ExpensesFreight:     strVal(req.ExpensesFreight),
		ExpensesOthers:      strVal(req.ExpensesOthers),
		ExpensesNonRecovery: strVal(req.ExpensesNonRecovery),
		ExpensesTotal:       strVal(req.ExpensesTotal),
		BranchOutgoing:      strVal(req.BranchOutgoing),
		BranchIncoming:      strVal(req.BranchIncoming),
		VehicleList:         strVal(req.VehicleList),
		ModifiedBy:          &createdBy,
	}

	if req.WeightNetto != nil {
		act.WeightNetto = math.Max(0.0, *req.WeightNetto)
	}
	if req.WeightGross != nil {
		act.WeightGross = math.Max(0.0, *req.WeightGross)
	}
	if req.Box != nil {
		act.Box = math.Max(0.0, *req.Box)
	}
	if req.ValueUSD != nil {
		act.ValueUSD = math.Max(0.0, *req.ValueUSD)
	}

	if err := s.dbInstance.DB.WithContext(ctx).Create(&act).Error; err != nil {
		log.Printf("[ERROR] failed to create activity: %v", err)
		return nil, fmt.Errorf("failed to create activity: %w", err)
	}

	InvalidateActivityCountCache()
	res, err := s.GetByID(ctx, act.ID)
	if err == nil && res != nil {
		TriggerCargoTrackForActivity(ctx, s.dbInstance, res)
	}
	return res, err
}

// Update updates an existing activity record.
func (s *activityServiceImpl) Update(ctx context.Context, id uint, req *dtos.ActivityRequest, modifiedBy string) (*models.Activity, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var act models.Activity
	if err := s.dbInstance.DB.WithContext(ctx).First(&act, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrActivityNotFound
		}
		log.Printf("[ERROR] failed to find activity for update: %v", err)
		return nil, fmt.Errorf("failed to find activity for update: %w", err)
	}

	updates := make(map[string]any)
	updates["modified_by"] = modifiedBy

	// Client lookup
	if req.ClientID != nil {
		if *req.ClientID == 0 {
			updates["client_id"] = nil
		} else {
			var c models.Client
			if err := s.dbInstance.DB.WithContext(ctx).First(&c, "client_id = ?", *req.ClientID).Error; err == nil {
				updates["client_id"] = c.ClientID
				updates["client"] = c.Nama
			}
		}
	} else if req.Client != nil {
		clientName := strings.TrimSpace(*req.Client)
		matchedClient, _ := s.matchClient(ctx, clientName)
		if matchedClient != nil {
			updates["client_id"] = matchedClient.ClientID
			updates["client"] = matchedClient.Nama
		} else {
			updates["client_id"] = nil
			updates["client"] = clientName
		}
	}

	if req.QuotationClientID != nil {
		if *req.QuotationClientID == 0 {
			updates["quotation_client_id"] = nil
		} else {
			var qc models.Client
			if err := s.dbInstance.DB.WithContext(ctx).First(&qc, "client_id = ?", *req.QuotationClientID).Error; err == nil {
				updates["quotation_client_id"] = qc.ClientID
			} else {
				updates["quotation_client_id"] = nil
			}
		}
	} else if req.BillTo1 != nil || req.Client != nil {
		effBillTo1 := act.BillTo1
		if req.BillTo1 != nil {
			effBillTo1 = *req.BillTo1
		}
		effClient := act.Client
		if req.Client != nil {
			effClient = *req.Client
		}
		updates["quotation_client_id"] = s.resolveQuotationClientID(ctx, effBillTo1, effClient)
	}

	if req.SubClient != nil {
		updates["sub_client"] = *req.SubClient
	}
	if req.Category != nil {
		updates["category"] = NormalizeActivityCategory(*req.Category)
	}
	if req.BillTo1 != nil {
		updates["bill_to1"] = *req.BillTo1
	}
	if req.BillTo2 != nil {
		updates["bill_to2"] = *req.BillTo2
	}
	if req.RefNo != nil {
		updates["ref_no"] = *req.RefNo
	}
	if req.FromLocation != nil {
		fromCity, fromAddr := ExtractCityAndAddress(*req.FromLocation)
		updates["from_location"] = fromCity
		if req.FromAddress != nil {
			updates["from_address"] = *req.FromAddress
		} else if fromAddr != "" {
			updates["from_address"] = fromAddr
		}
	} else if req.FromAddress != nil {
		updates["from_address"] = *req.FromAddress
	}

	if req.ToLocation != nil {
		toCity, toAddr := ExtractCityAndAddress(*req.ToLocation)
		updates["to_location"] = toCity
		if req.ToAddress != nil {
			updates["to_address"] = *req.ToAddress
		} else if toAddr != "" {
			updates["to_address"] = toAddr
		}
	} else if req.ToAddress != nil {
		updates["to_address"] = *req.ToAddress
	}

	if req.FromPostCode != nil {
		updates["from_post_code"] = req.FromPostCode
	} else if req.FromAddress != nil || req.FromLocation != nil {
		fromAddrVal := ""
		if req.FromAddress != nil {
			fromAddrVal = *req.FromAddress
		}
		if fromAddrVal == "" && req.FromLocation != nil {
			fromAddrVal = *req.FromLocation
		}
		if code := ExtractPostCode(fromAddrVal); code != nil {
			updates["from_post_code"] = code
		}
	}
	if req.ToPostCode != nil {
		updates["to_post_code"] = req.ToPostCode
	} else if req.ToAddress != nil || req.ToLocation != nil {
		toAddrVal := ""
		if req.ToAddress != nil {
			toAddrVal = *req.ToAddress
		}
		if toAddrVal == "" && req.ToLocation != nil {
			toAddrVal = *req.ToLocation
		}
		if code := ExtractPostCode(toAddrVal); code != nil {
			updates["to_post_code"] = code
		}
	}

	if req.Method != nil {
		updates["method"] = *req.Method
	}
	if req.Shipment != nil {
		updates["shipment"] = *req.Shipment
	}
	if req.ShipmentNo != nil {
		updates["shipment_no"] = *req.ShipmentNo
	}
	if req.CashAdvanceNo != nil {
		updates["cash_advance_no"] = *req.CashAdvanceNo
	}
	if req.ReqForm != nil {
		updates["req_form"] = *req.ReqForm
	}
	if req.InstructionNo != nil {
		newIns := strings.TrimSpace(*req.InstructionNo)
		if newIns == "" {
			return nil, ErrInvalidActivityData
		}
		if newIns != act.InstructionNo {
			var collision models.Activity
			if err := s.dbInstance.DB.WithContext(ctx).Where("instruction_no = ? AND id != ?", newIns, id).First(&collision).Error; err == nil {
				return nil, ErrInstructionNoTaken
			}
			updates["instruction_no"] = newIns
		}
	}
	if req.ORNumber != nil {
		updates["or_number"] = *req.ORNumber
	}
	if req.UoM != nil {
		if *req.UoM == "" {
			updates["uo_m"] = nil
		} else {
			updates["uo_m"] = *req.UoM
		}
	}
	if req.CrewsOutgoing != nil {
		updates["crews_outgoing"] = *req.CrewsOutgoing
	}
	if req.CrewsIncoming != nil {
		updates["crews_incoming"] = *req.CrewsIncoming
	}
	if req.WeightNetto != nil {
		updates["weight_netto"] = math.Max(0.0, *req.WeightNetto)
	}
	if req.WeightGross != nil {
		updates["weight_gross"] = math.Max(0.0, *req.WeightGross)
	}
	if req.Box != nil {
		updates["box"] = math.Max(0.0, *req.Box)
	}
	if req.CurAmount != nil {
		updates["cur_amount"] = *req.CurAmount
	}
	if req.ValueUSD != nil {
		updates["value_usd"] = math.Max(0.0, *req.ValueUSD)
	}
	if req.MetalType != nil {
		updates["metal_type"] = *req.MetalType
	}
	if req.TroyOunce != nil {
		updates["troy_ounce"] = *req.TroyOunce
	}
	if req.MetalCur != nil {
		updates["metal_cur"] = *req.MetalCur
	}
	if req.MetalPrice != nil {
		updates["metal_price"] = *req.MetalPrice
	}
	if req.MetalValueIDR != nil {
		updates["metal_value_id_r"] = *req.MetalValueIDR
	}
	if req.AWBSMU != nil {
		updates["awbsmu"] = *req.AWBSMU
	}
	if req.Start != nil {
		if t, err := parseExcelDate(*req.Start); err == nil {
			updates["start_date"] = t
		}
	}
	if req.Due != nil {
		if t, err := parseExcelDate(*req.Due); err == nil {
			updates["due_date"] = t
		}
	}
	if req.ExpensesTicket != nil {
		updates["expenses_ticket"] = *req.ExpensesTicket
	}
	if req.ExpensesFreight != nil {
		updates["expenses_freight"] = *req.ExpensesFreight
	}
	if req.ExpensesOthers != nil {
		updates["expenses_others"] = *req.ExpensesOthers
	}
	if req.ExpensesNonRecovery != nil {
		updates["expenses_non_recovery"] = *req.ExpensesNonRecovery
	}
	if req.ExpensesTotal != nil {
		updates["expenses_total"] = *req.ExpensesTotal
	}
	if req.BranchOutgoing != nil {
		updates["branch_outgoing"] = *req.BranchOutgoing
	}
	if req.BranchIncoming != nil {
		updates["branch_incoming"] = *req.BranchIncoming
	}
	if req.VehicleList != nil {
		updates["vehicle_list"] = *req.VehicleList
	}

	if err := s.dbInstance.DB.WithContext(ctx).Model(&act).Updates(updates).Error; err != nil {
		log.Printf("[ERROR] failed to update activity: %v", err)
		return nil, fmt.Errorf("failed to update activity: %w", err)
	}

	InvalidateActivityCountCache()
	res, err := s.GetByID(ctx, id)
	if err == nil && res != nil {
		TriggerCargoTrackForActivity(ctx, s.dbInstance, res)
	}
	return res, err
}

// Delete performs a GORM soft deletion on the activity record.
func (s *activityServiceImpl) Delete(ctx context.Context, id uint, deletedBy string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	var act models.Activity
	if err := s.dbInstance.DB.WithContext(ctx).First(&act, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrActivityNotFound
		}
		log.Printf("[ERROR] failed to find activity for deletion: %v", err)
		return fmt.Errorf("failed to find activity for deletion: %w", err)
	}

	if deletedBy != "" {
		_ = s.dbInstance.DB.WithContext(ctx).Model(&act).Update("modified_by", deletedBy).Error
	}

	if err := s.dbInstance.DB.WithContext(ctx).Delete(&act).Error; err != nil {
		log.Printf("[ERROR] failed to soft delete activity: %v", err)
		return fmt.Errorf("failed to soft delete activity: %w", err)
	}

	InvalidateActivityCountCache()
	return nil
}

// ReadExcelData extracts rows from either an .xlsx (via excelize) or .xls (via pure Go BIFF8) buffer.
func ReadExcelData(buf []byte) ([][]string, error) {
	// 1. Primary: Excelize for modern OpenXML (.xlsx) files
	xlFile, err := excelize.OpenReader(bytes.NewReader(buf))
	if err == nil {
		defer xlFile.Close()
		sheets := xlFile.GetSheetList()
		if len(sheets) == 0 {
			return nil, errors.New("no sheets found in workbook")
		}
		return xlFile.GetRows(sheets[0])
	}

	// 2. Fallback: robust pure Go BIFF8 reader for legacy BIFF8 (.xls) files
	rows, xlsErr := ReadLegacyXLS(buf)
	if xlsErr == nil {
		return rows, nil
	}

	log.Printf("[ERROR] [Activity] Failed to parse Excel file (excelize error: %v, xls error: %v)", err, xlsErr)
	return nil, fmt.Errorf("failed to parse Excel file (excelize error: %v, xls error: %v)", err, xlsErr)
}

// getCell safely fetches a column string from a row slice and strips invalid UTF-8 bytes, null characters, and invisible format runes.
func getCell(row []string, col int) string {
	if col >= 0 && col < len(row) {
		return validator.SanitizeUTF8(strings.TrimSpace(row[col]))
	}
	return ""
}

// parseFloat safely converts string to float64, clamping negative values to 0.0 to prevent negative quantities/weights/rates.
// Correctly handles both US format (1,234,567.89) and Indonesian/European format (1.234.567,89).
func parseFloat(s string) float64 {
	clean := strings.TrimSpace(s)
	if clean == "" {
		return 0.0
	}

	// If contains both '.' and ','
	if strings.Contains(clean, ".") && strings.Contains(clean, ",") {
		lastDot := strings.LastIndex(clean, ".")
		lastComma := strings.LastIndex(clean, ",")
		if lastComma > lastDot {
			// Indonesian/European format: e.g. 36.110.300,08
			clean = strings.ReplaceAll(clean, ".", "")
			clean = strings.ReplaceAll(clean, ",", ".")
		} else {
			// US format: e.g. 36,110,300.08
			clean = strings.ReplaceAll(clean, ",", "")
		}
	} else if strings.Contains(clean, ",") {
		parts := strings.Split(clean, ",")
		if len(parts) == 2 && len(parts[1]) != 3 {
			// e.g. 1234,56
			clean = strings.ReplaceAll(clean, ",", ".")
		} else {
			// e.g. 1,000,000
			clean = strings.ReplaceAll(clean, ",", "")
		}
	} else if strings.Contains(clean, ".") {
		parts := strings.Split(clean, ".")
		if len(parts) > 2 {
			// e.g. 1.000.000
			clean = strings.ReplaceAll(clean, ".", "")
		}
	}

	if v, err := strconv.ParseFloat(clean, 64); err == nil {
		if v < 0 {
			return 0.0
		}
		return v
	}
	return 0.0
}

// ValidateActivityHeaders scans the workbook's initial rows to verify that it matches
// the Cargo Activity header signature (must contain Instruction No, Client, From, To, OR Number).
// Returns the 0-based index of the matching header row, or an error if invalid.
func ValidateActivityHeaders(rows [][]string) (int, error) {
	if len(rows) == 0 {
		return -1, errors.New("excel sheet is completely empty")
	}

	maxScan := len(rows)
	if maxScan > 15 {
		maxScan = 15
	}

	for r := 0; r < maxScan; r++ {
		row := rows[r]
		var hasInstruction, hasClient, hasFrom, hasTo, hasOR bool

		for _, cell := range row {
			lower := strings.ToLower(strings.TrimSpace(cell))
			if lower == "" {
				continue
			}
			// Normalize inner whitespace and newlines (e.g. "Instruction\nNo." or "Instruction  No.")
			lower = strings.ReplaceAll(lower, "\n", " ")
			lower = strings.ReplaceAll(lower, "\r", " ")
			lower = strings.Join(strings.Fields(lower), " ")

			if strings.Contains(lower, "instruction no") || strings.Contains(lower, "no. instruksi") || strings.Contains(lower, "nomor instruksi") {
				hasInstruction = true
			}
			if lower == "client" || lower == "client name" || lower == "customer" || lower == "nama client" {
				hasClient = true
			}
			if lower == "from" || lower == "asal" || lower == "origin" || lower == "from location" || lower == "from address" {
				hasFrom = true
			}
			if lower == "to" || lower == "tujuan" || lower == "destination" || lower == "to location" || lower == "to address" {
				hasTo = true
			}
			if strings.Contains(lower, "or number") || strings.Contains(lower, "or no") || strings.Contains(lower, "no. or") || strings.Contains(lower, "nomor or") {
				hasOR = true
			}
		}

		if hasInstruction && hasClient && hasFrom && hasTo && hasOR {
			return r, nil
		}
	}

	return -1, errors.New("invalid excel template: file headers do not match cargo activity format (mandatory columns: Instruction No, Client, From, To, OR Number)")
}

// ImportExcel reads an Excel workbook, maps rows to activities, looks up clients,
// imports all valid rows, leaves clientId null if unmatched, and collects warnings per Instruction No.
func (s *activityServiceImpl) ImportExcel(ctx context.Context, r io.Reader, filename string, importedBy string) (*models.ActivityImportResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	buf, err := io.ReadAll(r)
	if err != nil {
		log.Printf("[ERROR] [Activity] Failed to read uploaded Excel file: %v", err)
		return nil, fmt.Errorf("failed to read uploaded file: %w", err)
	}

	rawRows, err := ReadExcelData(buf)
	if err != nil {
		log.Printf("[ERROR] failed to parse Excel content: %v", err)
		return nil, fmt.Errorf("failed to parse Excel content: %w", err)
	}

	if len(rawRows) == 0 {
		return nil, errors.New("excel sheet is completely empty")
	}

	headerIdx, err := ValidateActivityHeaders(rawRows)
	if err != nil {
		log.Printf("[WARN] [Activity] Rejected invalid Excel import (%s): %v", filename, err)
		return nil, err
	}

	// Pre-fetch all clients to build in-memory lookup cache (O(1) lookup per row, zero N+1 queries)
	var allClients []models.Client
	if err := s.dbInstance.DB.WithContext(ctx).Find(&allClients).Error; err != nil {
		log.Printf("[ERROR] [Activity] Failed to fetch clients for lookup: %v", err)
		return nil, fmt.Errorf("failed to fetch clients for lookup: %w", err)
	}

	clientExactMap := make(map[string]*models.Client, len(allClients))
	clientNormMap := make(map[string]*models.Client, len(allClients))
	clientPtrs := make([]*models.Client, len(allClients))
	for i := range allClients {
		c := &allClients[i]
		clientPtrs[i] = c
		clientExactMap[strings.ToLower(strings.TrimSpace(c.Nama))] = c
		norm := normalizeCompanyName(c.Nama)
		if norm != "" {
			clientNormMap[norm] = c
		}
	}

	// Helper closure to match client from cache
	matchClientFromCache := func(clientName string) *models.Client {
		trimmed := strings.TrimSpace(clientName)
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

	warnings := make([]models.ImportWarning, 0)
	activitiesToInsert := make([]models.Activity, 0, len(rawRows))
	totalDataRows := 0

	for r := headerIdx + 1; r < len(rawRows); r++ {
		row := rawRows[r]
		// Skip completely empty rows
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

		// Skip header rows
		isHeader := false
		for _, cell := range row {
			lower := strings.ToLower(strings.TrimSpace(cell))
			if lower == "instruction no." || lower == "instruction no" || lower == "client" ||
				lower == "outgoing" || lower == "incomming" || lower == "ticket" || lower == "freight" ||
				lower == "netto" || lower == "non recovery" || strings.HasPrefix(lower, "cargo monthly") ||
				strings.HasPrefix(lower, "period:") {
				isHeader = true
				break
			}
		}
		if isHeader {
			continue
		}

		instructionNo := getCell(row, 15)
		client := getCell(row, 1)

		// If both client and instruction no are empty, it's not a valid activity row
		if client == "" && instructionNo == "" {
			continue
		}

		totalDataRows++

		if instructionNo == "" {
			warnings = append(warnings, models.ImportWarning{
				Row:           r + 1,
				InstructionNo: "-",
				Warning:       "Row missing required Instruction No.",
			})
			continue
		}

		rawFrom := getCell(row, 8)
		fromCity, fromAddr := ExtractCityAndAddress(rawFrom)
		rawTo := getCell(row, 9)
		toCity, toAddr := ExtractCityAndAddress(rawTo)

		fromPostCode := ExtractPostCode(fromAddr)
		if fromPostCode == nil {
			fromPostCode = ExtractPostCode(rawFrom)
		}
		toPostCode := ExtractPostCode(toAddr)
		if toPostCode == nil {
			toPostCode = ExtractPostCode(rawTo)
		}

		// Client lookup (no auto-create: leave client_id nil if not matched)
		var clientID *uint
		if client != "" {
			matchedClient := matchClientFromCache(client)
			if matchedClient != nil {
				clientID = &matchedClient.ClientID
				client = matchedClient.Nama
			}
		}

		// QuotationClientID lookup (no auto-create: leave quotation_client_id nil if not matched)
		billTo1 := getCell(row, 5)
		var quotationClientID *uint
		if matchedQC := resolveQuotationClientFromSlice(clientPtrs, billTo1, client); matchedQC != nil {
			qcID := matchedQC.ClientID
			quotationClientID = &qcID
		}

		startDate, errStart := parseExcelDate(getCell(row, 31))
		if errStart != nil && getCell(row, 31) != "" {
			warnings = append(warnings, models.ImportWarning{
				Row:           r + 1,
				InstructionNo: instructionNo,
				Warning:       fmt.Sprintf("Invalid Start Date: %s", getCell(row, 31)),
			})
		}

		dueDate, errDue := parseExcelDate(getCell(row, 32))
		if errDue != nil && getCell(row, 32) != "" {
			warnings = append(warnings, models.ImportWarning{
				Row:           r + 1,
				InstructionNo: instructionNo,
				Warning:       fmt.Sprintf("Invalid Due Date: %s", getCell(row, 32)),
			})
		}

		act := models.Activity{
			ClientID:            clientID,
			QuotationClientID:   quotationClientID,
			Client:              client,
			SubClient:           getCell(row, 3),
			Category:            NormalizeActivityCategory(getCell(row, 4)),
			BillTo1:             billTo1,
			BillTo2:             getCell(row, 6),
			RefNo:               getCell(row, 7),
			FromLocation:        fromCity,
			ToLocation:          toCity,
			FromAddress:         fromAddr,
			ToAddress:           toAddr,
			FromPostCode:        fromPostCode,
			ToPostCode:          toPostCode,
			Method:              getCell(row, 10),
			Shipment:            getCell(row, 11),
			ShipmentNo:          getCell(row, 12),
			CashAdvanceNo:       getCell(row, 13),
			ReqForm:             getCell(row, 14),
			InstructionNo:       instructionNo,
			ORNumber:            getCell(row, 16),
			UoM:                 models.ParseActivityUoM(getCell(row, 17)),
			CrewsOutgoing:       getCell(row, 18),
			CrewsIncoming:       getCell(row, 19),
			WeightNetto:         parseFloat(getCell(row, 20)),
			WeightGross:         parseFloat(getCell(row, 21)),
			Box:                 parseFloat(getCell(row, 22)),
			CurAmount:           getCell(row, 23),
			ValueUSD:            parseFloat(getCell(row, 24)),
			MetalType:           getCell(row, 25),
			TroyOunce:           getCell(row, 26),
			MetalCur:            getCell(row, 27),
			MetalPrice:          getCell(row, 28),
			MetalValueIDR:       getCell(row, 29),
			AWBSMU:              getCell(row, 30),
			StartDate:           startDate,
			DueDate:             dueDate,
			ExpensesTicket:      getCell(row, 33),
			ExpensesFreight:     getCell(row, 34),
			ExpensesOthers:      getCell(row, 35),
			ExpensesNonRecovery: getCell(row, 36),
			ExpensesTotal:       getCell(row, 37),
			BranchOutgoing:      getCell(row, 38),
			BranchIncoming:      getCell(row, 39),
			VehicleList:         getCell(row, 40),
			ModifiedBy:          &importedBy,
		}

		activitiesToInsert = append(activitiesToInsert, act)
	}

	// Deduplicate activities by Instruction No. in order of appearance (later row in Excel updates earlier row)
	actMap := make(map[string]models.Activity, len(activitiesToInsert))
	actOrder := make([]string, 0, len(activitiesToInsert))
	for _, act := range activitiesToInsert {
		if existing, exists := actMap[act.InstructionNo]; exists {
			// If later row in the same Excel file does not provide address / post code, preserve from earlier row
			if act.FromAddress == "" && existing.FromAddress != "" {
				act.FromAddress = existing.FromAddress
			}
			if act.FromPostCode == nil && existing.FromPostCode != nil {
				act.FromPostCode = existing.FromPostCode
			}
			if act.ToAddress == "" && existing.ToAddress != "" {
				act.ToAddress = existing.ToAddress
			}
			if act.ToPostCode == nil && existing.ToPostCode != nil {
				act.ToPostCode = existing.ToPostCode
			}
		} else {
			actOrder = append(actOrder, act.InstructionNo)
		}
		actMap[act.InstructionNo] = act
	}

	dedupedActivities := make([]models.Activity, 0, len(actOrder))
	for _, insNo := range actOrder {
		dedupedActivities = append(dedupedActivities, actMap[insNo])
	}

	importedCount := 0
	standardCols := []string{
		"client_id", "quotation_client_id", "client", "sub_client", "category", "bill_to1", "bill_to2",
		"ref_no", "from_location", "to_location", "method", "shipment", "shipment_no",
		"cash_advance_no", "req_form", "or_number", "uo_m", "crews_outgoing", "crews_incoming",
		"weight_netto", "weight_gross", "box", "cur_amount", "value_usd", "metal_type",
		"troy_ounce", "metal_cur", "metal_price", "metal_value_id_r", "awbsmu", "start_date",
		"due_date", "expenses_ticket", "expenses_freight", "expenses_others", "expenses_non_recovery",
		"expenses_total", "branch_outgoing", "branch_incoming", "vehicle_list", "modified_by", "modified_at", "deleted_at",
	}

	assignments := clause.AssignmentColumns(standardCols)
	assignments = append(assignments,
		clause.Assignment{
			Column: clause.Column{Name: "from_address"},
			Value:  gorm.Expr("CASE WHEN EXCLUDED.from_address IS NOT NULL AND EXCLUDED.from_address != '' THEN EXCLUDED.from_address ELSE activities.from_address END"),
		},
		clause.Assignment{
			Column: clause.Column{Name: "to_address"},
			Value:  gorm.Expr("CASE WHEN EXCLUDED.to_address IS NOT NULL AND EXCLUDED.to_address != '' THEN EXCLUDED.to_address ELSE activities.to_address END"),
		},
		clause.Assignment{
			Column: clause.Column{Name: "from_post_code"},
			Value:  gorm.Expr("CASE WHEN EXCLUDED.from_post_code IS NOT NULL AND EXCLUDED.from_post_code != '' THEN EXCLUDED.from_post_code ELSE activities.from_post_code END"),
		},
		clause.Assignment{
			Column: clause.Column{Name: "to_post_code"},
			Value:  gorm.Expr("CASE WHEN EXCLUDED.to_post_code IS NOT NULL AND EXCLUDED.to_post_code != '' THEN EXCLUDED.to_post_code ELSE activities.to_post_code END"),
		},
	)

	onConflictClause := clause.OnConflict{
		Columns:     []clause.Column{{Name: "instruction_no"}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "deleted_at IS NULL"}}},
		DoUpdates:   assignments,
	}

	// Batch upsert to minimize memory footprint and DB roundtrips
	if len(dedupedActivities) > 0 {
		batchSize := 100
		for i := 0; i < len(dedupedActivities); i += batchSize {
			end := i + batchSize
			if end > len(dedupedActivities) {
				end = len(dedupedActivities)
			}
			chunk := dedupedActivities[i:end]
			if err := s.dbInstance.DB.WithContext(ctx).Clauses(onConflictClause).CreateInBatches(chunk, len(chunk)).Error; err != nil {
				// If batch fails, fallback to row-by-row to collect row-level warnings per Instruction No.
				for _, singleAct := range chunk {
					if errSingle := s.dbInstance.DB.WithContext(ctx).Clauses(onConflictClause).Create(&singleAct).Error; errSingle != nil {
						log.Printf("[ERROR] Failed to save activity: : %v", errSingle)
						warnings = append(warnings, models.ImportWarning{
							Row:           0,
							InstructionNo: singleAct.InstructionNo,
							Warning:       fmt.Sprintf("Failed to save activity: %v", errSingle),
						})
					} else {
						importedCount++
					}
				}
			} else {
				importedCount += len(chunk)
			}
		}
	}

	if importedCount > 0 {
		InvalidateActivityCountCache()

		// Trigger background crawling for eligible activities with debounce
		go func() {
			bgCtx, bgCancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer bgCancel()

			var insNos []string
			for _, act := range dedupedActivities {
				if act.InstructionNo != "" {
					insNos = append(insNos, act.InstructionNo)
				}
			}

			if len(insNos) > 0 {
				var savedActs []models.Activity
				if err := s.dbInstance.DB.WithContext(bgCtx).Where("instruction_no IN ?", insNos).Find(&savedActs).Error; err == nil {
					TriggerCargoTrackForActivities(bgCtx, s.dbInstance, savedActs)
				}
			}
		}()
	}

	return &models.ActivityImportResult{
		TotalRows:     totalDataRows,
		ImportedCount: importedCount,
		ErrorCount:    len(warnings),
		Warnings:      warnings,
	}, nil
}
