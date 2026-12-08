package services

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
)

func TestDecimalHelpers_AvoidFloat64RoundingDrift(t *testing.T) {
	// Classic IEEE-754 trap: 1.005 * 100 == 100.49999999999999 in float64,
	// which math.Round(1.005*100)/100 turns into 1.00 instead of 1.01.
	assert.Equal(t, 1.01, roundDecimal(1.005, 2))
	assert.Equal(t, 0.3, addRoundDecimal(2, 0.1, 0.2))
	assert.Equal(t, 0.02, mulRoundDecimal(0.1, 0.2, 2))

	// USD -> IDR conversion with exact base-10 rounding
	assert.Equal(t, 177170.0, mulRoundDecimal(10.0, 17717.0, 0))
	assert.Equal(t, 17726.0, mulRoundDecimal(1.0005, 17717.0, 0))
}

func TestCalculateColumnVATDecimal(t *testing.T) {
	// Scalar float64
	vat := calculateColumnVATDecimal(1000.0, decimalVATRate1_1)
	assert.Equal(t, 11.0, vat.InexactFloat64())

	// Trip-based map[string]float64
	tripVat := calculateColumnVATDecimal(map[string]float64{
		"Collect":  500.0,
		"Delivery": 500.0,
	}, decimalVATRate11)
	assert.Equal(t, 110.0, tripVat.InexactFloat64())

	// Nil / unsupported type returns zero
	assert.True(t, calculateColumnVATDecimal(nil, decimal.NewFromFloat(0.11)).IsZero())
	assert.True(t, calculateColumnVATDecimal("invalid", decimal.NewFromFloat(0.11)).IsZero())
}
