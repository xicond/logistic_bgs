package database

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"logistic_bgs/pkg/config"

	"github.com/sony/gobreaker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestInitCircuitBreaker(t *testing.T) {
	InitCircuitBreaker()
	require.NotNil(t, DBBreaker)
	assert.Equal(t, "PostgresConnectionBreaker", DBBreaker.Name())
	assert.Equal(t, gobreaker.StateClosed, DBBreaker.State())
}

func TestCircuitBreaker_IsSuccessful_Classification(t *testing.T) {
	InitCircuitBreaker()

	// 1. Success cases
	_, err := DBBreaker.Execute(func() (any, error) {
		return "ok", nil
	})
	assert.NoError(t, err)

	// Business errors should be counted as success by infrastructure breaker
	_, err = DBBreaker.Execute(func() (any, error) {
		return nil, gorm.ErrRecordNotFound
	})
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)

	_, err = DBBreaker.Execute(func() (any, error) {
		return nil, gorm.ErrDuplicatedKey
	})
	assert.ErrorIs(t, err, gorm.ErrDuplicatedKey)

	_, err = DBBreaker.Execute(func() (any, error) {
		return nil, context.Canceled
	})
	assert.ErrorIs(t, err, context.Canceled)

	// Non-connection SQL/schema errors must NOT trip the infrastructure breaker
	_, err = DBBreaker.Execute(func() (any, error) {
		return nil, errors.New("ERROR: there is no unique or exclusion constraint matching the ON CONFLICT specification (SQLSTATE 42P10)")
	})
	assert.Error(t, err)

	// Counts should still show 0 failures
	assert.Equal(t, uint32(0), DBBreaker.Counts().TotalFailures)

	// 2. Failure cases (connection / timeout / resource errors)
	_, err = DBBreaker.Execute(func() (any, error) {
		return nil, errors.New("pq: sorry, too many clients already")
	})
	assert.Error(t, err)
	assert.Equal(t, uint32(1), DBBreaker.Counts().TotalFailures)

	_, err = DBBreaker.Execute(func() (any, error) {
		return nil, errors.New("dial tcp 127.0.0.1:5432: connect: connection refused")
	})
	assert.Error(t, err)
	assert.Equal(t, uint32(2), DBBreaker.Counts().TotalFailures)

	_, err = DBBreaker.Execute(func() (any, error) {
		return nil, context.DeadlineExceeded
	})
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, uint32(3), DBBreaker.Counts().TotalFailures)
}

func TestCircuitBreaker_QueriesWorkInClosedState(t *testing.T) {
	InitCircuitBreaker()

	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "cb_test.db")

	dbInstance, err := Connect(cfg)
	require.NoError(t, err)
	require.NoError(t, dbInstance.AutoMigrate(&testUser{}))
	db := dbInstance.DB

	// 1. Create
	user := testUser{
		Username: "cb_user_1",
		FullName: "CB User 1",
		Role:     "staff",
		IsActive: true,
	}
	err = db.Create(&user).Error
	assert.NoError(t, err)
	assert.NotZero(t, user.ID)

	// 2. Query / Find
	var fetchedUser testUser
	err = db.Where("username = ?", "cb_user_1").First(&fetchedUser).Error
	assert.NoError(t, err)
	assert.Equal(t, "CB User 1", fetchedUser.FullName)

	// 3. Update
	err = db.Model(&fetchedUser).Update("full_name", "CB User Updated").Error
	assert.NoError(t, err)

	// 4. Raw & Row
	var count int64
	row := db.Raw("SELECT count(*) FROM users WHERE username = ?", "cb_user_1").Row()
	err = row.Scan(&count)
	assert.NoError(t, err)
	assert.Equal(t, int64(1), count)

	// 5. Transaction
	err = db.Transaction(func(tx *gorm.DB) error {
		u := testUser{
			Username: "cb_tx_user",
			FullName: "CB Tx User",
			Role:     "staff",
			IsActive: true,
		}
		return tx.Create(&u).Error
	})
	assert.NoError(t, err)

	// 6. Delete
	err = db.Where("username = ?", "cb_user_1").Delete(&testUser{}).Error
	assert.NoError(t, err)

	// State should still be closed and operational
	assert.Equal(t, gobreaker.StateClosed, DBBreaker.State())
}

func TestCircuitBreaker_TripsOnFailuresAndBlocksQueries(t *testing.T) {
	// Configure breaker with rapid tripping for deterministic testing
	var st gobreaker.Settings
	st.Name = "TestTripBreaker"
	st.MaxRequests = 1
	st.Interval = 5 * time.Second
	st.Timeout = 100 * time.Millisecond
	st.ReadyToTrip = func(counts gobreaker.Counts) bool {
		return counts.TotalFailures >= 3
	}
	st.IsSuccessful = func(err error) bool {
		return err == nil
	}

	testCB := gobreaker.NewCircuitBreaker(st)
	// Swap active DBBreaker and restore after test
	originalBreaker := DBBreaker
	DBBreaker = testCB
	defer func() {
		DBBreaker = originalBreaker
	}()

	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "cb_trip_test.db")

	dbInstance, err := Connect(cfg)
	require.NoError(t, err)
	require.NoError(t, dbInstance.AutoMigrate(&testUser{}))
	db := dbInstance.DB

	// Trigger 3 simulated failures to trip the circuit breaker
	for i := 0; i < 3; i++ {
		_, _ = testCB.Execute(func() (any, error) {
			return nil, errors.New("simulated database connection refused")
		})
	}

	assert.Equal(t, gobreaker.StateOpen, testCB.State())

	// When breaker is Open, queries must immediately fail with ErrOpenState
	var users []testUser
	queryErr := db.Find(&users).Error
	assert.ErrorIs(t, queryErr, gobreaker.ErrOpenState)

	createErr := db.Create(&testUser{Username: "blocked"}).Error
	assert.ErrorIs(t, createErr, gobreaker.ErrOpenState)

	execErr := db.Exec("DELETE FROM users").Error
	assert.ErrorIs(t, execErr, gobreaker.ErrOpenState)

	txErr := db.Transaction(func(tx *gorm.DB) error {
		return tx.Create(&testUser{Username: "tx_blocked"}).Error
	})
	assert.ErrorIs(t, txErr, gobreaker.ErrOpenState)

	// Wait for timeout to transition to Half-Open
	time.Sleep(150 * time.Millisecond)
	assert.Equal(t, gobreaker.StateHalfOpen, testCB.State())

	// Successful query in half-open should close the breaker
	var count int64
	err = db.Model(&testUser{}).Count(&count).Error
	assert.NoError(t, err)
	assert.Equal(t, gobreaker.StateClosed, testCB.State())
}
