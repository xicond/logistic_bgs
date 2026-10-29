package models

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDateOnly_JSONSerialization(t *testing.T) {
	t.Run("Marshal non-zero date", func(t *testing.T) {
		d := NewDateOnly(time.Date(2026, 5, 20, 14, 30, 0, 0, time.UTC))
		bytes, err := json.Marshal(d)
		require.NoError(t, err)
		assert.Equal(t, `"2026-05-20"`, string(bytes))
	})

	t.Run("Marshal zero date", func(t *testing.T) {
		var d DateOnly
		bytes, err := json.Marshal(d)
		require.NoError(t, err)
		assert.Equal(t, `null`, string(bytes))
	})

	t.Run("Unmarshal ISO date string", func(t *testing.T) {
		var d DateOnly
		err := json.Unmarshal([]byte(`"2026-08-15"`), &d)
		require.NoError(t, err)
		assert.Equal(t, 2026, d.Year())
		assert.Equal(t, time.Month(8), d.Month())
		assert.Equal(t, 15, d.Day())
		assert.Equal(t, "2026-08-15", d.String())
	})

	t.Run("Unmarshal RFC3339 string", func(t *testing.T) {
		var d DateOnly
		err := json.Unmarshal([]byte(`"2026-10-29T11:55:00Z"`), &d)
		require.NoError(t, err)
		assert.Equal(t, 2026, d.Year())
		assert.Equal(t, time.Month(10), d.Month())
		assert.Equal(t, 29, d.Day())
		assert.Equal(t, "2026-10-29", d.String())
	})

	t.Run("Unmarshal null or empty", func(t *testing.T) {
		var d DateOnly
		err := json.Unmarshal([]byte(`null`), &d)
		require.NoError(t, err)
		assert.True(t, d.IsZero())

		err = json.Unmarshal([]byte(`""`), &d)
		require.NoError(t, err)
		assert.True(t, d.IsZero())
	})

	t.Run("Unmarshal invalid format fails", func(t *testing.T) {
		var d DateOnly
		err := json.Unmarshal([]byte(`"not-a-date"`), &d)
		assert.Error(t, err)
	})
}

func TestDateOnly_SQLDriver(t *testing.T) {
	t.Run("Value non-zero", func(t *testing.T) {
		d := NewDateOnly(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
		val, err := d.Value()
		require.NoError(t, err)
		assert.Equal(t, "2026-12-31", val)
	})

	t.Run("Value zero", func(t *testing.T) {
		var d DateOnly
		val, err := d.Value()
		require.NoError(t, err)
		assert.Nil(t, val)
	})

	t.Run("Scan time.Time", func(t *testing.T) {
		var d DateOnly
		now := time.Date(2026, 7, 4, 18, 0, 0, 0, time.UTC)
		err := d.Scan(now)
		require.NoError(t, err)
		assert.Equal(t, "2026-07-04", d.String())
	})

	t.Run("Scan string", func(t *testing.T) {
		var d DateOnly
		err := d.Scan("2026-09-01")
		require.NoError(t, err)
		assert.Equal(t, "2026-09-01", d.String())
	})

	t.Run("Scan bytes", func(t *testing.T) {
		var d DateOnly
		err := d.Scan([]byte("2026-09-02"))
		require.NoError(t, err)
		assert.Equal(t, "2026-09-02", d.String())
	})

	t.Run("Scan nil", func(t *testing.T) {
		var d DateOnly
		err := d.Scan(nil)
		require.NoError(t, err)
		assert.True(t, d.IsZero())
	})

	t.Run("Scan invalid type", func(t *testing.T) {
		var d DateOnly
		err := d.Scan(12345)
		assert.Error(t, err)
	})
}

func TestDateOnly_Helpers(t *testing.T) {
	t.Run("DateOnlyPtr", func(t *testing.T) {
		now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		ptr := DateOnlyPtr(now)
		require.NotNil(t, ptr)
		assert.Equal(t, "2026-01-01", ptr.String())
	})

	t.Run("DateOnlyFromTimePtr", func(t *testing.T) {
		assert.Nil(t, DateOnlyFromTimePtr(nil))

		now := time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC)
		ptr := DateOnlyFromTimePtr(&now)
		require.NotNil(t, ptr)
		assert.Equal(t, "2026-02-02", ptr.String())
	})

	t.Run("ParseDateOnly", func(t *testing.T) {
		res, err := ParseDateOnly("")
		require.NoError(t, err)
		assert.Nil(t, res)

		res, err = ParseDateOnly("2026-03-03")
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Equal(t, "2026-03-03", res.String())

		_, err = ParseDateOnly("invalid")
		assert.Error(t, err)
	})
}

