package database

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"logistic_bgs/pkg/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/plugin/dbresolver"
)

// TestDBResolver_AllowWithoutReplication verifies that Connect() runs seamlessly
// when no replica hosts or DSNs are provided ("allow tanpa replication untuk awal awal").
func TestDBResolver_AllowWithoutReplication(t *testing.T) {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "no_replica.db")
	cfg.DBReplicaHosts = ""
	cfg.DBReplicaDSNs = ""

	inst, err := Connect(cfg)
	require.NoError(t, err)
	_ = inst.AutoMigrate(&testUser{})
	require.NotNil(t, inst)
	_ = inst.AutoMigrate(&testUser{})
	require.NotNil(t, inst.DB)

	// 1. Create a user (Writer)
	user := testUser{
		Username: "no_rep_user",
		FullName: "No Replica User",
		Role:     "staff",
		IsActive: true,
	}
	err = inst.DB.Create(&user).Error
	assert.NoError(t, err)
	assert.NotZero(t, user.ID)

	// 2. Read user (Routes smoothly to fallback primary replica)
	var found testUser
	err = inst.DB.Where("username = ?", "no_rep_user").First(&found).Error
	assert.NoError(t, err)
	assert.Equal(t, "No Replica User", found.FullName)

	// 3. Read with explicit Write clause
	var foundWriter testUser
	err = inst.UseWriter(inst.DB).Where("username = ?", "no_rep_user").First(&foundWriter).Error
	assert.NoError(t, err)
	assert.Equal(t, "No Replica User", foundWriter.FullName)

	// 4. ReadDB / WriteDB helpers
	ctx := context.Background()
	var foundReadDB testUser
	err = inst.ReadDB(ctx).Where("username = ?", "no_rep_user").First(&foundReadDB).Error
	assert.NoError(t, err)
	assert.Equal(t, "No Replica User", foundReadDB.FullName)
}

// TestDBResolver_ConfiguredReplicas verifies multi-replica resolution when replicas are explicitly provided.
func TestDBResolver_ConfiguredReplicas(t *testing.T) {
	tempDir := t.TempDir()
	primaryPath := filepath.Join(tempDir, "multi_primary.db")
	replica1Path := filepath.Join(tempDir, "multi_replica1.db")
	replica2Path := filepath.Join(tempDir, "multi_replica2.db")

	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = primaryPath
	cfg.DBReplicaDSNs = replica1Path + "," + replica2Path

	inst, err := Connect(cfg)
	require.NoError(t, err)
	_ = inst.AutoMigrate(&testUser{})
	require.NotNil(t, inst)
	_ = inst.AutoMigrate(&testUser{})

	// The primary has the migrations and tables
	user := testUser{
		Username: "multi_user",
		FullName: "Multi Replica User",
		Role:     "staff",
		IsActive: true,
	}
	err = inst.WriteDB(context.Background()).Create(&user).Error
	assert.NoError(t, err)

	// Querying primary via WriteDB works
	var found testUser
	err = inst.WriteDB(context.Background()).Where("username = ?", "multi_user").First(&found).Error
	assert.NoError(t, err)
	assert.Equal(t, "Multi Replica User", found.FullName)
}

// TestDBResolver_ReadAfterWrite_InRequestAutoTracking verifies that within the same request context,
// any write mutation automatically transitions subsequent reads to route to Primary / Writer.
func TestDBResolver_ReadAfterWrite_InRequestAutoTracking(t *testing.T) {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "raw_tracking.db")

	inst, err := Connect(cfg)
	require.NoError(t, err)
	_ = inst.AutoMigrate(&testUser{})

	// Create a request-scoped context with WriteTracker
	ctx := WithReadAfterWriteTracker(context.Background())
	tracker := WriteTrackerFromContext(ctx)
	require.NotNil(t, tracker)
	assert.False(t, tracker.HasWritten())
	assert.False(t, ShouldRouteToWriter(ctx))

	// Initial Read before any mutation
	var users []testUser
	err = inst.DB.WithContext(ctx).Find(&users).Error
	assert.NoError(t, err)
	assert.False(t, tracker.HasWritten())

	// Mutation: Create
	newUser := testUser{
		Username: "raw_track_user",
		FullName: "RAW Track",
		Role:     "staff",
		IsActive: true,
	}
	err = inst.DB.WithContext(ctx).Create(&newUser).Error
	assert.NoError(t, err)

	// Tracker must now report written
	assert.True(t, tracker.HasWritten())
	assert.True(t, ShouldRouteToWriter(ctx))

	// Subsequent Read in same context routes to Writer automatically
	var found testUser
	tx := inst.DB.WithContext(ctx).Where("username = ?", "raw_track_user").First(&found)
	assert.NoError(t, tx.Error)
	assert.Equal(t, "RAW Track", found.FullName)
	mode := tx.Statement.Context.Value(dbresolver.ResolverModeKey("dbresolver:resolver_mode_key"))
	assert.Equal(t, dbresolver.ResolverModeSource, mode)
}

// TestDBResolver_ReadAfterWrite_ExplicitWithWriter verifies explicit context pinning with WithWriter.
func TestDBResolver_ReadAfterWrite_ExplicitWithWriter(t *testing.T) {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "raw_explicit.db")

	inst, err := Connect(cfg)
	require.NoError(t, err)
	_ = inst.AutoMigrate(&testUser{})

	ctxWriter := WithWriter(context.Background())
	assert.True(t, ShouldRouteToWriter(ctxWriter))

	var users []testUser
	tx := inst.DB.WithContext(ctxWriter).Find(&users)
	assert.NoError(t, tx.Error)
	mode := tx.Statement.Context.Value(dbresolver.ResolverModeKey("dbresolver:resolver_mode_key"))
	assert.Equal(t, dbresolver.ResolverModeSource, mode)
}

// TestDBResolver_StickyWriterUserWindow verifies cross-request replication lag protection
// for authenticated users using PinWriterForUser and IsWriterPinnedForUser.
func TestDBResolver_StickyWriterUserWindow(t *testing.T) {
	userID := uint(9999)
	ctx := context.Background()

	// Clear any previous state
	ClearWriterPinForUser(ctx, userID)
	assert.False(t, IsWriterPinnedForUser(ctx, userID))

	// Pin writer for 1 second window
	PinWriterForUser(ctx, userID, 1*time.Second)
	assert.True(t, IsWriterPinnedForUser(ctx, userID))

	// Verify ShouldRouteToWriter returns true when user ID is attached to context
	userCtx := WithContextUserID(context.Background(), userID)
	assert.True(t, ShouldRouteToWriter(userCtx))

	// Wait for expiration
	time.Sleep(1100 * time.Millisecond)
	assert.False(t, IsWriterPinnedForUser(ctx, userID))
	assert.False(t, ShouldRouteToWriter(userCtx))
}

// TestDBResolver_ReadAfterTransaction_AutoTracking verifies that after a transaction with a write commits,
// subsequent read queries in the same context outside the transaction automatically route to Primary / Writer.
func TestDBResolver_ReadAfterTransaction_AutoTracking(t *testing.T) {
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "raw_tx_tracking.db")

	inst, err := Connect(cfg)
	require.NoError(t, err)
	_ = inst.AutoMigrate(&testUser{})

	ctx := WithReadAfterWriteTracker(context.Background())
	tracker := WriteTrackerFromContext(ctx)
	require.NotNil(t, tracker)
	assert.False(t, tracker.HasWritten())

	var user testUser
	// Perform transaction with Create
	err = inst.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		u := testUser{
			Username: "tx_user",
			FullName: "Tx User",
			Role:     "staff",
			IsActive: true,
		}
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		user = u
		return nil
	})
	require.NoError(t, err)

	// Tracker must be marked
	assert.True(t, tracker.HasWritten())
	assert.True(t, ShouldRouteToWriter(ctx))

	// Subsequent Read outside transaction (e.g. s.GetByID(ctx, user.ID))
	var fetched testUser
	queryTx := inst.DB.WithContext(ctx).First(&fetched, user.ID)
	assert.NoError(t, queryTx.Error)
	assert.Equal(t, "Tx User", fetched.FullName)

	mode := queryTx.Statement.Context.Value(dbresolver.ResolverModeKey("dbresolver:resolver_mode_key"))
	assert.Equal(t, dbresolver.ResolverModeSource, mode)
}

func TestParseReplicaDSN(t *testing.T) {
	masterDefault := 25

	// 1. URL format with max_open_conns
	urlDSN := "postgres://user:pass@host:5432/db?sslmode=disable&max_open_conns=50"
	cleanURL, maxOpen1 := parseReplicaDSN(urlDSN, masterDefault)
	assert.Equal(t, 50, maxOpen1)
	assert.NotContains(t, cleanURL, "max_open_conns")
	assert.Contains(t, cleanURL, "sslmode=disable")

	// 2. Key-value format with max_open_conns
	kvDSN := "host=replica1 port=5432 user=postgres max_open_conns=60 dbname=test"
	cleanKV, maxOpen2 := parseReplicaDSN(kvDSN, masterDefault)
	assert.Equal(t, 60, maxOpen2)
	assert.NotContains(t, cleanKV, "max_open_conns")
	assert.Contains(t, cleanKV, "host=replica1")

	// 3. Semicolon format with max_open_conns
	semiDSN := "host=replica2 port=5432;max_open_conns=70"
	cleanSemi, maxOpen3 := parseReplicaDSN(semiDSN, masterDefault)
	assert.Equal(t, 70, maxOpen3)
	assert.NotContains(t, cleanSemi, "max_open_conns")
	assert.Contains(t, cleanSemi, "host=replica2")

	// 4. No max_open_conns specified -> Fallback to master default
	noMaxDSN := "host=replica3 port=5432 user=postgres dbname=test"
	cleanNoMax, maxOpen4 := parseReplicaDSN(noMaxDSN, masterDefault)
	assert.Equal(t, masterDefault, maxOpen4)
	assert.Equal(t, "host=replica3 port=5432 user=postgres dbname=test", cleanNoMax)
}

func TestDBResolver_PerReplicaMaxOpenConns(t *testing.T) {
	tempDir := t.TempDir()
	p := filepath.Join(tempDir, "master.db")
	r1 := filepath.Join(tempDir, "rep1.db") + ";max_open_conns=45"
	r2 := filepath.Join(tempDir, "rep2.db") // no max_open -> uses master 25

	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = p
	cfg.DBMaxOpenConns = 25
	cfg.DBReplicaDSNs = r1 + "," + r2

	dialectors, maxOpens := buildReplicaDialectors(cfg, nil)
	require.Len(t, dialectors, 2)
	require.Len(t, maxOpens, 2)
	assert.Equal(t, 45, maxOpens[0])
	assert.Equal(t, 25, maxOpens[1]) // fallback to master

	inst, err := Connect(cfg)
	require.NoError(t, err)
	_ = inst.AutoMigrate(&testUser{})
	require.NotNil(t, inst)
	_ = inst.AutoMigrate(&testUser{})
}
