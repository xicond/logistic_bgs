package services

import (
	"context"

	authDatabase "logistic_bgs/apps/auth/database"
	"logistic_bgs/pkg/database"
)

// MigrateAndSeed delegates to auth database AutoMigrate.
func MigrateAndSeed(ctx context.Context, d *database.DBInstance) error {
	return authDatabase.AutoMigrate(ctx, d)
}
