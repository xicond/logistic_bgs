package services

import (
	"testing"

	"logistic_bgs/apps/server/models"

	"github.com/dgraph-io/ristretto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestUoMBaselineLookup(t *testing.T, entries []UoMBaselineStats) *UoMBaselineLookup {
	t.Helper()
	c, err := ristretto.NewCache(&ristretto.Config{
		NumCounters: 1000,
		MaxCost:     100,
		BufferItems: 64,
	})
	require.NoError(t, err)
	for i := range entries {
		e := entries[i]
		c.Set(e.Key, &e, 1)
	}
	c.Wait()
	return &UoMBaselineLookup{cache: c}
}

func TestDetectActivityUoMAnomaly_CGO01261022017(t *testing.T) {
	uomKg := models.ActivityUoMKg
	cid := uint(51)

	lookup := newTestUoMBaselineLookup(t, []UoMBaselineStats{
		{
			Key:              "uom:c:51:gold coin:gram",
			SampleCount:      12,
			MinWeight:        4000,
			MaxWeight:        41000,
			MedianLogWeight:  4.0,  // 10,000 g
			MADLogWeight:     0.35, // ~2.2x spread
			MedianUSDPerUnit: 144.67,
		},
		{
			Key:              "uom:g:gold coin:gold:kg",
			SampleCount:      20,
			MinWeight:        1,
			MaxWeight:        50,
			MedianLogWeight:  1.0, // 10 Kg
			MADLogWeight:     0.3,
			MedianUSDPerUnit: 120000.0,
		},
	})

	act := models.Activity{
		ID:            41840,
		ClientID:      &cid,
		InstructionNo: "CGO01261022017",
		Category:      "Gold Coin",
		MetalType:     "Gold",
		Method:        "Hand Carried",
		UoM:           &uomKg,
		WeightNetto:   2755.00,
		WeightGross:   3400.00,
		Box:           4.00,
		ValueUSD:      384404.32,
	}

	res := DetectActivityUoMAnomaly(act, lookup)
	require.NotNil(t, res)
	assert.True(t, res.ShouldAutoResolve)
	assert.Equal(t, models.ActivityUoMGram, res.EffectiveUoM)
	assert.Equal(t, models.ActivityUoMKg, res.OriginalUoM)
	assert.Contains(t, res.Warning, "Kg -> Gram")
}

func TestDetectActivityUoMAnomaly_ValidShipments(t *testing.T) {
	uomKg := models.ActivityUoMKg
	uomGram := models.ActivityUoMGram

	lookup := newTestUoMBaselineLookup(t, []UoMBaselineStats{
		{
			Key:              "uom:g:gold bars:gold:kg",
			SampleCount:      50,
			MedianLogWeight:  2.0,
			MADLogWeight:     0.4,
			MedianUSDPerUnit: 112088.77,
		},
		{
			Key:              "uom:g:gold coin:gold:gram",
			SampleCount:      50,
			MedianLogWeight:  4.0,
			MADLogWeight:     0.4,
			MedianUSDPerUnit: 144.67,
		},
	})

	validKg := models.Activity{
		Category:    "Gold Bars",
		MetalType:   "Gold",
		Method:      "Air Cargo",
		UoM:         &uomKg,
		WeightNetto: 100.0,
		WeightGross: 110.0,
		ValueUSD:    12000000.0,
	}
	assert.Nil(t, DetectActivityUoMAnomaly(validKg, lookup))

	validGram := models.Activity{
		Category:    "Gold Coin",
		MetalType:   "Gold",
		Method:      "Air Cargo",
		UoM:         &uomGram,
		WeightNetto: 10000.0,
		WeightGross: 12000.0,
		ValueUSD:    1400000.0,
	}
	assert.Nil(t, DetectActivityUoMAnomaly(validGram, lookup))
}

func TestDetectActivityUoMAnomaly_DualHypothesisRejectsWhenNeitherFits(t *testing.T) {
	uomKg := models.ActivityUoMKg

	lookup := newTestUoMBaselineLookup(t, []UoMBaselineStats{
		{
			Key:              "uom:g:gold coin:gold:gram",
			SampleCount:      50,
			MedianLogWeight:  4.0,
			MADLogWeight:     0.3,
			MedianUSDPerUnit: 144.67,
		},
	})

	// Hand Carried 200,000 Kg -> even if converted to Gram (200 Kg) it still violates Hand Carried > 100 Kg
	// and $1.92/unit is way outside Gold Gram ($10-$1000). Must NOT auto-resolve.
	extremeAct := models.Activity{
		Category:    "Gold Coin",
		MetalType:   "Gold",
		Method:      "Hand Carried",
		UoM:         &uomKg,
		WeightNetto: 200000.0,
		WeightGross: 200000.0,
		ValueUSD:    384404.32,
	}

	res := DetectActivityUoMAnomaly(extremeAct, lookup)
	require.NotNil(t, res)
	assert.False(t, res.ShouldAutoResolve)
	assert.Equal(t, models.ActivityUoMKg, res.EffectiveUoM)
	assert.Contains(t, res.Warning, "tidak diubah otomatis")
}

func TestDetectActivityUoMAnomaly_AllClientsNilClientIDAndUnknownUoM(t *testing.T) {
	uomKg := models.ActivityUoMKg
	uomOther := models.ActivityUoM("Box")

	lookup := newTestUoMBaselineLookup(t, []UoMBaselineStats{
		{
			Key:              "uom:g:silver:silver:gram",
			SampleCount:      40,
			MedianLogWeight:  4.0,
			MADLogWeight:     0.4,
			MedianUSDPerUnit: 2.45,
		},
	})

	// All-clients mode: ClientID is nil, falls back to global baseline
	silverAct := models.Activity{
		ClientID:    nil,
		Category:    "Silver",
		MetalType:   "Silver",
		Method:      "Air Cargo",
		UoM:         &uomKg,
		WeightNetto: 10000.0,
		WeightGross: 11000.0,
		ValueUSD:    25000.0, // $2.50/unit -> Silver Gram
	}
	res := DetectActivityUoMAnomaly(silverAct, lookup)
	require.NotNil(t, res)
	assert.True(t, res.ShouldAutoResolve)
	assert.Equal(t, models.ActivityUoMGram, res.EffectiveUoM)

	// Non-Kg/Gram UoM should be ignored
	otherAct := models.Activity{
		Category:    "Gold Coin",
		MetalType:   "Gold",
		UoM:         &uomOther,
		WeightGross: 3400.0,
		ValueUSD:    384404.32,
	}
	assert.Nil(t, DetectActivityUoMAnomaly(otherAct, lookup))
}

func TestDetectActivityUoMAnomaly_CGO01261012088_ZeroValueExtremeBoxWeight(t *testing.T) {
	uomKg := models.ActivityUoMKg
	cid := uint(38)

	lookup := newTestUoMBaselineLookup(t, []UoMBaselineStats{
		{
			Key:              "uom:c:38:gold bars:gram",
			SampleCount:      35,
			MinWeight:        497.5,
			MaxWeight:        516000,
			MedianLogWeight:  4.84, // ~69,350 g
			MADLogWeight:     0.45,
			MedianUSDPerUnit: 0,
		},
	})

	act := models.Activity{
		ID:            41122,
		ClientID:      &cid,
		InstructionNo: "CGO01261012088",
		Category:      "Gold Bars",
		MetalType:     "Gold",
		Method:        "Air Cargo",
		UoM:           &uomKg,
		WeightNetto:   200001.10,
		WeightGross:   206400.00,
		Box:           6.00,
		ValueUSD:      0.00,
	}

	res := DetectActivityUoMAnomaly(act, lookup)
	require.NotNil(t, res)
	assert.True(t, res.ShouldAutoResolve)
	assert.Equal(t, models.ActivityUoMGram, res.EffectiveUoM)
	assert.Equal(t, models.ActivityUoMKg, res.OriginalUoM)
	assert.Contains(t, res.Warning, "Kg -> Gram")
}

func TestDetectActivityUoMAnomaly_CitraPaluMineral_GramToKgAndDore(t *testing.T) {
	uomGram := models.ActivityUoMGram
	uomKg := models.ActivityUoMKg
	cid := uint(32)

	lookup := newTestUoMBaselineLookup(t, []UoMBaselineStats{
		{
			Key:              "uom:c:32:gold granules:kg",
			SampleCount:      21,
			MinWeight:        0.33,
			MaxWeight:        4353.10,
			MedianLogWeight:  1.08, // ~12 Kg
			MADLogWeight:     0.85,
			MedianUSDPerUnit: 124023.88,
		},
		{
			Key:              "uom:c:32:dore:gram",
			SampleCount:      10,
			MinWeight:        121011.10,
			MaxWeight:        388986.90,
			MedianLogWeight:  5.34, // ~219,372 g
			MADLogWeight:     0.25,
			MedianUSDPerUnit: 40.72,
		},
	})

	// CGO01260915004: 0.84 Gram worth $114,341.08 ($136,120.33/unit) -> actually 0.84 Kg
	actGramToKg := models.Activity{
		ClientID:      &cid,
		InstructionNo: "CGO01260915004",
		Category:      "Gold Granules",
		MetalType:     "Gold",
		Method:        "Hand Carried",
		UoM:           &uomGram,
		WeightNetto:   0.84,
		WeightGross:   0.84,
		Box:           1.00,
		ValueUSD:      114341.08,
	}
	res1 := DetectActivityUoMAnomaly(actGramToKg, lookup)
	require.NotNil(t, res1)
	assert.True(t, res1.ShouldAutoResolve)
	assert.Equal(t, models.ActivityUoMKg, res1.EffectiveUoM)
	assert.Equal(t, models.ActivityUoMGram, res1.OriginalUoM)
	assert.Contains(t, res1.Warning, "Gram -> Kg")

	// CGO01261018001: Dore Air Cargo 210,363.90 Kg ($34.51/unit) -> actually Gram
	actDore := models.Activity{
		ClientID:      &cid,
		InstructionNo: "CGO01261018001",
		Category:      "Dore",
		Method:        "Air Cargo",
		UoM:           &uomKg,
		WeightNetto:   200553.20,
		WeightGross:   210363.90,
		Box:           14.00,
		ValueUSD:      6920813.77,
	}
	res2 := DetectActivityUoMAnomaly(actDore, lookup)
	require.NotNil(t, res2)
	assert.True(t, res2.ShouldAutoResolve)
	assert.Equal(t, models.ActivityUoMGram, res2.EffectiveUoM)
	assert.Equal(t, models.ActivityUoMKg, res2.OriginalUoM)
	assert.Contains(t, res2.Warning, "Kg -> Gram")
}

func TestDetectActivityUoMAnomaly_MultiBoxHandCarried_PuncakEmas(t *testing.T) {
	uomKg := models.ActivityUoMKg
	cid := uint(35)

	lookup := newTestUoMBaselineLookup(t, []UoMBaselineStats{
		{
			Key:              "uom:g:gold granules:gold:gram",
			SampleCount:      50,
			MedianLogWeight:  4.5, // ~31,622 g
			MADLogWeight:     0.6,
			MedianUSDPerUnit: 132.69,
		},
	})

	// CGO01260908017: 190,425.60 Kg across 20 boxes -> 190.43 Kg (9.52 Kg/box)
	act := models.Activity{
		ClientID:      &cid,
		InstructionNo: "CGO01260908017",
		Category:      "Gold Granules",
		MetalType:     "Gold",
		Method:        "Hand Carried",
		UoM:           &uomKg,
		WeightNetto:   190425.60,
		WeightGross:   190425.60,
		Box:           20.00,
		ValueUSD:      14456686.31,
	}

	res := DetectActivityUoMAnomaly(act, lookup)
	require.NotNil(t, res)
	assert.True(t, res.ShouldAutoResolve)
	assert.Equal(t, models.ActivityUoMGram, res.EffectiveUoM)
	assert.Equal(t, models.ActivityUoMKg, res.OriginalUoM)
}

func TestDetectActivityUoMAnomaly_SmallGrossKgNotConvertedToGram(t *testing.T) {
	uomKg := models.ActivityUoMKg
	cid := uint(40)

	// CGO01260929041 (16 Kg) & CGO01261013028 (50 Kg): Gold Coin where gross weight <= 100 Kg
	// must NOT be auto-resolved to Gram (would become 0.016 Kg / 0.05 Kg).
	for _, tc := range []struct {
		insNo  string
		weight float64
		valUSD float64
	}{
		{"CGO01260929041", 16.0, 2325.70},
		{"CGO01261013028", 50.0, 7226.07},
	} {
		act := models.Activity{
			ClientID:      &cid,
			InstructionNo: tc.insNo,
			Category:      "Gold Coin",
			MetalType:     "Gold",
			Method:        "Hand Carried",
			UoM:           &uomKg,
			WeightNetto:   tc.weight,
			WeightGross:   tc.weight,
			Box:           1.0,
			ValueUSD:      tc.valUSD,
		}
		res := DetectActivityUoMAnomaly(act, nil)
		if res != nil {
			assert.False(t, res.ShouldAutoResolve, tc.insNo)
			assert.Equal(t, models.ActivityUoMKg, res.EffectiveUoM, tc.insNo)
		}
	}
}
