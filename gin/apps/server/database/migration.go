package database

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/database"

	"gorm.io/gorm"
)

// DefaultCommodities defines default standard commodities.
var DefaultCommodities = []string{
	"Aloy Bar",
	"Aloy Gold",
	"Bag / Pouch",
	"Bank Notes",
	"Blue Box",
	"Credit Card",
	"Crucible",
	"Diamond",
	"Document",
	"Dore",
	"Fine Gold Sheets",
	"Gold",
	"Gold Bars",
	"Gold Cast Bars",
	"Gold Coin",
	"Gold Granules",
	"Gold Jewellery",
	"Gold Pendant",
	"Gold Scrap",
	"Hologram",
	"Jewellery",
	"Luxury Goods",
	"Luxury Watch",
	"Pearls",
	"Platinum Bars",
	"Precious Stone",
	"Sample",
	"Sample Dore",
	"Sample Gold & Silver",
	"Sapphire",
	"Security Items",
	"Silver",
	"Silver Bars",
	"Silver Granules",
	"Slag/Sample",
	"Spare Part",
	"Tax Stamp",
}

// DefaultChargeNames defines the initial standard charge names for quotation pricing items.
var DefaultChargeNames = []string{
	"Base Charge",
	"Closing Charge",
	"Opening Charge",
	"Insurance Base",
	"Insurance Closing",
	"Insurance Opening",
	"Airfreight",
	"Insurance",
	"Vaulting",
	"Holiday Charge",
	"Additional Charge",
	"Additional Charge 10%",
	"Additional Charge 50%",
	"Additional per kg",
	"ADD COST",
	"Excess Weight Charge",
	"MAWB Fee",
	"DOM TO JKT",
}

var (
	allChargeMatrices   = []string{"flat", "per_kg", "per_additional_kg", "per_excess_weight", "minimum_charge"}
	allChargeDenoms     = []string{"idr", "usd"}
	allKursTypes        = []string{"kmk", "jisdor", "ondemand"}
	allWeightTypes      = []string{"net", "gross", "troyounce"}
	allActivityUoMs     = []string{"Kg", "Gram"}
	allVatTypes         = []string{"include", "exclude", "non_vat"}
	allInstCombineTypes = []string{"split_flat", "base_additional", "unique_trip_commodity_precedence"}
	allShipmentTypes    = []string{"export", "import", "domestic"}
)

// AutoMigrate performs complete auto migration, enum initialization, legacy schema updates,
// stored route matching functions, index synchronization, and default seeding for Server domain entities.
func AutoMigrate(ctx context.Context, d *database.DBInstance, driver ...string) error {
	if d == nil || d.DB == nil {
		return errors.New("nil database handle")
	}

	dbDriver := d.DB.Name()
	if len(driver) > 0 && driver[0] != "" {
		dbDriver = driver[0]
	}

	// 1. Initialize Enums for PostgreSQL before GORM AutoMigrate
	if err := initDatabaseEnums(d.DB, dbDriver); err != nil {
		log.Printf("[WARN] [Server Migration] Failed to init database enums: %v", err)
	}

	// 1b. Migrate quotations.commodity from varchar/text to PostgreSQL TEXT[] before GORM AutoMigrate
	if err := migrateQuotationsCommodityToTextArray(d.DB, dbDriver); err != nil {
		return fmt.Errorf("failed to migrate quotations.commodity to text[]: %w", err)
	}

	// 2. AutoMigrate Server Models
	if err := d.AutoMigrate(
		&models.Client{},
		&models.ClientShipment{},
		&models.Activity{},
		&models.Commodity{},
		&models.ChargeName{},
		&models.Quotation{},
		&models.QuotationRoute{},
		&models.QuotationPricingItem{},
		&models.ExchangeRate{},
		&models.Holiday{},
		&models.Invoice{},
		&models.InvoiceDetail{},
	); err != nil {
		return fmt.Errorf("failed to auto migrate server models: %w", err)
	}

	// 3. Run Schema Migrations (drop deprecated columns, backfill, install route matching functions)
	if err := runSchemaMigrations(d.DB); err != nil {
		log.Printf("[WARN] [Server Migration] Failed to run schema migrations: %v", err)
	}

	// 4. Ensure mission-critical performance indexes in PostgreSQL
	if err := syncDatabaseIndexes(d.DB); err != nil {
		log.Printf("[WARN] [Server Migration] Failed to sync database indexes: %v", err)
	}

	// 5. Ensure active unique partial indexes
	d.DB.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_exchange_rates_active ON exchange_rates (kurs_type, date_validity, currency_code) WHERE deleted_at IS NULL`)
	d.DB.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_holidays_date_active ON holidays (date) WHERE deleted_at IS NULL`)
	d.DB.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_commodities_nama_active ON commodities (nama) WHERE deleted_at IS NULL`)
	d.DB.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_charge_names_nama_active ON charge_names (nama) WHERE deleted_at IS NULL`)

	// 6. Seed Default Commodities & Charge Names
	SeedCommodities(ctx, d)
	SeedChargeNames(ctx, d)

	return nil
}

// MigrateAndSeed is an alias for AutoMigrate for backward compatibility.
func MigrateAndSeed(ctx context.Context, d *database.DBInstance, driver ...string) error {
	return AutoMigrate(ctx, d, driver...)
}

func initDatabaseEnums(db *gorm.DB, driver string) error {
	if driver != "postgres" && db.Name() != "postgres" {
		return nil
	}

	// 1. Rename charge_formula enum to charge_matrix if old type exists and new one does not, or create charge_matrix
	var matrixVals []string
	for _, m := range allChargeMatrices {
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
		log.Printf("[ERROR] [Server Migration] failed to create or rename charge_matrix enum type: %v", err)
		return fmt.Errorf("failed to create or rename charge_matrix enum type: %w", err)
	}

	for _, m := range allChargeMatrices {
		_ = db.Exec(fmt.Sprintf("ALTER TYPE charge_matrix ADD VALUE IF NOT EXISTS '%s'", m)).Error
	}

	// 2. Rename charge_unit enum to charge_denom if old type exists and new one does not, or create charge_denom
	var denomVals []string
	for _, d := range allChargeDenoms {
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
		log.Printf("[ERROR] [Server Migration] failed to create or rename charge_denom enum type: %v", err)
		return fmt.Errorf("failed to create or rename charge_denom enum type: %w", err)
	}

	for _, d := range allChargeDenoms {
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
		log.Printf("[ERROR] [Server Migration] failed to migrate quotation_pricing_items columns: %v", err)
		return fmt.Errorf("failed to migrate quotation_pricing_items columns: %w", err)
	}

	// 4. Create or ensure kurs_type enum
	var kursVals []string
	for _, k := range allKursTypes {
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
		log.Printf("[ERROR] [Server Migration] failed to create kurs_type enum type: %v", err)
		return fmt.Errorf("failed to create kurs_type enum type: %w", err)
	}

	for _, k := range allKursTypes {
		_ = db.Exec(fmt.Sprintf("ALTER TYPE kurs_type ADD VALUE IF NOT EXISTS '%s'", k)).Error
	}

	// 5. Create or ensure weight_type enum (net, gross, troyounce)
	pruneLegacyWeightSQL := `
		DO $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM pg_enum e 
				JOIN pg_type t ON e.enumtypid = t.oid 
				WHERE t.typname = 'weight_type' AND e.enumlabel = 'tryounce'
			) THEN
				IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'clients') THEN
					ALTER TABLE clients ALTER COLUMN weight_type DROP DEFAULT;
					ALTER TABLE clients ALTER COLUMN weight_type TYPE varchar(32) USING weight_type::varchar;
					UPDATE clients SET weight_type = 'troyounce' WHERE weight_type = 'tryounce';
					UPDATE clients SET weight_type = 'net' WHERE weight_type IS NULL OR weight_type NOT IN ('net', 'gross', 'troyounce');
				END IF;

				DROP TYPE IF EXISTS weight_type CASCADE;

				CREATE TYPE weight_type AS ENUM ('net', 'gross', 'troyounce');

				IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'clients') THEN
					ALTER TABLE clients ALTER COLUMN weight_type TYPE weight_type USING weight_type::weight_type;
					ALTER TABLE clients ALTER COLUMN weight_type SET DEFAULT 'net'::weight_type;
					ALTER TABLE clients ALTER COLUMN weight_type SET NOT NULL;
					CREATE INDEX IF NOT EXISTS idx_clients_weight_type ON clients (weight_type);
				END IF;
			END IF;
		END$$;
	`
	_ = db.Exec(pruneLegacyWeightSQL).Error

	var weightVals []string
	for _, w := range allWeightTypes {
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
		log.Printf("[ERROR] [Server Migration] failed to create weight_type enum type: %v", err)
		return fmt.Errorf("failed to create weight_type enum type: %w", err)
	}

	for _, w := range allWeightTypes {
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
				UPDATE clients SET weight_type = 'net' WHERE weight_type IS NULL OR weight_type::text NOT IN ('net', 'gross', 'troyounce');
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
		log.Printf("[ERROR] [Server Migration] failed to migrate clients and exchange_rates enum columns: %v", err)
		return fmt.Errorf("failed to migrate clients and exchange_rates enum columns: %w", err)
	}

	// 7. Create or ensure activity_uom enum
	var uomVals []string
	for _, u := range allActivityUoMs {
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
		log.Printf("[ERROR] [Server Migration] failed to create activity_uom enum type: %v", err)
		return fmt.Errorf("failed to create activity_uom enum type: %w", err)
	}

	for _, u := range allActivityUoMs {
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
		log.Printf("[ERROR] [Server Migration] failed to migrate activities.uo_m column to activity_uom: %v", err)
		return fmt.Errorf("failed to migrate activities.uo_m column to activity_uom: %w", err)
	}

	// 9. Create or ensure vat_type enum and migrate quotation_pricing_items.is_include_vat
	var vatVals []string
	for _, v := range allVatTypes {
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
		log.Printf("[ERROR] [Server Migration] failed to create vat_type enum type: %v", err)
		return fmt.Errorf("failed to create vat_type enum type: %w", err)
	}

	for _, v := range allVatTypes {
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
		log.Printf("[ERROR] [Server Migration] failed to migrate quotation_pricing_items.is_include_vat column: %v", err)
		return fmt.Errorf("failed to migrate quotation_pricing_items.is_include_vat column: %w", err)
	}

	// 10. Create or ensure inst_combine_type enum
	cleanupInstCombineSQL := `
		DO $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM pg_enum e 
				JOIN pg_type t ON t.oid = e.enumtypid 
				WHERE t.typname = 'inst_combine_type' AND e.enumlabel IN ('total_commodity_precedence', 'unique_trip')
			) THEN
				ALTER TYPE inst_combine_type RENAME TO inst_combine_type_old;
				CREATE TYPE inst_combine_type AS ENUM ('split_flat', 'base_additional', 'unique_trip_commodity_precedence');
				IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'clients' AND column_name = 'inst_combine') THEN
					ALTER TABLE clients ALTER COLUMN inst_combine DROP DEFAULT;
					ALTER TABLE clients ALTER COLUMN inst_combine TYPE inst_combine_type 
						USING (
							CASE 
								WHEN inst_combine::text IN ('total_commodity_precedence', 'unique_trip', 'unique_trip_commodity_precedence') THEN 'unique_trip_commodity_precedence'::inst_combine_type
								ELSE inst_combine::text::inst_combine_type 
							END
						);
				END IF;
				IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'client_shipment' AND column_name = 'inst_combine') THEN
					ALTER TABLE client_shipment ALTER COLUMN inst_combine DROP DEFAULT;
					ALTER TABLE client_shipment ALTER COLUMN inst_combine TYPE inst_combine_type 
						USING (
							CASE 
								WHEN inst_combine::text IN ('total_commodity_precedence', 'unique_trip', 'unique_trip_commodity_precedence') THEN 'unique_trip_commodity_precedence'::inst_combine_type
								ELSE inst_combine::text::inst_combine_type 
							END
						);
				END IF;
				DROP TYPE inst_combine_type_old;
			END IF;
		END$$;
	`
	_ = db.Exec(cleanupInstCombineSQL).Error

	var instCombineVals []string
	for _, ic := range allInstCombineTypes {
		instCombineVals = append(instCombineVals, fmt.Sprintf("'%s'", ic))
	}
	createInstCombineSQL := fmt.Sprintf(`
		DO $$ 
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'inst_combine_type') THEN
				CREATE TYPE inst_combine_type AS ENUM (%s);
			END IF;
		END$$;
	`, strings.Join(instCombineVals, ", "))

	if err := db.Exec(createInstCombineSQL).Error; err != nil {
		log.Printf("[ERROR] [Server Migration] failed to create inst_combine_type enum type: %v", err)
		return fmt.Errorf("failed to create inst_combine_type enum type: %w", err)
	}

	for _, ic := range allInstCombineTypes {
		_ = db.Exec(fmt.Sprintf("ALTER TYPE inst_combine_type ADD VALUE IF NOT EXISTS '%s'", ic)).Error
	}

	// 11. Create or ensure shipment_type enum (export, import, domestic)
	var shipmentVals []string
	for _, s := range allShipmentTypes {
		shipmentVals = append(shipmentVals, fmt.Sprintf("'%s'", s))
	}
	createShipmentSQL := fmt.Sprintf(`
		DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'shipment_type') THEN
				CREATE TYPE shipment_type AS ENUM (%s);
			END IF;
		END$$;
	`, strings.Join(shipmentVals, ", "))

	if err := db.Exec(createShipmentSQL).Error; err != nil {
		log.Printf("[ERROR] [Server Migration] failed to create shipment_type enum type: %v", err)
		return fmt.Errorf("failed to create shipment_type enum type: %w", err)
	}

	for _, s := range allShipmentTypes {
		_ = db.Exec(fmt.Sprintf("ALTER TYPE shipment_type ADD VALUE IF NOT EXISTS '%s'", s)).Error
	}

	return nil
}

// migrateQuotationsCommodityToTextArray safely converts existing quotations.commodity
// from varchar/text to PostgreSQL TEXT[] before GORM AutoMigrate runs, preserving
// existing comma/semicolon-separated values as trimmed array elements.
func migrateQuotationsCommodityToTextArray(db *gorm.DB, driver string) error {
	if driver != "postgres" && db.Name() != "postgres" {
		return nil
	}

	sql := `
		DO $$
		BEGIN
			IF EXISTS (
				SELECT 1
				FROM information_schema.columns
				WHERE table_schema = current_schema()
				  AND table_name = 'quotations'
				  AND column_name = 'commodity'
				  AND udt_name <> '_text'
			) THEN
				PERFORM pg_advisory_xact_lock(718293847193);
				ALTER TABLE quotations ALTER COLUMN commodity DROP DEFAULT;
				ALTER TABLE quotations
				ALTER COLUMN commodity TYPE text[]
				USING (
					CASE
						WHEN commodity IS NULL OR BTRIM(commodity) = '' THEN ARRAY[]::text[]
						WHEN BTRIM(commodity) LIKE '{%}' THEN BTRIM(commodity)::text[]
						ELSE array_remove(
							regexp_split_to_array(
								BTRIM(REPLACE(commodity, ';', ',')),
								'\s*,\s*'
							),
							''
						)
					END
				);
				ALTER TABLE quotations ALTER COLUMN commodity SET DEFAULT '{}'::text[];
				ALTER TABLE quotations ALTER COLUMN commodity SET NOT NULL;
			END IF;
		END$$;
	`
	if err := db.Exec(sql).Error; err != nil {
		log.Printf("[ERROR] [Server Migration] failed to migrate quotations.commodity to text[]: %v", err)
		return fmt.Errorf("failed to migrate quotations.commodity to text[]: %w", err)
	}
	return nil
}

// runSchemaMigrations safely drops deprecated columns and backfills existing records.
func runSchemaMigrations(db *gorm.DB) error {
	m := db.Migrator()

	// 1. Quotations: drop deprecated service_term column if it exists, ensure accepted_date exists
	if m.HasColumn("quotations", "service_term") {
		_ = m.DropColumn("quotations", "service_term")
	}
	if !m.HasColumn("quotations", "accepted_date") {
		_ = m.AddColumn("quotations", "accepted_date")
	}
	if db.Name() == "postgres" {
		// Clean up any rows whose text[] elements were wrapped as literal '{"..."}' strings
		// (e.g. if a varchar row containing '{"Gold Coin"}' was split before type conversion)
		if err := db.Exec(`
			UPDATE quotations
			SET commodity = (
				SELECT COALESCE(array_agg(cleaned ORDER BY ord), ARRAY[]::text[])
				FROM (
					SELECT
						BTRIM(BTRIM(REGEXP_REPLACE(elem, '^\{|\}$', '', 'g'), '"')) AS cleaned,
						ord
					FROM unnest(commodity) WITH ORDINALITY AS t(elem, ord)
				) sub
				WHERE cleaned <> ''
			)
			WHERE EXISTS (
				SELECT 1 FROM unnest(commodity) AS e WHERE e LIKE '{%' OR e LIKE '%}'
			)
		`).Error; err != nil {
			log.Printf("[WARN] [Server Migration] failed to clean wrapped quotation commodity elements: %v", err)
		}
	}

	// 2. QuotationRoutes: backfill origin_name / destination_name and drop obsolete codes
	if m.HasColumn("quotation_routes", "origin_code") {
		db.Exec(`UPDATE quotation_routes SET origin_name = origin_code WHERE (origin_name IS NULL OR origin_name = '') AND origin_code IS NOT NULL`)
		_ = m.DropColumn("quotation_routes", "origin_code")
	}
	if m.HasColumn("quotation_routes", "destination_code") {
		db.Exec(`UPDATE quotation_routes SET destination_name = destination_code WHERE (destination_name IS NULL OR destination_name = '') AND destination_code IS NOT NULL`)
		_ = m.DropColumn("quotation_routes", "destination_code")
	}
	if m.HasColumn("quotation_routes", "description") {
		_ = m.DropColumn("quotation_routes", "description")
	}

	// 3. QuotationPricingItems: backfill charge_name and tiers before dropping deprecated columns
	if m.HasColumn("quotation_pricing_items", "charge_category") || m.HasColumn("quotation_pricing_items", "charge_variable") {
		db.Exec(`UPDATE quotation_pricing_items SET charge_name = COALESCE(NULLIF(charge_name, ''), NULLIF(charge_variable, ''), charge_category, 'Charge') WHERE charge_name IS NULL OR charge_name = ''`)
	}
	if m.HasColumn("quotation_pricing_items", "min_weight") {
		db.Exec(`UPDATE quotation_pricing_items SET min_value_tier = min_weight WHERE min_value_tier IS NULL AND min_weight IS NOT NULL`)
		_ = m.DropColumn("quotation_pricing_items", "min_weight")
	}
	if m.HasColumn("quotation_pricing_items", "max_weight") {
		db.Exec(`UPDATE quotation_pricing_items SET max_value_tier = max_weight WHERE max_value_tier IS NULL AND max_weight IS NOT NULL`)
		_ = m.DropColumn("quotation_pricing_items", "max_weight")
	}
	db.Exec(`UPDATE quotation_pricing_items SET max_value_tier = NULL WHERE max_value_tier = 0`)
	db.Exec(`UPDATE quotation_pricing_items SET min_value_tier = NULL WHERE min_value_tier = 0 AND charge_matrix = 'per_shipment'`)
	if m.HasColumn("quotation_pricing_items", "rate_formula") {
		db.Exec(`UPDATE quotation_pricing_items SET is_percentage = true WHERE rate_formula ILIKE '%percent%'`)
		_ = m.DropColumn("quotation_pricing_items", "rate_formula")
	}
	if m.HasColumn("quotation_pricing_items", "is_optional") {
		_ = m.DropColumn("quotation_pricing_items", "is_optional")
	}
	if m.HasColumn("quotation_pricing_items", "remarks") {
		_ = m.DropColumn("quotation_pricing_items", "remarks")
	}
	if m.HasColumn("quotation_pricing_items", "charge_category") {
		_ = m.DropColumn("quotation_pricing_items", "charge_category")
	}
	if m.HasColumn("quotation_pricing_items", "charge_variable") {
		_ = m.DropColumn("quotation_pricing_items", "charge_variable")
	}

	// 4. ExchangeRates: ensure active unique constraint on (kurs_type, date_validity, currency_code) WHERE deleted_at IS NULL
	if m.HasTable("exchange_rates") {
		db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_exchange_rates_active ON exchange_rates (kurs_type, date_validity, currency_code) WHERE deleted_at IS NULL`)
	}

	// 5. Holidays: ensure active unique constraint on date WHERE deleted_at IS NULL
	if m.HasTable("holidays") {
		db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_holidays_date_active ON holidays (date) WHERE deleted_at IS NULL`)
	}

	// 5b. Commodities: ensure active unique constraint on nama WHERE deleted_at IS NULL
	if m.HasTable("commodities") {
		db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_commodities_nama_active ON commodities (nama) WHERE deleted_at IS NULL`)
		// Standardize 'Jewelery' / 'Jewelry' -> 'Jewellery' safely under unique index
		db.Exec(`UPDATE commodities SET deleted_at = CURRENT_TIMESTAMP WHERE LOWER(TRIM(nama)) IN ('jewelery', 'jewelry') AND deleted_at IS NULL AND EXISTS (SELECT 1 FROM commodities c2 WHERE LOWER(TRIM(c2.nama)) = 'jewellery' AND c2.deleted_at IS NULL)`)
		db.Exec(`UPDATE commodities SET nama = 'Jewellery' WHERE LOWER(TRIM(nama)) IN ('jewelery', 'jewelry') AND deleted_at IS NULL`)
	}

	// 5b-2. Quotations: standardize TEXT[] commodity 'Jewelery' / 'Jewelry' -> 'Jewellery' with deduplication
	if m.HasTable("quotations") && db.Name() == "postgres" {
		db.Exec(`
			UPDATE quotations
			SET commodity = COALESCE((
				SELECT array_agg(val ORDER BY first_ord)
				FROM (
					SELECT
						REGEXP_REPLACE(BTRIM(elem), 'jewel(e)?ry', 'Jewellery', 'gi') AS val,
						MIN(ord) AS first_ord
					FROM unnest(commodity) WITH ORDINALITY AS t(elem, ord)
					WHERE BTRIM(elem) <> ''
					GROUP BY REGEXP_REPLACE(BTRIM(elem), 'jewel(e)?ry', 'Jewellery', 'gi')
				) dedup
			), '{}'::text[])
			WHERE commodity IS NOT NULL
			  AND EXISTS (
				  SELECT 1 FROM unnest(commodity) AS elem
				  WHERE elem ~* 'jewel(e)?ry'
			  )
		`)
	}

	// 5c. ChargeNames: ensure active unique constraint on nama WHERE deleted_at IS NULL
	if m.HasTable("charge_names") {
		db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_charge_names_nama_active ON charge_names (nama) WHERE deleted_at IS NULL`)
	}

	// 6. Activities: ensure from_address, to_address exist, awbsmu is text, and prune line_no/period
	if m.HasTable("activities") {
		if db.Name() == "postgres" {
			db.Exec(`ALTER TABLE activities ADD COLUMN IF NOT EXISTS from_address text`)
			db.Exec(`ALTER TABLE activities ADD COLUMN IF NOT EXISTS to_address text`)
			db.Exec(`ALTER TABLE activities ADD COLUMN IF NOT EXISTS from_post_code varchar(32)`)
			db.Exec(`ALTER TABLE activities ADD COLUMN IF NOT EXISTS to_post_code varchar(32)`)
			db.Exec(`ALTER TABLE activities ADD COLUMN IF NOT EXISTS quotation_client_id bigint`)
			db.Exec(`ALTER TABLE activities ADD COLUMN IF NOT EXISTS awb_notes jsonb`)
		} else {
			if m.HasColumn("activities", "line_no") {
				_ = m.DropColumn("activities", "line_no")
			}
			if m.HasColumn("activities", "period") {
				_ = m.DropColumn("activities", "period")
			}
		}
	}

	// 6b. Clients: backfill bill_to_name with nama when empty
	if m.HasTable("clients") && m.HasColumn("clients", "bill_to_name") {
		db.Exec(`UPDATE clients SET bill_to_name = nama WHERE bill_to_name IS NULL OR TRIM(bill_to_name) = ''`)
	}

	// 7. QuotationRoutes: ensure origin_post_code and dest_post_code exist
	if m.HasTable("quotation_routes") {
		if db.Name() == "postgres" {
			db.Exec(`ALTER TABLE quotation_routes ADD COLUMN IF NOT EXISTS origin_post_code varchar(32)`)
			db.Exec(`ALTER TABLE quotation_routes ADD COLUMN IF NOT EXISTS dest_post_code varchar(32)`)
		}
	}

	// 8. Clients -> client_shipment migration (move weight_type, troyounce_rate, inst_combine to client_shipment)
	if m.HasTable("clients") && m.HasTable("client_shipment") {
		if db.Name() == "postgres" {
			hasWeight := m.HasColumn("clients", "weight_type")
			hasTroy := m.HasColumn("clients", "troyounce_rate")
			hasInst := m.HasColumn("clients", "inst_combine")
			if hasWeight {
				db.Exec(`UPDATE clients SET weight_type = 'troyounce' WHERE weight_type::text = 'tryounce'`)
			}
			if hasWeight && hasTroy {
				db.Exec(`UPDATE clients SET troyounce_rate = 32.151 WHERE weight_type::text = 'troyounce' AND (troyounce_rate IS NULL OR troyounce_rate <= 0)`)
			}
			weightExpr := `'net'::weight_type`
			if hasWeight {
				weightExpr = `COALESCE(NULLIF(c.weight_type::text, ''), 'net')::weight_type`
			}
			troyExpr := `NULL::numeric(15,4)`
			if hasTroy {
				troyExpr = `c.troyounce_rate`
			}
			instExpr := `NULL::inst_combine_type`
			if hasInst {
				instExpr = `c.inst_combine`
			}
			if hasWeight || hasTroy || hasInst {
				backfillSQL := fmt.Sprintf(`
					INSERT INTO client_shipment (client_id, shipment, weight_type, troyounce_rate, inst_combine, created_at, updated_at)
					SELECT c.client_id, s.shipment::shipment_type, %s, %s, %s, NOW(), NOW()
					FROM clients c
					CROSS JOIN (VALUES ('export'), ('import'), ('domestic')) AS s(shipment)
					ON CONFLICT (client_id, shipment) DO NOTHING
				`, weightExpr, troyExpr, instExpr)
				if err := db.Exec(backfillSQL).Error; err != nil {
					log.Printf("[WARN] [Server Migration] failed to backfill client_shipment from clients: %v", err)
				}
			}
			// Ensure every existing client has all 3 shipment rows
			db.Exec(`
				INSERT INTO client_shipment (client_id, shipment, weight_type, created_at, updated_at)
				SELECT c.client_id, s.shipment::shipment_type, 'net'::weight_type, NOW(), NOW()
				FROM clients c
				CROSS JOIN (VALUES ('export'), ('import'), ('domestic')) AS s(shipment)
				ON CONFLICT (client_id, shipment) DO NOTHING
			`)
			// Drop deprecated columns from clients after successful backfill
			if hasWeight {
				_ = m.DropColumn("clients", "weight_type")
			}
			if hasTroy {
				_ = m.DropColumn("clients", "troyounce_rate")
			}
			if hasInst {
				_ = m.DropColumn("clients", "inst_combine")
			}
			db.Exec(`DROP INDEX IF EXISTS idx_clients_weight_type`)
			db.Exec(`DROP INDEX IF EXISTS idx_clients_inst_combine`)
		} else {
			// SQLite / non-postgres test compatibility: ensure defaults exist and drop legacy columns
			var legacyRows []struct {
				ClientID      uint
				WeightType    string
				TroyounceRate *float64
				InstCombine   *string
			}
			if m.HasColumn("clients", "weight_type") {
				_ = db.Table("clients").Select("client_id, weight_type, troyounce_rate, inst_combine").Scan(&legacyRows).Error
				for _, r := range legacyRows {
					wt := models.WeightType(r.WeightType)
					if !models.IsValidWeightType(wt) {
						wt = models.WeightNet
					}
					var ic *models.InstCombineType
					if r.InstCombine != nil && models.IsValidInstCombineType(models.InstCombineType(*r.InstCombine)) {
						v := models.InstCombineType(*r.InstCombine)
						ic = &v
					}
					for _, st := range models.AllShipmentTypes {
						cs := models.ClientShipment{
							ClientID:      r.ClientID,
							Shipment:      st,
							WeightType:    wt,
							TroyounceRate: r.TroyounceRate,
							InstCombine:   ic,
						}
						db.Where("client_id = ? AND shipment = ?", r.ClientID, st).FirstOrCreate(&cs)
					}
				}
				_ = m.DropColumn("clients", "weight_type")
			}
			if m.HasColumn("clients", "troyounce_rate") {
				_ = m.DropColumn("clients", "troyounce_rate")
			}
			if m.HasColumn("clients", "inst_combine") {
				_ = m.DropColumn("clients", "inst_combine")
			}
		}
	}

	// 8b. Quotations: backfill shipment enum from shipping_method & quotation_no
	if m.HasTable("quotations") && m.HasColumn("quotations", "shipment") {
		if db.Name() == "postgres" {
			db.Exec(`
				UPDATE quotations
				SET shipment = CASE
					WHEN shipping_method ILIKE '%export%'
						OR (shipping_method ILIKE '%air international%' AND quotation_no ILIKE '%EX%') THEN 'export'::shipment_type
					WHEN shipping_method ILIKE '%import%'
						OR (shipping_method ILIKE '%air international%' AND quotation_no ILIKE '%IM%') THEN 'import'::shipment_type
					ELSE 'domestic'::shipment_type
				END
				WHERE shipment IS NULL OR shipment::text = '' OR shipment::text = 'domestic'
			`)
		}
	}

	// 9. Invoices: ensure bill_to and bill_to_id exist, client_name is nullable, drop status
	if m.HasTable("invoices") {
		if db.Name() == "postgres" {
			db.Exec(`ALTER TABLE invoices ADD COLUMN IF NOT EXISTS bill_to varchar(255)`)
			db.Exec(`ALTER TABLE invoices ADD COLUMN IF NOT EXISTS bill_to_id bigint`)
			db.Exec(`ALTER TABLE invoices ALTER COLUMN client_name DROP NOT NULL`)
			db.Exec(`ALTER TABLE invoices DROP COLUMN IF EXISTS status`)
			db.Exec(`CREATE INDEX IF NOT EXISTS idx_invoices_bill_to_id ON invoices(bill_to_id)`)
			db.Exec(`
				UPDATE invoices i 
				SET bill_to_id = c.client_id 
				FROM clients c 
				WHERE i.bill_to_id IS NULL 
				  AND (LOWER(TRIM(c.nama)) = LOWER(TRIM(i.bill_to)) OR LOWER(TRIM(c.bill_to_name)) = LOWER(TRIM(i.bill_to)))
			`)
		}
	}

	// 9b. InvoiceDetails: ensure quotation_id and quotation_route_id exist
	if m.HasTable("invoice_details") {
		if db.Name() == "postgres" {
			db.Exec(`ALTER TABLE invoice_details ADD COLUMN IF NOT EXISTS quotation_id bigint`)
			db.Exec(`ALTER TABLE invoice_details ADD COLUMN IF NOT EXISTS quotation_route_id bigint`)
			db.Exec(`CREATE INDEX IF NOT EXISTS idx_invoice_details_quotation_id ON invoice_details(quotation_id)`)
			db.Exec(`CREATE INDEX IF NOT EXISTS idx_invoice_details_quotation_route_id ON invoice_details(quotation_route_id)`)
		}
	}

	// 10. Install stored functions for quotation route matching if PostgreSQL
	if db.Name() == "postgres" {
		if err := initRouteMatchingFunctions(db); err != nil {
			if isPgProcUniqueConstraintErr(err) {
				log.Printf("[INFO] [Server Migration] Route matching functions already created concurrently by another replica: %v", err)
			} else {
				log.Printf("[WARN] [Server Migration] Failed to initialize route matching functions: %v", err)
			}
		}
	}

	return nil
}

// isPgProcUniqueConstraintErr checks if error is caused by concurrent insertion into pg_proc system catalog.
func isPgProcUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	errStr := strings.ToLower(err.Error())
	return strings.Contains(errStr, "pg_proc_proname_args_nsp_index") ||
		(strings.Contains(errStr, "23505") && strings.Contains(errStr, "pg_proc"))
}

// initRouteMatchingFunctions installs or updates is_city_match and match_quotation_routes_by_activity_ids in PostgreSQL.
func initRouteMatchingFunctions(db *gorm.DB) error {
	if db.Name() != "postgres" {
		return nil
	}

	isCommodityMatchSQL := `
CREATE OR REPLACE FUNCTION is_commodity_match(p_quotation_commodity TEXT[], p_activity_category VARCHAR)
RETURNS BOOLEAN AS $$
DECLARE
    a VARCHAR := LOWER(TRIM(COALESCE(p_activity_category, '')));
    q_elem TEXT;
    q_part TEXT;
    a_part TEXT;
    a_arr TEXT[];
    is_q_bn BOOLEAN;
    is_a_bn BOOLEAN;
BEGIN
    IF a = '' THEN
        RETURN TRUE;
    END IF;

    IF p_quotation_commodity IS NULL OR cardinality(p_quotation_commodity) = 0 THEN
        RETURN FALSE;
    END IF;

    a_arr := string_to_array(REPLACE(a, ';', ','), ',');
    is_a_bn := a IN ('valas', 'bank notes', 'bank note', 'cash');

    -- Check each quotation commodity element in TEXT[]
    FOREACH q_elem IN ARRAY p_quotation_commodity LOOP
        q_part := LOWER(TRIM(COALESCE(q_elem, '')));
        IF q_part <> '' THEN
            IF q_part = a THEN
                RETURN TRUE;
            END IF;

            is_q_bn := q_part IN ('valas', 'bank notes', 'bank note', 'cash');
            IF is_q_bn AND is_a_bn THEN
                RETURN TRUE;
            END IF;

            -- If activity category also has multiple parts (or commas)
            IF array_length(a_arr, 1) > 1 THEN
                FOREACH a_part IN ARRAY a_arr LOOP
                    a_part := TRIM(a_part);
                    IF a_part <> '' THEN
                        IF q_part = a_part THEN
                            RETURN TRUE;
                        END IF;
                        IF is_q_bn AND a_part IN ('valas', 'bank notes', 'bank note', 'cash') THEN
                            RETURN TRUE;
                        END IF;
                    END IF;
                END LOOP;
            END IF;

            -- Check slash parts if not exact match (preserving 'bag / pouch')
            IF POSITION('/' IN q_part) > 0 AND q_part <> 'bag / pouch' THEN
                DECLARE
                    sub_part TEXT;
                BEGIN
                    FOREACH sub_part IN ARRAY string_to_array(q_part, '/') LOOP
                        sub_part := TRIM(sub_part);
                        IF sub_part <> '' THEN
                            IF sub_part = a OR (is_q_bn AND sub_part IN ('valas', 'bank notes', 'bank note', 'cash')) THEN
                                RETURN TRUE;
                            END IF;
                        END IF;
                    END LOOP;
                END;
            END IF;
        END IF;
    END LOOP;

    RETURN FALSE;
END;
$$ LANGUAGE plpgsql IMMUTABLE;
`

	isCityMatchSQL := `
CREATE OR REPLACE FUNCTION is_city_match(city1 TEXT, city2 TEXT) 
RETURNS BOOLEAN AS $$
DECLARE
    c1 TEXT := LOWER(TRIM(COALESCE(city1, '')));
    c2 TEXT := LOWER(TRIM(COALESCE(city2, '')));
    part TEXT;
    v_jabodetabek TEXT[] := ARRAY[
        'jakarta', 'dki jakarta', 'jakarta pusat', 'jakarta utara', 'jakarta barat', 'jakarta selatan', 'jakarta timur',
        'bogor', 'kota bogor', 'kabupaten bogor',
        'depok', 'kota depok',
        'tangerang', 'kota tangerang', 'kabupaten tangerang', 'tangerang selatan', 'tangsel',
        'bekasi', 'kota bekasi', 'kabupaten bekasi',
        'jabodetabek', 'jadetabek', 'jabotabek'
    ];
    v_jadetabek TEXT[] := ARRAY[
        'jakarta', 'dki jakarta', 'jakarta pusat', 'jakarta utara', 'jakarta barat', 'jakarta selatan', 'jakarta timur',
        'depok', 'kota depok',
        'tangerang', 'kota tangerang', 'kabupaten tangerang', 'tangerang selatan', 'tangsel',
        'bekasi', 'kota bekasi', 'kabupaten bekasi',
        'jadetabek'
    ];
    v_jabotabek TEXT[] := ARRAY[
        'jakarta', 'dki jakarta', 'jakarta pusat', 'jakarta utara', 'jakarta barat', 'jakarta selatan', 'jakarta timur',
        'bogor', 'kota bogor', 'kabupaten bogor',
        'tangerang', 'kota tangerang', 'kabupaten tangerang', 'tangerang selatan', 'tangsel',
        'bekasi', 'kota bekasi', 'kabupaten bekasi',
        'jabotabek'
    ];
BEGIN
    IF c1 = '' OR c2 = '' THEN
        RETURN FALSE;
    END IF;

    -- 1. Exact Match
    IF c1 = c2 THEN
        RETURN TRUE;
    END IF;

    -- 2. Jabodetabek / Jadetabek / Jabotabek Regional Alias Match (bi-directional)
    IF (c1 = 'jabodetabek' AND c2 = ANY(v_jabodetabek)) OR (c2 = 'jabodetabek' AND c1 = ANY(v_jabodetabek)) THEN
        RETURN TRUE;
    END IF;
    IF (c1 = 'jadetabek' AND c2 = ANY(v_jadetabek)) OR (c2 = 'jadetabek' AND c1 = ANY(v_jadetabek)) THEN
        RETURN TRUE;
    END IF;
    IF (c1 = 'jabotabek' AND c2 = ANY(v_jabotabek)) OR (c2 = 'jabotabek' AND c1 = ANY(v_jabotabek)) THEN
        RETURN TRUE;
    END IF;

    -- 3. Slash delimiter split check (e.g. 'jakarta/surabaya' matching 'jakarta' or 'surabaya')
    IF POSITION('/' IN c1) > 0 THEN
        FOREACH part IN ARRAY string_to_array(c1, '/') LOOP
            IF is_city_match(TRIM(part), c2) THEN
                RETURN TRUE;
            END IF;
        END LOOP;
    END IF;
    IF POSITION('/' IN c2) > 0 THEN
        FOREACH part IN ARRAY string_to_array(c2, '/') LOOP
            IF is_city_match(c1, TRIM(part)) THEN
                RETURN TRUE;
            END IF;
        END LOOP;
    END IF;

    RETURN FALSE;
END;
$$ LANGUAGE plpgsql IMMUTABLE;
`

	isQuotationLocationMatchSQL := `
CREATE OR REPLACE FUNCTION is_quotation_location_match(route_loc TEXT, filter_loc TEXT)
RETURNS BOOLEAN AS $$
DECLARE
    r TEXT := LOWER(TRIM(COALESCE(route_loc, '')));
    f TEXT := LOWER(TRIM(COALESCE(filter_loc, '')));
    part TEXT;
    v_jabodetabek TEXT[] := ARRAY[
        'jakarta', 'dki jakarta', 'jakarta pusat', 'jakarta utara', 'jakarta barat', 'jakarta selatan', 'jakarta timur',
        'bogor', 'kota bogor', 'kabupaten bogor',
        'depok', 'kota depok',
        'tangerang', 'kota tangerang', 'kabupaten tangerang', 'tangerang selatan', 'tangsel',
        'bekasi', 'kota bekasi', 'kabupaten bekasi',
        'jabodetabek', 'jadetabek', 'jabotabek'
    ];
    v_jadetabek TEXT[] := ARRAY[
        'jakarta', 'dki jakarta', 'jakarta pusat', 'jakarta utara', 'jakarta barat', 'jakarta selatan', 'jakarta timur',
        'depok', 'kota depok',
        'tangerang', 'kota tangerang', 'kabupaten tangerang', 'tangerang selatan', 'tangsel',
        'bekasi', 'kota bekasi', 'kabupaten bekasi',
        'jadetabek'
    ];
    v_jabotabek TEXT[] := ARRAY[
        'jakarta', 'dki jakarta', 'jakarta pusat', 'jakarta utara', 'jakarta barat', 'jakarta selatan', 'jakarta timur',
        'bogor', 'kota bogor', 'kabupaten bogor',
        'tangerang', 'kota tangerang', 'kabupaten tangerang', 'tangerang selatan', 'tangsel',
        'bekasi', 'kota bekasi', 'kabupaten bekasi',
        'jabotabek'
    ];
BEGIN
    IF r = '' OR f = '' THEN
        RETURN FALSE;
    END IF;

    -- 1. Direct exact or substring match on quotation route location
    IF r = f OR POSITION(f IN r) > 0 THEN
        RETURN TRUE;
    END IF;

    -- 2. Slash delimiter split on route_loc (e.g. 'jabodetabek/bandung' matching 'depok' or 'bandung')
    IF POSITION('/' IN r) > 0 THEN
        FOREACH part IN ARRAY string_to_array(r, '/') LOOP
            IF is_quotation_location_match(TRIM(part), f) THEN
                RETURN TRUE;
            END IF;
        END LOOP;
        RETURN FALSE;
    END IF;

    -- 3. One-way regional expansion: ONLY when route_loc is a region (never reversed!)
    IF r = 'jabodetabek' AND (
        f = ANY(v_jabodetabek)
        OR (LENGTH(f) >= 4 AND EXISTS (SELECT 1 FROM unnest(v_jabodetabek) AS m WHERE m LIKE f || '%'))
    ) THEN
        RETURN TRUE;
    END IF;

    IF r = 'jadetabek' AND (
        f = ANY(v_jadetabek)
        OR (LENGTH(f) >= 4 AND EXISTS (SELECT 1 FROM unnest(v_jadetabek) AS m WHERE m LIKE f || '%'))
    ) THEN
        RETURN TRUE;
    END IF;

    IF r = 'jabotabek' AND (
        f = ANY(v_jabotabek)
        OR (LENGTH(f) >= 4 AND EXISTS (SELECT 1 FROM unnest(v_jabotabek) AS m WHERE m LIKE f || '%'))
    ) THEN
        RETURN TRUE;
    END IF;

    RETURN FALSE;
END;
$$ LANGUAGE plpgsql IMMUTABLE;
`

	getAWBCarrierCodesSQL := `
CREATE OR REPLACE FUNCTION get_awb_preferred_carrier_codes(p_awbsmu TEXT)
RETURNS TEXT[] AS $$
DECLARE
    parts TEXT[];
    part TEXT;
    cleaned TEXT;
    prefix TEXT;
    carrier TEXT;
    res TEXT[] := '{}';
BEGIN
    IF NULLIF(TRIM(COALESCE(p_awbsmu, '')), '') IS NULL THEN
        RETURN res;
    END IF;

    parts := regexp_split_to_array(p_awbsmu, '[,;/ \t]+');
    FOREACH part IN ARRAY parts LOOP
        cleaned := TRIM(BOTH '()[]{}:. ' FROM COALESCE(part, ''));
        IF cleaned <> '' THEN
            IF POSITION('-' IN cleaned) > 0 THEN
                prefix := SPLIT_PART(cleaned, '-', 1);
            ELSIF LENGTH(cleaned) >= 3 THEN
                prefix := LEFT(cleaned, 3);
            ELSE
                prefix := '';
            END IF;

            carrier := CASE prefix
                WHEN '618' THEN 'sq'
                WHEN '126' THEN 'ga'
                WHEN '888' THEN 'ga'
                WHEN '160' THEN 'cx'
                WHEN '176' THEN 'ek'
                WHEN '235' THEN 'tk'
                ELSE NULL
            END;

            IF carrier IS NOT NULL AND NOT (carrier = ANY(res)) THEN
                res := array_append(res, carrier);
            END IF;
        END IF;
    END LOOP;

    RETURN res;
END;
$$ LANGUAGE plpgsql IMMUTABLE;
`

	matchRoutesSQL := `
CREATE OR REPLACE FUNCTION match_quotation_routes_by_activity_ids(
    p_quotation_id BIGINT,
    p_activity_ids BIGINT[],
    p_ignore_dates BOOLEAN DEFAULT FALSE
)
RETURNS TABLE (
    activity_id            BIGINT,
    instruction_no         VARCHAR,
    shipment               VARCHAR,
    from_location          VARCHAR,
    to_location            VARCHAR,
    from_post_code         VARCHAR,
    to_post_code           VARCHAR,
    matched_route_id       BIGINT,
    route_name             VARCHAR,
    route_type             VARCHAR,
    origin_name            VARCHAR,
    destination_name       VARCHAR,
    origin_post_code       VARCHAR,
    dest_post_code         VARCHAR,
    is_viseverse           BOOLEAN,
    matched_precedence     INT,
    precedence_desc        TEXT
) 
LANGUAGE plpgsql
STABLE
AS $$
BEGIN
    RETURN QUERY
    SELECT 
        a.id                        AS activity_id,
        a.instruction_no,
        a.shipment,
        a.from_location,
        a.to_location,
        a.from_post_code,
        a.to_post_code,
        matched.route_id            AS matched_route_id,
        matched.route_name,
        matched.route_type,
        matched.origin_name,
        matched.destination_name,
        matched.origin_post_code,
        matched.dest_post_code,
        matched.viseverse           AS is_viseverse,
        matched.precedence_level    AS matched_precedence,
        matched.precedence_desc
    FROM activities a
    LEFT JOIN clients c ON c.client_id = a.quotation_client_id AND c.deleted_at IS NULL
    CROSS JOIN LATERAL (SELECT get_awb_preferred_carrier_codes(a.awbsmu) AS pref_carriers) awb
    LEFT JOIN LATERAL (
        SELECT 
            qr.route_id,
            qr.route_name,
            qr.route_type,
            qr.origin_name,
            qr.destination_name,
            qr.origin_post_code,
            qr.dest_post_code,
            qr.viseverse,
            CASE
                WHEN cardinality(awb.pref_carriers) > 0
                     AND LOWER(TRIM(COALESCE(qr.carrier_code, ''))) = ANY(awb.pref_carriers)
                    THEN 1
                WHEN cardinality(awb.pref_carriers) > 0
                    THEN 2
                ELSE 1
            END AS carrier_priority,
            CASE
                -- 1. OriginPostCode - DestPostCode (Direct)
                WHEN NULLIF(TRIM(a.from_post_code), '') IS NOT NULL 
                     AND NULLIF(TRIM(a.to_post_code), '') IS NOT NULL 
                     AND LOWER(TRIM(qr.origin_post_code)) = LOWER(TRIM(a.from_post_code)) 
                     AND LOWER(TRIM(qr.dest_post_code))   = LOWER(TRIM(a.to_post_code))
                    THEN 1
                -- 1b. OriginPostCode - DestPostCode (Viseverse)
                WHEN qr.viseverse 
                     AND NULLIF(TRIM(a.from_post_code), '') IS NOT NULL 
                     AND NULLIF(TRIM(a.to_post_code), '') IS NOT NULL 
                     AND LOWER(TRIM(qr.origin_post_code)) = LOWER(TRIM(a.to_post_code)) 
                     AND LOWER(TRIM(qr.dest_post_code))   = LOWER(TRIM(a.from_post_code))
                    THEN 2

                -- 2. OriginPostCode - DestinationName (Direct)
                WHEN NULLIF(TRIM(a.from_post_code), '') IS NOT NULL 
                     AND LOWER(TRIM(qr.origin_post_code)) = LOWER(TRIM(a.from_post_code)) 
                     AND is_city_match(qr.destination_name, a.to_location)
                    THEN 3
                -- 2b. OriginPostCode - DestinationName (Viseverse)
                WHEN qr.viseverse 
                     AND NULLIF(TRIM(a.to_post_code), '') IS NOT NULL 
                     AND LOWER(TRIM(qr.origin_post_code)) = LOWER(TRIM(a.to_post_code)) 
                     AND is_city_match(qr.destination_name, a.from_location)
                    THEN 4

                -- 3. OriginName - DestPostCode (Direct)
                WHEN NULLIF(TRIM(a.to_post_code), '') IS NOT NULL 
                     AND LOWER(TRIM(qr.dest_post_code)) = LOWER(TRIM(a.to_post_code))
                     AND is_city_match(qr.origin_name, a.from_location)
                    THEN 5
                -- 3b. OriginName - DestPostCode (Viseverse)
                WHEN qr.viseverse 
                     AND NULLIF(TRIM(a.from_post_code), '') IS NOT NULL 
                     AND LOWER(TRIM(qr.dest_post_code)) = LOWER(TRIM(a.from_post_code))
                     AND is_city_match(qr.origin_name, a.to_location)
                    THEN 6

                -- 4. OriginName - DestinationName (Direct)
                WHEN is_city_match(qr.origin_name, a.from_location) 
                     AND is_city_match(qr.destination_name, a.to_location)
                    THEN 7
                -- 4b. OriginName - DestinationName (Viseverse)
                WHEN qr.viseverse 
                     AND is_city_match(qr.origin_name, a.to_location) 
                     AND is_city_match(qr.destination_name, a.from_location)
                    THEN 8
                ELSE 8
            END AS precedence_level,

            CASE
                WHEN NULLIF(TRIM(a.from_post_code), '') IS NOT NULL AND NULLIF(TRIM(a.to_post_code), '') IS NOT NULL 
                     AND LOWER(TRIM(qr.origin_post_code)) = LOWER(TRIM(a.from_post_code)) AND LOWER(TRIM(qr.dest_post_code)) = LOWER(TRIM(a.to_post_code))
                    THEN '1. OriginPostCode - DestPostCode (Direct)'
                WHEN qr.viseverse AND NULLIF(TRIM(a.from_post_code), '') IS NOT NULL AND NULLIF(TRIM(a.to_post_code), '') IS NOT NULL 
                     AND LOWER(TRIM(qr.origin_post_code)) = LOWER(TRIM(a.to_post_code)) AND LOWER(TRIM(qr.dest_post_code)) = LOWER(TRIM(a.from_post_code))
                    THEN '1. OriginPostCode - DestPostCode (Viseverse)'
                WHEN NULLIF(TRIM(a.from_post_code), '') IS NOT NULL AND LOWER(TRIM(qr.origin_post_code)) = LOWER(TRIM(a.from_post_code)) AND is_city_match(qr.destination_name, a.to_location)
                    THEN '2. OriginPostCode - DestinationName (Direct, Regional Aliases Supported)'
                WHEN qr.viseverse AND NULLIF(TRIM(a.to_post_code), '') IS NOT NULL AND LOWER(TRIM(qr.origin_post_code)) = LOWER(TRIM(a.to_post_code)) AND is_city_match(qr.destination_name, a.from_location)
                    THEN '2. OriginPostCode - DestinationName (Viseverse, Regional Aliases Supported)'
                WHEN NULLIF(TRIM(a.to_post_code), '') IS NOT NULL AND LOWER(TRIM(qr.dest_post_code)) = LOWER(TRIM(a.to_post_code)) AND is_city_match(qr.origin_name, a.from_location)
                    THEN '3. OriginName - DestPostCode (Direct, Regional Aliases Supported)'
                WHEN qr.viseverse AND NULLIF(TRIM(a.from_post_code), '') IS NOT NULL AND LOWER(TRIM(qr.dest_post_code)) = LOWER(TRIM(a.from_post_code)) AND is_city_match(qr.origin_name, a.to_location)
                    THEN '3. OriginName - DestPostCode (Viseverse, Regional Aliases Supported)'
                WHEN is_city_match(qr.origin_name, a.from_location) AND is_city_match(qr.destination_name, a.to_location)
                    THEN '4. OriginName - DestinationName (Direct, Regional Aliases Supported)'
                ELSE '4. OriginName - DestinationName (Viseverse, Regional Aliases Supported)'
            END AS precedence_desc

        FROM quotation_routes qr
        JOIN quotations q ON q.quotation_id = qr.quotation_id AND q.deleted_at IS NULL
        WHERE qr.quotation_id = p_quotation_id
          AND q.client_id = a.quotation_client_id
          AND qr.deleted_at IS NULL
          AND is_commodity_match(q.commodity, REGEXP_REPLACE(COALESCE(a.category, ''), 'jewel(e)?ry', 'Jewellery', 'gi'))
          AND (
              p_ignore_dates
              OR (LOWER(q.status) = 'accepted' AND q.validity_date IS NULL)
              OR COALESCE(a.start_date, a.due_date) IS NULL
              OR (
                  (q.accepted_date IS NULL OR COALESCE(a.start_date, a.due_date)::date >= q.accepted_date::date)
                  AND (q.validity_date IS NULL OR COALESCE(a.start_date, a.due_date)::date <= q.validity_date)
              )
          )
          AND qr.route_type = CASE 
              WHEN LOWER(COALESCE(a.shipment, '')) LIKE '%export%' THEN 'export'
              WHEN LOWER(COALESCE(a.shipment, '')) LIKE '%import%' THEN 'import'
              ELSE 'domestic'
          END
          AND (
              CASE
                  WHEN cardinality(awb.pref_carriers) > 0 THEN
                      LOWER(TRIM(COALESCE(qr.carrier_code, ''))) = ANY(awb.pref_carriers)
                      OR (
                          NULLIF(TRIM(a.method), '') IS NOT NULL
                          AND LOWER(TRIM(COALESCE(qr.carrier_code, ''))) = LOWER(TRIM(a.method))
                      )
                  ELSE
                      qr.route_type <> 'export' 
                      OR c.carrier_code IS NULL 
                      OR TRIM(c.carrier_code) = '' 
                      OR LOWER(TRIM(COALESCE(qr.carrier_code, ''))) = LOWER(TRIM(c.carrier_code))
              END
          )
          AND (
              -- Match 1
              (NULLIF(TRIM(a.from_post_code), '') IS NOT NULL AND NULLIF(TRIM(a.to_post_code), '') IS NOT NULL AND
               NULLIF(TRIM(qr.origin_post_code), '') IS NOT NULL AND NULLIF(TRIM(qr.dest_post_code), '') IS NOT NULL AND
               ((LOWER(TRIM(qr.origin_post_code)) = LOWER(TRIM(a.from_post_code)) AND LOWER(TRIM(qr.dest_post_code)) = LOWER(TRIM(a.to_post_code)))
                OR (qr.viseverse AND LOWER(TRIM(qr.origin_post_code)) = LOWER(TRIM(a.to_post_code)) AND LOWER(TRIM(qr.dest_post_code)) = LOWER(TRIM(a.from_post_code)))))
              -- Match 2
              OR (NULLIF(TRIM(a.from_post_code), '') IS NOT NULL AND NULLIF(TRIM(qr.origin_post_code), '') IS NOT NULL AND
                  ((LOWER(TRIM(qr.origin_post_code)) = LOWER(TRIM(a.from_post_code)) AND is_city_match(qr.destination_name, a.to_location))
                   OR (qr.viseverse AND LOWER(TRIM(qr.origin_post_code)) = LOWER(TRIM(a.to_post_code)) AND is_city_match(qr.destination_name, a.from_location))))
              -- Match 3
              OR (NULLIF(TRIM(a.to_post_code), '') IS NOT NULL AND NULLIF(TRIM(qr.dest_post_code), '') IS NOT NULL AND
                  ((LOWER(TRIM(qr.dest_post_code)) = LOWER(TRIM(a.to_post_code)) AND is_city_match(qr.origin_name, a.from_location))
                   OR (qr.viseverse AND LOWER(TRIM(qr.dest_post_code)) = LOWER(TRIM(a.from_post_code)) AND is_city_match(qr.origin_name, a.to_location))))
              -- Match 4
              OR ((is_city_match(qr.origin_name, a.from_location) AND is_city_match(qr.destination_name, a.to_location))
                  OR (qr.viseverse AND is_city_match(qr.origin_name, a.to_location) AND is_city_match(qr.destination_name, a.from_location)))
          )
        ORDER BY carrier_priority ASC, precedence_level ASC
        LIMIT 1
    ) matched ON TRUE
    WHERE a.id = ANY(p_activity_ids)
      AND a.deleted_at IS NULL
    ORDER BY a.id ASC;
END;
$$;
`

	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(718293847192)").Error; err != nil {
			log.Printf("[ERROR] [Server Migration] failed to acquire route matching advisory lock: %v", err)
			return fmt.Errorf("failed to acquire route matching advisory lock: %w", err)
		}

		if err := tx.Exec("DROP FUNCTION IF EXISTS is_commodity_match(VARCHAR, VARCHAR)").Error; err != nil {
			log.Printf("[WARN] [Server Migration] failed to drop legacy is_commodity_match(varchar, varchar): %v", err)
		}

		if err := tx.Exec(isCommodityMatchSQL).Error; err != nil {
			log.Printf("[ERROR] [Server Migration] failed to create is_commodity_match function: %v", err)
			return fmt.Errorf("failed to create is_commodity_match function: %w", err)
		}

		if err := tx.Exec(isCityMatchSQL).Error; err != nil {
			log.Printf("[ERROR] [Server Migration] failed to create is_city_match function: %v", err)
			return fmt.Errorf("failed to create is_city_match function: %w", err)
		}

		if err := tx.Exec(isQuotationLocationMatchSQL).Error; err != nil {
			log.Printf("[ERROR] [Server Migration] failed to create is_quotation_location_match function: %v", err)
			return fmt.Errorf("failed to create is_quotation_location_match function: %w", err)
		}

		if err := tx.Exec(getAWBCarrierCodesSQL).Error; err != nil {
			log.Printf("[ERROR] [Server Migration] failed to create get_awb_preferred_carrier_codes function: %v", err)
			return fmt.Errorf("failed to create get_awb_preferred_carrier_codes function: %w", err)
		}

		if err := tx.Exec("DROP FUNCTION IF EXISTS match_quotation_routes_by_activity_ids(BIGINT, BIGINT[])").Error; err != nil {
			log.Printf("[WARN] [Server Migration] failed to drop 2-param match_quotation_routes_by_activity_ids: %v", err)
		}

		if err := tx.Exec(matchRoutesSQL).Error; err != nil {
			log.Printf("[ERROR] [Server Migration] failed to create match_quotation_routes_by_activity_ids function: %v", err)
			return fmt.Errorf("failed to create match_quotation_routes_by_activity_ids function: %w", err)
		}

		return nil
	})
}

// syncDatabaseIndexes ensures all mission-critical performance indexes, partial indexes,
// and compound indexes for Server domain are synchronized in PostgreSQL.
func syncDatabaseIndexes(db *gorm.DB) error {
	if db.Name() != "postgres" {
		_ = db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_activities_instruction_no ON activities (instruction_no) WHERE deleted_at IS NULL").Error
		return nil
	}

	indexStatements := []string{
		// Extensions for fast substring search (LOWER(...) LIKE '%...%')
		"CREATE EXTENSION IF NOT EXISTS pg_trgm",

		// Activities table performance & partial indexes
		"CREATE INDEX IF NOT EXISTS idx_activities_active ON activities (id) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_start_date_active ON activities (start_date ASC) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_due_date_active ON activities (due_date ASC) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_id_active ON activities (id DESC) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_client_active ON activities (client) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_client_id ON activities (client_id)",
		"CREATE INDEX IF NOT EXISTS idx_activities_quotation_client_id ON activities (quotation_client_id)",
		"CREATE INDEX IF NOT EXISTS idx_activities_bill_to1_active ON activities (bill_to1) WHERE deleted_at IS NULL",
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
		"CREATE INDEX IF NOT EXISTS idx_clients_bill_to_name ON clients (bill_to_name)",
		"CREATE INDEX IF NOT EXISTS idx_clients_lower_bill_to_name_active ON clients (LOWER(bill_to_name)) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_clients_lower_npwp_active ON clients (LOWER(npwp)) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_clients_npwp ON clients (npwp)",
		"CREATE INDEX IF NOT EXISTS idx_clients_kurs ON clients (kurs)",
		"CREATE INDEX IF NOT EXISTS idx_clients_kurs_active ON clients (kurs) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_clients_deleted ON clients (deleted_at)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_client_shipment_unique ON client_shipment (client_id, shipment)",
		"CREATE INDEX IF NOT EXISTS idx_client_shipment_client ON client_shipment (client_id)",
		"CREATE INDEX IF NOT EXISTS idx_client_shipment_shipment ON client_shipment (shipment)",
		"CREATE INDEX IF NOT EXISTS idx_client_shipment_weight_type ON client_shipment (weight_type)",
		"CREATE INDEX IF NOT EXISTS idx_client_shipment_inst_combine ON client_shipment (inst_combine)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_shipment ON quotations (shipment)",
		`DO $$ BEGIN
			IF EXISTS (
				SELECT 1 FROM pg_indexes
				WHERE schemaname = 'public' AND indexname = 'idx_clients_nama_active'
				  AND indexdef NOT ILIKE '%UNIQUE%'
			) THEN
				DROP INDEX IF EXISTS idx_clients_nama_active;
			END IF;
		END $$;`,
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_clients_nama_active ON clients (nama) WHERE deleted_at IS NULL AND nama IS NOT NULL",
		`DO $$ BEGIN
			IF EXISTS (
				SELECT 1 FROM pg_indexes
				WHERE schemaname = 'public' AND indexname = 'idx_clients_bill_to_name_active'
				  AND indexdef NOT ILIKE '%<> ''''%'
			) THEN
				DROP INDEX IF EXISTS idx_clients_bill_to_name_active;
			END IF;
		END $$;`,
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_clients_bill_to_name_active ON clients (bill_to_name) WHERE deleted_at IS NULL AND bill_to_name IS NOT NULL AND bill_to_name <> ''",
		`DO $$ BEGIN
			IF EXISTS (
				SELECT 1 FROM pg_indexes
				WHERE schemaname = 'public' AND indexname = 'idx_clients_npwp_active'
				  AND indexdef NOT ILIKE '%<> ''''%'
			) THEN
				DROP INDEX IF EXISTS idx_clients_npwp_active;
			END IF;
		END $$;`,
		`UPDATE clients SET npwp = NULL WHERE npwp IS NOT NULL AND BTRIM(npwp) = ''`,
		`UPDATE clients SET npwp = NULL WHERE client_id IN (
			SELECT client_id FROM (
				SELECT client_id, ROW_NUMBER() OVER (PARTITION BY npwp ORDER BY client_id ASC) AS rn
				FROM clients
				WHERE deleted_at IS NULL AND npwp IS NOT NULL AND BTRIM(npwp) <> ''
			) dup WHERE dup.rn > 1
		)`,
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_clients_npwp_active ON clients (npwp) WHERE deleted_at IS NULL AND npwp IS NOT NULL AND npwp <> ''",

		// Drop obsolete/redundant unique indexes
		"DROP INDEX IF EXISTS idx_charge_names_nama_deleted",
		"DROP INDEX IF EXISTS idx_commodities_nama_deleted",
		"DROP INDEX IF EXISTS idx_exchange_rates_kurs_date_curr_deleted",
		"DROP INDEX IF EXISTS idx_invoices_number_active",
		"DROP INDEX IF EXISTS idx_quotations_no_client",

		// Exchange Rates
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_exchange_rates_active ON exchange_rates (kurs_type, date_validity, currency_code) WHERE deleted_at IS NULL",

		// Holidays
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_holidays_date_active ON holidays (date) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_holidays_deleted ON holidays (deleted_at)",

		// Commodities
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_commodities_nama_active ON commodities (nama) WHERE deleted_at IS NULL",

		// Charge Names
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_charge_names_nama_active ON charge_names (nama) WHERE deleted_at IS NULL",

		// Activities
		`DO $$ BEGIN
			IF EXISTS (
				SELECT 1 FROM pg_indexes
				WHERE schemaname = 'public' AND indexname = 'idx_activities_instruction_no'
				  AND indexdef NOT ILIKE '%WHERE (deleted_at IS NULL)%'
			) THEN
				DROP INDEX IF EXISTS idx_activities_instruction_no;
			END IF;
		END $$;`,
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_activities_instruction_no ON activities (instruction_no) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_qclient_due_active ON activities (quotation_client_id, due_date) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_client_id_due_active ON activities (client_id, due_date) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_bill_to1_lower_due_active ON activities (LOWER(TRIM(bill_to1)), due_date) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_client_trgm ON activities USING GIN (LOWER(client) gin_trgm_ops) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_instruction_no_trgm ON activities USING GIN (LOWER(instruction_no) gin_trgm_ops) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_or_number_trgm ON activities USING GIN (LOWER(or_number) gin_trgm_ops) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_from_loc_trgm ON activities USING GIN (LOWER(from_location) gin_trgm_ops) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_activities_to_loc_trgm ON activities USING GIN (LOWER(to_location) gin_trgm_ops) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_clients_nama_trgm ON clients USING GIN (LOWER(nama) gin_trgm_ops) WHERE deleted_at IS NULL",

		// Quotations & Routes
		`DO $$ BEGIN
			IF EXISTS (
				SELECT 1 FROM pg_indexes
				WHERE schemaname = 'public' AND indexname = 'idx_quotations_no'
				  AND indexdef NOT ILIKE '%WHERE (deleted_at IS NULL)%'
			) THEN
				DROP INDEX IF EXISTS idx_quotations_no;
			END IF;
		END $$;`,
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_quotations_no ON quotations (quotation_no) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_quotations_client ON quotations (client_id)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_client_lower_status ON quotations (client_id, LOWER(status)) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_quotations_lower_client_name_status ON quotations (LOWER(client_name), LOWER(status)) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_quotations_no_trgm ON quotations USING GIN (LOWER(quotation_no) gin_trgm_ops) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_quotations_client_name_trgm ON quotations USING GIN (LOWER(client_name) gin_trgm_ops) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_quotations_client_name ON quotations (client_name)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_method ON quotations (shipping_method)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_commodity_gin ON quotations USING GIN (commodity)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_status ON quotations (status)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_validity_date ON quotations (validity_date)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_accepted_date ON quotations (accepted_date)",
		"CREATE INDEX IF NOT EXISTS idx_quotations_deleted ON quotations (deleted_at)",
		`DO $$ BEGIN
			IF EXISTS (
				SELECT 1 FROM pg_indexes
				WHERE schemaname = 'public' AND indexname = 'idx_quotation_route_carrier'
				  AND indexdef NOT ILIKE '%origin_name%'
			) THEN
				DROP INDEX IF EXISTS idx_quotation_route_carrier;
			END IF;
		END $$;`,
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_quotation_route_carrier ON quotation_routes (quotation_id, origin_name, origin_post_code, destination_name, dest_post_code, COALESCE(carrier_code, '')) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_routes_quotation ON quotation_routes (quotation_id)",
		"CREATE INDEX IF NOT EXISTS idx_routes_type ON quotation_routes (route_type)",
		"CREATE INDEX IF NOT EXISTS idx_quotation_routes_deleted_at ON quotation_routes (deleted_at)",
		"CREATE INDEX IF NOT EXISTS idx_items_route ON quotation_pricing_items (route_id)",
		"CREATE INDEX IF NOT EXISTS idx_items_charge_name ON quotation_pricing_items (charge_name)",
		"CREATE INDEX IF NOT EXISTS idx_items_matrix ON quotation_pricing_items (charge_matrix)",
		"CREATE INDEX IF NOT EXISTS idx_items_denom ON quotation_pricing_items (charge_denom)",
		"CREATE INDEX IF NOT EXISTS idx_quotation_pricing_items_deleted_at ON quotation_pricing_items (deleted_at)",

		// Invoices & Invoice Details
		"CREATE INDEX IF NOT EXISTS idx_invoices_client_id ON invoices (client_id)",
		"CREATE INDEX IF NOT EXISTS idx_invoices_bill_to ON invoices (bill_to)",
		"CREATE INDEX IF NOT EXISTS idx_invoices_period ON invoices (period)",
		"CREATE INDEX IF NOT EXISTS idx_invoices_deleted ON invoices (deleted_at)",
		"CREATE INDEX IF NOT EXISTS idx_invoice_details_invoice_id ON invoice_details (invoice_id)",
		"CREATE INDEX IF NOT EXISTS idx_invoice_details_activity_id ON invoice_details (activity_id)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_invoice_details_activity_id_active ON invoice_details (activity_id) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_invoice_details_quotation_id ON invoice_details (quotation_id)",
		"CREATE INDEX IF NOT EXISTS idx_invoice_details_quotation_route_id ON invoice_details (quotation_route_id)",
		"CREATE INDEX IF NOT EXISTS idx_invoice_details_deleted ON invoice_details (deleted_at)",
	}

	for _, stmt := range indexStatements {
		if err := db.Exec(stmt).Error; err != nil {
			log.Printf("[WARN] [Server Migration] Failed to execute index statement '%s': %v", stmt, err)
		}
	}

	ensurePostgresForeignKeys(db)

	return nil
}

// ensurePostgresForeignKeys idempotently applies relational foreign key constraints
// with ON UPDATE CASCADE and ON DELETE SET NULL on PostgreSQL.
func ensurePostgresForeignKeys(db *gorm.DB) {
	if db == nil {
		return
	}

	type fkSpec struct {
		table      string
		constraint string
		column     string
		refTable   string
		refColumn  string
	}

	specs := []fkSpec{
		{table: "invoice_details", constraint: "fk_invoice_details_client_id", column: "client_id", refTable: "clients", refColumn: "client_id"},
		{table: "invoice_details", constraint: "fk_invoice_details_quotation_client_id", column: "quotation_client_id", refTable: "clients", refColumn: "client_id"},
		{table: "invoices", constraint: "fk_invoices_client_id", column: "client_id", refTable: "clients", refColumn: "client_id"},
		{table: "invoices", constraint: "fk_invoices_bill_to_id", column: "bill_to_id", refTable: "clients", refColumn: "client_id"},
		{table: "quotations", constraint: "fk_quotations_client_id", column: "client_id", refTable: "clients", refColumn: "client_id"},
		{table: "activities", constraint: "fk_activities_client_id", column: "client_id", refTable: "clients", refColumn: "client_id"},
		{table: "activities", constraint: "fk_activities_quotation_client_id", column: "quotation_client_id", refTable: "clients", refColumn: "client_id"},
		{table: "invoice_details", constraint: "fk_invoice_details_activity_id", column: "activity_id", refTable: "activities", refColumn: "id"},
		{table: "invoice_details", constraint: "fk_invoice_details_quotation_id", column: "quotation_id", refTable: "quotations", refColumn: "quotation_id"},
		{table: "invoice_details", constraint: "fk_invoice_details_quotation_route_id", column: "quotation_route_id", refTable: "quotation_routes", refColumn: "route_id"},
	}

	_ = db.Exec(`ALTER TABLE quotations DROP COLUMN IF EXISTS customer_id`).Error
	_ = db.Exec(`ALTER TABLE activities DROP COLUMN IF EXISTS customer_id`).Error

	for _, s := range specs {
		stmt := fmt.Sprintf(`
DO $$
BEGIN
	IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = '%s') THEN
		ALTER TABLE %s
			ADD CONSTRAINT %s
			FOREIGN KEY (%s) REFERENCES %s(%s)
			ON UPDATE CASCADE
			ON DELETE SET NULL;
	END IF;
END $$;`, s.constraint, s.table, s.constraint, s.column, s.refTable, s.refColumn)

		if err := db.Exec(stmt).Error; err != nil {
			log.Printf("[WARN] [Server Migration] Failed to add foreign key %s (%s.%s -> %s.%s): %v",
				s.constraint, s.table, s.column, s.refTable, s.refColumn, err)
		}
	}
}

// SeedCommodities inserts the default commodities if not already present.
func SeedCommodities(ctx context.Context, d *database.DBInstance) {
	if d == nil || d.DB == nil {
		return
	}
	if err := ctx.Err(); err != nil {
		return
	}

	var existing []string
	if err := d.DB.WithContext(ctx).Model(&models.Commodity{}).
		Where("deleted_at IS NULL").
		Pluck("nama", &existing).Error; err != nil {
		log.Printf("[WARN] [Server Seed] Failed to fetch existing commodities during seed: %v", err)
		return
	}

	existMap := make(map[string]struct{}, len(existing))
	for _, name := range existing {
		existMap[name] = struct{}{}
	}

	toInsert := make([]models.Commodity, 0, len(DefaultCommodities))
	for _, name := range DefaultCommodities {
		if _, ok := existMap[name]; !ok {
			toInsert = append(toInsert, models.Commodity{Nama: name})
		}
	}

	if len(toInsert) > 0 {
		if err := d.DB.WithContext(ctx).Create(&toInsert).Error; err != nil {
			log.Printf("[WARN] [Server Seed] Failed to seed default commodities: %v", err)
		} else {
			log.Printf("[INFO] [Server Seed] Successfully seeded %d default commodities", len(toInsert))
		}
	}
}

// SeedChargeNames inserts the default charge names into the charge_names table if they do not exist.
func SeedChargeNames(ctx context.Context, d *database.DBInstance) {
	if d == nil || d.DB == nil {
		return
	}
	if err := ctx.Err(); err != nil {
		return
	}

	var existing []string
	if err := d.DB.WithContext(ctx).Model(&models.ChargeName{}).
		Where("deleted_at IS NULL").
		Pluck("nama", &existing).Error; err != nil {
		log.Printf("[WARN] [Server Seed] Failed to fetch existing charge names during seed: %v", err)
		return
	}

	existMap := make(map[string]struct{}, len(existing))
	for _, name := range existing {
		existMap[name] = struct{}{}
	}

	toInsert := make([]models.ChargeName, 0, len(DefaultChargeNames))
	for _, name := range DefaultChargeNames {
		if _, ok := existMap[name]; !ok {
			toInsert = append(toInsert, models.ChargeName{Nama: name})
		}
	}

	if len(toInsert) > 0 {
		if err := d.DB.WithContext(ctx).Create(&toInsert).Error; err != nil {
			log.Printf("[WARN] [Server Seed] Failed to seed default charge names: %v", err)
		} else {
			log.Printf("[INFO] [Server Seed] Successfully seeded %d default charge names", len(toInsert))
		}
	}
}
