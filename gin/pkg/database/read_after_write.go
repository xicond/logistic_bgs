package database

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"logistic_bgs/pkg/redis"

	"gorm.io/gorm"
	"gorm.io/plugin/dbresolver"
)

// contextKey defines a private type for database context values to avoid collisions.
type contextKey string

const (
	contextKeyUseWriter contextKey = "db:context:use_writer"
	contextKeyTracker   contextKey = "db:context:write_tracker"
	contextKeyUserID    contextKey = "db:context:user_id"
)

// WriteTracker tracks whether any write operation (INSERT, UPDATE, DELETE)
// has occurred within the scope of a request or context.
type WriteTracker struct {
	written int32
}

// NewWriteTracker initializes a new WriteTracker.
func NewWriteTracker() *WriteTracker {
	return &WriteTracker{}
}

// Mark sets the written state to true (atomic thread-safe).
func (w *WriteTracker) Mark() {
	if w != nil {
		atomic.StoreInt32(&w.written, 1)
	}
}

// HasWritten returns true if a write operation has been executed.
func (w *WriteTracker) HasWritten() bool {
	if w == nil {
		return false
	}
	return atomic.LoadInt32(&w.written) == 1
}

// WithWriter returns a derived context that explicitly forces all database operations
// to target the primary / writer database instance (dbresolver.Write).
func WithWriter(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, contextKeyUseWriter, true)
}

// WithContextUserID attaches an authenticated user ID to the database context,
// enabling user-level replication lag sticky-writer window checks.
func WithContextUserID(ctx context.Context, userID uint) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, contextKeyUserID, userID)
}

// WithReadAfterWriteTracker attaches a WriteTracker to the context to enable
// automatic read-after-write detection within the same request lifecycle.
func WithReadAfterWriteTracker(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Value(contextKeyTracker) != nil {
		return ctx
	}
	return context.WithValue(ctx, contextKeyTracker, NewWriteTracker())
}

// WriteTrackerFromContext retrieves the WriteTracker from context, if present.
func WriteTrackerFromContext(ctx context.Context) *WriteTracker {
	if ctx == nil {
		return nil
	}
	if tr, ok := ctx.Value(contextKeyTracker).(*WriteTracker); ok {
		return tr
	}
	return nil
}

// MarkContextAsWritten marks the context's WriteTracker as having performed a write.
func MarkContextAsWritten(ctx context.Context) {
	if tr := WriteTrackerFromContext(ctx); tr != nil {
		tr.Mark()
	}
}

// ShouldRouteToWriter determines if a query with this context must be routed to the writer database.
// It checks:
//  1. Explicit writer routing flag (WithWriter)
//  2. Automatic in-request read-after-write tracker (if a mutation already succeeded in this request)
//  3. User sticky-writer window (if the user recently executed a write in another request within replication lag window)
func ShouldRouteToWriter(ctx context.Context) bool {
	if ctx == nil {
		return false
	}

	// 1. Explicit writer override
	if v, ok := ctx.Value(contextKeyUseWriter).(bool); ok && v {
		return true
	}

	// 2. In-request WriteTracker
	if tr := WriteTrackerFromContext(ctx); tr != nil && tr.HasWritten() {
		return true
	}

	// 3. User sticky writer window
	if uid, ok := ctx.Value(contextKeyUserID).(uint); ok && uid > 0 {
		if IsWriterPinnedForUser(ctx, uid) {
			return true
		}
	}

	return false
}

// localStickyWriterUsers stores user-level sticky writer expiration timestamps in memory
// as an instant fallback when Redis is absent or during tests.
var localStickyWriterUsers sync.Map // map[uint]time.Time

// PinWriterForUser records that a specific user has performed a mutation and guarantees
// that subsequent reads from this user route to the primary writer for the specified duration.
// This directly mitigates the Replication Lag Anomaly in distributed database clusters.
func PinWriterForUser(ctx context.Context, userID uint, duration time.Duration) {
	if userID == 0 || duration <= 0 {
		return
	}

	// Local memory cache
	localStickyWriterUsers.Store(userID, time.Now().Add(duration))

	// Distributed Redis cache singleton
	if redis.IsAvailable() {
		rdb := redis.GetClient()
		if rdb != nil {
			key := fmt.Sprintf("db:sticky_writer:user:%d", userID)
			_ = rdb.Set(ctx, key, "1", duration).Err()
		}
	}
}

// IsWriterPinnedForUser verifies whether a user is currently within their sticky writer window.
func IsWriterPinnedForUser(ctx context.Context, userID uint) bool {
	if userID == 0 {
		return false
	}

	// Check local memory first
	if val, ok := localStickyWriterUsers.Load(userID); ok {
		if exp, okTime := val.(time.Time); okTime {
			if time.Now().Before(exp) {
				return true
			}
			localStickyWriterUsers.Delete(userID)
		}
	}

	// Check distributed Redis singleton
	if redis.IsAvailable() {
		rdb := redis.GetClient()
		if rdb != nil {
			key := fmt.Sprintf("db:sticky_writer:user:%d", userID)
			if exists, err := rdb.Exists(ctx, key).Result(); err == nil && exists > 0 {
				return true
			}
		}
	}

	return false
}

// ClearWriterPinForUser cleans up the sticky writer state for a user.
func ClearWriterPinForUser(ctx context.Context, userID uint) {
	if userID == 0 {
		return
	}
	localStickyWriterUsers.Delete(userID)
	if redis.IsAvailable() {
		rdb := redis.GetClient()
		if rdb != nil {
			key := fmt.Sprintf("db:sticky_writer:user:%d", userID)
			_ = rdb.Del(ctx, key).Err()
		}
	}
}

// UseWriter applies the dbresolver.Write clause to explicitly direct a query to the writer database.
func (d *DBInstance) UseWriter(tx *gorm.DB) *gorm.DB {
	return tx.Clauses(dbresolver.Write)
}

// ReadDB returns a *gorm.DB scoped to ctx, automatically routing to the primary writer if
// read-after-write consistency or sticky-writer window is active.
func (d *DBInstance) ReadDB(ctx context.Context) *gorm.DB {
	tx := d.DB.WithContext(ctx)
	if ShouldRouteToWriter(ctx) {
		return tx.Clauses(dbresolver.Write)
	}
	return tx
}

// WriteDB returns a *gorm.DB explicitly bound to the primary writer database.
func (d *DBInstance) WriteDB(ctx context.Context) *gorm.DB {
	return d.DB.WithContext(ctx).Clauses(dbresolver.Write)
}

// WithContext returns a *gorm.DB with the provided context, automatically routing to the writer
// if read-after-write consistency is required.
func (d *DBInstance) WithContext(ctx context.Context) *gorm.DB {
	tx := d.DB.WithContext(ctx)
	if ShouldRouteToWriter(ctx) {
		return tx.Clauses(dbresolver.Write)
	}
	return tx
}
