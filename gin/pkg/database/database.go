package database

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/validator"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DBInstance encapsulates the GORM database connection wrapper
// providing a thread-safe handle for queries and transactions.
type DBInstance struct {
	DB *gorm.DB
}

// Connect initializes the GORM database connection using either PostgreSQL or SQLite,
// configures connection pool limits, executes auto-migrations, and seeds the default administrator.
func Connect(cfg *config.Config) (*DBInstance, error) {
	var gormDialector gorm.Dialector

	logLevel := logger.Warn
	if cfg.AppEnv == "development" {
		logLevel = logger.Info
	} else if cfg.AppEnv == "production" {
		logLevel = logger.Error
	}

	gormConfig := &gorm.Config{
		Logger: logger.Default.LogMode(logLevel),
		// PrepareStmt: true creates a prepared statement cache which speeds up repeated queries
		PrepareStmt: true,
		// SkipDefaultTransaction disables implicit transactions for single operations to maximize write throughput
		SkipDefaultTransaction: true,
	}

	switch cfg.DBDriver {
	case "sqlite":
		gormDialector = sqlite.Open(cfg.DBName)
	default:
		dsn := fmt.Sprintf(
			"host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=Asia/Jakarta",
			cfg.DBHost, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBPort, cfg.DBSSLMode,
		)
		gormDialector = postgres.Open(dsn)
	}

	var db *gorm.DB
	var err error
	maxAttempts := 12
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		db, err = gorm.Open(gormDialector, gormConfig)
		if err == nil {
			if sqlDB, dbErr := db.DB(); dbErr == nil {
				pingCtx, pingCancel := context.WithTimeout(context.Background(), 3*time.Second)
				err = sqlDB.PingContext(pingCtx)
				pingCancel()
				if err == nil {
					break
				}
			}
		}

		if attempt < maxAttempts {
			log.Printf("[Database] Connecting to %s:%s (attempt %d/%d) failed: %v. Retrying in 2s...",
				cfg.DBHost, cfg.DBPort, attempt, maxAttempts, err)
			time.Sleep(3 * time.Second)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("failed to connect to database after %d attempts: %w", maxAttempts, err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get sql.DB instance: %w", err)
	}

	// Optimize connection pool
	sqlDB.SetMaxOpenConns(cfg.DBMaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.DBMaxIdleConns)
	sqlDB.SetConnMaxLifetime(time.Duration(cfg.DBConnMaxLifetimeMinutes) * time.Minute)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	// Initialize database custom enum types before AutoMigrate runs
	if err := initDatabaseEnums(db, cfg.DBDriver); err != nil {
		log.Printf("Warning: failed to initialize database enums: %v", err)
	}

	// Run auto migrations
	if err := db.AutoMigrate(
		&models.User{},
		&models.RefreshToken{},
		&models.Client{},
		&models.Role{},
		&models.Permission{},
		&models.RolePermission{},
		&models.UserRole{},
		&models.Activity{},
		&models.Quotation{},
		&models.QuotationRoute{},
		&models.QuotationPricingItem{},
		&models.ExchangeRate{},
		&models.Holiday{},
	); err != nil {
		return nil, fmt.Errorf("failed to auto migrate models: %w", err)
	}

	// Safely clean up deprecated columns and migrate existing records
	if err := runSchemaMigrations(db); err != nil {
		log.Printf("Warning: schema migration encountered an issue: %v", err)
	}

	// Synchronize high-performance, partial, and compound database indexes
	if err := syncDatabaseIndexes(db); err != nil {
		log.Printf("Warning: index synchronization encountered an issue: %v", err)
	}

	instance := &DBInstance{DB: db}
	validator.SetDefaultDB(db)
	instance.SeedDefaultUser(context.Background())
	instance.SeedRBAC(context.Background())

	return instance, nil
}

// SeedDefaultUser checks if any user accounts exist in the database and creates
// a default admin user account ('admin' / 'password') if the table is empty.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
func (d *DBInstance) SeedDefaultUser(ctx context.Context) {
	var count int64
	// Always use WithContext to support cancellation
	if err := d.DB.WithContext(ctx).Model(&models.User{}).Count(&count).Error; err != nil {
		log.Printf("Warning: failed to count users during seed: %v", err)
		return
	}

	if count == 0 {
		adminUser := models.User{
			Username: "admin",
			FullName: "System Administrator",
			Role:     "admin",
			IsActive: true,
		}
		if err := adminUser.SetPassword("password"); err != nil {
			log.Printf("Failed to hash default admin password: %v", err)
			return
		}

		if err := d.DB.WithContext(ctx).Create(&adminUser).Error; err != nil {
			log.Printf("Failed to seed default admin user: %v", err)
		} else {
			log.Printf("Seeded default admin user: username=admin password=password")
		}
	}
}

// SeedRBAC ensures default permissions, the Admin role, and user-role assignments exist.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
func (d *DBInstance) SeedRBAC(ctx context.Context) {
	// 1. Seed Permissions
	permissions := []models.Permission{
		{Resource: "client", Action: "read", Slug: models.PermClientRead},
		{Resource: "client", Action: "write", Slug: models.PermClientWrite},
		{Resource: "client", Action: "delete", Slug: models.PermClientDelete},
		{Resource: "client", Action: "all", Slug: models.PermClientAll},
		{Resource: "user_login", Action: "read", Slug: models.PermUserLoginRead},
		{Resource: "user_login", Action: "write", Slug: models.PermUserLoginWrite},
		{Resource: "user_login", Action: "delete", Slug: models.PermUserLoginDelete},
		{Resource: "user_login", Action: "all", Slug: models.PermUserLoginAll},
		{Resource: "report", Action: "read", Slug: models.PermReportRead},
		{Resource: "report", Action: "generate", Slug: models.PermReportGenerate},
		{Resource: "report", Action: "delete", Slug: models.PermReportDelete},
		{Resource: "report", Action: "all", Slug: models.PermReportAll},
		{Resource: "activity", Action: "read", Slug: models.PermActivityRead},
		{Resource: "activity", Action: "write", Slug: models.PermActivityWrite},
		{Resource: "activity", Action: "delete", Slug: models.PermActivityDelete},
		{Resource: "activity", Action: "all", Slug: models.PermActivityAll},
		{Resource: "quotation", Action: "read", Slug: models.PermQuotationRead},
		{Resource: "quotation", Action: "write", Slug: models.PermQuotationWrite},
		{Resource: "quotation", Action: "delete", Slug: models.PermQuotationDelete},
		{Resource: "quotation", Action: "import", Slug: models.PermQuotationImport},
		{Resource: "quotation", Action: "all", Slug: models.PermQuotationAll},
		{Resource: "proforma", Action: "read", Slug: models.PermProformaRead},
		{Resource: "proforma", Action: "generate", Slug: models.PermProformaGenerate},
		{Resource: "proforma", Action: "all", Slug: models.PermProformaAll},
		{Resource: "all", Action: "all", Slug: models.PermAll},
	}

	for _, p := range permissions {
		var existing models.Permission
		if err := d.DB.WithContext(ctx).Where("slug = ?", p.Slug).First(&existing).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				_ = d.DB.WithContext(ctx).Create(&p).Error
			}
		}
	}

	// 3. Seed Admin Role (strictly ID 1 or named Admin)
	var adminRole models.Role
	if err := d.DB.WithContext(ctx).Where("id = ? OR name = ?", 1, "Admin").First(&adminRole).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			adminRole = models.Role{
				ID:          1,
				Name:        "Admin",
				Description: "Full system superadmin access",
			}
			_ = d.DB.WithContext(ctx).Create(&adminRole).Error
		}
	} else if adminRole.Name != "Admin" {
		adminRole.Name = "Admin"
		_ = d.DB.WithContext(ctx).Save(&adminRole).Error
	}

	// 3. Assign Wildcard Permission (*) exclusively to Admin Role
	if adminRole.ID > 0 {
		var starPerm models.Permission
		if err := d.DB.WithContext(ctx).Where("slug = ?", models.PermAll).First(&starPerm).Error; err == nil {
			// Enforce only starPerm assigned to Admin role
			_ = d.DB.WithContext(ctx).Where("role_id = ? AND permission_id != ?", adminRole.ID, starPerm.ID).Delete(&models.RolePermission{}).Error

			var rp models.RolePermission
			err := d.DB.WithContext(ctx).Where("role_id = ? AND permission_id = ?", adminRole.ID, starPerm.ID).First(&rp).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				rp = models.RolePermission{
					RoleID:       adminRole.ID,
					PermissionID: starPerm.ID,
				}
				_ = d.DB.WithContext(ctx).Create(&rp).Error
			}
		}

		// 4. Assign Admin Role to Default 'admin' User
		var adminUser models.User
		if err := d.DB.WithContext(ctx).Where("username = ?", "admin").First(&adminUser).Error; err == nil {
			var ur models.UserRole
			err := d.DB.WithContext(ctx).Where("user_id = ? AND role_id = ?", adminUser.ID, adminRole.ID).First(&ur).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				ur = models.UserRole{
					UserID: adminUser.ID,
					RoleID: adminRole.ID,
				}
				_ = d.DB.WithContext(ctx).Create(&ur).Error
			}
		}
	}
}

// UserHasActiveRole checks if a user has at least one valid role assigned.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - userID: uint user primary key.
//
// Returns:
//   - bool: true if user is associated with at least one active role.
//   - error: database query error if any.
func (d *DBInstance) UserHasActiveRole(ctx context.Context, userID uint) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	var count int64
	err := d.DB.WithContext(ctx).Table("roles").
		Where("EXISTS (?)",
			d.DB.Table("user_roles").
				Select("1").
				Where("user_roles.role_id = roles.id").
				Where("user_roles.user_id = ?", userID),
		).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// GetUserPermissions queries distinct permission slugs granted to a user across all assigned roles.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - userID: uint user primary key.
//
// Returns:
//   - []string: slice of distinct permission slug strings (never nil).
//   - error: database query error if any.
func (d *DBInstance) GetUserPermissions(ctx context.Context, userID uint) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var slugs []string
	err := d.DB.WithContext(ctx).Table("permissions").
		Where("EXISTS (?)",
			d.DB.Table("role_permissions").
				Select("1").
				Where("role_permissions.permission_id = permissions.id").
				Where("EXISTS (?)",
					d.DB.Table("user_roles").
						Select("1").
						Where("user_roles.role_id = role_permissions.role_id").
						Where("user_roles.user_id = ?", userID),
				),
		).
		Pluck("slug", &slugs).Error

	if err != nil {
		return nil, err
	}

	if slugs == nil {
		slugs = make([]string, 0)
	}

	return slugs, nil
}

// GetUserRoles queries distinct role names assigned to a user across user_roles.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - userID: uint user primary key.
//
// Returns:
//   - []string: slice of distinct role name strings (never nil).
//   - error: database query error if any.
func (d *DBInstance) GetUserRoles(ctx context.Context, userID uint) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var roles []string
	err := d.DB.WithContext(ctx).Table("roles").
		Where("EXISTS (?)",
			d.DB.Table("user_roles").
				Select("1").
				Where("user_roles.role_id = roles.id").
				Where("user_roles.user_id = ?", userID),
		).
		Pluck("name", &roles).Error

	if err != nil {
		return nil, err
	}

	if roles == nil {
		roles = make([]string, 0)
	}

	return roles, nil
}


type permCacheItem struct {
	slugs     map[string]struct{}
	expiresAt time.Time
}

var (
	userPermCacheMutex sync.RWMutex
	userPermCache      = make(map[uint]permCacheItem)
)

// InvalidateUserPermissionCache removes cached permissions for a user, or all users if userID is 0.
func InvalidateUserPermissionCache(userID uint) {
	userPermCacheMutex.Lock()
	defer userPermCacheMutex.Unlock()
	if userID == 0 {
		userPermCache = make(map[uint]permCacheItem)
	} else {
		delete(userPermCache, userID)
	}
}

// UserHasPermission checks if a given user has been granted a specific permission slug.
// Employs a thread-safe in-memory cache with TTL to eliminate repeated 3-table join queries.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - userID: uint user primary key.
//   - slug: string permission slug to verify (e.g. 'client:read').
//
// Returns:
//   - bool: true if permission is granted, false otherwise.
//   - error: database query error if any.
func (d *DBInstance) UserHasPermission(ctx context.Context, userID uint, slug string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	candidates := models.GetHierarchicalPermissionCandidates(slug)

	// Check in-memory cache first
	now := time.Now()
	userPermCacheMutex.RLock()
	cached, found := userPermCache[userID]
	userPermCacheMutex.RUnlock()

	if found && now.Before(cached.expiresAt) {
		for _, cand := range candidates {
			if _, ok := cached.slugs[cand]; ok {
				return true, nil
			}
		}
		return false, nil
	}

	// Cache miss or expired: fetch all permission slugs for this user in 1 query
	var slugs []string
	err := d.DB.WithContext(ctx).Table("permissions").
		Where("EXISTS (?)",
			d.DB.Table("role_permissions").
				Select("1").
				Where("role_permissions.permission_id = permissions.id").
				Where("EXISTS (?)",
					d.DB.Table("user_roles").
						Select("1").
						Where("user_roles.role_id = role_permissions.role_id").
						Where("user_roles.user_id = ?", userID),
				),
		).
		Pluck("slug", &slugs).Error

	if err != nil {
		return false, err
	}

	slugMap := make(map[string]struct{}, len(slugs))
	for _, s := range slugs {
		slugMap[s] = struct{}{}
	}

	userPermCacheMutex.Lock()
	userPermCache[userID] = permCacheItem{
		slugs:     slugMap,
		expiresAt: now.Add(60 * time.Second),
	}
	userPermCacheMutex.Unlock()

	for _, cand := range candidates {
		if _, ok := slugMap[cand]; ok {
			return true, nil
		}
	}
	return false, nil
}

// runSchemaMigrations safely drops deprecated columns and backfills existing records
// where GORM AutoMigrate does not drop or rename removed columns.
func runSchemaMigrations(db *gorm.DB) error {
	m := db.Migrator()

	// 1. Quotations: drop deprecated service_term column if it exists
	if m.HasColumn(&models.Quotation{}, "service_term") {
		_ = m.DropColumn(&models.Quotation{}, "service_term")
	}

	// 2. QuotationRoutes: backfill origin_name / destination_name and drop obsolete codes
	if m.HasColumn(&models.QuotationRoute{}, "origin_code") {
		db.Exec(`UPDATE quotation_routes SET origin_name = origin_code WHERE (origin_name IS NULL OR origin_name = '') AND origin_code IS NOT NULL`)
		_ = m.DropColumn(&models.QuotationRoute{}, "origin_code")
	}
	if m.HasColumn(&models.QuotationRoute{}, "destination_code") {
		db.Exec(`UPDATE quotation_routes SET destination_name = destination_code WHERE (destination_name IS NULL OR destination_name = '') AND destination_code IS NOT NULL`)
		_ = m.DropColumn(&models.QuotationRoute{}, "destination_code")
	}
	if m.HasColumn(&models.QuotationRoute{}, "description") {
		_ = m.DropColumn(&models.QuotationRoute{}, "description")
	}

	// 3. QuotationPricingItems: backfill charge_name and tiers before dropping deprecated columns
	if m.HasColumn(&models.QuotationPricingItem{}, "charge_category") || m.HasColumn(&models.QuotationPricingItem{}, "charge_variable") {
		db.Exec(`UPDATE quotation_pricing_items SET charge_name = COALESCE(NULLIF(charge_name, ''), NULLIF(charge_variable, ''), charge_category, 'Charge') WHERE charge_name IS NULL OR charge_name = ''`)
	}
	if m.HasColumn(&models.QuotationPricingItem{}, "min_weight") {
		db.Exec(`UPDATE quotation_pricing_items SET min_value_tier = min_weight WHERE min_value_tier IS NULL AND min_weight IS NOT NULL`)
		_ = m.DropColumn(&models.QuotationPricingItem{}, "min_weight")
	}
	if m.HasColumn(&models.QuotationPricingItem{}, "max_weight") {
		db.Exec(`UPDATE quotation_pricing_items SET max_value_tier = max_weight WHERE max_value_tier IS NULL AND max_weight IS NOT NULL`)
		_ = m.DropColumn(&models.QuotationPricingItem{}, "max_weight")
	}
	db.Exec(`UPDATE quotation_pricing_items SET max_value_tier = NULL WHERE max_value_tier = 0`)
	db.Exec(`UPDATE quotation_pricing_items SET min_value_tier = NULL WHERE min_value_tier = 0 AND charge_matrix = 'per_shipment'`)
	if m.HasColumn(&models.QuotationPricingItem{}, "rate_formula") {
		db.Exec(`UPDATE quotation_pricing_items SET is_percentage = true WHERE rate_formula ILIKE '%percent%'`)
		_ = m.DropColumn(&models.QuotationPricingItem{}, "rate_formula")
	}
	if m.HasColumn(&models.QuotationPricingItem{}, "is_optional") {
		_ = m.DropColumn(&models.QuotationPricingItem{}, "is_optional")
	}
	if m.HasColumn(&models.QuotationPricingItem{}, "remarks") {
		_ = m.DropColumn(&models.QuotationPricingItem{}, "remarks")
	}
	if m.HasColumn(&models.QuotationPricingItem{}, "charge_category") {
		_ = m.DropColumn(&models.QuotationPricingItem{}, "charge_category")
	}
	if m.HasColumn(&models.QuotationPricingItem{}, "charge_variable") {
		_ = m.DropColumn(&models.QuotationPricingItem{}, "charge_variable")
	}

	// 4. ExchangeRates: ensure active unique constraint on (kurs_type, date_validity, currency_code) WHERE deleted_at IS NULL
	if m.HasTable(&models.ExchangeRate{}) {
		db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_exchange_rates_active ON exchange_rates (kurs_type, date_validity, currency_code) WHERE deleted_at IS NULL`)
	}

	// 5. Holidays: ensure active unique constraint on date WHERE deleted_at IS NULL
	if m.HasTable(&models.Holiday{}) {
		db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_holidays_date_active ON holidays (date) WHERE deleted_at IS NULL`)
	}

	// 5. Users: drop deprecated email column if it exists
	if m.HasColumn(&models.User{}, "email") {
		_ = m.DropColumn(&models.User{}, "email")
	}

	// 6. Activities: ensure from_address, to_address exist, awbsmu is text, and prune line_no/period
	if m.HasTable(&models.Activity{}) {
		if db.Dialector.Name() == "postgres" {
			db.Exec(`ALTER TABLE activities ADD COLUMN IF NOT EXISTS from_address text`)
			db.Exec(`ALTER TABLE activities ADD COLUMN IF NOT EXISTS to_address text`)
			db.Exec(`ALTER TABLE activities ADD COLUMN IF NOT EXISTS from_post_code varchar(32)`)
			db.Exec(`ALTER TABLE activities ADD COLUMN IF NOT EXISTS to_post_code varchar(32)`)
		} else {
			if m.HasColumn(&models.Activity{}, "line_no") {
				_ = m.DropColumn(&models.Activity{}, "line_no")
			}
			if m.HasColumn(&models.Activity{}, "period") {
				_ = m.DropColumn(&models.Activity{}, "period")
			}
		}
	}

	// 7. QuotationRoutes: ensure origin_post_code and dest_post_code exist
	if m.HasTable(&models.QuotationRoute{}) {
		if db.Dialector.Name() == "postgres" {
			db.Exec(`ALTER TABLE quotation_routes ADD COLUMN IF NOT EXISTS origin_post_code varchar(32)`)
			db.Exec(`ALTER TABLE quotation_routes ADD COLUMN IF NOT EXISTS dest_post_code varchar(32)`)
		}
	}

	return nil
}

// initDatabaseEnums ensures custom ENUM types exist in PostgreSQL before GORM AutoMigrate runs.
func initDatabaseEnums(db *gorm.DB, driver string) error {
	if driver != "postgres" {
		return nil
	}

	// 1. Rename charge_formula enum to charge_matrix if old type exists and new one does not, or create charge_matrix
	var matrixVals []string
	for _, m := range models.AllChargeMatrices {
		matrixVals = append(matrixVals, fmt.Sprintf("'%s'", m))
	}
	createMatrixSQL := fmt.Sprintf(`
		DO $$ 
		BEGIN
			IF EXISTS (SELECT 1 FROM pg_type WHERE typname = 'charge_formula') AND NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'charge_matrix') THEN
				ALTER TYPE charge_formula RENAME TO charge_matrix;
			ELSIF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'charge_matrix') THEN
				CREATE TYPE charge_matrix AS ENUM (%s);
			END IF;
		END$$;
	`, strings.Join(matrixVals, ", "))

	if err := db.Exec(createMatrixSQL).Error; err != nil {
		return fmt.Errorf("failed to create or rename charge_matrix enum type: %w", err)
	}

	for _, m := range models.AllChargeMatrices {
		_ = db.Exec(fmt.Sprintf("ALTER TYPE charge_matrix ADD VALUE IF NOT EXISTS '%s'", m)).Error
	}

	// 2. Rename charge_unit enum to charge_denom if old type exists and new one does not, or create charge_denom
	var denomVals []string
	for _, d := range models.AllChargeDenoms {
		denomVals = append(denomVals, fmt.Sprintf("'%s'", d))
	}
	createDenomSQL := fmt.Sprintf(`
		DO $$ 
		BEGIN
			IF EXISTS (
				SELECT 1 FROM pg_enum e 
				JOIN pg_type t ON t.oid = e.enumtypid 
				WHERE t.typname = 'charge_unit' AND e.enumlabel = 'USD'
			) AND NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'charge_denom') THEN
				ALTER TYPE charge_unit RENAME TO charge_denom;
			ELSIF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'charge_denom') THEN
				CREATE TYPE charge_denom AS ENUM (%s);
			END IF;
		END$$;
	`, strings.Join(denomVals, ", "))

	if err := db.Exec(createDenomSQL).Error; err != nil {
		return fmt.Errorf("failed to create or rename charge_denom enum type: %w", err)
	}

	for _, d := range models.AllChargeDenoms {
		_ = db.Exec(fmt.Sprintf("ALTER TYPE charge_denom ADD VALUE IF NOT EXISTS '%s'", d)).Error
	}

	// 3. Migrate quotation_pricing_items columns to charge_matrix and charge_denom
	migrateColsSQL := `
		DO $$
		BEGIN
			-- A. Migrate formula -> matrix
			IF EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'quotation_pricing_items' AND column_name = 'charge_formula'
			) AND NOT EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'quotation_pricing_items' AND column_name = 'charge_matrix'
			) THEN
				ALTER TABLE quotation_pricing_items RENAME COLUMN charge_formula TO charge_matrix;
			ELSIF EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'quotation_pricing_items' AND column_name = 'charge_unit'
			) AND NOT EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'quotation_pricing_items' AND column_name = 'charge_matrix'
			) THEN
				ALTER TABLE quotation_pricing_items ADD COLUMN charge_matrix charge_matrix DEFAULT 'per_shipment'::charge_matrix;
				UPDATE quotation_pricing_items SET charge_matrix = charge_unit::text::charge_matrix;
				ALTER TABLE quotation_pricing_items ALTER COLUMN charge_matrix SET NOT NULL;
			END IF;

			-- Rename index if exists
			ALTER INDEX IF EXISTS idx_items_formula RENAME TO idx_items_matrix;

			-- B. Migrate unit -> denom
			IF EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'quotation_pricing_items' AND column_name = 'charge_unit'
			) AND NOT EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'quotation_pricing_items' AND column_name = 'charge_denom'
			) THEN
				ALTER TABLE quotation_pricing_items RENAME COLUMN charge_unit TO charge_denom;
			END IF;

			-- Rename index if exists
			ALTER INDEX IF EXISTS idx_items_unit RENAME TO idx_items_denom;

			-- C. Purge legacy currency and is_percentage columns if still present
			IF EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'quotation_pricing_items' AND column_name = 'currency'
			) THEN
				ALTER TABLE quotation_pricing_items DROP COLUMN currency;
			END IF;

			IF EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'quotation_pricing_items' AND column_name = 'is_percentage'
			) THEN
				ALTER TABLE quotation_pricing_items DROP COLUMN is_percentage;
			END IF;
		END$$;
	`
	if err := db.Exec(migrateColsSQL).Error; err != nil {
		return fmt.Errorf("failed to migrate quotation_pricing_items columns: %w", err)
	}

	// 4. Create or ensure kurs_type enum
	var kursVals []string
	for _, k := range models.AllKursTypes {
		kursVals = append(kursVals, fmt.Sprintf("'%s'", k))
	}
	createKursSQL := fmt.Sprintf(`
		DO $$ 
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'kurs_type') THEN
				CREATE TYPE kurs_type AS ENUM (%s);
			END IF;
		END$$;
	`, strings.Join(kursVals, ", "))

	if err := db.Exec(createKursSQL).Error; err != nil {
		return fmt.Errorf("failed to create kurs_type enum type: %w", err)
	}

	for _, k := range models.AllKursTypes {
		_ = db.Exec(fmt.Sprintf("ALTER TYPE kurs_type ADD VALUE IF NOT EXISTS '%s'", k)).Error
	}

	// 5. Create or ensure weight_type enum
	var weightVals []string
	for _, w := range models.AllWeightTypes {
		weightVals = append(weightVals, fmt.Sprintf("'%s'", w))
	}
	createWeightSQL := fmt.Sprintf(`
		DO $$ 
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'weight_type') THEN
				CREATE TYPE weight_type AS ENUM (%s);
			END IF;
		END$$;
	`, strings.Join(weightVals, ", "))

	if err := db.Exec(createWeightSQL).Error; err != nil {
		return fmt.Errorf("failed to create weight_type enum type: %w", err)
	}

	for _, w := range models.AllWeightTypes {
		_ = db.Exec(fmt.Sprintf("ALTER TYPE weight_type ADD VALUE IF NOT EXISTS '%s'", w)).Error
	}

	// 6. Migrate clients and exchange_rates columns to kurs_type and weight_type
	migrateClientColsSQL := `
		DO $$
		BEGIN
			-- A. Migrate clients.kurs
			IF EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'clients' AND column_name = 'kurs' AND udt_name != 'kurs_type'
			) THEN
				ALTER TABLE clients ALTER COLUMN kurs DROP DEFAULT;
				UPDATE clients SET kurs = 'kmk' WHERE kurs IS NULL OR kurs::text NOT IN ('kmk', 'jisdor', 'ondemand');
				ALTER TABLE clients ALTER COLUMN kurs TYPE kurs_type USING kurs::kurs_type;
				ALTER TABLE clients ALTER COLUMN kurs SET DEFAULT 'kmk'::kurs_type;
				ALTER TABLE clients ALTER COLUMN kurs SET NOT NULL;
			END IF;

			-- B. Migrate clients.weight_type
			IF EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'clients' AND column_name = 'weight_type' AND udt_name != 'weight_type'
			) THEN
				ALTER TABLE clients ALTER COLUMN weight_type DROP DEFAULT;
				UPDATE clients SET weight_type = 'net' WHERE weight_type IS NULL OR weight_type::text NOT IN ('net', 'gross', 'tryounce');
				ALTER TABLE clients ALTER COLUMN weight_type TYPE weight_type USING weight_type::weight_type;
				ALTER TABLE clients ALTER COLUMN weight_type SET DEFAULT 'net'::weight_type;
				ALTER TABLE clients ALTER COLUMN weight_type SET NOT NULL;
			END IF;

			-- C. Migrate exchange_rates.kurs_type
			IF EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'exchange_rates' AND column_name = 'kurs_type' AND udt_name != 'kurs_type'
			) THEN
				UPDATE exchange_rates SET kurs_type = 'kmk' WHERE kurs_type IS NULL OR kurs_type::text NOT IN ('kmk', 'jisdor', 'ondemand');
				ALTER TABLE exchange_rates ALTER COLUMN kurs_type TYPE kurs_type USING kurs_type::kurs_type;
				ALTER TABLE exchange_rates ALTER COLUMN kurs_type SET NOT NULL;
			END IF;
		END$$;
	`
	if err := db.Exec(migrateClientColsSQL).Error; err != nil {
		return fmt.Errorf("failed to migrate clients and exchange_rates enum columns: %w", err)
	}

	// 7. Create or ensure activity_uom enum
	var uomVals []string
	for _, u := range models.AllActivityUoMs {
		uomVals = append(uomVals, fmt.Sprintf("'%s'", u))
	}
	createUomSQL := fmt.Sprintf(`
		DO $$ 
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'activity_uom') THEN
				CREATE TYPE activity_uom AS ENUM (%s);
			END IF;
		END$$;
	`, strings.Join(uomVals, ", "))

	if err := db.Exec(createUomSQL).Error; err != nil {
		return fmt.Errorf("failed to create activity_uom enum type: %w", err)
	}

	for _, u := range models.AllActivityUoMs {
		_ = db.Exec(fmt.Sprintf("ALTER TYPE activity_uom ADD VALUE IF NOT EXISTS '%s'", u)).Error
	}

	// 8. Migrate activities.uo_m column to activity_uom
	migrateActivityUoMSQL := `
		DO $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'activities' AND column_name = 'uo_m' AND udt_name != 'activity_uom'
			) THEN
				ALTER TABLE activities ALTER COLUMN uo_m DROP DEFAULT;
				UPDATE activities 
				SET uo_m = CASE 
					WHEN LOWER(TRIM(uo_m::text)) IN ('kg', 'kgs', 'kilogram', 'kilograms') THEN 'Kg'
					WHEN LOWER(TRIM(uo_m::text)) IN ('gr', 'gram', 'grams', 'g') THEN 'Gram'
					ELSE NULL 
				END;

				ALTER TABLE activities 
				ALTER COLUMN uo_m TYPE activity_uom 
				USING (
					CASE 
						WHEN LOWER(TRIM(uo_m::text)) IN ('kg', 'kgs', 'kilogram', 'kilograms') THEN 'Kg'::activity_uom
						WHEN LOWER(TRIM(uo_m::text)) IN ('gr', 'gram', 'grams', 'g') THEN 'Gram'::activity_uom
						ELSE NULL 
					END
				);
			END IF;
		END$$;
	`
	if err := db.Exec(migrateActivityUoMSQL).Error; err != nil {
		return fmt.Errorf("failed to migrate activities.uo_m column to activity_uom: %w", err)
	}

	// 9. Create or ensure vat_type enum and migrate quotation_pricing_items.is_include_vat
	var vatVals []string
	for _, v := range models.AllVatTypes {
		vatVals = append(vatVals, fmt.Sprintf("'%s'", v))
	}
	createVatSQL := fmt.Sprintf(`
		DO $$ 
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'vat_type') THEN
				CREATE TYPE vat_type AS ENUM (%s);
			END IF;
		END$$;
	`, strings.Join(vatVals, ", "))

	if err := db.Exec(createVatSQL).Error; err != nil {
		return fmt.Errorf("failed to create vat_type enum type: %w", err)
	}

	for _, v := range models.AllVatTypes {
		_ = db.Exec(fmt.Sprintf("ALTER TYPE vat_type ADD VALUE IF NOT EXISTS '%s'", v)).Error
	}

	migrateVatColsSQL := `
		DO $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'quotation_pricing_items' 
				  AND column_name = 'is_include_vat' 
				  AND data_type = 'boolean'
			) THEN
				ALTER TABLE quotation_pricing_items ALTER COLUMN is_include_vat DROP DEFAULT;
				ALTER TABLE quotation_pricing_items 
					ALTER COLUMN is_include_vat TYPE vat_type 
					USING (
						CASE 
							WHEN is_include_vat = false THEN '1_1'::vat_type
							WHEN is_include_vat = true THEN NULL::vat_type
							ELSE NULL::vat_type
						END
					);
			END IF;
		END$$;
	`
	if err := db.Exec(migrateVatColsSQL).Error; err != nil {
		return fmt.Errorf("failed to migrate quotation_pricing_items.is_include_vat column: %w", err)
	}

	return nil
}

// syncDatabaseIndexes ensures all mission-critical performance indexes, partial indexes,
// and compound indexes are synchronized in PostgreSQL.
func syncDatabaseIndexes(db *gorm.DB) error {
	if db.Dialector.Name() != "postgres" {
		return nil
	}

	indexStatements := []string{
		// Activities table performance & partial indexes
		"CREATE INDEX IF NOT EXISTS idx_activities_active ON activities (id) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_start_date_active ON activities (start_date ASC) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_due_date_active ON activities (due_date ASC) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_id_active ON activities (id DESC) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_client_active ON activities (client) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_client_id ON activities (client_id)",
		"CREATE INDEX IF NOT EXISTS idx_activities_from ON activities (from_location)",
		"CREATE INDEX IF NOT EXISTS idx_activities_to ON activities (to_location)",
		"CREATE INDEX IF NOT EXISTS idx_activities_or_number ON activities (or_number)",
		"CREATE INDEX IF NOT EXISTS idx_activities_uom ON activities (uo_m) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_start ON activities (start_date)",
		"CREATE INDEX IF NOT EXISTS idx_activities_due ON activities (due_date)",
		"CREATE INDEX IF NOT EXISTS idx_activities_deleted ON activities (deleted_at)",

		// Clients & Customers
		"CREATE INDEX IF NOT EXISTS idx_clients_id_active ON clients (client_id DESC) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_clients_active ON clients (client_id) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_clients_nama ON clients (nama)",
		"CREATE INDEX IF NOT EXISTS idx_clients_nama_active ON clients (nama) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_clients_lower_nama_active ON clients (LOWER(nama)) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_clients_lower_npwp_active ON clients (LOWER(npwp)) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_clients_npwp ON clients (npwp)",
		"CREATE INDEX IF NOT EXISTS idx_clients_kurs ON clients (kurs)",
		"CREATE INDEX IF NOT EXISTS idx_clients_kurs_active ON clients (kurs) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_clients_weight_type ON clients (weight_type)",
		"CREATE INDEX IF NOT EXISTS idx_clients_deleted ON clients (deleted_at)",

		// Exchange Rates
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_exchange_rates_active ON exchange_rates (kurs_type, date_validity, currency_code) WHERE deleted_at IS NULL",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_exchange_rates_kurs_date_curr_deleted ON exchange_rates (kurs_type, date_validity, currency_code, deleted_at)",

		// Holidays
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_holidays_date_active ON holidays (date) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_holidays_deleted ON holidays (deleted_at)",

		// Quotations & Routes
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_quotations_no ON quotations (quotation_no)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_quotations_no_client ON quotations (quotation_no, client_id)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_client ON quotations (client_id)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_client_name ON quotations (client_name)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_method ON quotations (shipping_method)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_status ON quotations (status)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_validity_date ON quotations (validity_date)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_deleted ON quotations (deleted_at)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_quotation_route_carrier ON quotation_routes (quotation_id, route_name, COALESCE(carrier_code, '')) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_routes_quotation ON quotation_routes (quotation_id)",
		"CREATE INDEX IF NOT EXISTS idx_routes_type ON quotation_routes (route_type)",
		"CREATE INDEX IF NOT EXISTS idx_quotation_routes_deleted_at ON quotation_routes (deleted_at)",
		"CREATE INDEX IF NOT EXISTS idx_items_route ON quotation_pricing_items (route_id)",
		"CREATE INDEX IF NOT EXISTS idx_items_charge_name ON quotation_pricing_items (charge_name)",
		"CREATE INDEX IF NOT EXISTS idx_items_matrix ON quotation_pricing_items (charge_matrix)",
		"CREATE INDEX IF NOT EXISTS idx_items_denom ON quotation_pricing_items (charge_denom)",
		"CREATE INDEX IF NOT EXISTS idx_quotation_pricing_items_deleted_at ON quotation_pricing_items (deleted_at)",

		// RBAC & Auth
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username ON users (username)",
		"CREATE INDEX IF NOT EXISTS idx_users_role ON users (role)",
		"CREATE INDEX IF NOT EXISTS idx_users_active_deleted ON users (is_active, deleted_at)",
		"CREATE INDEX IF NOT EXISTS idx_users_deleted ON users (deleted_at)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_roles_name ON roles (name)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_permissions_slug ON permissions (slug)",
		"CREATE INDEX IF NOT EXISTS idx_permissions_resource ON permissions (resource)",
		"CREATE INDEX IF NOT EXISTS idx_permissions_action ON permissions (action)",
		"CREATE INDEX IF NOT EXISTS idx_role_permissions_role_id ON role_permissions (role_id)",
		"CREATE INDEX IF NOT EXISTS idx_role_permissions_perm_id ON role_permissions (permission_id)",
		"CREATE INDEX IF NOT EXISTS idx_user_roles_user_id ON user_roles (user_id)",
		"CREATE INDEX IF NOT EXISTS idx_user_roles_role_id ON user_roles (role_id)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_token_hash ON refresh_tokens (token_hash)",
		"CREATE INDEX IF NOT EXISTS idx_refresh_user_id ON refresh_tokens (user_id)",
		"CREATE INDEX IF NOT EXISTS idx_refresh_active_lookup ON refresh_tokens (token_hash, revoked, expires_at)",
		"CREATE INDEX IF NOT EXISTS idx_refresh_deleted ON refresh_tokens (deleted_at)",
	}

	for _, stmt := range indexStatements {
		if err := db.Exec(stmt).Error; err != nil {
			log.Printf("Warning: failed to execute index statement '%s': %v", stmt, err)
		}
	}

	return nil
}
