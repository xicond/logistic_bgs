package services

import (
	"context"

	serverDatabase "logistic_bgs/apps/server/database"
	"logistic_bgs/pkg/database"
)

// DefaultCommodities delegates to server database DefaultCommodities.
var DefaultCommodities = serverDatabase.DefaultCommodities

// DefaultChargeNames delegates to server database DefaultChargeNames.
var DefaultChargeNames = serverDatabase.DefaultChargeNames

// MigrateAndSeed delegates to server database AutoMigrate.
func MigrateAndSeed(ctx context.Context, d *database.DBInstance, driver ...string) error {
	return serverDatabase.AutoMigrate(ctx, d, driver...)
}
