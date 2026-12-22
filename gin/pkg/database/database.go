package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strconv"
	"strings"
	"time"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/redis"
	"logistic_bgs/pkg/validator"

	"github.com/sony/gobreaker"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/plugin/dbresolver"
)

// DialectorFactory builds a gorm.Dialector from a DSN/name string.
type DialectorFactory func(dsn string) gorm.Dialector

var customDialectors = map[string]DialectorFactory{}

// RegisterDialector registers a custom GORM dialector factory for the given driver name
// (used to keep test-only drivers such as sqlite out of production binaries).
func RegisterDialector(driver string, factory DialectorFactory) {
	if driver != "" && factory != nil {
		customDialectors[driver] = factory
	}
}

// DBBreaker is the global database circuit breaker instance to prevent cascading failures
// when the underlying database experiences downtime or connection saturation.
var DBBreaker *gobreaker.CircuitBreaker

func init() {
	InitCircuitBreaker()
}

// InitCircuitBreaker initializes the PostgreSQL connection circuit breaker with
// threshold-based tripping, half-open trial concurrency limits, and intelligent
// error classification distinguishing system infrastructure failures from business logic errors.
func InitCircuitBreaker() {
	var st gobreaker.Settings
	st.Name = "PostgresConnectionBreaker"
	st.MaxRequests = 3             // Jumlah request yang diizinkan saat setengah terbuka (half-open)
	st.Interval = 10 * time.Second // Jangka waktu clearing counts di state closed
	st.Timeout = 30 * time.Second  // Durasi state open sebelum mencoba masuk ke half-open

	// Kustomisasi kapan breaker harus TRIP (Open)
	st.ReadyToTrip = func(counts gobreaker.Counts) bool {
		// Trip jika persentase kegagalan melebihi 50% dengan minimal 5 request
		failureRatio := float64(counts.TotalFailures) / float64(counts.Requests)
		return counts.Requests >= 5 && failureRatio >= 0.5
	}

	// Filter error apa saja yang dianggap kegagalan sistem oleh breaker.
	// Hanya error koneksi, timeout, atau resource DB yang men-trip breaker;
	// error bisnis maupun error schema/SQL non-koneksi (misal ON CONFLICT, syntax, constraint) tidak memblokir seluruh query DB.
	st.IsSuccessful = func(err error) bool {
		if err == nil || errors.Is(err, context.Canceled) {
			return true
		}

		if errors.Is(err, context.DeadlineExceeded) {
			return false
		}

		errStr := strings.ToLower(err.Error())
		if strings.Contains(errStr, "too many clients already") ||
			strings.Contains(errStr, "remaining connection slots are reserved") ||
			strings.Contains(errStr, "connection refused") ||
			strings.Contains(errStr, "connection reset by peer") ||
			strings.Contains(errStr, "broken pipe") ||
			strings.Contains(errStr, "i/o timeout") ||
			strings.Contains(errStr, "connection timed out") ||
			strings.Contains(errStr, "dial tcp") ||
			strings.Contains(errStr, "bad connection") ||
			strings.Contains(errStr, "database is closed") ||
			strings.Contains(errStr, "server closed the connection unexpectedly") ||
			strings.Contains(errStr, "terminating connection due to") ||
			strings.Contains(errStr, "the database system is starting up") ||
			strings.Contains(errStr, "the database system is shutting down") ||
			strings.Contains(errStr, "cannot connect now") ||
			strings.Contains(errStr, "unexpected eof") {
			return false
		}

		return true
	}

	st.OnStateChange = func(name string, from gobreaker.State, to gobreaker.State) {
		log.Printf("[WARN] [CircuitBreaker] %s state changed from %s to %s", name, from, to)
	}

	DBBreaker = gobreaker.NewCircuitBreaker(st)
}

// CircuitBreakerPlugin is a GORM plugin that wraps all query execution callbacks
// (create, query, update, delete, row, raw) and transaction beginners within a CircuitBreaker.
type CircuitBreakerPlugin struct {
	cb *gobreaker.CircuitBreaker
}

// NewCircuitBreakerPlugin creates a GORM plugin wrapping queries with the circuit breaker.
// If cb is nil, it falls back to the global DBBreaker.
func NewCircuitBreakerPlugin(cb *gobreaker.CircuitBreaker) *CircuitBreakerPlugin {
	return &CircuitBreakerPlugin{cb: cb}
}

// Name returns the unique identifier for the GORM plugin.
func (p *CircuitBreakerPlugin) Name() string {
	return "gorm:circuit_breaker"
}

// Initialize registers circuit breaker wrappers across all GORM execution callbacks and ConnPool.
func (p *CircuitBreakerPlugin) Initialize(db *gorm.DB) error {
	getBreaker := func() *gobreaker.CircuitBreaker {
		if p.cb != nil {
			return p.cb
		}
		return DBBreaker
	}

	wrap := func(original func(*gorm.DB)) func(*gorm.DB) {
		return func(d *gorm.DB) {
			if d.Error != nil {
				return
			}
			cb := getBreaker()
			if cb == nil {
				original(d)
				return
			}

			_, err := cb.Execute(func() (any, error) {
				original(d)
				return nil, d.Error
			})

			if err != nil && d.Error == nil {
				_ = d.AddError(err)
			}
		}
	}

	// 1. Create callback
	if orig := db.Callback().Create().Get("gorm:create"); orig != nil {
		if err := db.Callback().Create().Replace("gorm:create", wrap(orig)); err != nil {
			return err
		}
	}

	// 2. Query callback
	if orig := db.Callback().Query().Get("gorm:query"); orig != nil {
		if err := db.Callback().Query().Replace("gorm:query", wrap(orig)); err != nil {
			return err
		}
	}

	// 3. Update callback
	if orig := db.Callback().Update().Get("gorm:update"); orig != nil {
		if err := db.Callback().Update().Replace("gorm:update", wrap(orig)); err != nil {
			return err
		}
	}

	// 4. Delete callback
	if orig := db.Callback().Delete().Get("gorm:delete"); orig != nil {
		if err := db.Callback().Delete().Replace("gorm:delete", wrap(orig)); err != nil {
			return err
		}
	}

	// 5. Row callback
	if orig := db.Callback().Row().Get("gorm:row"); orig != nil {
		if err := db.Callback().Row().Replace("gorm:row", wrap(orig)); err != nil {
			return err
		}
	}

	// 6. Raw callback
	if orig := db.Callback().Raw().Get("gorm:raw"); orig != nil {
		if err := db.Callback().Raw().Replace("gorm:raw", wrap(orig)); err != nil {
			return err
		}
	}

	// 7. Wrap ConnPool to protect BeginTx / explicit transactions
	if db.ConnPool != nil {
		if _, alreadyWrapped := db.ConnPool.(*circuitBreakerConnPool); !alreadyWrapped {
			db.ConnPool = &circuitBreakerConnPool{
				ConnPool:   db.ConnPool,
				getBreaker: getBreaker,
			}
			if db.Statement != nil {
				db.Statement.ConnPool = db.ConnPool
			}
		}
	}

	return nil
}

type circuitBreakerConnPool struct {
	gorm.ConnPool
	getBreaker func() *gobreaker.CircuitBreaker
}

// BeginTx intercepts explicit transaction starts (db.Begin / db.Transaction) with the circuit breaker.
func (p *circuitBreakerConnPool) BeginTx(ctx context.Context, opt *sql.TxOptions) (gorm.ConnPool, error) {
	cb := p.getBreaker()
	if cb == nil {
		if beginner, ok := p.ConnPool.(gorm.ConnPoolBeginner); ok {
			return beginner.BeginTx(ctx, opt)
		}
		if beginner, ok := p.ConnPool.(gorm.TxBeginner); ok {
			return beginner.BeginTx(ctx, opt)
		}
		return nil, gorm.ErrInvalidTransaction
	}

	var res gorm.ConnPool
	_, err := cb.Execute(func() (any, error) {
		if beginner, ok := p.ConnPool.(gorm.ConnPoolBeginner); ok {
			var bErr error
			res, bErr = beginner.BeginTx(ctx, opt)
			return nil, bErr
		}
		if beginner, ok := p.ConnPool.(gorm.TxBeginner); ok {
			var bErr error
			res, bErr = beginner.BeginTx(ctx, opt)
			return nil, bErr
		}
		return nil, gorm.ErrInvalidTransaction
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// GetDBConn implements gorm.GetDBConnector so db.DB() continues to return the underlying *sql.DB.
func (p *circuitBreakerConnPool) GetDBConn() (*sql.DB, error) {
	if connector, ok := p.ConnPool.(gorm.GetDBConnector); ok {
		return connector.GetDBConn()
	}
	if sqldb, ok := p.ConnPool.(*sql.DB); ok {
		return sqldb, nil
	}
	return nil, gorm.ErrInvalidDB
}

func (p *circuitBreakerConnPool) SetMaxOpenConns(n int) {
	if s, ok := p.ConnPool.(interface{ SetMaxOpenConns(int) }); ok {
		s.SetMaxOpenConns(n)
	}
}

func (p *circuitBreakerConnPool) SetMaxIdleConns(n int) {
	if s, ok := p.ConnPool.(interface{ SetMaxIdleConns(int) }); ok {
		s.SetMaxIdleConns(n)
	}
}

func (p *circuitBreakerConnPool) SetConnMaxLifetime(d time.Duration) {
	if s, ok := p.ConnPool.(interface{ SetConnMaxLifetime(time.Duration) }); ok {
		s.SetConnMaxLifetime(d)
	}
}

func (p *circuitBreakerConnPool) SetConnMaxIdleTime(d time.Duration) {
	if s, ok := p.ConnPool.(interface{ SetConnMaxIdleTime(time.Duration) }); ok {
		s.SetConnMaxIdleTime(d)
	}
}

// DBInstance encapsulates the GORM database connection wrapper
// providing a thread-safe handle for queries and transactions.
type DBInstance struct {
	DB *gorm.DB
}

// Connect initializes the GORM database connection using either PostgreSQL or SQLite,
// configures connection pool limits, executes auto-migrations, and seeds the default administrator.
func Connect(cfg *config.Config) (*DBInstance, error) {
	var gormDialector gorm.Dialector

	logLevel := logger.Warn
	if cfg.AppEnv == "development" {
		logLevel = logger.Info
	} else if cfg.AppEnv == "production" {
		logLevel = logger.Error
	}

	dbLogger := logger.New(
		log.Default(),
		logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  logLevel,
			IgnoreRecordNotFoundError: true,
			Colorful:                  cfg.AppEnv != "production",
		},
	)

	gormConfig := &gorm.Config{
		Logger: dbLogger,
		// PrepareStmt: true creates a prepared statement cache which speeds up repeated queries
		PrepareStmt: true,
		// Bound prepared statements safely using GORM's internal stmt_store LRU + TTL eviction
		PrepareStmtMaxSize: 500,
		PrepareStmtTTL:     15 * time.Minute,
		// SkipDefaultTransaction disables implicit transactions for single operations to maximize write throughput
		SkipDefaultTransaction: true,
	}

	if factory, ok := customDialectors[cfg.DBDriver]; ok {
		gormDialector = factory(cfg.DBName)
	} else if cfg.DBDriver == "sqlite" {
		return nil, fmt.Errorf("sqlite driver is only available in test builds (import logistic_bgs/pkg/database/sqlite)")
	} else {
		dsn := fmt.Sprintf(
			"host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=Asia/Jakarta",
			cfg.DBHost, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBPort, cfg.DBSSLMode,
		)
		gormDialector = postgres.Open(dsn)
	}

	var db *gorm.DB
	var err error
	maxAttempts := 12
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		db, err = gorm.Open(gormDialector, gormConfig)
		if err == nil {
			if sqlDB, dbErr := db.DB(); dbErr == nil {
				pingCtx, pingCancel := context.WithTimeout(context.Background(), 3*time.Second)
				err = sqlDB.PingContext(pingCtx)
				pingCancel()
				if err == nil {
					break
				}
			}
		}

		if attempt < maxAttempts {
			log.Printf("[WARN] [Database] Connecting to %s:%s (attempt %d/%d) failed: %v. Retrying in 2s...",
				cfg.DBHost, cfg.DBPort, attempt, maxAttempts, err)
			time.Sleep(3 * time.Second)
		}
	}

	if err != nil {
		log.Printf("[ERROR] failed to connect to database after %d attempts: %v", maxAttempts, err)
		return nil, fmt.Errorf("failed to connect to database after %d attempts: %w", maxAttempts, err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Printf("[ERROR] failed to get sql.DB instance: %v", err)
		return nil, fmt.Errorf("failed to get sql.DB instance: %w", err)
	}

	// Optimize connection pool
	sqlDB.SetMaxOpenConns(cfg.DBMaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.DBMaxIdleConns)
	sqlDB.SetConnMaxLifetime(time.Duration(cfg.DBConnMaxLifetimeMinutes) * time.Minute)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	// Apply circuit breaker plugin to protect all queries and transactions
	if DBBreaker == nil {
		InitCircuitBreaker()
	}
	if err := db.Use(NewCircuitBreakerPlugin(nil)); err != nil {
		log.Printf("[WARN] [Database] Failed to register circuit breaker plugin: %v", err)
	}

	// Configure gorm.io/plugin/dbresolver for Read-Write separation.
	// Allow running without replication initially: if no replicas are defined,
	// the primary writer dialector acts as the single replica fallback so dbresolver
	// functions smoothly and seamlessly without requiring replicas.
	replicaDialectors, replicaMaxOpens := buildReplicaDialectors(cfg, gormDialector)
	resolverCfg := dbresolver.Config{
		Sources:           []gorm.Dialector{gormDialector},
		Replicas:          replicaDialectors,
		Policy:            dbresolver.RandomPolicy{},
		TraceResolverMode: cfg.AppEnv == "development" || cfg.AppEnv == "test",
	}

	resolverPlugin := dbresolver.Register(resolverCfg).
		SetMaxOpenConns(cfg.DBMaxOpenConns).
		SetMaxIdleConns(cfg.DBMaxIdleConns).
		SetConnMaxLifetime(time.Duration(cfg.DBConnMaxLifetimeMinutes) * time.Minute).
		SetConnMaxIdleTime(5 * time.Minute)

	if err := db.Use(resolverPlugin); err != nil {
		log.Printf("[WARN] [Database] Failed to register dbresolver plugin: %v", err)
	} else {
		log.Printf("[INFO] [Database] dbresolver registered with %d replica(s)", len(replicaDialectors))
	}

	// Apply individual MaxOpenConns to each replica pool (if custom specified in DSN, otherwise master's DBMaxOpenConns)
	poolIdx := 0
	_ = resolverPlugin.Call(func(connPool gorm.ConnPool) error {
		// Index 0 is the primary Source pool; subsequent pools are replicas in order
		if poolIdx > 0 {
			repIdx := poolIdx - 1
			if repIdx < len(replicaMaxOpens) {
				limit := replicaMaxOpens[repIdx]
				if setter, ok := connPool.(interface{ SetMaxOpenConns(int) }); ok {
					setter.SetMaxOpenConns(limit)
				}
			}
		}
		poolIdx++
		return nil
	})

	// Register Read-After-Write and replication lag anomaly callbacks
	registerReadAfterWriteCallbacks(db)

	instance := &DBInstance{DB: db}
	validator.SetDefaultDB(db)
	return instance, nil
}

// AutoMigrate runs auto migrations on the primary writer DB for the given models.
func (d *DBInstance) AutoMigrate(dst ...interface{}) error {
	if d == nil || d.DB == nil {
		return errors.New("nil database handle")
	}
	return d.DB.Clauses(dbresolver.Write).AutoMigrate(dst...)
}

// parseReplicaDSN parses an individual replica DSN and extracts MaxOpenConns if specified.
// Supported syntax within DSN:
//   - URL query parameter: ?max_open_conns=50 or &max_open_conns=50 (also max_open, max_connections)
//   - Key-value pair: max_open_conns=50
//   - Semicolon suffix: ;max_open_conns=50
//
// If no max_open_conns is provided, it falls back to defaultMaxOpen (master setting).
func parseReplicaDSN(rawDSN string, defaultMaxOpen int) (string, int) {
	raw := strings.TrimSpace(rawDSN)
	if raw == "" {
		return "", defaultMaxOpen
	}

	maxOpen := defaultMaxOpen

	// 1. URL format (e.g. postgres:// or postgresql://)
	if strings.HasPrefix(raw, "postgres://") || strings.HasPrefix(raw, "postgresql://") {
		if u, err := url.Parse(raw); err == nil {
			q := u.Query()
			for _, paramKey := range []string{"max_open_conns", "max_open", "max_connections"} {
				if val := q.Get(paramKey); val != "" {
					if n, err := strconv.Atoi(val); err == nil && n > 0 {
						maxOpen = n
					}
					q.Del(paramKey)
				}
			}
			u.RawQuery = q.Encode()
			return u.String(), maxOpen
		}
	}

	// 2. Semicolon suffix (e.g. "host=replica1 ...;max_open_conns=50")
	if idx := strings.Index(raw, ";"); idx != -1 {
		mainPart := strings.TrimSpace(raw[:idx])
		extraPart := strings.TrimSpace(raw[idx+1:])
		raw = mainPart
		for _, part := range strings.Split(extraPart, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 {
				k := strings.ToLower(strings.TrimSpace(kv[0]))
				if k == "max_open_conns" || k == "max_open" || k == "max_connections" {
					if n, err := strconv.Atoi(strings.TrimSpace(kv[1])); err == nil && n > 0 {
						maxOpen = n
					}
				}
			}
		}
	}

	// 3. Key-Value pairs (e.g. "host=replica1 port=5432 user=... max_open_conns=50")
	parts := strings.Fields(raw)
	var cleanParts []string
	for _, p := range parts {
		kv := strings.SplitN(p, "=", 2)
		if len(kv) == 2 {
			k := strings.ToLower(strings.TrimSpace(kv[0]))
			if k == "max_open_conns" || k == "max_open" || k == "max_connections" {
				if n, err := strconv.Atoi(strings.TrimSpace(kv[1])); err == nil && n > 0 {
					maxOpen = n
				}
				continue // Strip custom parameter so PostgreSQL driver does not error on unknown option
			}
		}
		cleanParts = append(cleanParts, p)
	}

	cleanDSN := strings.Join(cleanParts, " ")
	return cleanDSN, maxOpen
}

// buildReplicaDialectors resolves read replica dialectors from configuration along with
// their corresponding MaxOpenConns limits (per-replica custom or master fallback).
// If no replica hosts or DSNs are specified, it returns the primary dialector as fallback
// allowing graceful single-instance deployment without requiring replication initially.
func buildReplicaDialectors(cfg *config.Config, primaryDialector gorm.Dialector) ([]gorm.Dialector, []int) {
	var replicas []gorm.Dialector
	var maxOpens []int
	defaultMasterMax := cfg.DBMaxOpenConns

	// 1. Direct DSNs (comma-separated)
	if strings.TrimSpace(cfg.DBReplicaDSNs) != "" {
		rawDSNs := strings.Split(cfg.DBReplicaDSNs, ",")
		for _, raw := range rawDSNs {
			cleanDSN, maxOpen := parseReplicaDSN(raw, defaultMasterMax)
			if cleanDSN == "" {
				continue
			}
			if factory, ok := customDialectors[cfg.DBDriver]; ok {
				replicas = append(replicas, factory(cleanDSN))
			} else {
				replicas = append(replicas, postgres.Open(cleanDSN))
			}
			maxOpens = append(maxOpens, maxOpen)
		}
	}

	// 2. Replica hosts (comma-separated host or host:port)
	if len(replicas) == 0 && strings.TrimSpace(cfg.DBReplicaHosts) != "" {
		hosts := strings.Split(cfg.DBReplicaHosts, ",")
		for _, hostRaw := range hosts {
			h := strings.TrimSpace(hostRaw)
			if h == "" {
				continue
			}
			port := cfg.DBPort
			if strings.Contains(h, ":") {
				parts := strings.SplitN(h, ":", 2)
				h = parts[0]
				port = parts[1]
			}
			dsn := fmt.Sprintf(
				"host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=Asia/Jakarta",
				h, cfg.DBUser, cfg.DBPassword, cfg.DBName, port, cfg.DBSSLMode,
			)
			replicas = append(replicas, postgres.Open(dsn))
			maxOpens = append(maxOpens, defaultMasterMax)
		}
	}

	// 3. Fallback when no replicas configured: use primary dialector and master max open conns
	if len(replicas) == 0 {
		replicas = append(replicas, primaryDialector)
		maxOpens = append(maxOpens, defaultMasterMax)
	}

	return replicas, maxOpens
}

// registerReadAfterWriteCallbacks sets up callback handlers on Query, Row, Raw, Create, Update, Delete
// to automatically intercept and prevent Replication Lag Anomalies by routing reads to the Primary / Writer DB.
func registerReadAfterWriteCallbacks(db *gorm.DB) {
	routeToWriterIfRequired := func(d *gorm.DB) {
		if d.Statement != nil && d.Statement.Context != nil {
			if ShouldRouteToWriter(d.Statement.Context) {
				dbresolver.Write.ModifyStatement(d.Statement)
			}
		}
	}

	// Register on Query, Row, and Raw after gorm:db_resolver and before query execution
	if cb := db.Callback().Query().Get("gorm:db_resolver"); cb != nil {
		_ = db.Callback().Query().After("gorm:db_resolver").Before("gorm:query").
			Register("gorm:read_after_write_query", routeToWriterIfRequired)
	}
	if cb := db.Callback().Row().Get("gorm:db_resolver"); cb != nil {
		_ = db.Callback().Row().After("gorm:db_resolver").Before("gorm:row").
			Register("gorm:read_after_write_row", routeToWriterIfRequired)
	}
	if cb := db.Callback().Raw().Get("gorm:db_resolver"); cb != nil {
		_ = db.Callback().Raw().After("gorm:db_resolver").Before("gorm:raw").
			Register("gorm:read_after_write_raw", routeToWriterIfRequired)
	}

	// Auto-track writes in request context
	markContextAsWritten := func(d *gorm.DB) {
		if d.Error == nil && d.Statement != nil && d.Statement.Context != nil {
			MarkContextAsWritten(d.Statement.Context)
		}
	}

	_ = db.Callback().Create().After("gorm:create").Register("gorm:raw_track_create", markContextAsWritten)
	_ = db.Callback().Update().After("gorm:update").Register("gorm:raw_track_update", markContextAsWritten)
	_ = db.Callback().Delete().After("gorm:delete").Register("gorm:raw_track_delete", markContextAsWritten)
}

// UserHasActiveRole checks if a user has at least one valid role assigned.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - userID: uint user primary key.
//
// Returns:
//   - bool: true if user is associated with at least one active role.
//   - error: database query error if any.
func (d *DBInstance) UserHasActiveRole(ctx context.Context, userID uint) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	var count int64
	err := d.DB.WithContext(ctx).Table("roles").
		Where("roles.deleted_at IS NULL AND EXISTS (SELECT 1 FROM user_roles WHERE user_roles.role_id = roles.id AND user_roles.user_id = ?)", userID).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// GetUserPermissions queries distinct permission slugs granted to a user across all assigned roles.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - userID: uint user primary key.
//
// Returns:
//   - []string: slice of distinct permission slug strings (never nil).
//   - error: database query error if any.
func (d *DBInstance) GetUserPermissions(ctx context.Context, userID uint) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var slugs []string
	err := d.DB.WithContext(ctx).Table("permissions").
		Where("EXISTS (SELECT 1 FROM role_permissions JOIN roles ON roles.id = role_permissions.role_id WHERE role_permissions.permission_id = permissions.id AND roles.deleted_at IS NULL AND EXISTS (SELECT 1 FROM user_roles WHERE user_roles.role_id = role_permissions.role_id AND user_roles.user_id = ?))", userID).
		Pluck("slug", &slugs).Error

	if err != nil {
		return nil, err
	}

	if slugs == nil {
		slugs = make([]string, 0)
	}

	return slugs, nil
}

// GetUserRoles queries distinct role names assigned to a user across user_roles.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - userID: uint user primary key.
//
// Returns:
//   - []string: slice of distinct role name strings (never nil).
//   - error: database query error if any.
func (d *DBInstance) GetUserRoles(ctx context.Context, userID uint) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var roles []string
	err := d.DB.WithContext(ctx).Table("roles").
		Where("roles.deleted_at IS NULL AND EXISTS (SELECT 1 FROM user_roles WHERE user_roles.role_id = roles.id AND user_roles.user_id = ?)", userID).
		Pluck("name", &roles).Error

	if err != nil {
		return nil, err
	}

	if roles == nil {
		roles = make([]string, 0)
	}

	return roles, nil
}

// GetRolePermissions queries distinct permission slugs assigned to a specific role name.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - roleName: string unique role name (e.g. 'Admin', 'Staff').
//
// Returns:
//   - []string: slice of distinct permission slug strings (never nil).
//   - error: database query error if any.
func (d *DBInstance) GetRolePermissions(ctx context.Context, roleName string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var slugs []string
	err := d.DB.WithContext(ctx).Table("permissions").
		Where("EXISTS (SELECT 1 FROM role_permissions WHERE role_permissions.permission_id = permissions.id AND EXISTS (SELECT 1 FROM roles WHERE roles.id = role_permissions.role_id AND LOWER(roles.name) = LOWER(?) AND roles.deleted_at IS NULL))", roleName).
		Pluck("slug", &slugs).Error

	if err != nil {
		return nil, err
	}

	if slugs == nil {
		slugs = make([]string, 0)
	}

	return slugs, nil
}

// CheckUserActiveAndNotDeleted performs a fast count/exists query to verify that a user exists,
// is active, and has not been soft-deleted.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - userID: uint user primary key.
//
// Returns:
//   - bool: true if user is active and not deleted, false otherwise.
//   - error: database query error if any.
func (d *DBInstance) CheckUserActiveAndNotDeleted(ctx context.Context, userID uint) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	var exists int64
	err := d.DB.WithContext(ctx).Table("users").
		Where("id = ? AND is_active = true AND deleted_at IS NULL", userID).
		Limit(1).
		Count(&exists).Error

	if err != nil {
		return false, err
	}

	return exists > 0, nil
}

// UserHasPermission checks if a given user has been granted a specific permission slug.
// Employs Redis role-permission caching with fallback to database.
//
// Params:
//   - ctx: context.Context supporting cancellation signal from caller.
//   - userID: uint user primary key.
//   - slug: string permission slug to verify (e.g. 'client:read').
//
// Returns:
//   - bool: true if permission is granted, false otherwise.
//   - error: database query error if any.
func (d *DBInstance) UserHasPermission(ctx context.Context, userID uint, slug string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	roles, err := d.GetUserRoles(ctx, userID)
	if err != nil {
		return false, err
	}

	candidates := getHierarchicalPermissionCandidates(slug)
	candMap := make(map[string]struct{}, len(candidates))
	for _, c := range candidates {
		candMap[c] = struct{}{}
	}

	for _, role := range roles {
		perms, _ := redis.GetRolePermissions(ctx, role)
		if perms == nil {
			dbPerms, err := d.GetRolePermissions(ctx, role)
			if err != nil {
				return false, err
			}
			_ = redis.SetRolePermissions(ctx, role, dbPerms, 24*time.Hour)
			perms = dbPerms
		}

		for _, p := range perms {
			if _, ok := candMap[p]; ok {
				return true, nil
			}
		}
	}

	return false, nil
}

// getHierarchicalPermissionCandidates generates candidate permission slugs matching hierarchical wildcards.
func getHierarchicalPermissionCandidates(slug string) []string {
	trimmed := strings.TrimSpace(slug)
	if trimmed == "" {
		return []string{"*"}
	}

	candidates := []string{"*"}
	parts := strings.Split(trimmed, ":")
	for i := 1; i < len(parts); i++ {
		candidates = append(candidates, strings.Join(parts[:i], ":")+":*")
	}
	candidates = append(candidates, trimmed)

	lastIdx := strings.LastIndex(trimmed, ":")
	if lastIdx != -1 {
		res := trimmed[:lastIdx]
		act := trimmed[lastIdx+1:]
		if act == "read" {
			candidates = append(candidates, res+":write", res+":generate", res+":import")
		} else if act == "write" {
			candidates = append(candidates, res+":generate", res+":import")
		}
	}

	seen := make(map[string]bool, len(candidates))
	unique := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if !seen[c] {
			seen[c] = true
			unique = append(unique, c)
		}
	}
	return unique
}
