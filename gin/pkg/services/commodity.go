package services

import (
	"context"
	"strings"

	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/models"
)

// CommodityService defines operations for managing and retrieving commodities for dropdown lookups.
type CommodityService interface {
	List(ctx context.Context, search string) ([]models.Commodity, error)
}

type commodityServiceImpl struct {
	dbInstance *database.DBInstance
}

// NewCommodityService creates a new CommodityService instance.
//
// Params:
//   - dbInstance: *database.DBInstance encapsulating the GORM connection pool.
//
// Returns:
//   - CommodityService: initialized service instance.
func NewCommodityService(dbInstance *database.DBInstance) CommodityService {
	return &commodityServiceImpl{
		dbInstance: dbInstance,
	}
}

// List retrieves all active commodities, optionally filtered by name search, ordered alphabetically.
// Employs pre-allocated slices and case-insensitive matching for optimal lookup performance.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - search: string search substring filter on commodity name.
//
// Returns:
//   - []models.Commodity: list of active commodities.
//   - error: database retrieval error if any.
func (s *commodityServiceImpl) List(ctx context.Context, search string) ([]models.Commodity, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	db := s.dbInstance.DB.WithContext(ctx).Model(&models.Commodity{}).Where("deleted_at IS NULL")

	search = strings.TrimSpace(search)
	if search != "" {
		term := "%" + strings.ToLower(search) + "%"
		db = db.Where("LOWER(nama) LIKE ?", term)
	}

	var commodities []models.Commodity
	if err := db.Order("nama ASC").Find(&commodities).Error; err != nil {
		return nil, err
	}

	if commodities == nil {
		commodities = make([]models.Commodity, 0)
	}

	return commodities, nil
}
