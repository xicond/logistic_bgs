package services

import (
	"context"
	"fmt"
	"testing"
	"time"

	"logistic_bgs/apps/server/dtos"
	"logistic_bgs/apps/server/models"

	"github.com/glebarez/sqlite"
	"github.com/go-gorm/caches/v4"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func TestRedisCacher_NilRedisSafe(t *testing.T) {
	cacher := NewRedisCacher(nil, 90*time.Second)
	assert.NotNil(t, cacher)

	// Force nil rdb to test nil-safety
	cacher.rdb = nil

	ctx := context.Background()
	q, err := cacher.Get(ctx, "test-key", &caches.Query[any]{})
	assert.NoError(t, err)
	assert.Nil(t, q)

	err = cacher.Store(ctx, "test-key", &caches.Query[any]{})
	assert.NoError(t, err)

	err = cacher.Invalidate(ctx)
	assert.NoError(t, err)
}

func TestRegisterGormCaches_Idempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.NoError(t, err)

	RegisterGormCaches(db)
	// Second invocation should be a no-op and not error
	RegisterGormCaches(db)
	assert.NotNil(t, db)
}

func TestActivityCountCache(t *testing.T) {
	filter := dtos.ActivityFilter{
		Client:        "Test Client",
		InstructionNo: "INS-101",
		ORNumber:      "OR-202",
		From:          "Jakarta",
		To:            "Bali",
		Start:         "2026-01-01",
		Due:           "2026-01-02",
	}

	key := buildActivityCountCacheKey(filter)
	assert.NotEmpty(t, key)

	// Clean slate
	InvalidateActivityCountCache()

	_, found := getCachedActivityCount(key)
	assert.False(t, found)

	setCachedActivityCount(key, 42)

	count, found := getCachedActivityCount(key)
	assert.True(t, found)
	assert.Equal(t, int64(42), count)

	InvalidateActivityCountCache()

	_, found = getCachedActivityCount(key)
	assert.False(t, found)
}

func TestActivityCountCache_BoundedRistrettoFallback(t *testing.T) {
	c := getActivityCountRistrettoCache()
	assert.NotNil(t, c)

	InvalidateActivityCountCache()
	defer InvalidateActivityCountCache()

	// Insert more than MaxCost (1,000) entries to verify bounded eviction
	for i := 0; i < 1200; i++ {
		setCachedActivityCount(fmt.Sprintf("count:bounded:%d", i), int64(i))
	}

	// Count how many keys remain in local Ristretto fallback
	present := 0
	for i := 0; i < 1200; i++ {
		if _, found := c.Get(fmt.Sprintf("count:bounded:%d", i)); found {
			present++
		}
	}
	assert.LessOrEqual(t, present, 1000)

	InvalidateActivityCountCache()
	for i := 0; i < 1200; i++ {
		_, found := c.Get(fmt.Sprintf("count:bounded:%d", i))
		assert.False(t, found)
	}
}

func TestGetCachedClients_And_Invalidate(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.NoError(t, err)

	err = db.AutoMigrate(&models.Client{})
	assert.NoError(t, err)

	// Clean slate
	InvalidateClientCache()

	client1 := models.Client{Nama: "Client One"}
	client2 := models.Client{Nama: "Client Two"}
	assert.NoError(t, db.Create(&client1).Error)
	assert.NoError(t, db.Create(&client2).Error)

	ctx := context.Background()
	clientsMap, err := getCachedClients(ctx, db)
	assert.NoError(t, err)
	assert.Len(t, clientsMap, 2)
	assert.Equal(t, "Client One", clientsMap[client1.ClientID].Nama)
	assert.Equal(t, "Client Two", clientsMap[client2.ClientID].Nama)

	// Repeated retrieval returns cached map
	clientsMap2, err := getCachedClients(ctx, db)
	assert.NoError(t, err)
	assert.Len(t, clientsMap2, 2)

	InvalidateClientCache()
}

func TestNewGormCachesPlugin(t *testing.T) {
	plugin := NewGormCachesPlugin(nil, 60*time.Second)
	assert.NotNil(t, plugin)
	assert.Equal(t, "gorm:caches", plugin.Name())
	assert.NotNil(t, plugin.Conf)
	assert.True(t, plugin.Conf.Easer)
	assert.NotNil(t, plugin.Conf.Cacher)
}
