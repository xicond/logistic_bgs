package services

import "github.com/shopspring/decimal"

var (
	// decimalVATRate1_1 represents the 1.1% VAT rate in exact base-10 decimal.
	decimalVATRate1_1 = decimal.NewFromFloat(0.011)
	// decimalVATRate11 represents the 11% VAT rate in exact base-10 decimal.
	decimalVATRate11 = decimal.NewFromFloat(0.11)
)

// roundDecimal rounds a float64 to the given decimal places using exact base-10 arithmetic,
// avoiding IEEE-754 binary float scaling inaccuracies (e.g. 1.005 * 100 = 100.49999999999999).
func roundDecimal(val float64, places int32) float64 {
	return decimal.NewFromFloat(val).Round(places).InexactFloat64()
}

// mulRoundDecimal multiplies two float64 values in exact base-10 arithmetic and rounds to places.
func mulRoundDecimal(a, b float64, places int32) float64 {
	return decimal.NewFromFloat(a).Mul(decimal.NewFromFloat(b)).Round(places).InexactFloat64()
}

// addRoundDecimal sums float64 values in exact base-10 arithmetic and rounds to places.
func addRoundDecimal(places int32, vals ...float64) float64 {
	sum := decimal.Zero
	for _, v := range vals {
		sum = sum.Add(decimal.NewFromFloat(v))
	}
	return sum.Round(places).InexactFloat64()
}
