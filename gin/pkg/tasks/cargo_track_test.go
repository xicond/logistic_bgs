package tasks

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewCargoTrackTask(t *testing.T) {
	t.Run("single activity", func(t *testing.T) {
		task := NewCargoTrackTask("618-12345678", 42)
		assert.Equal(t, TypeCargoTrack, task.Type())

		var payload CargoTrackPayload
		require.NoError(t, json.Unmarshal(task.Payload(), &payload))
		assert.Equal(t, uint(42), payload.ActivityID)
		assert.Equal(t, []uint{42}, payload.ActivityIDs)
		assert.Equal(t, "618-12345678", payload.AWB)
		assert.False(t, payload.IsMultiInstruction)
	})

	t.Run("multiple activities", func(t *testing.T) {
		task := NewCargoTrackTask("618-12345678", 10, 20)
		assert.Equal(t, TypeCargoTrack, task.Type())

		var payload CargoTrackPayload
		require.NoError(t, json.Unmarshal(task.Payload(), &payload))
		assert.Equal(t, uint(10), payload.ActivityID)
		assert.Equal(t, []uint{10, 20}, payload.ActivityIDs)
		assert.Equal(t, "618-12345678", payload.AWB)
		assert.True(t, payload.IsMultiInstruction)
	})

	t.Run("explicit payload", func(t *testing.T) {
		task := NewCargoTrackTaskWithPayload(CargoTrackPayload{
			ActivityIDs:        []uint{5, 6},
			AWB:                "160-99998888",
			IsMultiInstruction: true,
		})
		var payload CargoTrackPayload
		require.NoError(t, json.Unmarshal(task.Payload(), &payload))
		assert.Equal(t, uint(5), payload.ActivityID)
		assert.Equal(t, []uint{5, 6}, payload.ActivityIDs)
		assert.Equal(t, "160-99998888", payload.AWB)
		assert.True(t, payload.IsMultiInstruction)
	})
}
