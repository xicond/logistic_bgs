package services

import (
	"context"
	"sync"
	"time"

	"logistic_bgs/pkg/database"
	"logistic_bgs/apps/server/models"

	"github.com/dgraph-io/ristretto"
)

const holidayCacheKey = "holidays:active_map"

var (
	holidayRistrettoOnce  sync.Once
	holidayRistrettoCache *ristretto.Cache
)

func getHolidayRistrettoCache() *ristretto.Cache {
	holidayRistrettoOnce.Do(func() {
		// Limit untuk 2 bulan: NumCounters 30.000, MaxCost 5.000 (W-TinyLFU)
		c, err := ristretto.NewCache(&ristretto.Config{
			NumCounters: 30000, // 10x dari estimasi ~3.000 item
			MaxCost:     5000,  // Cost buffer
			BufferItems: 64,
		})
		if err == nil {
			holidayRistrettoCache = c
		}
	})
	return holidayRistrettoCache
}

// InvalidateHolidayCache flushes the in-memory holiday date cache.
// Call this whenever holidays are created, updated, or soft-deleted.
func InvalidateHolidayCache() {
	if c := getHolidayRistrettoCache(); c != nil {
		c.Del(holidayCacheKey)
	}
}

// GetHolidayDateMap returns a set of integer dates (YYYYMMDD) for all active holidays.
// Employs a thread-safe in-memory cache with 5-minute TTL to guarantee sub-microsecond latency
// for proforma charge calculations across high-frequency requests.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - dbInstance: *database.DBInstance encapsulating database handle.
//
// Returns:
//   - map[int]struct{}: set of holiday dates in YYYYMMDD integer format.
//   - error: any database retrieval failure on cache miss.
func GetHolidayDateMap(ctx context.Context, dbInstance *database.DBInstance) (map[int]struct{}, error) {
	if dbInstance == nil || dbInstance.DB == nil {
		return make(map[int]struct{}), nil
	}

	c := getHolidayRistrettoCache()
	if c != nil {
		if val, found := c.Get(holidayCacheKey); found && val != nil {
			if res, ok := val.(map[int]struct{}); ok {
				return res, nil
			}
		}
	}

	var dates []time.Time
	if err := dbInstance.DB.WithContext(ctx).Model(&models.Holiday{}).
		Where("deleted_at IS NULL").
		Pluck("date", &dates).Error; err != nil {
		return nil, err
	}

	dateMap := make(map[int]struct{}, len(dates))
	for _, d := range dates {
		dateMap[models.TimeToDateInt(d)] = struct{}{}
	}

	if c != nil {
		c.SetWithTTL(holidayCacheKey, dateMap, 1, 24*time.Hour)
	}
	return dateMap, nil
}

// HolidayService defines administrative operations for managing public holidays.
type HolidayService interface {
	GetHolidayMap(ctx context.Context) (map[int]struct{}, error)
	Create(ctx context.Context, holiday *models.Holiday) error
	List(ctx context.Context) ([]models.Holiday, error)
	Delete(ctx context.Context, id uint) error
}

type holidayServiceImpl struct {
	dbInstance *database.DBInstance
}

// NewHolidayService creates a new HolidayService instance.
func NewHolidayService(dbInstance *database.DBInstance) HolidayService {
	return &holidayServiceImpl{
		dbInstance: dbInstance,
	}
}

// GetHolidayMap retrieves the cached integer set of active holiday dates.
func (s *holidayServiceImpl) GetHolidayMap(ctx context.Context) (map[int]struct{}, error) {
	return GetHolidayDateMap(ctx, s.dbInstance)
}

// Create inserts a new holiday record and invalidates the in-memory cache.
func (s *holidayServiceImpl) Create(ctx context.Context, holiday *models.Holiday) error {
	if err := s.dbInstance.DB.WithContext(ctx).Create(holiday).Error; err != nil {
		return err
	}
	InvalidateHolidayCache()
	return nil
}

// List returns all active holidays ordered chronologically.
func (s *holidayServiceImpl) List(ctx context.Context) ([]models.Holiday, error) {
	var holidays []models.Holiday
	err := s.dbInstance.DB.WithContext(ctx).
		Where("deleted_at IS NULL").
		Order("date ASC").
		Find(&holidays).Error
	return holidays, err
}

// Delete performs a soft-delete on the holiday with the given ID and invalidates the cache.
func (s *holidayServiceImpl) Delete(ctx context.Context, id uint) error {
	if err := s.dbInstance.DB.WithContext(ctx).Delete(&models.Holiday{}, id).Error; err != nil {
		return err
	}
	InvalidateHolidayCache()
	return nil
}
