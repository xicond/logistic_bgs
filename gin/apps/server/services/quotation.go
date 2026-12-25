package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"logistic_bgs/pkg/database"
	"logistic_bgs/apps/server/models"

	"gorm.io/gorm"
)

var (
	// ErrQuotationNotFound indicates the requested quotation was not found in the database.
	ErrQuotationNotFound = errors.New("quotation not found")
	// ErrQuotationNoTaken indicates the quotation number already exists.
	ErrQuotationNoTaken = errors.New("quotation number already exists")
	// ErrInvalidQuotationData indicates invalid quotation attributes.
	ErrInvalidQuotationData = errors.New("invalid quotation data")
	// ErrQuotationLocked indicates that the quotation is in a locked status (Accepted, Rejected, Expired, Archived) and cannot be modified or deleted.
	ErrQuotationLocked = errors.New("quotation is locked")
	// ErrQuotationStatusTransition indicates an invalid or disallowed status transition.
	ErrQuotationStatusTransition = errors.New("invalid quotation status transition")
)

type quotationContextKey string

const (
	// ContextKeyQuotationAdmin is the context key for the quotation:admin permission flag.
	ContextKeyQuotationAdmin quotationContextKey = "is_quotation_admin"
)

// WithQuotationAdmin attaches the quotation:admin permission flag to context.
func WithQuotationAdmin(ctx context.Context, isAdmin bool) context.Context {
	return context.WithValue(ctx, ContextKeyQuotationAdmin, isAdmin)
}

// IsQuotationAdminFromContext checks if the context has quotation:admin permission.
func IsQuotationAdminFromContext(ctx context.Context) bool {
	if val := ctx.Value(ContextKeyQuotationAdmin); val != nil {
		if b, ok := val.(bool); ok {
			return b
		}
	}
	return false
}

// QuotationService defines contract operations for managing quotation headers, routes, and pricing items.
type QuotationService interface {
	AutoExpire(ctx context.Context) (int64, error)
	GenerateQuotationNo(ctx context.Context) (string, error)
	List(ctx context.Context, filter models.QuotationFilter) (*models.QuotationPagination, error)
	GetByID(ctx context.Context, id uint) (*models.Quotation, error)
	GetByQuotationNo(ctx context.Context, quotationNo string) (*models.Quotation, error)
	Create(ctx context.Context, q *models.Quotation) error
	Update(ctx context.Context, id uint, q *models.Quotation, modifiedBy string) (*models.Quotation, error)
	Delete(ctx context.Context, id uint, deletedBy string) error
	ListByClient(ctx context.Context, clientID uint) ([]models.Quotation, error)
	ImportPDF(ctx context.Context, clientID *uint, pdfPath string, createdBy string) (*models.Quotation, error)
	SaveQuotationFromRawJSON(ctx context.Context, rawJSON []byte, clientID *uint, createdBy string) (*models.Quotation, error)
	GenerateExcelTemplate() ([]byte, string, error)
	ExportExcel(ctx context.Context, id uint) ([]byte, string, error)
	ImportExcel(ctx context.Context, r io.Reader, filename string, importedBy string) (*models.QuotationImportResult, error)
	UserHasQuotationAdmin(ctx context.Context, userID uint) bool
	ListRoutes(ctx context.Context, quotationID uint) ([]models.QuotationRoute, error)
	CreateRoute(ctx context.Context, quotationID uint, route *models.QuotationRoute, modifiedBy string) (*models.QuotationRoute, error)
	UpdateRoute(ctx context.Context, quotationID, routeID uint, route *models.QuotationRoute, modifiedBy string) (*models.QuotationRoute, error)
	DeleteRoute(ctx context.Context, quotationID, routeID uint, modifiedBy string) (string, error)
	ListPricings(ctx context.Context, quotationID, routeID uint) ([]models.QuotationPricingItem, error)
	CreatePricing(ctx context.Context, quotationID, routeID uint, item *models.QuotationPricingItem, modifiedBy string) (*models.QuotationPricingItem, error)
	UpdatePricing(ctx context.Context, quotationID, routeID, itemID uint, item *models.QuotationPricingItem, modifiedBy string) (*models.QuotationPricingItem, error)
	DeletePricing(ctx context.Context, quotationID, routeID, itemID uint, modifiedBy string) error
}

// quotationServiceImpl implements QuotationService using GORM.
type quotationServiceImpl struct {
	dbInstance *database.DBInstance
}

// NewQuotationService constructs a new QuotationService instance.
//
// Params:
//   - dbInstance: *database.DBInstance encapsulating the active database handle.
//
// Returns:
//   - QuotationService: initialized service instance.
func NewQuotationService(dbInstance *database.DBInstance) QuotationService {
	return &quotationServiceImpl{
		dbInstance: dbInstance,
	}
}

// UserHasQuotationAdmin checks if a user has the quotation:admin permission in database.
func (s *quotationServiceImpl) UserHasQuotationAdmin(ctx context.Context, userID uint) bool {
	if s.dbInstance == nil || userID == 0 {
		return false
	}
	hasPerm, err := s.dbInstance.UserHasPermission(ctx, userID, models.PermQuotationAdmin)
	return err == nil && hasPerm
}

// AutoExpireQuotations executes a lightweight on-query / lazy database sweep that marks quotations
// whose validity_date has elapsed (strictly prior to today) as Expired.
//
// Quotations with status 'Rejected' or already 'Expired', or without a validity_date (NULL), are left unchanged.
// Accepted quotations preserve their AcceptedDate for historical and auditing reference.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - db: *gorm.DB active database handle.
//
// Returns:
//   - int64: number of quotation records transitioned to Expired.
//   - error: database execution error if any.
func AutoExpireQuotations(ctx context.Context, db *gorm.DB) (int64, error) {
	if db == nil {
		return 0, nil
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	todayStr := time.Now().Format("2006-01-02")
	res := db.WithContext(ctx).
		Model(&models.Quotation{}).
		Where("validity_date IS NOT NULL AND validity_date < ? AND status NOT IN (?, ?, ?, ?)",
			todayStr, models.QuotationStatusRejected, models.QuotationStatusExpired, models.QuotationStatusArchived, "Archieved").
		Updates(map[string]any{
			"status": models.QuotationStatusExpired,
		})

	return res.RowsAffected, res.Error
}

type autoExpireTracker struct {
	running     atomic.Bool
	lastRunNano atomic.Int64
}

var autoExpireTrackers sync.Map

const autoExpireAsyncCooldown = 10 * time.Second

func getAutoExpireTracker(db *gorm.DB) *autoExpireTracker {
	if existing, ok := autoExpireTrackers.Load(db); ok {
		return existing.(*autoExpireTracker)
	}
	created := &autoExpireTracker{}
	actual, _ := autoExpireTrackers.LoadOrStore(db, created)
	return actual.(*autoExpireTracker)
}

// AutoExpireQuotationsAsync triggers AutoExpireQuotations in a fire-and-forget background goroutine
// guarded by an in-flight atomic lock and short cooldown so concurrent GET requests never block
// or contend on PostgreSQL row locks.
//
// Params:
//   - db: *gorm.DB active database handle.
func AutoExpireQuotationsAsync(db *gorm.DB) {
	if db == nil {
		return
	}
	tracker := getAutoExpireTracker(db)
	nowNano := time.Now().UnixNano()
	lastNano := tracker.lastRunNano.Load()
	if lastNano > 0 && nowNano-lastNano < int64(autoExpireAsyncCooldown) {
		return
	}
	if !tracker.running.CompareAndSwap(false, true) {
		return
	}

	go func() {
		defer tracker.running.Store(false)
		tracker.lastRunNano.Store(time.Now().UnixNano())
		bgCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = AutoExpireQuotations(bgCtx, db)
	}()
}

// applyEffectiveExpiredStatus updates a loaded quotation's Status to Expired in-memory
// when its validity_date has strictly elapsed prior to todayStr, matching AutoExpireQuotations rules.
//
// Params:
//   - q: *models.Quotation record to normalize in-memory.
//   - todayStr: string formatted YYYY-MM-DD current calendar date.
func applyEffectiveExpiredStatus(q *models.Quotation, todayStr string) {
	if q == nil || q.ValidityDate == nil || q.ValidityDate.IsZero() {
		return
	}
	if q.ValidityDate.Format("2006-01-02") >= todayStr {
		return
	}
	switch strings.ToLower(strings.TrimSpace(q.Status)) {
	case strings.ToLower(models.QuotationStatusRejected),
		strings.ToLower(models.QuotationStatusExpired),
		strings.ToLower(models.QuotationStatusArchived),
		"archieved":
		return
	}
	q.Status = models.QuotationStatusExpired
}

// AutoExpire performs lazy auto-expiration sweep on quotations whose validity dates have expired.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//
// Returns:
//   - int64: count of updated quotation rows.
//   - error: database error if any.
func (s *quotationServiceImpl) AutoExpire(ctx context.Context) (int64, error) {
	return AutoExpireQuotations(ctx, s.dbInstance.DB)
}

// AutoExpireAsync triggers a fire-and-forget background auto-expiration sweep without blocking the caller.
func (s *quotationServiceImpl) AutoExpireAsync() {
	if s.dbInstance == nil {
		return
	}
	AutoExpireQuotationsAsync(s.dbInstance.DB)
}

// GenerateQuotationNo computes the next automatic quotation number following BGS/QUO/YYYY/MM/XXXX
// where XXXX is calculated as the count of all quotations created within the same year + 1,
// regardless of existing quotation number format or status.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//
// Returns:
//   - string: generated unique quotation number.
//   - error: database execution error if any.
func (s *quotationServiceImpl) GenerateQuotationNo(ctx context.Context) (string, error) {
	return generateQuotationNo(ctx, s.dbInstance.DB, time.Now())
}

func generateQuotationNo(ctx context.Context, db *gorm.DB, now time.Time) (string, error) {
	startOfYear := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	endOfYear := time.Date(now.Year()+1, 1, 1, 0, 0, 0, 0, time.UTC)

	var count int64
	if err := db.WithContext(ctx).Unscoped().Model(&models.Quotation{}).
		Where("created_at >= ? AND created_at < ?", startOfYear, endOfYear).
		Count(&count).Error; err != nil {
		log.Printf("[ERROR] failed to count quotations for auto-numbering: %v", err)
		return "", fmt.Errorf("failed to count quotations for auto-numbering: %w", err)
	}

	seq := count + 1
	for {
		candidate := fmt.Sprintf("BGS/QUO/%04d/%02d/%04d", now.Year(), int(now.Month()), seq)
		var exists int64
		if err := db.WithContext(ctx).Unscoped().Model(&models.Quotation{}).
			Where("quotation_no = ?", candidate).
			Count(&exists).Error; err != nil {
			log.Printf("[ERROR] failed to verify quotation_no uniqueness: %v", err)
			return "", fmt.Errorf("failed to verify quotation_no uniqueness: %w", err)
		}
		if exists == 0 {
			return candidate, nil
		}
		seq++
	}
}

// preloadQuotationQuery attaches standard preload scopes for quotation routes and pricing items.
func preloadQuotationQuery(db *gorm.DB) *gorm.DB {
	return db.
		Preload("Client", func(tx *gorm.DB) *gorm.DB {
			return tx.Unscoped()
		}).
		Preload("Routes", func(tx *gorm.DB) *gorm.DB {
			return tx.Order("sort_order ASC, route_id ASC")
		}).
		Preload("Routes.PricingItems", func(tx *gorm.DB) *gorm.DB {
			return tx.Order("sort_order ASC, item_id ASC")
		})
}

// List queries quotations with optional search filters, client filtering, and pagination.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - filter: models.QuotationFilter containing pagination and criteria filters.
//
// Returns:
//   - *models.QuotationPagination: paginated quotation records and metadata.
//   - error: database query error if any.
// buildQuotationLocSQLiteCond builds a SQLite-compatible condition mirroring the PostgreSQL
// is_quotation_location_match(route_loc, filter_loc) stored function (one-way region expansion).
func buildQuotationLocSQLiteCond(col, rawFilter string) (string, []any) {
	f := strings.ToLower(strings.TrimSpace(rawFilter))
	if f == "" {
		return "1 = 1", nil
	}
	conds := []string{fmt.Sprintf("LOWER(%s) LIKE ?", col)}
	args := []any{"%" + f + "%"}

	regionMembers := map[string][]string{
		"jabodetabek": {
			"jakarta", "dki jakarta", "jakarta pusat", "jakarta utara", "jakarta barat", "jakarta selatan", "jakarta timur",
			"bogor", "kota bogor", "kabupaten bogor",
			"depok", "kota depok",
			"tangerang", "kota tangerang", "kabupaten tangerang", "tangerang selatan", "tangsel",
			"bekasi", "kota bekasi", "kabupaten bekasi",
			"jabodetabek", "jadetabek", "jabotabek",
		},
		"jadetabek": {
			"jakarta", "dki jakarta", "jakarta pusat", "jakarta utara", "jakarta barat", "jakarta selatan", "jakarta timur",
			"depok", "kota depok",
			"tangerang", "kota tangerang", "kabupaten tangerang", "tangerang selatan", "tangsel",
			"bekasi", "kota bekasi", "kabupaten bekasi",
			"jadetabek",
		},
		"jabotabek": {
			"jakarta", "dki jakarta", "jakarta pusat", "jakarta utara", "jakarta barat", "jakarta selatan", "jakarta timur",
			"bogor", "kota bogor", "kabupaten bogor",
			"tangerang", "kota tangerang", "kabupaten tangerang", "tangerang selatan", "tangsel",
			"bekasi", "kota bekasi", "kabupaten bekasi",
			"jabotabek",
		},
	}

	for region, members := range regionMembers {
		for _, m := range members {
			if m == f || (len(f) >= 4 && strings.HasPrefix(m, f)) {
				conds = append(conds, fmt.Sprintf("LOWER(%s) LIKE ?", col))
				args = append(args, "%"+region+"%")
				break
			}
		}
	}

	return "(" + strings.Join(conds, " OR ") + ")", args
}

func (s *quotationServiceImpl) List(ctx context.Context, filter models.QuotationFilter) (*models.QuotationPagination, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Fire-and-forget background auto-expiration sweep (hit-and-run coroutine)
	s.AutoExpireAsync()

	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 {
		limit = 10
	} else if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit

	buildQuery := func(db *gorm.DB) *gorm.DB {
		q := db.Model(&models.Quotation{})
		if filter.Search != "" {
			term := "%" + strings.ToLower(strings.TrimSpace(filter.Search)) + "%"
			if db.Name() == "postgres" {
				q = q.Where("LOWER(quotation_no) LIKE ? OR LOWER(client_name) LIKE ? OR LOWER(array_to_string(commodity, ', ')) LIKE ? OR LOWER(remark) LIKE ?", term, term, term, term)
			} else {
				q = q.Where("LOWER(quotation_no) LIKE ? OR LOWER(client_name) LIKE ? OR LOWER(commodity) LIKE ? OR LOWER(remark) LIKE ?", term, term, term, term)
			}
		}
		clientID := filter.ClientID
		if clientID > 0 {
			q = q.Where("client_id = ?", clientID)
		}
		if filter.ShippingMethod != "" {
			q = q.Where("LOWER(shipping_method) = ?", strings.ToLower(strings.TrimSpace(filter.ShippingMethod)))
		}
		if filter.Shipment != "" {
			if st, ok := models.ParseShipmentType(filter.Shipment); ok {
				q = q.Where("shipment = ?", st)
			}
		}
		if filter.Commodity != "" {
			comm := strings.ToLower(strings.TrimSpace(filter.Commodity))
			if db.Name() == "postgres" {
				q = q.Where("EXISTS (SELECT 1 FROM unnest(commodity) AS c WHERE LOWER(BTRIM(c)) = ?)", comm)
			} else {
				q = q.Where("LOWER(commodity) LIKE ? OR LOWER(commodity) = ?", "%\""+comm+"\"%", comm)
			}
		}
		if len(filter.Status) > 0 {
			statuses := make([]string, 0, len(filter.Status))
			for _, st := range filter.Status {
				if trimmed := strings.ToLower(strings.TrimSpace(st)); trimmed != "" {
					statuses = append(statuses, trimmed)
				}
			}
			if len(statuses) > 0 {
				q = q.Where("LOWER(status) IN ?", statuses)
			}
		}
		orig := strings.TrimSpace(filter.OriginName)
		dest := strings.TrimSpace(filter.DestinationName)
		carrier := strings.TrimSpace(filter.CarrierCode)
		if orig != "" || dest != "" || carrier != "" {
			subConds := make([]string, 0, 5)
			subArgs := make([]any, 0, 6)
			subConds = append(subConds, "qr.quotation_id = quotations.quotation_id", "qr.deleted_at IS NULL")
			if db.Name() == "postgres" {
				// Use stored proc is_quotation_location_match(route_loc, filter_loc):
				// - One-way region expansion (route 'jabodetabek'/'jadetabek'/'jabotabek' matches filter 'jakarta', NOT reversed)
				// - Covers viseverse = true for origin/destination swap
				if orig != "" && dest != "" {
					subConds = append(subConds, "((is_quotation_location_match(qr.origin_name, ?) AND is_quotation_location_match(qr.destination_name, ?)) OR (qr.viseverse = TRUE AND is_quotation_location_match(qr.destination_name, ?) AND is_quotation_location_match(qr.origin_name, ?)))")
					subArgs = append(subArgs, orig, dest, orig, dest)
				} else if orig != "" {
					subConds = append(subConds, "(is_quotation_location_match(qr.origin_name, ?) OR (qr.viseverse = TRUE AND is_quotation_location_match(qr.destination_name, ?)))")
					subArgs = append(subArgs, orig, orig)
				} else if dest != "" {
					subConds = append(subConds, "(is_quotation_location_match(qr.destination_name, ?) OR (qr.viseverse = TRUE AND is_quotation_location_match(qr.origin_name, ?)))")
					subArgs = append(subArgs, dest, dest)
				}
			} else {
				// Non-postgres (SQLite unit tests) mirror of the exact same one-way regional + viseverse logic
				if orig != "" && dest != "" {
					oc, oa := buildQuotationLocSQLiteCond("qr.origin_name", orig)
					dc, da := buildQuotationLocSQLiteCond("qr.destination_name", dest)
					voc, voa := buildQuotationLocSQLiteCond("qr.destination_name", orig)
					vdc, vda := buildQuotationLocSQLiteCond("qr.origin_name", dest)
					subConds = append(subConds, fmt.Sprintf("((%s AND %s) OR (qr.viseverse = 1 AND %s AND %s))", oc, dc, voc, vdc))
					subArgs = append(subArgs, oa...)
					subArgs = append(subArgs, da...)
					subArgs = append(subArgs, voa...)
					subArgs = append(subArgs, vda...)
				} else if orig != "" {
					oc, oa := buildQuotationLocSQLiteCond("qr.origin_name", orig)
					voc, voa := buildQuotationLocSQLiteCond("qr.destination_name", orig)
					subConds = append(subConds, fmt.Sprintf("(%s OR (qr.viseverse = 1 AND %s))", oc, voc))
					subArgs = append(subArgs, oa...)
					subArgs = append(subArgs, voa...)
				} else if dest != "" {
					dc, da := buildQuotationLocSQLiteCond("qr.destination_name", dest)
					vdc, vda := buildQuotationLocSQLiteCond("qr.origin_name", dest)
					subConds = append(subConds, fmt.Sprintf("(%s OR (qr.viseverse = 1 AND %s))", dc, vdc))
					subArgs = append(subArgs, da...)
					subArgs = append(subArgs, vda...)
				}
			}
			if carrier != "" {
				subConds = append(subConds, "LOWER(TRIM(qr.carrier_code)) = ?")
				subArgs = append(subArgs, strings.ToLower(carrier))
			}
			q = q.Where("EXISTS (SELECT 1 FROM quotation_routes qr WHERE "+strings.Join(subConds, " AND ")+")", subArgs...)
		}
		return q
	}

	var total int64
	var items []models.Quotation
	var countErr, listErr error
	var wg sync.WaitGroup
	wg.Add(2)

	// Concurrently query total count and paginated items
	go func() {
		defer wg.Done()
		countQuery := buildQuery(s.dbInstance.DB.WithContext(ctx))
		countErr = countQuery.Count(&total).Error
	}()

	go func() {
		defer wg.Done()
		listQuery := buildQuery(s.dbInstance.DB.WithContext(ctx))
		listQuery = listQuery.Preload("Client", func(tx *gorm.DB) *gorm.DB {
			return tx.Unscoped().Select("client_id", "nama", "bill_to_name", "kurs")
		})

		sortCol := "quotation_id"
		sortOrder := "DESC"
		switch strings.ToLower(filter.SortBy) {
		case "quotation_no":
			sortCol = "quotation_no"
		case "client_name":
			sortCol = "client_name"
		case "created_at":
			sortCol = "created_at"
		case "validity_date":
			sortCol = "validity_date"
		}
		if strings.ToUpper(filter.SortOrder) == "ASC" {
			sortOrder = "ASC"
		}

		items = make([]models.Quotation, 0, limit)
		listErr = listQuery.Order(fmt.Sprintf("%s %s", sortCol, sortOrder)).
			Offset(offset).
			Limit(limit).
			Find(&items).Error
	}()

	wg.Wait()

	if countErr != nil {
		log.Printf("[ERROR] failed to count quotations: %v", countErr)
		return nil, fmt.Errorf("failed to count quotations: %w", countErr)
	}
	if listErr != nil {
		log.Printf("[ERROR] failed to list quotations: %v", listErr)
		return nil, fmt.Errorf("failed to list quotations: %w", listErr)
	}

	todayStr := time.Now().Format("2006-01-02")
	for i := range items {
		applyEffectiveExpiredStatus(&items[i], todayStr)
	}

	return &models.QuotationPagination{
		Total: total,
		Page:  page,
		Limit: limit,
		Data:  items,
	}, nil
}

// GetByID retrieves a single quotation along with its routes and pricing items by ID.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - id: uint quotation primary key.
//
// Returns:
//   - *models.Quotation: loaded quotation record.
//   - error: ErrQuotationNotFound if not present, or database query error.
func (s *quotationServiceImpl) GetByID(ctx context.Context, id uint) (*models.Quotation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Fire-and-forget background auto-expiration sweep (hit-and-run coroutine)
	s.AutoExpireAsync()

	var q models.Quotation
	err := preloadQuotationQuery(s.dbInstance.DB.WithContext(ctx)).
		First(&q, "quotation_id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrQuotationNotFound
		}
		log.Printf("[ERROR] failed to get quotation by id: %v", err)
		return nil, fmt.Errorf("failed to get quotation by id: %w", err)
	}

	applyEffectiveExpiredStatus(&q, time.Now().Format("2006-01-02"))
	return &q, nil
}

// GetByQuotationNo retrieves a quotation by its unique quotation number.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - quotationNo: string unique quotation number.
//
// Returns:
//   - *models.Quotation: loaded quotation record.
//   - error: ErrQuotationNotFound if not present, or database query error.
func (s *quotationServiceImpl) GetByQuotationNo(ctx context.Context, quotationNo string) (*models.Quotation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Fire-and-forget background auto-expiration sweep (hit-and-run coroutine)
	s.AutoExpireAsync()

	var q models.Quotation
	err := preloadQuotationQuery(s.dbInstance.DB.WithContext(ctx)).
		First(&q, "quotation_no = ?", strings.TrimSpace(quotationNo)).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrQuotationNotFound
		}
		log.Printf("[ERROR] failed to get quotation by no: %v", err)
		return nil, fmt.Errorf("failed to get quotation by no: %w", err)
	}

	applyEffectiveExpiredStatus(&q, time.Now().Format("2006-01-02"))
	return &q, nil
}

// ValidateQuotationRoutesAndItems verifies route uniqueness and validates route types and pricing item rules.
func ValidateQuotationRoutesAndItems(routes []models.QuotationRoute) error {
	return validateQuotationRoutesAndItems(routes)
}

// validateQuotationRoutesAndItems verifies route uniqueness and validates route types and pricing item rules.
func validateQuotationRoutesAndItems(routes []models.QuotationRoute) error {
	seenRoutes := make(map[string]bool)
	for i := range routes {
		routes[i].Normalize()
		r := &routes[i]
		rName := strings.TrimSpace(r.RouteName)
		cCode := strings.TrimSpace(r.CarrierCode)
		key := fmt.Sprintf("%s|%s", strings.ToLower(rName), strings.ToLower(cCode))
		if seenRoutes[key] {
			log.Printf("[ERROR] %v: duplicate route '%s' with carrier '%s'", ErrInvalidQuotationData, rName, cCode)
			return fmt.Errorf("%w: duplicate route '%s' with carrier '%s'", ErrInvalidQuotationData, rName, cCode)
		}
		seenRoutes[key] = true

		if r.RouteType != "" && !models.IsValidRouteType(r.RouteType) {
			log.Printf("[ERROR] %v: invalid route_type '%s'", ErrInvalidQuotationData, r.RouteType)
			return fmt.Errorf("%w: invalid route_type '%s'", ErrInvalidQuotationData, r.RouteType)
		}
		if (r.RouteType == models.RouteExport || r.RouteType == models.RouteImport) && r.Viseverse {
			log.Printf("[ERROR] %v: route '%s' with route_type '%s' cannot have viseverse=true", ErrInvalidQuotationData, rName, r.RouteType)
			return fmt.Errorf("%w: route '%s' with route_type '%s' cannot have viseverse=true", ErrInvalidQuotationData, rName, r.RouteType)
		}

		if strings.TrimSpace(r.OriginName) == "" && strings.TrimSpace(r.OriginPostCode) == "" {
			log.Printf("[ERROR] %v: route '%s' must have either OriginName or OriginPostCode", ErrInvalidQuotationData, rName)
			return fmt.Errorf("%w: route '%s' must have either OriginName or OriginPostCode", ErrInvalidQuotationData, rName)
		}
		if strings.TrimSpace(r.DestinationName) == "" && strings.TrimSpace(r.DestPostCode) == "" {
			log.Printf("[ERROR] %v: route '%s' must have either DestinationName or DestPostCode", ErrInvalidQuotationData, rName)
			return fmt.Errorf("%w: route '%s' must have either DestinationName or DestPostCode", ErrInvalidQuotationData, rName)
		}

		hasPerBaseMatrix := false
		hasBaseChargeName := false
		for _, item := range r.PricingItems {
			cNameLower := strings.ToLower(strings.TrimSpace(item.ChargeName))
			if item.ChargeMatrix == models.ChargeMatrixPercentageBase || item.ChargeMatrix == models.ChargeMatrixPerHolidayBase || item.ChargeMatrix == models.ChargeMatrixProgressiveValPerBase {
				hasPerBaseMatrix = true
			}
			if strings.Contains(cNameLower, "base charge") || strings.Contains(cNameLower, "base price") || cNameLower == "charge" || strings.Contains(cNameLower, "base") {
				hasBaseChargeName = true
			}

			if item.ChargeDenom == models.ChargeDenomPercent {
				if item.RateAmount == nil || *item.RateAmount <= 0 || *item.RateAmount > 100 {
					log.Printf("[ERROR] %v: rate_amount must be greater than 0 and less than or equal to 100 when charge_denom is Percent", ErrInvalidQuotationData)
					return fmt.Errorf("%w: rate_amount must be greater than 0 and less than or equal to 100 when charge_denom is Percent", ErrInvalidQuotationData)
				}
			}
			if item.ChargeMatrix == models.ChargeMatrixPercentageBase || item.ChargeMatrix == models.ChargeMatrixPerVaulting || item.ChargeMatrix == models.ChargeMatrixPerHolidayBase || item.ChargeMatrix == models.ChargeMatrixProgressiveValPerBase {
				if item.ChargeDenom != models.ChargeDenomPercent {
					log.Printf("[ERROR] %v: charge matrix '%s' requires charge_denom to be 'Percent'", ErrInvalidQuotationData, item.ChargeMatrix)
					return fmt.Errorf("%w: charge matrix '%s' requires charge_denom to be 'Percent'", ErrInvalidQuotationData, item.ChargeMatrix)
				}
			}
			if item.ChargeMatrix == models.ChargeMatrixPerExcessWeight {
				if item.ChargeDenom != models.ChargeDenomUSD && item.ChargeDenom != models.ChargeDenomIDR {
					log.Printf("[ERROR] %v: charge matrix 'per_excess_weight' requires charge_denom to be 'USD' or 'IDR'", ErrInvalidQuotationData)
					return fmt.Errorf("%w: charge matrix 'per_excess_weight' requires charge_denom to be 'USD' or 'IDR'", ErrInvalidQuotationData)
				}
			}
			if item.ChargeDenom != "" && !models.IsValidChargeDenom(item.ChargeDenom) {
				log.Printf("[ERROR] %v: invalid charge_denom '%s'", ErrInvalidQuotationData, item.ChargeDenom)
				return fmt.Errorf("%w: invalid charge_denom '%s'", ErrInvalidQuotationData, item.ChargeDenom)
			}
			if item.ChargeMatrix != "" && !models.IsValidChargeMatrix(item.ChargeMatrix) {
				log.Printf("[ERROR] %v: invalid charge_matrix '%s'", ErrInvalidQuotationData, item.ChargeMatrix)
				return fmt.Errorf("%w: invalid charge_matrix '%s'", ErrInvalidQuotationData, item.ChargeMatrix)
			}
			if item.ChargeMatrix == models.ChargeMatrixPerAdditionalKg {
				if item.MaxValueTier != nil && *item.MaxValueTier > 0 {
					log.Printf("[ERROR] %v: charge matrix 'per_additional_kg' only supports progressive min_value_tier, max_value_tier is not allowed", ErrInvalidQuotationData)
					return fmt.Errorf("%w: charge matrix 'per_additional_kg' only supports progressive min_value_tier, max_value_tier is not allowed", ErrInvalidQuotationData)
				}
			} else if !item.ChargeMatrix.SupportsTiering() {
				hasMin := item.MinValueTier != nil && *item.MinValueTier > 0
				hasMax := item.MaxValueTier != nil && *item.MaxValueTier > 0
				if hasMin || hasMax {
					log.Printf("[ERROR] %v: tiering (min_value_tier/max_value_tier) is only allowed for charge matrix 'per_kg' and 'per_value', got '%s'", ErrInvalidQuotationData, item.ChargeMatrix)
					return fmt.Errorf("%w: tiering (min_value_tier/max_value_tier) is only allowed for charge matrix 'per_kg' and 'per_value', got '%s'", ErrInvalidQuotationData, item.ChargeMatrix)
				}
			} else if item.ChargeMatrix == models.ChargeMatrixProgressiveValPerBase {
				// progressive_val_per_base: min_value_tier is base threshold (limit) and max_value_tier is block interval / tolerance,
				// so min_value_tier can validly be greater than max_value_tier.
			} else if item.MinValueTier != nil && item.MaxValueTier != nil && *item.MaxValueTier > 0 && *item.MinValueTier > *item.MaxValueTier {
				log.Printf("[ERROR] %v: min_value_tier cannot be greater than max_value_tier", ErrInvalidQuotationData)
				return fmt.Errorf("%w: min_value_tier cannot be greater than max_value_tier", ErrInvalidQuotationData)
			}
		}

		if hasPerBaseMatrix && !hasBaseChargeName {
			log.Printf("[ERROR] %v: route '%s' with 'per_base' matrix must have a pricing item with Charge Name 'Base Charge'", ErrInvalidQuotationData, rName)
			return fmt.Errorf("%w: route '%s' with 'per_base' matrix must have a pricing item with Charge Name 'Base Charge'", ErrInvalidQuotationData, rName)
		}
	}
	return nil
}

// areRoutesModified checks whether incoming routes/pricing items differ from existing routes/pricing items.
func areRoutesModified(existing []models.QuotationRoute, incoming []models.QuotationRoute) bool {
	if len(existing) != len(incoming) {
		return true
	}
	existingMap := make(map[uint]models.QuotationRoute, len(existing))
	for _, er := range existing {
		existingMap[er.RouteID] = er
	}

	for i := range incoming {
		inc := incoming[i]
		inc.Normalize()
		targetRouteID := inc.RouteID
		if targetRouteID == 0 && i < len(existing) {
			targetRouteID = existing[i].RouteID
		}
		ex, exists := existingMap[targetRouteID]
		if !exists {
			return true
		}
		exNorm := ex
		exNorm.Normalize()

		if strings.TrimSpace(inc.RouteName) != strings.TrimSpace(exNorm.RouteName) ||
			strings.TrimSpace(inc.CarrierCode) != strings.TrimSpace(exNorm.CarrierCode) ||
			inc.RouteType != exNorm.RouteType ||
			strings.TrimSpace(inc.OriginName) != strings.TrimSpace(exNorm.OriginName) ||
			strings.TrimSpace(inc.DestinationName) != strings.TrimSpace(exNorm.DestinationName) ||
			strings.TrimSpace(inc.OriginPostCode) != strings.TrimSpace(exNorm.OriginPostCode) ||
			strings.TrimSpace(inc.DestPostCode) != strings.TrimSpace(exNorm.DestPostCode) ||
			inc.Viseverse != exNorm.Viseverse {
			return true
		}

		if len(inc.PricingItems) != len(ex.PricingItems) {
			return true
		}

		exItemMap := make(map[uint]models.QuotationPricingItem, len(ex.PricingItems))
		for _, pi := range ex.PricingItems {
			exItemMap[pi.ItemID] = pi
		}

		for j := range inc.PricingItems {
			incPI := inc.PricingItems[j]
			targetItemID := incPI.ItemID
			if targetItemID == 0 && j < len(ex.PricingItems) {
				targetItemID = ex.PricingItems[j].ItemID
			}
			exPI, itemExists := exItemMap[targetItemID]
			if !itemExists {
				return true
			}
			if strings.TrimSpace(incPI.ChargeName) != strings.TrimSpace(exPI.ChargeName) ||
				incPI.ChargeDenom != exPI.ChargeDenom ||
				incPI.ChargeMatrix != exPI.ChargeMatrix {
				return true
			}
			// Value-based comparison for *VatType (pointer)
			if (incPI.IsIncludeVAT == nil) != (exPI.IsIncludeVAT == nil) {
				return true
			}
			if incPI.IsIncludeVAT != nil && exPI.IsIncludeVAT != nil && *incPI.IsIncludeVAT != *exPI.IsIncludeVAT {
				return true
			}
			if (incPI.RateAmount == nil) != (exPI.RateAmount == nil) {
				return true
			}
			if incPI.RateAmount != nil && exPI.RateAmount != nil && math.Abs(*incPI.RateAmount-*exPI.RateAmount) > 0.0001 {
				return true
			}
			if (incPI.MinValueTier == nil) != (exPI.MinValueTier == nil) {
				return true
			}
			if incPI.MinValueTier != nil && exPI.MinValueTier != nil && math.Abs(*incPI.MinValueTier-*exPI.MinValueTier) > 0.01 {
				return true
			}
			if (incPI.MaxValueTier == nil) != (exPI.MaxValueTier == nil) {
				return true
			}
			if incPI.MaxValueTier != nil && exPI.MaxValueTier != nil && math.Abs(*incPI.MaxValueTier-*exPI.MaxValueTier) > 0.01 {
				return true
			}
		}
	}
	return false
}

// Create inserts a new quotation along with nested routes and pricing items in a single transaction.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - q: *models.Quotation quotation instance to create.
//
// Returns:
//   - error: ErrQuotationNoTaken on duplicate, or database error.
func (s *quotationServiceImpl) Create(ctx context.Context, q *models.Quotation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if q == nil {
		return ErrInvalidQuotationData
	}
	q.Commodity = models.NormalizeStringArray(q.Commodity)
	if models.IsArchivedQuotationStatus(q.Status) {
		log.Printf("[ERROR] %v: quotation cannot be created with 'Archived' status; can only transition from 'Expired'", ErrQuotationStatusTransition)
		return fmt.Errorf("%w: quotation cannot be created with 'Archived' status; can only transition from 'Expired'", ErrQuotationStatusTransition)
	}

	return s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q.QuotationNo = strings.TrimSpace(q.QuotationNo)
		if q.QuotationNo == "" {
			autoNo, err := generateQuotationNo(ctx, tx, time.Now())
			if err != nil {
				return err
			}
			q.QuotationNo = autoNo
		}

		// 1. Verify (quotation_no, client_id) uniqueness
		var count int64
		uq := tx.Model(&models.Quotation{}).Where("quotation_no = ?", q.QuotationNo)
		if q.ClientID != nil {
			uq = uq.Where("client_id = ?", *q.ClientID)
		} else {
			uq = uq.Where("client_id IS NULL")
		}
		if err := uq.Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrQuotationNoTaken
		}

		// 2. Validate Client association if ClientID provided
		if q.ClientID != nil && *q.ClientID > 0 {
			var client models.Client
			if err := tx.First(&client, "client_id = ?", *q.ClientID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					log.Printf("[ERROR] %v: client_id %d does not exist", ErrInvalidQuotationData, *q.ClientID)
					return fmt.Errorf("%w: client_id %d does not exist", ErrInvalidQuotationData, *q.ClientID)
				}
				return err
			}
			if strings.TrimSpace(q.ClientName) == "" {
				q.ClientName = client.Nama
			}
		}

		if q.Status == "" {
			q.Status = "Draft"
		}
		if strings.EqualFold(strings.TrimSpace(q.Status), models.QuotationStatusAccepted) && q.AcceptedDate == nil {
			now := time.Now()
			q.AcceptedDate = &now
		}

		// Validate unique route_name + carrier_code and route/pricing rules within this quotation
		if len(q.Routes) > 0 {
			if err := validateQuotationRoutesAndItems(q.Routes); err != nil {
				return err
			}
		}

		// 3. Create Quotation header and cascade routes/pricing items
		if err := tx.Create(q).Error; err != nil {
			log.Printf("[ERROR] failed to create quotation: %v", err)
			return fmt.Errorf("failed to create quotation: %w", err)
		}

		return nil
	})
}

// Update modifies an existing quotation header, synchronizing nested routes and pricing items in a transaction.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - id: uint quotation primary key.
//   - q: *models.Quotation quotation values containing updates.
//   - modifiedBy: string actor username performing the change.
//
// Returns:
//   - *models.Quotation: reloaded updated quotation instance.
//   - error: ErrQuotationNotFound, ErrQuotationNoTaken, or database error.
func (s *quotationServiceImpl) Update(ctx context.Context, id uint, q *models.Quotation, modifiedBy string) (*models.Quotation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if q == nil {
		return nil, ErrInvalidQuotationData
	}

	var updated models.Quotation
	var warnings []string
	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing models.Quotation
		if err := tx.Preload("Routes.PricingItems").First(&existing, "quotation_id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrQuotationNotFound
			}
			return err
		}

		existingStatus := strings.TrimSpace(existing.Status)
		if existingStatus == "" {
			existingStatus = models.QuotationStatusDraft
		}

		targetStatus := existingStatus
		if q.Status != "" {
			targetStatus = strings.TrimSpace(q.Status)
			if strings.EqualFold(targetStatus, "archieved") {
				targetStatus = models.QuotationStatusArchived
			}
		}

		isQuoAdmin := IsQuotationAdminFromContext(ctx)

		if isQuoAdmin {
			// quotation:admin can change any status without restrictions
			// 1. kalau accepted turun status jadi draft atau issued: accepted_date nya jadi null
			if strings.EqualFold(existingStatus, models.QuotationStatusAccepted) && (models.IsDraftQuotationStatus(targetStatus) || models.IsIssuedQuotationStatus(targetStatus)) {
				existing.AcceptedDate = nil
				q.AcceptedDate = nil
				_ = tx.Model(&existing).Update("accepted_date", nil).Error
			}

			// 2. kalau jadi expired / archived: expired_date nya di update jadi saat itu
			if models.IsExpiredQuotationStatus(targetStatus) || models.IsArchivedQuotationStatus(targetStatus) {
				today := models.DateOnlyPtr(time.Now())
				existing.ValidityDate = today
				q.ValidityDate = today
			}

			// 3. kalau targetStatus jadi Accepted dan accepted_date nil: set saat itu
			if strings.EqualFold(targetStatus, models.QuotationStatusAccepted) && existing.AcceptedDate == nil {
				now := time.Now()
				existing.AcceptedDate = &now
			}

			existing.Status = targetStatus
		} else {
			// Normal users: strict lifecycle state machine validations
			// 1. When quotation status is Archived or Rejected, it is completely immutable
			if models.IsArchivedQuotationStatus(existingStatus) {
				log.Printf("[ERROR] %v: quotation with status 'Archived' is totally locked and cannot be modified or have its status changed", ErrQuotationLocked)
				return fmt.Errorf("%w: quotation with status 'Archived' is totally locked and cannot be modified or have its status changed", ErrQuotationLocked)
			}
			if strings.EqualFold(existingStatus, models.QuotationStatusRejected) {
				log.Printf("[ERROR] %v: quotation with status 'Rejected' is totally locked and cannot be modified or have its status changed", ErrQuotationLocked)
				return fmt.Errorf("%w: quotation with status 'Rejected' is totally locked and cannot be modified or have its status changed", ErrQuotationLocked)
			}

			// 2. Draft status: can only remain Draft or transition to Issued
			if models.IsDraftQuotationStatus(existingStatus) {
				if !models.IsDraftQuotationStatus(targetStatus) && !models.IsIssuedQuotationStatus(targetStatus) {
					log.Printf("[ERROR] %v: quotation in 'Draft' status can only transition to 'Issued' (got '%s')", ErrQuotationStatusTransition, targetStatus)
					return fmt.Errorf("%w: quotation in 'Draft' status can only transition to 'Issued' (got '%s')", ErrQuotationStatusTransition, targetStatus)
				}
			}

			// 3. Issued status: can only remain Issued or transition to Accepted or Rejected
			if models.IsIssuedQuotationStatus(existingStatus) {
				if !models.IsIssuedQuotationStatus(targetStatus) &&
					!strings.EqualFold(targetStatus, models.QuotationStatusAccepted) &&
					!strings.EqualFold(targetStatus, models.QuotationStatusRejected) {
					log.Printf("[ERROR] %v: quotation in 'Issued' status can only transition to 'Accepted' or 'Rejected' (got '%s')", ErrQuotationStatusTransition, targetStatus)
					return fmt.Errorf("%w: quotation in 'Issued' status can only transition to 'Accepted' or 'Rejected' (got '%s')", ErrQuotationStatusTransition, targetStatus)
				}
			}

			// 4. Accepted status: can only remain Accepted or transition to Expired
			if strings.EqualFold(existingStatus, models.QuotationStatusAccepted) {
				if !strings.EqualFold(targetStatus, models.QuotationStatusAccepted) && !models.IsExpiredQuotationStatus(targetStatus) {
					log.Printf("[ERROR] %v: quotation in 'Accepted' status can only transition to 'Expired' (got '%s')", ErrQuotationStatusTransition, targetStatus)
					return fmt.Errorf("%w: quotation in 'Accepted' status can only transition to 'Expired' (got '%s')", ErrQuotationStatusTransition, targetStatus)
				}
				// When manually expired, validity_date is forced to today
				if models.IsExpiredQuotationStatus(targetStatus) {
					today := models.DateOnlyPtr(time.Now())
					existing.ValidityDate = today
					q.ValidityDate = today
				}
			}

			// 5. When quotation status is Expired, it is completely immutable except transitioning to Archived
			if models.IsExpiredQuotationStatus(existingStatus) {
				if models.IsArchivedQuotationStatus(targetStatus) {
					existing.Status = models.QuotationStatusArchived
					if q.ModifiedBy != "" {
						existing.ModifiedBy = q.ModifiedBy
					}
					today := models.DateOnlyPtr(time.Now())
					existing.ValidityDate = today
					if err := tx.Model(&existing).Select("status", "validity_date", "modified_by", "updated_at").Updates(&existing).Error; err != nil {
						return err
					}
					updated = existing
					return nil
				}
				log.Printf("[ERROR] %v: quotation with status 'Expired' is totally locked and cannot be modified or have its status changed except to 'Archived'", ErrQuotationLocked)
				return fmt.Errorf("%w: quotation with status 'Expired' is totally locked and cannot be modified or have its status changed except to 'Archived'", ErrQuotationLocked)
			}

			// 6. For any other status, transitioning to Archived is not allowed (only from Expired)
			if models.IsArchivedQuotationStatus(targetStatus) {
				log.Printf("[ERROR] %v: quotation can only be archived from 'Expired' status (current status: '%s')", ErrQuotationStatusTransition, existingStatus)
				return fmt.Errorf("%w: quotation can only be archived from 'Expired' status (current status: '%s')", ErrQuotationStatusTransition, existingStatus)
			}

			existing.Status = targetStatus
		}

		// Check uniqueness if quotation_no or client_id changed
		newNo := strings.TrimSpace(q.QuotationNo)
		if newNo == "" {
			newNo = existing.QuotationNo
		}
		targetClientID := existing.ClientID
		if q.ClientID != nil {
			targetClientID = q.ClientID
		}

		clientChanged := false
		if (existing.ClientID == nil) != (targetClientID == nil) {
			clientChanged = true
		} else if existing.ClientID != nil && targetClientID != nil && *existing.ClientID != *targetClientID {
			clientChanged = true
		}

		if newNo != existing.QuotationNo || clientChanged {
			var count int64
			uq := tx.Model(&models.Quotation{}).Where("quotation_no = ? AND quotation_id != ?", newNo, id)
			if targetClientID != nil {
				uq = uq.Where("client_id = ?", *targetClientID)
			} else {
				uq = uq.Where("client_id IS NULL")
			}
			if err := uq.Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return ErrQuotationNoTaken
			}
			existing.QuotationNo = newNo
		}

		// Check client if changed or validate existing
		if q.ClientID != nil {
			if *q.ClientID > 0 {
				var client models.Client
				query := tx
				// If client has not changed, allow soft-deleted client (historical quotation record)
				if existing.ClientID != nil && *existing.ClientID == *q.ClientID {
					query = tx.Unscoped()
				}
				if err := query.First(&client, "client_id = ?", *q.ClientID).Error; err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						log.Printf("[ERROR] %v: client_id %d does not exist", ErrInvalidQuotationData, *q.ClientID)
						return fmt.Errorf("%w: client_id %d does not exist", ErrInvalidQuotationData, *q.ClientID)
					}
					return err
				}
				existing.ClientID = q.ClientID
				if strings.TrimSpace(q.ClientName) == "" {
					existing.ClientName = client.Nama
				} else {
					existing.ClientName = strings.TrimSpace(q.ClientName)
				}
			} else {
				existing.ClientID = nil
			}
		} else if strings.TrimSpace(q.ClientName) != "" {
			existing.ClientName = strings.TrimSpace(q.ClientName)
		}

		if q.ShippingMethod != "" {
			existing.ShippingMethod = strings.TrimSpace(q.ShippingMethod)
		}
		if q.Shipment != "" && models.IsValidShipmentType(q.Shipment) {
			existing.Shipment = q.Shipment
		}
		if len(q.Commodity) > 0 {
			existing.Commodity = models.NormalizeStringArray(q.Commodity)
		}
		if q.ClearValidityText {
			existing.QuotationValidity = ""
		} else if q.QuotationValidity != "" {
			existing.QuotationValidity = strings.TrimSpace(q.QuotationValidity)
		}

		if q.ClearValidityDate {
			existing.ValidityDate = nil
		} else if q.ValidityDate != nil {
			if q.ValidityDate.IsZero() {
				existing.ValidityDate = nil
			} else {
				existing.ValidityDate = q.ValidityDate
			}
		}

		if q.AcceptedDate != nil {
			existing.AcceptedDate = q.AcceptedDate
		}
		if q.Status != "" {
			newStatus := strings.TrimSpace(q.Status)
			if strings.EqualFold(newStatus, models.QuotationStatusAccepted) {
				if !strings.EqualFold(existing.Status, models.QuotationStatusAccepted) || existing.AcceptedDate == nil {
					now := time.Now()
					existing.AcceptedDate = &now
				}
			}
			existing.Status = newStatus
		}
		if isQuoAdmin && (models.IsDraftQuotationStatus(targetStatus) || models.IsIssuedQuotationStatus(targetStatus)) && strings.EqualFold(existingStatus, models.QuotationStatusAccepted) {
			existing.AcceptedDate = nil
			_ = tx.Model(&existing).Update("accepted_date", nil).Error
		}
		if q.ClearRemark {
			existing.Remark = ""
		} else if q.Remark != "" {
			existing.Remark = strings.TrimSpace(q.Remark)
		}
		existing.ModifiedBy = modifiedBy
		existing.UpdatedAt = time.Now()

		if err := tx.Save(&existing).Error; err != nil {
			log.Printf("[ERROR] failed to update quotation header: %v", err)
			return fmt.Errorf("failed to update quotation header: %w", err)
		}

		// If Routes are supplied in update
		if q.Routes != nil {
			if err := validateQuotationRoutesAndItems(q.Routes); err != nil {
				return err
			}

			// When existing status is Locked (Accepted, Rejected, Expired):
			// Route and pricing are totally locked. They cannot be added, deleted, or edited.
			if models.IsLockedQuotationStatus(existingStatus) {
				if len(existing.Routes) > 0 && areRoutesModified(existing.Routes, q.Routes) {
					// Only allow modifying routes if status is being explicitly reverted to Draft
					if !models.IsDraftQuotationStatus(targetStatus) {
						log.Printf("[ERROR] %v: route and pricing are totally locked when quotation status is '%s'", ErrQuotationLocked, existingStatus)
						return fmt.Errorf("%w: route and pricing are totally locked when quotation status is '%s'", ErrQuotationLocked, existingStatus)
					}
				} else {
					// If routes were unchanged or quotation has no previous routes, keep existing routes/pricing intact in DB
					goto headerOnlyUpdate
				}
			} else if models.IsIssuedQuotationStatus(existingStatus) && !models.IsDraftQuotationStatus(targetStatus) {
				// When status is Issued: only editing existing routes and pricing items is allowed.
				// Adding new routes/pricing or deleting existing routes/pricing is forbidden.
				if len(q.Routes) > len(existing.Routes) {
					log.Printf("[ERROR] %v: cannot add new routes to an issued quotation (only editing existing routes is allowed)", ErrInvalidQuotationData)
					return fmt.Errorf("%w: cannot add new routes to an issued quotation (only editing existing routes is allowed)", ErrInvalidQuotationData)
				}
				if len(q.Routes) < len(existing.Routes) {
					log.Printf("[ERROR] %v: cannot delete routes from an issued quotation (only editing existing routes is allowed)", ErrInvalidQuotationData)
					return fmt.Errorf("%w: cannot delete routes from an issued quotation (only editing existing routes is allowed)", ErrInvalidQuotationData)
				}

				existingRouteMap := make(map[uint]models.QuotationRoute, len(existing.Routes))
				for _, er := range existing.Routes {
					existingRouteMap[er.RouteID] = er
				}

				seenRoutes := make(map[uint]bool, len(q.Routes))
				for i := range q.Routes {
					r := &q.Routes[i]
					r.Normalize()
					targetRouteID := r.RouteID
					// Fallback to positional match if RouteID was not explicitly provided
					if targetRouteID == 0 {
						targetRouteID = existing.Routes[i].RouteID
						r.RouteID = targetRouteID
					}

					existingRoute, exists := existingRouteMap[targetRouteID]
					if !exists {
						log.Printf("[ERROR] %v: route with ID %d does not belong to this quotation", ErrInvalidQuotationData, targetRouteID)
						return fmt.Errorf("%w: route with ID %d does not belong to this quotation", ErrInvalidQuotationData, targetRouteID)
					}
					if seenRoutes[targetRouteID] {
						log.Printf("[ERROR] %v: duplicate route ID %d in update payload", ErrInvalidQuotationData, targetRouteID)
						return fmt.Errorf("%w: duplicate route ID %d in update payload", ErrInvalidQuotationData, targetRouteID)
					}
					seenRoutes[targetRouteID] = true

					// Check pricing items of this route
					if len(r.PricingItems) > len(existingRoute.PricingItems) {
						log.Printf("[ERROR] %v: cannot add new pricing items to route '%s' in an issued quotation (only editing existing items is allowed)", ErrInvalidQuotationData, r.RouteName)
						return fmt.Errorf("%w: cannot add new pricing items to route '%s' in an issued quotation (only editing existing items is allowed)", ErrInvalidQuotationData, r.RouteName)
					}
					if len(r.PricingItems) < len(existingRoute.PricingItems) {
						log.Printf("[ERROR] %v: cannot delete pricing items from route '%s' in an issued quotation (only editing existing items is allowed)", ErrInvalidQuotationData, r.RouteName)
						return fmt.Errorf("%w: cannot delete pricing items from route '%s' in an issued quotation (only editing existing items is allowed)", ErrInvalidQuotationData, r.RouteName)
					}

					existingItemMap := make(map[uint]models.QuotationPricingItem, len(existingRoute.PricingItems))
					for _, pi := range existingRoute.PricingItems {
						existingItemMap[pi.ItemID] = pi
					}

					seenItems := make(map[uint]bool, len(r.PricingItems))
					for j := range r.PricingItems {
						pi := &r.PricingItems[j]
						targetItemID := pi.ItemID
						if targetItemID == 0 {
							targetItemID = existingRoute.PricingItems[j].ItemID
							pi.ItemID = targetItemID
						}

						if _, itemExists := existingItemMap[targetItemID]; !itemExists {
							log.Printf("[ERROR] %v: pricing item with ID %d does not belong to route '%s'", ErrInvalidQuotationData, targetItemID, r.RouteName)
							return fmt.Errorf("%w: pricing item with ID %d does not belong to route '%s'", ErrInvalidQuotationData, targetItemID, r.RouteName)
						}
						if seenItems[targetItemID] {
							log.Printf("[ERROR] %v: duplicate pricing item ID %d in route '%s'", ErrInvalidQuotationData, targetItemID, r.RouteName)
							return fmt.Errorf("%w: duplicate pricing item ID %d in route '%s'", ErrInvalidQuotationData, targetItemID, r.RouteName)
						}
						seenItems[targetItemID] = true

						// Update pricing item in-place
						updateItemMap := map[string]any{
							"charge_name":    pi.ChargeName,
							"min_value_tier": pi.MinValueTier,
							"max_value_tier": pi.MaxValueTier,
							"rate_amount":    pi.RateAmount,
							"charge_denom":   pi.ChargeDenom,
							"charge_matrix":  pi.ChargeMatrix,
							"is_include_vat": pi.IsIncludeVAT,
							"sort_order":     pi.SortOrder,
							"updated_at":     time.Now(),
						}
						if err := tx.Model(&models.QuotationPricingItem{}).
							Where("item_id = ? AND route_id = ?", targetItemID, targetRouteID).
							Updates(updateItemMap).Error; err != nil {
							log.Printf("[ERROR] failed to update pricing item: %v", err)
							return fmt.Errorf("failed to update pricing item: %w", err)
						}
					}

					// Update route in-place
					updateRouteMap := map[string]any{
						"route_name":       r.RouteName,
						"carrier_code":     r.CarrierCode,
						"route_type":       r.RouteType,
						"origin_name":      r.OriginName,
						"destination_name": r.DestinationName,
						"origin_post_code": r.OriginPostCode,
						"dest_post_code":   r.DestPostCode,
						"viseverse":        r.Viseverse,
						"sort_order":       r.SortOrder,
						"updated_at":       time.Now(),
					}
					if err := tx.Model(&models.QuotationRoute{}).
						Where("route_id = ? AND quotation_id = ?", targetRouteID, id).
						Updates(updateRouteMap).Error; err != nil {
						log.Printf("[ERROR] failed to update route: %v", err)
						return fmt.Errorf("failed to update route: %w", err)
					}
				}
			} else {
				// In Draft status: diff/upsert in-place by route_id / item_id so existing IDs
				// (and FK links such as invoice_details.quotation_route_id) stay intact and
				// sequences do not jump on unchanged/edited rows.
				existingRouteMap := make(map[uint]models.QuotationRoute, len(existing.Routes))
				for _, er := range existing.Routes {
					existingRouteMap[er.RouteID] = er
				}

				keptRouteIDs := make(map[uint]bool, len(q.Routes))
				for i := range q.Routes {
					r := &q.Routes[i]
					r.Normalize()

					if existingRoute, exists := existingRouteMap[r.RouteID]; r.RouteID > 0 && exists {
						if keptRouteIDs[r.RouteID] {
							log.Printf("[ERROR] %v: duplicate route ID %d in update payload", ErrInvalidQuotationData, r.RouteID)
							return fmt.Errorf("%w: duplicate route ID %d in update payload", ErrInvalidQuotationData, r.RouteID)
						}
						keptRouteIDs[r.RouteID] = true

						updateRouteMap := map[string]any{
							"route_name":       r.RouteName,
							"carrier_code":     r.CarrierCode,
							"route_type":       r.RouteType,
							"origin_name":      r.OriginName,
							"destination_name": r.DestinationName,
							"origin_post_code": r.OriginPostCode,
							"dest_post_code":   r.DestPostCode,
							"viseverse":        r.Viseverse,
							"sort_order":       r.SortOrder,
							"updated_at":       time.Now(),
						}
						if err := tx.Model(&models.QuotationRoute{}).
							Where("route_id = ? AND quotation_id = ?", r.RouteID, id).
							Updates(updateRouteMap).Error; err != nil {
							log.Printf("[ERROR] failed to update route: %v", err)
							return fmt.Errorf("failed to update route: %w", err)
						}

						// Diff/upsert pricing items for this route
						existingItemMap := make(map[uint]models.QuotationPricingItem, len(existingRoute.PricingItems))
						for _, ei := range existingRoute.PricingItems {
							existingItemMap[ei.ItemID] = ei
						}

						keptItemIDs := make(map[uint]bool, len(r.PricingItems))
						for j := range r.PricingItems {
							pi := &r.PricingItems[j]
							if _, itemExists := existingItemMap[pi.ItemID]; pi.ItemID > 0 && itemExists {
								if keptItemIDs[pi.ItemID] {
									log.Printf("[ERROR] %v: duplicate pricing item ID %d in route '%s'", ErrInvalidQuotationData, pi.ItemID, r.RouteName)
									return fmt.Errorf("%w: duplicate pricing item ID %d in route '%s'", ErrInvalidQuotationData, pi.ItemID, r.RouteName)
								}
								keptItemIDs[pi.ItemID] = true

								updateItemMap := map[string]any{
									"charge_name":    pi.ChargeName,
									"min_value_tier": pi.MinValueTier,
									"max_value_tier": pi.MaxValueTier,
									"rate_amount":    pi.RateAmount,
									"charge_denom":   pi.ChargeDenom,
									"charge_matrix":  pi.ChargeMatrix,
									"is_include_vat": pi.IsIncludeVAT,
									"sort_order":     pi.SortOrder,
									"updated_at":     time.Now(),
								}
								if err := tx.Model(&models.QuotationPricingItem{}).
									Where("item_id = ? AND route_id = ?", pi.ItemID, r.RouteID).
									Updates(updateItemMap).Error; err != nil {
									log.Printf("[ERROR] failed to update pricing item: %v", err)
									return fmt.Errorf("failed to update pricing item: %w", err)
								}
							} else {
								pi.ItemID = 0
								pi.RouteID = r.RouteID
								if err := tx.Create(pi).Error; err != nil {
									log.Printf("[ERROR] failed to create pricing item: %v", err)
									return fmt.Errorf("failed to create pricing item: %w", err)
								}
								keptItemIDs[pi.ItemID] = true
							}
						}

						var removedItemIDs []uint
						for _, ei := range existingRoute.PricingItems {
							if !keptItemIDs[ei.ItemID] {
								removedItemIDs = append(removedItemIDs, ei.ItemID)
							}
						}
						if len(removedItemIDs) > 0 {
							if err := tx.Unscoped().
								Where("route_id = ? AND item_id IN ?", r.RouteID, removedItemIDs).
								Delete(&models.QuotationPricingItem{}).Error; err != nil {
								log.Printf("[ERROR] failed to delete removed pricing items: %v", err)
								return fmt.Errorf("failed to delete removed pricing items: %w", err)
							}
						}
					} else {
						// Insert new route and its pricing items
						r.RouteID = 0
						r.QuotationID = id
						for j := range r.PricingItems {
							r.PricingItems[j].ItemID = 0
							r.PricingItems[j].RouteID = 0
						}
						if err := tx.Create(r).Error; err != nil {
							log.Printf("[ERROR] failed to create quotation route: %v", err)
							return fmt.Errorf("failed to create quotation route: %w", err)
						}
					}
				}

				// Delete only routes that were removed from the payload AND are not referenced by invoice_details.
				var removedRouteIDs []uint
				for _, er := range existing.Routes {
					if !keptRouteIDs[er.RouteID] {
						removedRouteIDs = append(removedRouteIDs, er.RouteID)
					}
				}
				if len(removedRouteIDs) > 0 {
					var referencedIDs []uint
					if err := tx.Model(&models.InvoiceDetail{}).
						Distinct("quotation_route_id").
						Where("quotation_route_id IN ? AND deleted_at IS NULL", removedRouteIDs).
						Pluck("quotation_route_id", &referencedIDs).Error; err != nil {
						log.Printf("[ERROR] failed to check invoice references for removed routes: %v", err)
						return fmt.Errorf("failed to check invoice references for removed routes: %w", err)
					}

					referencedSet := make(map[uint]bool, len(referencedIDs))
					for _, rid := range referencedIDs {
						referencedSet[rid] = true
					}

					var deletableRouteIDs []uint
					for _, rid := range removedRouteIDs {
						if referencedSet[rid] {
							routeName := existingRouteMap[rid].RouteName
							msg := fmt.Sprintf("Route '%s' (ID %d) could not be deleted because it is still referenced by invoice details; kept intact.", routeName, rid)
							log.Printf("[WARN] %s", msg)
							warnings = append(warnings, msg)
							continue
						}
						deletableRouteIDs = append(deletableRouteIDs, rid)
					}

					if len(deletableRouteIDs) > 0 {
						if err := tx.Unscoped().
							Where("route_id IN ?", deletableRouteIDs).
							Delete(&models.QuotationPricingItem{}).Error; err != nil {
							log.Printf("[ERROR] failed to delete pricing items for removed routes: %v", err)
							return fmt.Errorf("failed to delete pricing items for removed routes: %w", err)
						}
						if err := tx.Unscoped().
							Where("quotation_id = ? AND route_id IN ?", id, deletableRouteIDs).
							Delete(&models.QuotationRoute{}).Error; err != nil {
							log.Printf("[ERROR] failed to delete removed quotation routes: %v", err)
							return fmt.Errorf("failed to delete removed quotation routes: %w", err)
						}
					}
				}
			}
		}

	headerOnlyUpdate:
		// Reload full updated object
		return preloadQuotationQuery(tx).First(&updated, "quotation_id = ?", id).Error
	})

	if err != nil {
		return nil, err
	}
	if len(warnings) > 0 {
		updated.Warnings = warnings
	}

	return &updated, nil
}

// Delete marks a quotation as deleted (soft delete) and cascades to its routes.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - id: uint quotation primary key.
//   - deletedBy: string actor username performing the deletion.
//
// Returns:
//   - error: ErrQuotationNotFound or database error.
func (s *quotationServiceImpl) Delete(ctx context.Context, id uint, deletedBy string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	return s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var q models.Quotation
		if err := tx.First(&q, "quotation_id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrQuotationNotFound
			}
			return err
		}

		// Only Draft status can be deleted unless caller is quotation:admin
		isQuoAdmin := IsQuotationAdminFromContext(ctx)
		if !isQuoAdmin && !models.IsDraftQuotationStatus(q.Status) {
			log.Printf("[ERROR] %v: quotation can only be deleted when in 'Draft' status (current status: '%s')", ErrQuotationLocked, q.Status)
			return fmt.Errorf("%w: quotation can only be deleted when in 'Draft' status (current status: '%s')", ErrQuotationLocked, q.Status)
		}

		// Audit tracker
		_ = tx.Model(&q).Update("modified_by", deletedBy).Error

		// Soft delete associated pricing items and routes
		var routes []models.QuotationRoute
		if err := tx.Where("quotation_id = ?", id).Find(&routes).Error; err == nil {
			for _, r := range routes {
				_ = tx.Where("route_id = ?", r.RouteID).Delete(&models.QuotationPricingItem{}).Error
			}
		}
		_ = tx.Where("quotation_id = ?", id).Delete(&models.QuotationRoute{}).Error

		// Soft delete quotation
		if err := tx.Delete(&q).Error; err != nil {
			log.Printf("[ERROR] failed to delete quotation: %v", err)
			return fmt.Errorf("failed to delete quotation: %w", err)
		}

		return nil
	})
}

// ListByClient queries all quotations associated with a specific client ID (1 to Many per client).
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - clientID: uint client primary key.
//
// Returns:
//   - []models.Quotation: list of quotations belonging to the client.
//   - error: database query error if any.
func (s *quotationServiceImpl) ListByClient(ctx context.Context, clientID uint) ([]models.Quotation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Fire-and-forget background auto-expiration sweep (hit-and-run coroutine)
	s.AutoExpireAsync()

	items := make([]models.Quotation, 0, 16)
	err := preloadQuotationQuery(s.dbInstance.DB.WithContext(ctx)).
		Where("client_id = ?", clientID).
		Order("quotation_id DESC").
		Find(&items).Error
	if err != nil {
		log.Printf("[ERROR] failed to query client quotations: %v", err)
		return nil, fmt.Errorf("failed to query client quotations: %w", err)
	}

	todayStr := time.Now().Format("2006-01-02")
	for i := range items {
		applyEffectiveExpiredStatus(&items[i], todayStr)
	}

	return items, nil
}

type parsedQuotationPayload struct {
	ClientName        string                        `json:"client_name"`
	QuotationNo       string                        `json:"quotation_no"`
	ShippingMethod    string                        `json:"shipping_method"`
	Shipment          string                        `json:"shipment"`
	Commodity         string                        `json:"commodity"`
	QuotationValidity string                        `json:"quotation_validity"`
	ValidityDate      string                        `json:"validity_date"`
	Routes            []parsedQuotationRoutePayload `json:"routes"`
}

type parsedQuotationRoutePayload struct {
	RouteName       string                              `json:"route_name"`
	CarrierCode     string                              `json:"carrier_code"`
	RouteType       models.RouteType                    `json:"route_type"`
	OriginName      string                              `json:"origin_name"`
	DestinationName string                              `json:"destination_name"`
	OriginPostCode  string                              `json:"origin_post_code"`
	DestPostCode    string                              `json:"dest_post_code"`
	Viseverse       bool                                `json:"viseverse"`
	OriginCode      string                              `json:"origin_code,omitempty"`
	DestinationCode string                              `json:"destination_code,omitempty"`
	SortOrder       int                                 `json:"sort_order"`
	PricingItems    []parsedQuotationPricingItemPayload `json:"pricing_items"`
}

type parsedQuotationPricingItemPayload struct {
	ChargeName   string              `json:"charge_name"`
	MinValueTier *float64            `json:"min_value_tier"`
	MaxValueTier *float64            `json:"max_value_tier"`
	RateAmount   *float64            `json:"rate_amount"`
	ChargeDenom  models.ChargeDenom  `json:"charge_denom"`
	ChargeMatrix models.ChargeMatrix `json:"charge_matrix"`
	IsIncludeVAT *models.VatType     `json:"is_include_vat"`
	SortOrder    int                 `json:"sort_order"`
	// Deprecated / legacy parse fields
	ChargeCategory string   `json:"charge_category,omitempty"`
	ChargeVariable string   `json:"charge_variable,omitempty"`
	IsPercentage   bool     `json:"is_percentage,omitempty"`
	Currency       *string  `json:"currency,omitempty"`
	RateFormula    string   `json:"rate_formula,omitempty"`
	MinWeight      *float64 `json:"min_weight,omitempty"`
	MaxWeight      *float64 `json:"max_weight,omitempty"`
}

// FindPythonInterpreter searches for available python executable in environment or host.
func FindPythonInterpreter() string {
	if bin := os.Getenv("PYTHON_BIN"); bin != "" {
		if path, err := exec.LookPath(bin); err == nil {
			return path
		}
		if _, err := os.Stat(bin); err == nil {
			return bin
		}
	}
	candidates := []string{
		"/Users/xicond/Workspace/www/logistic_bgs/python/venv/bin/python",
		"../python/venv/bin/python",
		"python/venv/bin/python",
		"../../python/venv/bin/python",
		"/usr/bin/python3",
		"/usr/local/bin/python3",
		"python3",
		"python",
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if path, err := exec.LookPath(c); err == nil {
			return path
		}
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return "python3"
}

// FindParserScript searches for quotation extraction python script file path.
func FindParserScript() string {
	if script := os.Getenv("QUOTATION_PARSER_SCRIPT"); script != "" {
		if _, err := os.Stat(script); err == nil {
			return script
		}
	}
	candidates := []string{
		"/workspace/python/parse_quotation.py",
		"/app/python/parse_quotation.py",
		"/Users/xicond/Workspace/www/logistic_bgs/python/parse_quotation.py",
		"../python/parse_quotation.py",
		"python/parse_quotation.py",
		"../../python/parse_quotation.py",
		"parse_quotation.py",
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return "parse_quotation.py"
}

// SaveQuotationFromRawJSON parses raw JSON emitted by the quotation parser and writes the quotation into the database within a transaction.
func (s *quotationServiceImpl) SaveQuotationFromRawJSON(ctx context.Context, rawJSON []byte, clientID *uint, createdBy string) (*models.Quotation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var payload parsedQuotationPayload
	if err := json.Unmarshal(rawJSON, &payload); err != nil {
		log.Printf("[ERROR] failed to decode python parser JSON output: %v", err)
		return nil, fmt.Errorf("failed to decode python parser JSON output: %w", err)
	}

	if payload.QuotationNo == "" {
		log.Printf("[ERROR] %v: parser could not extract quotation_no", ErrInvalidQuotationData)
		return nil, fmt.Errorf("%w: parser could not extract quotation_no", ErrInvalidQuotationData)
	}

	var finalQuotation models.Quotation
	err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. Resolve Client
		var targetClientID *uint
		var clientName = strings.TrimSpace(payload.ClientName)

		if clientID != nil && *clientID > 0 {
			var c models.Client
			if err := tx.First(&c, "client_id = ?", *clientID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					log.Printf("[ERROR] %v: client_id %d does not exist", ErrInvalidQuotationData, *clientID)
					return fmt.Errorf("%w: client_id %d does not exist", ErrInvalidQuotationData, *clientID)
				}
				return err
			}
			targetClientID = &c.ClientID
			if clientName == "" {
				clientName = c.Nama
			}
		} else if clientName != "" {
			// Find existing client by name or create
			var c models.Client
			if err := tx.Where("LOWER(nama) = LOWER(?)", clientName).First(&c).Error; err == nil {
				targetClientID = &c.ClientID
				clientName = c.Nama
			} else if errors.Is(err, gorm.ErrRecordNotFound) {
				// Auto-create client
				newClient := models.Client{
					Nama:       clientName,
					Alamat:     "-",
					Kurs:       models.KursKMK,
					ModifiedBy: createdBy,
				}
				if err := tx.Create(&newClient).Error; err == nil {
					targetClientID = &newClient.ClientID
				}
			}
		}

		if clientName == "" {
			clientName = "Unknown Client"
		}

		// 2. Check if existing quotation exists for quotation_no (hard delete previous instance and associations on re-import)
		var existingIDs []uint
		tx.Unscoped().Model(&models.Quotation{}).Where("quotation_no = ?", payload.QuotationNo).Pluck("quotation_id", &existingIDs)
		if len(existingIDs) > 0 {
			_ = tx.Unscoped().Exec("DELETE FROM quotation_pricing_items WHERE route_id IN (SELECT route_id FROM quotation_routes WHERE quotation_id IN (?))", existingIDs).Error
			_ = tx.Unscoped().Exec("DELETE FROM quotation_routes WHERE quotation_id IN (?)", existingIDs).Error
			_ = tx.Unscoped().Exec("DELETE FROM quotations WHERE quotation_id IN (?)", existingIDs).Error
		}

		// 3. Assemble new Quotation model
		var validityDate *models.DateOnly
		if payload.ValidityDate != "" {
			if d, err := models.ParseDateOnly(payload.ValidityDate); err == nil {
				validityDate = d
			}
		}

		seenRoutes := make(map[string]bool)
		routes := make([]models.QuotationRoute, 0, len(payload.Routes))
		for _, r := range payload.Routes {
			rName := strings.TrimSpace(r.RouteName)
			cCode := strings.TrimSpace(r.CarrierCode)
			key := fmt.Sprintf("%s|%s", strings.ToLower(rName), strings.ToLower(cCode))
			if seenRoutes[key] {
				continue // deduplicate duplicate route + carrier in parsed output
			}
			seenRoutes[key] = true

			rType := r.RouteType
			if rType == "" {
				lowerNo := strings.ToLower(payload.QuotationNo)
				lowerMethod := strings.ToLower(payload.ShippingMethod)
				if strings.Contains(lowerNo, "dom") || strings.Contains(lowerMethod, "domestic") {
					rType = models.RouteDomestic
				} else if strings.Contains(lowerNo, "ex") || strings.Contains(lowerMethod, "international") || strings.Contains(lowerMethod, "export") {
					rType = models.RouteExport
				} else {
					rType = models.RouteDomestic
				}
			}
			orig := strings.TrimSpace(r.OriginName)
			if orig == "" {
				orig = strings.TrimSpace(r.OriginCode)
			}
			dest := strings.TrimSpace(r.DestinationName)
			if dest == "" {
				dest = strings.TrimSpace(r.DestinationCode)
			}

			pItems := make([]models.QuotationPricingItem, 0, len(r.PricingItems))
			for sOrder, pi := range r.PricingItems {
				cName := strings.TrimSpace(pi.ChargeName)
				if cName == "" {
					if pi.ChargeCategory != "" || pi.ChargeVariable != "" {
						cName = strings.TrimSpace(fmt.Sprintf("%s %s", pi.ChargeCategory, pi.ChargeVariable))
					}
				}
				if cName == "" {
					cName = fmt.Sprintf("Charge Item %d", sOrder+1)
				}

				minVal := pi.MinValueTier
				if minVal == nil {
					minVal = pi.MinWeight
				}
				maxVal := pi.MaxValueTier
				if maxVal == nil {
					maxVal = pi.MaxWeight
				}

				isPct := pi.ChargeDenom == models.ChargeDenomPercent || pi.IsPercentage
				if !isPct && strings.EqualFold(pi.RateFormula, "percentage") {
					isPct = true
				}

				cDenom := pi.ChargeDenom
				if cDenom == "" {
					if isPct {
						cDenom = models.ChargeDenomPercent
					} else if pi.Currency != nil && strings.EqualFold(*pi.Currency, "IDR") {
						cDenom = models.ChargeDenomIDR
					} else {
						cDenom = models.ChargeDenomUSD
					}
				}

				cMatrix := pi.ChargeMatrix
				if cMatrix == "" {
					if cDenom == models.ChargeDenomPercent {
						cMatrix = models.ChargeMatrixPerValue
					} else {
						cMatrix = models.ChargeMatrixPerShipment
					}
				}

				if cMatrix == models.ChargeMatrixPerAdditionalKg {
					maxVal = nil
				} else if !cMatrix.SupportsTiering() {
					minVal = nil
					maxVal = nil
				}

				pItems = append(pItems, models.QuotationPricingItem{
					ChargeName:   cName,
					MinValueTier: minVal,
					MaxValueTier: maxVal,
					RateAmount:   pi.RateAmount,
					ChargeDenom:  cDenom,
					ChargeMatrix: cMatrix,
					IsIncludeVAT: pi.IsIncludeVAT,
					SortOrder:    sOrder + 1,
				})
			}
			routes = append(routes, models.QuotationRoute{
				RouteName:       rName,
				CarrierCode:     cCode,
				RouteType:       rType,
				OriginName:      orig,
				DestinationName: dest,
				OriginPostCode:  r.OriginPostCode,
				DestPostCode:    r.DestPostCode,
				Viseverse:       r.Viseverse,
				SortOrder:       r.SortOrder,
				PricingItems:    pItems,
			})
		}

		if len(routes) > 0 {
			if err := validateQuotationRoutesAndItems(routes); err != nil {
				return err
			}
		}

		shipmentVal, okShip := models.ParseShipmentType(payload.Shipment)
		if !okShip {
			shipmentVal = models.InferQuotationShipment(payload.ShippingMethod, payload.QuotationNo)
		}

		newQ := models.Quotation{
			ClientID:          targetClientID,
			ClientName:        clientName,
			QuotationNo:       payload.QuotationNo,
			ShippingMethod:    payload.ShippingMethod,
			Shipment:          shipmentVal,
			Commodity:         models.ParseCommodities(payload.Commodity),
			QuotationValidity: payload.QuotationValidity,
			ValidityDate:      validityDate,
			Status:            "Draft",
			CreatedBy:         createdBy,
			ModifiedBy:        createdBy,
			Routes:            routes,
		}

		if err := tx.Create(&newQ).Error; err != nil {
			log.Printf("[ERROR] failed to insert imported quotation: %v", err)
			return fmt.Errorf("failed to insert imported quotation: %w", err)
		}

		finalQuotation = newQ
		return nil
	})

	if err != nil {
		return nil, err
	}

	return s.GetByID(ctx, finalQuotation.QuotationID)
}

// ImportPDF parses a quotation PDF file using the python parser script and imports it into the database synchronously.
// If a quotation with the same (QuotationNo, ClientID) exists, it replaces the existing quotation.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - clientID: *uint optional client primary key to bind to.
//   - pdfPath: string filesystem path to the uploaded PDF file.
//   - createdBy: string actor username performing the import.
//
// Returns:
//   - *models.Quotation: saved quotation record with routes and pricing items preloaded.
//   - error: parser execution or database error.
func (s *quotationServiceImpl) ImportPDF(ctx context.Context, clientID *uint, pdfPath string, createdBy string) (*models.Quotation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	pyBin := FindPythonInterpreter()
	scriptPath := FindParserScript()

	cmd := exec.CommandContext(ctx, pyBin, scriptPath, pdfPath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		log.Printf("[ERROR] python parser failed: %v (stderr: %s)", err, stderr.String())
		return nil, fmt.Errorf("python parser failed: %w (stderr: %s)", err, stderr.String())
	}

	return s.SaveQuotationFromRawJSON(ctx, stdout.Bytes(), clientID, createdBy)
}
