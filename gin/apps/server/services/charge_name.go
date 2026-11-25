package services

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"logistic_bgs/pkg/database"
	"logistic_bgs/apps/server/models"
)

// ErrChargeNameEmpty indicates the provided charge name is empty or blank.
var ErrChargeNameEmpty = errors.New("charge name cannot be empty")

// ChargeNameService defines operations for managing and retrieving charge names for dropdown lookups.
type ChargeNameService interface {
	List(ctx context.Context, search string) ([]models.ChargeName, error)
	Create(ctx context.Context, name string) (*models.ChargeName, error)
}

type chargeNameServiceImpl struct {
	dbInstance *database.DBInstance
	mu         sync.RWMutex
	cache      []models.ChargeName
	cacheTime  time.Time
	cacheTTL   time.Duration
}

// NewChargeNameService creates a new ChargeNameService instance with memory caching.
//
// Params:
//   - dbInstance: *database.DBInstance encapsulating the GORM connection pool.
//
// Returns:
//   - ChargeNameService: initialized service instance.
func NewChargeNameService(dbInstance *database.DBInstance) ChargeNameService {
	return &chargeNameServiceImpl{
		dbInstance: dbInstance,
		cacheTTL:   10 * time.Minute,
	}
}

// List retrieves all active charge names, optionally filtered by name search, ordered alphabetically.
// Employs a thread-safe in-memory cache and in-memory filtering for sub-millisecond dropdown lookups.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - search: string search substring filter on charge name.
//
// Returns:
//   - []models.ChargeName: list of active charge names.
//   - error: database retrieval error if any.
func (s *chargeNameServiceImpl) List(ctx context.Context, search string) ([]models.ChargeName, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	search = strings.TrimSpace(search)

	// Fetch all charge names from cache if valid
	var all []models.ChargeName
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
			var fetched []models.ChargeName
			if err := s.dbInstance.DB.WithContext(ctx).Model(&models.ChargeName{}).Order("nama ASC").Find(&fetched).Error; err != nil {
				s.mu.Unlock()
				return nil, err
			}
			if fetched == nil {
				fetched = make([]models.ChargeName, 0)
			}
			s.cache = fetched
			s.cacheTime = now
			all = fetched
		}
		s.mu.Unlock()
	}

	// If no search filter, return a copy of all cached charge names
	if search == "" {
		res := make([]models.ChargeName, len(all))
		copy(res, all)
		return res, nil
	}

	// Filter in-memory with sub-millisecond execution
	searchTerm := strings.ToLower(search)
	filtered := make([]models.ChargeName, 0, len(all))
	for _, c := range all {
		if strings.Contains(strings.ToLower(c.Nama), searchTerm) {
			filtered = append(filtered, c)
		}
	}

	return filtered, nil
}

// Create inserts a new charge name record if it does not already exist, invalidating the cache.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - name: string name of the charge to create.
//
// Returns:
//   - *models.ChargeName: created or existing charge name.
//   - error: validation or database persistence error if any.
func (s *chargeNameServiceImpl) Create(ctx context.Context, name string) (*models.ChargeName, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, ErrChargeNameEmpty
	}

	var existing models.ChargeName
	err := s.dbInstance.DB.WithContext(ctx).Where("LOWER(nama) = LOWER(?)", trimmed).First(&existing).Error
	if err == nil {
		return &existing, nil
	}

	item := models.ChargeName{Nama: trimmed}
	if err := s.dbInstance.DB.WithContext(ctx).Create(&item).Error; err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.cache = nil
	s.mu.Unlock()

	return &item, nil
}
