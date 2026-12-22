package pool

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	_ "logistic_bgs/pkg/database/sqlite"
	"logistic_bgs/pkg/tasks"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func setupTestWorkerPoolDB(t *testing.T) *database.DBInstance {
	t.Helper()
	cfg := config.LoadTestConfig()
	cfg.DBDriver = "sqlite"
	cfg.DBName = filepath.Join(t.TempDir(), "worker_pool_test.db")
	cfg.DBReplicaHosts = ""
	cfg.DBReplicaDSNs = ""

	inst, err := database.Connect(cfg)
	require.NoError(t, err)
	require.NotNil(t, inst)
	require.NoError(t, inst.DB.AutoMigrate(&models.Activity{}))
	return inst
}

func TestWorkerPool_SingleInstruction_ReplacesWeightAndClearsNotes(t *testing.T) {
	inst := setupTestWorkerPoolDB(t)
	wp := NewWorkerPool(inst)
	defer wp.Stop()

	wp.crawlFn = func(ctx context.Context, awb string) (string, float64, error) {
		return "Singapore Airlines Cargo", 125.5, nil
	}

	act := models.Activity{
		Client:        "PT Test",
		InstructionNo: "INS-SINGLE-1",
		AWBSMU:        "618-12345678",
		WeightGross:   100.0,
		AWBNotes:      datatypes.JSON(`{"total":"99.000","items":[]}`),
	}
	require.NoError(t, inst.DB.Create(&act).Error)

	err := wp.SubmitPayload(context.Background(), tasks.CargoTrackPayload{
		ActivityID:         act.ID,
		ActivityIDs:        []uint{act.ID},
		AWB:                "618-12345678",
		IsMultiInstruction: false,
	})
	require.NoError(t, err)

	var updated models.Activity
	require.NoError(t, inst.DB.First(&updated, "id = ?", act.ID).Error)
	assert.Equal(t, 125.5, updated.WeightGross)
	assert.Empty(t, updated.AWBNotes)
	require.NotNil(t, updated.ModifiedBy)
	assert.Equal(t, "crawler:auto", *updated.ModifiedBy)
}

func TestWorkerPool_MultiInstruction_WritesAWBNotesWithoutReplacingWeight(t *testing.T) {
	inst := setupTestWorkerPoolDB(t)
	wp := NewWorkerPool(inst)
	defer wp.Stop()

	crawlCalls := 0
	wp.crawlFn = func(ctx context.Context, awb string) (string, float64, error) {
		crawlCalls++
		return "Singapore Airlines Cargo", 150.5, nil
	}

	uomKg := models.ActivityUoMKg
	uomGram := models.ActivityUoMGram

	act1 := models.Activity{
		Client:        "PT Test",
		InstructionNo: "INS-001",
		AWBSMU:        "618-88887777",
		UoM:           &uomKg,
		WeightGross:   100.25,
	}
	act2 := models.Activity{
		Client:        "PT Test",
		InstructionNo: "INS-002",
		AWBSMU:        "618-88887777",
		UoM:           &uomGram,
		WeightGross:   50250.0, // 50.250 kg
	}
	actDeleted := models.Activity{
		Client:        "PT Test",
		InstructionNo: "INS-003",
		AWBSMU:        "618-88887777",
		UoM:           &uomKg,
		WeightGross:   10.0,
	}
	require.NoError(t, inst.DB.Create(&act1).Error)
	require.NoError(t, inst.DB.Create(&act2).Error)
	require.NoError(t, inst.DB.Create(&actDeleted).Error)
	require.NoError(t, inst.DB.Delete(&actDeleted).Error)

	err := wp.SubmitPayload(context.Background(), tasks.CargoTrackPayload{
		ActivityID:         act1.ID,
		ActivityIDs:        []uint{act1.ID, act2.ID, actDeleted.ID},
		AWB:                "618-88887777",
		IsMultiInstruction: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, crawlCalls)

	var got1, got2 models.Activity
	require.NoError(t, inst.DB.First(&got1, "id = ?", act1.ID).Error)
	require.NoError(t, inst.DB.First(&got2, "id = ?", act2.ID).Error)

	// Weights must NOT be replaced
	assert.Equal(t, 100.25, got1.WeightGross)
	assert.Equal(t, 50250.0, got2.WeightGross)

	// Both must have the exact same awb_notes JSON
	assert.JSONEq(t, string(got1.AWBNotes), string(got2.AWBNotes))

	var parsed awbNotesPayload
	require.NoError(t, json.Unmarshal(got1.AWBNotes, &parsed))
	assert.Equal(t, "150.500", parsed.Total)
	assert.Equal(t, []map[string]string{
		{"INS-001": "100.250"},
		{"INS-002": "50.250"},
	}, parsed.Items)
}

func TestWorkerPool_MultiInstruction_AllDeletedSkipsCrawl(t *testing.T) {
	inst := setupTestWorkerPoolDB(t)
	wp := NewWorkerPool(inst)
	defer wp.Stop()

	crawlCalls := 0
	wp.crawlFn = func(ctx context.Context, awb string) (string, float64, error) {
		crawlCalls++
		return "Singapore Airlines Cargo", 150.5, nil
	}

	act := models.Activity{
		Client:        "PT Test",
		InstructionNo: "INS-DEL-1",
		AWBSMU:        "618-00001111",
		WeightGross:   10.0,
	}
	require.NoError(t, inst.DB.Create(&act).Error)
	require.NoError(t, inst.DB.Delete(&act).Error)

	err := wp.SubmitPayload(context.Background(), tasks.CargoTrackPayload{
		ActivityID:         act.ID,
		ActivityIDs:        []uint{act.ID},
		AWB:                "618-00001111",
		IsMultiInstruction: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 0, crawlCalls)
}
