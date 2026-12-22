package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"

	"logistic_bgs/apps/server/dtos"
	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/database"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrClientNotFound indicates the requested client was not found in the database.
	ErrClientNotFound = errors.New("client not found")
	// ErrInvalidClientData indicates invalid client payload attributes.
	ErrInvalidClientData = errors.New("invalid client data")
)

// ClientFilter holds filtering and pagination parameters for client queries.
type ClientFilter struct {
	Search string
	Kurs   string
	Page   int
	Limit  int
}

// ClientPagination is an alias to models.ClientPagination (models.Pagination[models.Client]).
type ClientPagination = models.ClientPagination

// ClientService defines contract operations for managing client records.
type ClientService interface {
	List(ctx context.Context, filter ClientFilter) (*ClientPagination, error)
	ListReference(ctx context.Context, filter dtos.ClientReferenceFilter) (*dtos.ClientReferenceResult, error)
	GetByID(ctx context.Context, id uint) (*models.Client, error)
	Create(ctx context.Context, client *models.Client) error
	Update(ctx context.Context, id uint, updates map[string]any, modifiedBy string) (*models.Client, error)
	Delete(ctx context.Context, id uint, deletedBy string) error
	ExtractClientsFromExcel(buf []byte) ([]string, error)
	SeedClientsFromExcel(ctx context.Context, buf []byte, modifiedBy string) (int, error)
}

// clientServiceImpl implements ClientService using GORM.
type clientServiceImpl struct {
	dbInstance *database.DBInstance
}

// NewClientService constructs a new ClientService instance.
//
// Params:
//   - dbInstance: *database.DBInstance active database handle.
//
// Returns:
//   - ClientService: initialized service instance.
func NewClientService(dbInstance *database.DBInstance) ClientService {
	if dbInstance != nil && dbInstance.DB != nil {
		RegisterGormCaches(dbInstance.DB)
	}
	return &clientServiceImpl{
		dbInstance: dbInstance,
	}
}

// ListReference queries clients projecting only client_id, nama, and kurs for dropdowns and autocomplete.
// Supports filtering by exact client_id and case-insensitive partial match on nama, with pagination support.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - filter: dtos.ClientReferenceFilter containing optional client_id, nama search, and pagination.
//
// Returns:
//   - *dtos.ClientReferenceResult: paginated lightweight client list.
//   - error: database query error if any.
func (s *clientServiceImpl) ListReference(ctx context.Context, filter dtos.ClientReferenceFilter) (*dtos.ClientReferenceResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit

	baseQuery := s.dbInstance.DB.WithContext(ctx).Model(&models.Client{})

	if filter.ClientID != nil && *filter.ClientID > 0 {
		baseQuery = baseQuery.Where("client_id = ?", *filter.ClientID)
	}

	if nama := strings.TrimSpace(filter.Nama); nama != "" {
		likePattern := "%" + strings.ToLower(nama) + "%"
		baseQuery = baseQuery.Where("LOWER(nama) LIKE ?", likePattern)
	}

	var total int64
	var results []dtos.ClientReferenceItem

	// Execute Count and Find concurrently to minimize latency
	var wg sync.WaitGroup
	var countErr, findErr error

	wg.Add(2)
	go func() {
		defer wg.Done()
		countErr = baseQuery.Session(&gorm.Session{}).Count(&total).Error
	}()

	go func() {
		defer wg.Done()
		findErr = baseQuery.Session(&gorm.Session{}).
			Select("client_id, nama, kurs").
			Order("nama ASC").
			Offset(offset).
			Limit(limit).
			Find(&results).Error
	}()

	wg.Wait()

	if countErr != nil {
		return nil, countErr
	}
	if findErr != nil {
		return nil, findErr
	}

	if results == nil {
		results = []dtos.ClientReferenceItem{}
	}
	return &dtos.ClientReferenceResult{
		Items: results,
		Total: total,
		Page:  page,
		Limit: limit,
	}, nil
}

// List queries clients with optional name/NPWP search, kurs filtering, and pagination.
// Executes Count and Find queries concurrently using goroutines and connection pooling.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - filter: ClientFilter containing pagination and search filters.
//
// Returns:
//   - *ClientPagination: paginated client records and count metadata.
//   - error: database query error if any.
func (s *clientServiceImpl) List(ctx context.Context, filter ClientFilter) (*ClientPagination, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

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
		q := db.Model(&models.Client{})
		if filter.Search != "" {
			searchTerm := "%" + strings.ToLower(strings.TrimSpace(filter.Search)) + "%"
			q = q.Where("LOWER(nama) LIKE ? OR LOWER(bill_to_name) LIKE ? OR LOWER(npwp) LIKE ?", searchTerm, searchTerm, searchTerm)
		}
		if filter.Kurs != "" {
			q = q.Where("kurs = ?", filter.Kurs)
		}
		return q
	}

	var (
		wg       sync.WaitGroup
		total    int64
		countErr error
		items    = make([]models.Client, 0, limit)
		findErr  error
	)

	wg.Add(2)
	// Concurrent count query
	go func() {
		defer wg.Done()
		countQuery := buildQuery(s.dbInstance.DB.WithContext(ctx))
		if err := countQuery.Count(&total).Error; err != nil {
			countErr = fmt.Errorf("failed to count clients: %w", err)
		}
	}()

	// Concurrent find items query
	go func() {
		defer wg.Done()
		findQuery := buildQuery(s.dbInstance.DB.WithContext(ctx))
		if err := findQuery.Preload("Shipments", func(db *gorm.DB) *gorm.DB {
			return db.Order("shipment ASC")
		}).Order("client_id DESC").Offset(offset).Limit(limit).Find(&items).Error; err != nil {
			findErr = fmt.Errorf("failed to query clients: %w", err)
		}
	}()

	wg.Wait()

	if countErr != nil {
		return nil, countErr
	}
	if findErr != nil {
		return nil, findErr
	}

	return &ClientPagination{
		Total: total,
		Page:  page,
		Limit: limit,
		Data:  items,
	}, nil
}

// GetByID retrieves a single client by primary key client_id.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - id: uint client primary key.
//
// Returns:
//   - *models.Client: client entity if found.
//   - error: ErrClientNotFound if not found, or internal error.
func (s *clientServiceImpl) GetByID(ctx context.Context, id uint) (*models.Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var client models.Client
	if err := s.dbInstance.DB.WithContext(ctx).Preload("Shipments", func(db *gorm.DB) *gorm.DB {
		return db.Order("shipment ASC")
	}).First(&client, "client_id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrClientNotFound
		}
		log.Printf("[ERROR] failed to get client: %v", err)
		return nil, fmt.Errorf("failed to get client: %w", err)
	}

	return &client, nil
}

// normalizeAndValidateShipments validates a slice of ClientShipment configs, applies defaults
// for missing shipment types (export, import, domestic), and normalizes troyounce_rate / inst_combine.
func normalizeAndValidateShipments(input []models.ClientShipment) ([]models.ClientShipment, error) {
	byType := make(map[models.ShipmentType]models.ClientShipment, len(models.AllShipmentTypes))
	for _, s := range input {
		st, ok := models.ParseShipmentType(string(s.Shipment))
		if !ok {
			return nil, fmt.Errorf("%w: invalid shipment %q", ErrInvalidClientData, s.Shipment)
		}
		wt := s.WeightType
		if wt == "" {
			wt = models.WeightNet
		}
		if !models.IsValidWeightType(wt) {
			return nil, fmt.Errorf("%w: invalid weight_type %q for shipment %s", ErrInvalidClientData, wt, st)
		}
		var tr *float64
		if s.TroyounceRate != nil {
			if *s.TroyounceRate < 0 {
				return nil, fmt.Errorf("%w: troyounce_rate must be non-negative for shipment %s", ErrInvalidClientData, st)
			}
			v := *s.TroyounceRate
			tr = &v
		}
		if wt == models.WeightTroyounce && (tr == nil || *tr <= 0) {
			defRate := 32.151
			tr = &defRate
		}
		if wt != models.WeightTroyounce {
			tr = nil
		}
		var ic *models.InstCombineType
		if s.InstCombine != nil && *s.InstCombine != "" {
			if !models.IsValidInstCombineType(*s.InstCombine) {
				return nil, fmt.Errorf("%w: invalid inst_combine %q for shipment %s", ErrInvalidClientData, *s.InstCombine, st)
			}
			v := *s.InstCombine
			ic = &v
		}
		byType[st] = models.ClientShipment{
			Shipment:      st,
			WeightType:    wt,
			TroyounceRate: tr,
			InstCombine:   ic,
		}
	}

	result := make([]models.ClientShipment, 0, len(models.AllShipmentTypes))
	for _, st := range models.AllShipmentTypes {
		if cfg, ok := byType[st]; ok {
			result = append(result, cfg)
		} else {
			result = append(result, models.ClientShipment{
				Shipment:   st,
				WeightType: models.WeightNet,
			})
		}
	}
	return result, nil
}

// Create inserts a new client record along with its 3 client_shipment configurations in a transaction.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - client: *models.Client entity to persist.
//
// Returns:
//   - error: database insertion error if any.
func (s *clientServiceImpl) Create(ctx context.Context, client *models.Client) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if strings.TrimSpace(client.Nama) == "" && strings.TrimSpace(client.BillToName) != "" {
		client.Nama = strings.TrimSpace(client.BillToName)
	}
	if strings.TrimSpace(client.BillToName) == "" && strings.TrimSpace(client.Nama) != "" {
		client.BillToName = strings.TrimSpace(client.Nama)
	}

	if !models.IsValidKurs(client.Kurs) {
		log.Printf("[ERROR] %v: invalid kurs %q", ErrInvalidClientData, client.Kurs)
		return fmt.Errorf("%w: invalid kurs %q", ErrInvalidClientData, client.Kurs)
	}

	shipments, err := normalizeAndValidateShipments(client.Shipments)
	if err != nil {
		log.Printf("[ERROR] %v", err)
		return err
	}
	client.Shipments = shipments

	if err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		toInsert := client.Shipments
		client.Shipments = nil
		if err := tx.Create(client).Error; err != nil {
			return err
		}
		for i := range toInsert {
			toInsert[i].ClientID = client.ClientID
		}
		if err := tx.Create(&toInsert).Error; err != nil {
			return err
		}
		client.Shipments = toInsert
		return nil
	}); err != nil {
		log.Printf("[ERROR] failed to create client: %v", err)
		return fmt.Errorf("failed to create client: %w", err)
	}

	InvalidateClientCache()
	return nil
}

// Update selectively updates client fields using GORM .Updates() and records the modifier identity.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - id: uint client primary key to update.
//   - updates: map[string]any column name to new value mappings.
//   - modifiedBy: string username of user issuing the modification.
//
// Returns:
//   - *models.Client: refreshed client entity post-update.
//   - error: ErrClientNotFound if record missing, or update failure.
func (s *clientServiceImpl) Update(ctx context.Context, id uint, updates map[string]any, modifiedBy string) (*models.Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var client models.Client
	if err := s.dbInstance.DB.WithContext(ctx).Preload("Shipments", func(db *gorm.DB) *gorm.DB {
		return db.Order("shipment ASC")
	}).First(&client, "client_id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrClientNotFound
		}
		log.Printf("[ERROR] failed to find client for update: %v", err)
		return nil, fmt.Errorf("failed to find client for update: %w", err)
	}

	if billToRaw, ok := updates["bill_to_name"].(string); ok {
		billToTrimmed := strings.TrimSpace(billToRaw)
		namaRaw, hasNama := updates["nama"].(string)
		if (!hasNama || strings.TrimSpace(namaRaw) == "") && strings.TrimSpace(client.Nama) == "" && billToTrimmed != "" {
			updates["nama"] = billToTrimmed
		}
	}

	if kVal, ok := updates["kurs"]; ok {
		var k models.KursType
		switch v := kVal.(type) {
		case models.KursType:
			k = v
		case string:
			k = models.KursType(v)
		default:
			log.Printf("[ERROR] %v: invalid kurs format", ErrInvalidClientData)
			return nil, fmt.Errorf("%w: invalid kurs format", ErrInvalidClientData)
		}
		if !models.IsValidKurs(k) {
			log.Printf("[ERROR] %v: invalid kurs %q", ErrInvalidClientData, k)
			return nil, fmt.Errorf("%w: invalid kurs %q", ErrInvalidClientData, k)
		}
		updates["kurs"] = k
	}

	var shipmentUpdates []models.ClientShipment
	hasShipmentUpdates := false
	if sVal, ok := updates["shipments"]; ok {
		delete(updates, "shipments")
		rawShipments, okCast := sVal.([]models.ClientShipment)
		if !okCast {
			log.Printf("[ERROR] %v: invalid shipments format", ErrInvalidClientData)
			return nil, fmt.Errorf("%w: invalid shipments format", ErrInvalidClientData)
		}
		// Validate each supplied shipment entry individually (allow partial update of 1-3 shipments)
		for _, s := range rawShipments {
			st, okSt := models.ParseShipmentType(string(s.Shipment))
			if !okSt {
				return nil, fmt.Errorf("%w: invalid shipment %q", ErrInvalidClientData, s.Shipment)
			}
			wt := s.WeightType
			if wt == "" {
				wt = models.WeightNet
			}
			if !models.IsValidWeightType(wt) {
				return nil, fmt.Errorf("%w: invalid weight_type %q for shipment %s", ErrInvalidClientData, wt, st)
			}
			var tr *float64
			if s.TroyounceRate != nil {
				if *s.TroyounceRate < 0 {
					return nil, fmt.Errorf("%w: troyounce_rate must be non-negative for shipment %s", ErrInvalidClientData, st)
				}
				v := *s.TroyounceRate
				tr = &v
			}
			if wt == models.WeightTroyounce && (tr == nil || *tr <= 0) {
				defRate := 32.151
				tr = &defRate
			}
			if wt != models.WeightTroyounce {
				tr = nil
			}
			var ic *models.InstCombineType
			if s.InstCombine != nil && *s.InstCombine != "" {
				if !models.IsValidInstCombineType(*s.InstCombine) {
					return nil, fmt.Errorf("%w: invalid inst_combine %q for shipment %s", ErrInvalidClientData, *s.InstCombine, st)
				}
				v := *s.InstCombine
				ic = &v
			}
			shipmentUpdates = append(shipmentUpdates, models.ClientShipment{
				ClientID:      id,
				Shipment:      st,
				WeightType:    wt,
				TroyounceRate: tr,
				InstCombine:   ic,
			})
		}
		hasShipmentUpdates = len(shipmentUpdates) > 0
	}

	if modifiedBy != "" {
		updates["modified_by"] = modifiedBy
	}

	if err := s.dbInstance.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(updates) > 0 {
			if err := tx.Model(&client).Updates(updates).Error; err != nil {
				return err
			}
		}
		if hasShipmentUpdates {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "client_id"}, {Name: "shipment"}},
				DoUpdates: clause.AssignmentColumns([]string{"weight_type", "troyounce_rate", "inst_combine", "updated_at"}),
			}).Create(&shipmentUpdates).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		log.Printf("[ERROR] failed to update client: %v", err)
		return nil, fmt.Errorf("failed to update client: %w", err)
	}

	// Reload updated record with shipments
	if err := s.dbInstance.DB.WithContext(ctx).Preload("Shipments", func(db *gorm.DB) *gorm.DB {
		return db.Order("shipment ASC")
	}).First(&client, "client_id = ?", id).Error; err != nil {
		log.Printf("[ERROR] failed to reload updated client: %v", err)
		return nil, fmt.Errorf("failed to reload updated client: %w", err)
	}

	InvalidateClientCache()
	return &client, nil
}

// Delete performs a GORM soft deletion on the client record and stamps the deleting user.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - id: uint client primary key to delete.
//   - deletedBy: string username of user issuing deletion.
//
// Returns:
//   - error: ErrClientNotFound if missing, or deletion error.
func (s *clientServiceImpl) Delete(ctx context.Context, id uint, deletedBy string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	var client models.Client
	if err := s.dbInstance.DB.WithContext(ctx).Preload("Shipments", func(db *gorm.DB) *gorm.DB {
		return db.Order("shipment ASC")
	}).First(&client, "client_id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrClientNotFound
		}
		log.Printf("[ERROR] failed to find client for deletion: %v", err)
		return fmt.Errorf("failed to find client for deletion: %w", err)
	}

	// Stamp modified_by before soft delete
	if deletedBy != "" {
		_ = s.dbInstance.DB.WithContext(ctx).Model(&client).Update("modified_by", deletedBy).Error
	}

	// Soft delete via DeletedAt
	if err := s.dbInstance.DB.WithContext(ctx).Delete(&client).Error; err != nil {
		log.Printf("[ERROR] failed to soft delete client: %v", err)
		return fmt.Errorf("failed to soft delete client: %w", err)
	}

	// Unlink all activities referencing this deleted client (set client_id = NULL)
	if err := s.dbInstance.DB.WithContext(ctx).Model(&models.Activity{}).
		Where("client_id = ?", id).
		Update("client_id", nil).Error; err != nil {
		log.Printf("[WARN] failed to unlink activities for deleted client_id %d: %v", id, err)
	}

	InvalidateClientCache()
	return nil
}

// ExtractClientsFromExcel parses an Excel workbook buffer and returns an ordered list of unique client candidates.
// It searches primary Client (column 1), Sub Client (column 3), Bill To 1 (column 5), and Bill To 2 (column 6).
func (s *clientServiceImpl) ExtractClientsFromExcel(buf []byte) ([]string, error) {
	rawRows, err := ReadExcelData(buf)
	if err != nil {
		log.Printf("[ERROR] failed to read excel workbook: %v", err)
		return nil, fmt.Errorf("failed to read excel workbook: %w", err)
	}

	seenExact := make(map[string]bool)
	seenNorm := make(map[string]bool)
	uniqueNames := make([]string, 0)

	addCandidate := func(name string) {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			return
		}
		lower := strings.ToLower(trimmed)
		norm := normalizeCompanyName(trimmed)

		// Ignore typical headers or meaningless cell values
		if lower == "client" || lower == "sub client" || lower == "bill to" || lower == "bill to 1" ||
			lower == "bill to 2" || lower == "company" || lower == "name" || lower == "-" || lower == "n/a" {
			return
		}

		if seenExact[lower] {
			return
		}
		if norm != "" && seenNorm[norm] {
			return
		}

		seenExact[lower] = true
		if norm != "" {
			seenNorm[norm] = true
		}
		uniqueNames = append(uniqueNames, trimmed)
	}

	for _, row := range rawRows {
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

		// 1. Primary: column 1 (Client)
		addCandidate(getCell(row, 1))
		// 2. Sub-client: column 3
		addCandidate(getCell(row, 3))
		// 3. Bill To 1: column 5
		addCandidate(getCell(row, 5))
		// 4. Bill To 2: column 6
		addCandidate(getCell(row, 6))
	}

	return uniqueNames, nil
}

// SeedClientsFromExcel extracts all possible clients from the provided Excel buffer,
// inserts any missing ones into the clients table with NPWP "1234567890123456", Kurs "kmk",
// and a generated fake address, ensuring no duplicates are created.
func (s *clientServiceImpl) SeedClientsFromExcel(ctx context.Context, buf []byte, modifiedBy string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	extracted, err := s.ExtractClientsFromExcel(buf)
	if err != nil {
		return 0, err
	}

	if len(extracted) == 0 {
		return 0, errors.New("no valid client names found in Excel file")
	}

	if modifiedBy == "" {
		modifiedBy = "admin"
	}

	// Fetch all existing clients from DB to build existing cache
	var existingClients []models.Client
	if err := s.dbInstance.DB.WithContext(ctx).Find(&existingClients).Error; err != nil {
		log.Printf("[ERROR] failed to query existing clients: %v", err)
		return 0, fmt.Errorf("failed to query existing clients: %w", err)
	}

	existingExact := make(map[string]bool, len(existingClients))
	existingNorm := make(map[string]bool, len(existingClients))
	for _, c := range existingClients {
		existingExact[strings.ToLower(strings.TrimSpace(c.Nama))] = true
		if norm := normalizeCompanyName(c.Nama); norm != "" {
			existingNorm[norm] = true
		}
	}

	corporateStreets := []string{
		"Jl. Jend. Sudirman Kav. %d, Karet Semanggi, Jakarta Selatan",
		"Jl. M.H. Thamrin No. %d, Menteng, Jakarta Pusat",
		"Jl. H.R. Rasuna Said Blok X-%d, Kuningan, Jakarta Selatan",
		"Jl. Gatot Subroto Kav. %d, Pancoran, Jakarta Selatan",
		"Kawasan Industri Pulogadung Blok A-%d, Jl. Rawa Gelam, Jakarta Timur",
		"Kawasan Industri Jababeka II Blok C-%d, Cikarang, Bekasi",
		"Kawasan Industri MM2100 Blok DD-%d, Cibitung, Bekasi",
		"Kawasan Industri Suryacipta Blok D-%d, Karawang Timur",
		"Kawasan Industri KIIC Blok C-%d, Karawang Barat",
		"Jl. TB Simatupang Kav. %d, Cilandak, Jakarta Selatan",
	}

	buildings := []string{
		"Gedung BGS Logistics Center Lt. %d",
		"Menara Graha Niaga Lt. %d",
		"Wisma Nusantara Lt. %d",
		"Plaza Centris Lt. %d",
		"Cyber Building Lt. %d",
		"Sentra Tower Lt. %d",
	}

	// Build map of client name -> address from rows if present
	clientAddrs := make(map[string]string)
	if rawRows, errRead := ReadExcelData(buf); errRead == nil {
		for _, row := range rawRows {
			cName := getCell(row, 1)
			if cName != "" {
				k := strings.ToLower(strings.TrimSpace(cName))
				if _, ok := clientAddrs[k]; !ok {
					addr := getCell(row, 8)
					if addr == "" {
						addr = getCell(row, 9)
					}
					if addr != "" {
						clientAddrs[k] = addr
					}
				}
			}
		}
	}

	seededCount := 0
	for i, clientName := range extracted {
		lower := strings.ToLower(strings.TrimSpace(clientName))
		norm := normalizeCompanyName(clientName)

		if existingExact[lower] || (norm != "" && existingNorm[norm]) {
			continue
		}

		address := fmt.Sprintf("%s, %s",
			fmt.Sprintf(buildings[i%len(buildings)], (i%15)+2),
			fmt.Sprintf(corporateStreets[i%len(corporateStreets)], (i%30)+1),
		)
		if realAddr, ok := clientAddrs[lower]; ok && realAddr != "" {
			address = realAddr
		}

		newClient := models.Client{
			Nama:       clientName,
			NPWP:       "1234567890123456",
			Kurs:       models.KursKMK,
			Alamat:     address,
			ModifiedBy: modifiedBy,
			Shipments:  models.DefaultClientShipments(0),
		}

		if err := s.dbInstance.DB.WithContext(ctx).Create(&newClient).Error; err != nil {
			log.Printf("[ERROR] failed to insert client %q: %v", clientName, err)
			return seededCount, fmt.Errorf("failed to insert client %q: %w", clientName, err)
		}

		existingExact[lower] = true
		if norm != "" {
			existingNorm[norm] = true
		}
		seededCount++
	}

	if seededCount > 0 {
		InvalidateClientCache()
	}

	return seededCount, nil
}
