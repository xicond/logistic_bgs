package database

import (
	"context"
	"errors"
	"fmt"
	"log"

	"logistic_bgs/apps/auth/models"
	"logistic_bgs/pkg/database"

	"gorm.io/gorm"
)

// AutoMigrate performs schema AutoMigration, schema updates, indexes, and seedings for the Auth domain.
func AutoMigrate(ctx context.Context, d *database.DBInstance) error {
	if d == nil || d.DB == nil {
		return errors.New("nil database instance")
	}

	// 1. AutoMigrate auth models
	err := d.AutoMigrate(
		&models.User{},
		&models.RefreshToken{},
		&models.Role{},
		&models.Permission{},
		&models.RolePermission{},
		&models.UserRole{},
	)
	if err != nil {
		return fmt.Errorf("auth AutoMigrate failed: %w", err)
	}

	// 2. Schema adjustments
	m := d.DB.Migrator()
	if m.HasColumn(&models.User{}, "email") {
		_ = m.DropColumn(&models.User{}, "email")
	}

	if m.HasTable(&models.Role{}) {
		if !m.HasColumn(&models.Role{}, "deleted_at") {
			_ = m.AddColumn(&models.Role{}, "deleted_at")
		}
		if d.DB.Name() == "postgres" {
			_ = d.DB.Exec(`DROP INDEX IF EXISTS idx_roles_name`).Error
			_ = d.DB.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_roles_name_active ON roles (name) WHERE deleted_at IS NULL`).Error
			_ = d.DB.Exec(`CREATE INDEX IF NOT EXISTS idx_roles_deleted ON roles (deleted_at)`).Error
		}
	}

	// 3. Ensure Auth indexes on PostgreSQL
	if d.DB.Name() == "postgres" {
		authIndexes := []string{
			`DO $$ BEGIN
				IF EXISTS (
					SELECT 1 FROM pg_indexes
					WHERE schemaname = 'public' AND indexname = 'idx_users_username'
					  AND indexdef NOT ILIKE '%WHERE (deleted_at IS NULL)%'
				) THEN
					DROP INDEX IF EXISTS idx_users_username;
				END IF;
			END $$;`,
			"CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username ON users (username) WHERE deleted_at IS NULL",
			"CREATE INDEX IF NOT EXISTS idx_users_role ON users (role)",
			"CREATE INDEX IF NOT EXISTS idx_users_active_deleted ON users (is_active, deleted_at)",
			"CREATE INDEX IF NOT EXISTS idx_users_deleted ON users (deleted_at)",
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
		for _, idx := range authIndexes {
			if err := d.DB.Exec(idx).Error; err != nil {
				log.Printf("[WARN] [Auth Migration] Failed to execute index statement '%s': %v", idx, err)
			}
		}
	}

	// 4. Seed default user & RBAC
	SeedDefaultUser(ctx, d)
	SeedRBAC(ctx, d)

	return nil
}

// MigrateAndSeed is an alias for AutoMigrate for backward compatibility.
func MigrateAndSeed(ctx context.Context, d *database.DBInstance) error {
	return AutoMigrate(ctx, d)
}

// SeedDefaultUser provisions the default "admin" account if no users exist.
func SeedDefaultUser(ctx context.Context, d *database.DBInstance) {
	if d == nil || d.DB == nil {
		return
	}
	var count int64
	if err := d.DB.WithContext(ctx).Model(&models.User{}).Count(&count).Error; err != nil {
		log.Printf("[WARN] [Auth Seed] Failed to count users during seed: %v", err)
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
			log.Printf("[ERROR] [Auth Seed] Failed to hash default admin password: %v", err)
			return
		}

		if err := d.DB.WithContext(ctx).Create(&adminUser).Error; err != nil {
			log.Printf("[ERROR] [Auth Seed] Failed to seed default admin user: %v", err)
		} else {
			log.Printf("[INFO] [Auth Seed] Seeded default admin user: username=admin password=password")
		}
	}
}

// SeedRBAC ensures default permissions, Admin role, and default user-role mappings exist.
func SeedRBAC(ctx context.Context, d *database.DBInstance) {
	if d == nil || d.DB == nil {
		return
	}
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
		{Resource: "quotation", Action: "admin", Slug: models.PermQuotationAdmin},
		{Resource: "quotation", Action: "all", Slug: models.PermQuotationAll},
		{Resource: "proforma", Action: "read", Slug: models.PermProformaRead},
		{Resource: "proforma", Action: "generate", Slug: models.PermProformaGenerate},
		{Resource: "proforma", Action: "all", Slug: models.PermProformaAll},
		{Resource: "invoice", Action: "read", Slug: models.PermInvoiceRead},
		{Resource: "invoice", Action: "write", Slug: models.PermInvoiceWrite},
		{Resource: "invoice", Action: "delete", Slug: models.PermInvoiceDelete},
		{Resource: "invoice", Action: "all", Slug: models.PermInvoiceAll},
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

	if adminRole.ID > 0 {
		var starPerm models.Permission
		if err := d.DB.WithContext(ctx).Where("slug = ?", models.PermAll).First(&starPerm).Error; err == nil {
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
