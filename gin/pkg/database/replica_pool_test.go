package database

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/plugin/dbresolver"
)

func TestReplica_CustomMaxOpenConns(t *testing.T) {
	tempDir := t.TempDir()
	sourcePath := filepath.Join(tempDir, "source.db")
	replica1Path := filepath.Join(tempDir, "replica1.db")
	replica2Path := filepath.Join(tempDir, "replica2.db")

	sourceDialector := sqlite.Open(sourcePath)
	rep1Dialector := sqlite.Open(replica1Path)
	rep2Dialector := sqlite.Open(replica2Path)

	db, err := gorm.Open(sourceDialector, &gorm.Config{
		SkipDefaultTransaction: true,
	})
	require.NoError(t, err)

	resolver := dbresolver.Register(dbresolver.Config{
		Sources:  []gorm.Dialector{sourceDialector},
		Replicas: []gorm.Dialector{rep1Dialector, rep2Dialector},
		Policy:   dbresolver.RandomPolicy{},
	}).SetMaxOpenConns(25) // Master default

	err = db.Use(resolver)
	require.NoError(t, err)

	// Now customize replica connection pools
	// Sources: 1 pool. Replicas: 2 pools.
	customLimits := []int{50, 75}
	poolIdx := 0
	err = resolver.Call(func(connPool gorm.ConnPool) error {
		// First pool is Source (index 0)
		if poolIdx > 0 {
			repIdx := poolIdx - 1
			if repIdx < len(customLimits) {
				if setter, ok := connPool.(interface{ SetMaxOpenConns(int) }); ok {
					setter.SetMaxOpenConns(customLimits[repIdx])
				}
			}
		}
		poolIdx++
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 3, poolIdx) // 1 source + 2 replicas
}
