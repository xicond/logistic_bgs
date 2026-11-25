package services

import (
	"context"
	"strings"
	"sync"
	"time"

	"logistic_bgs/pkg/database"
	"logistic_bgs/apps/server/models"
)

// CommodityService defines operations for managing and retrieving commodities for dropdown lookups.
type CommodityService interface {
	List(ctx context.Context, search string) ([]models.Commodity, error)
}

type commodityServiceImpl struct {
	dbInstance *database.DBInstance
	mu         sync.RWMutex
	cache      []models.Commodity
	cacheTime  time.Time
	cacheTTL   time.Duration
}

// NewCommodityService creates a new CommodityService instance with memory caching.
//
// Params:
//   - dbInstance: *database.DBInstance encapsulating the GORM connection pool.
//
// Returns:
//   - CommodityService: initialized service instance.
func NewCommodityService(dbInstance *database.DBInstance) CommodityService {
	return &commodityServiceImpl{
		dbInstance: dbInstance,
		cacheTTL:   10 * time.Minute,
	}
}

// List retrieves all active commodities, optionally filtered by name search, ordered alphabetically.
// Employs a thread-safe in-memory cache and in-memory filtering for sub-millisecond dropdown lookups.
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

	search = strings.TrimSpace(search)

	// Fetch all commodities from cache if valid
	var all []models.Commodity
	now := time.Now()

	s.mu.RLock()
	if len(s.cache) > 0 && now.Sub(s.cacheTime) < s.cacheTTL {
		all = s.cache
	}
	s.mu.RUnlock()

	// If cache miss or expired, fetch from database under write lock
	if all == nil {
		s.mu.Lock()
		// Double check under lock
		if len(s.cache) > 0 && now.Sub(s.cacheTime) < s.cacheTTL {
			all = s.cache
		} else {
			var fetched []models.Commodity
			if err := s.dbInstance.DB.WithContext(ctx).Model(&models.Commodity{}).Order("nama ASC").Find(&fetched).Error; err != nil {
				s.mu.Unlock()
				return nil, err
			}
			if fetched == nil {
				fetched = make([]models.Commodity, 0)
			}
			s.cache = fetched
			s.cacheTime = now
			all = fetched
		}
		s.mu.Unlock()
	}

	// If no search filter, return a copy of all cached commodities
	if search == "" {
		res := make([]models.Commodity, len(all))
		copy(res, all)
		return res, nil
	}

	// Filter in-memory with sub-millisecond execution
	searchTerm := strings.ToLower(search)
	filtered := make([]models.Commodity, 0, len(all))
	for _, c := range all {
		if strings.Contains(strings.ToLower(c.Nama), searchTerm) {
			filtered = append(filtered, c)
		}
	}

	return filtered, nil
}
