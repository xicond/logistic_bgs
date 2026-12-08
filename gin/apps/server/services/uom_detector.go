package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"time"

	"logistic_bgs/apps/server/models"
	pkgRedis "logistic_bgs/pkg/redis"

	"github.com/dgraph-io/ristretto"
	"gorm.io/gorm"
)

const (
	uomBaselineTTL         = 30 * time.Minute
	uomBaselineRedisKey    = "uom:baseline:v1"
	uomBaselineSentinelKey = "uom:meta:loaded"
	uomMinClientSamples    = 10
)

// UoMBaselineStats stores robust statistical baselines for a specific UoM group.
// Using median and MAD on log10(weight) makes the baseline resilient to existing dirty outliers.
type UoMBaselineStats struct {
	Key              string  `json:"k"`
	SampleCount      int64   `json:"n"`
	MinWeight        float64 `json:"min"`
	MaxWeight        float64 `json:"max"`
	MedianLogWeight  float64 `json:"med"`
	MADLogWeight     float64 `json:"mad"`
	MedianUSDPerUnit float64 `json:"usd"`
}

// UoMAnomalyResult describes the outcome of evaluating an activity's UoM against baselines and physical rules.
type UoMAnomalyResult struct {
	EffectiveUoM      models.ActivityUoM
	OriginalUoM       models.ActivityUoM
	ShouldAutoResolve bool
	Score             int
	Warning           string
}

// UoMBaselineLookup provides O(1) bounded Ristretto lookup for UoM baseline statistics.
type UoMBaselineLookup struct {
	cache *ristretto.Cache
}

var (
	uomRistrettoOnce  sync.Once
	uomRistrettoCache *ristretto.Cache
	uomBaselineLoadMu sync.Mutex
)

// getUoMBaselineRistrettoCache lazily initializes and returns the bounded in-memory
// Ristretto cache for UoM baseline stats (max 2,000 entries, W-TinyLFU eviction).
//
// Returns:
//   - *ristretto.Cache: bounded in-memory cache instance (nil if initialization fails).
func getUoMBaselineRistrettoCache() *ristretto.Cache {
	uomRistrettoOnce.Do(func() {
		c, err := ristretto.NewCache(&ristretto.Config{
			NumCounters: 20000, // 10x max expected items (2,000)
			MaxCost:     2000,  // Cap L1 entries at 2,000 keys (~100 KB RAM)
			BufferItems: 64,
		})
		if err == nil {
			uomRistrettoCache = c
		}
	})
	return uomRistrettoCache
}

// GetUoMBaselineLookup ensures the bounded Ristretto L1 cache is warm (from Redis L2 or PostgreSQL)
// and returns a lightweight lookup wrapper for zero-DB-query evaluation inside loops.
//
// Params:
//   - ctx: context.Context for cancellation and timeouts.
//   - db: *gorm.DB database handle used only on cold cache miss.
//
// Returns:
//   - *UoMBaselineLookup: lookup handle backed by bounded Ristretto L1.
func GetUoMBaselineLookup(ctx context.Context, db *gorm.DB) *UoMBaselineLookup {
	c := getUoMBaselineRistrettoCache()
	if c == nil {
		return &UoMBaselineLookup{cache: nil}
	}

	if _, found := c.Get(uomBaselineSentinelKey); found {
		return &UoMBaselineLookup{cache: c}
	}

	uomBaselineLoadMu.Lock()
	defer uomBaselineLoadMu.Unlock()

	if _, found := c.Get(uomBaselineSentinelKey); found {
		return &UoMBaselineLookup{cache: c}
	}

	entries, err := loadUoMBaselinesFromRedisOrDB(ctx, db)
	if err != nil {
		log.Printf("[WARN] [UoMDetector] Failed to load UoM baselines: %v", err)
		// Avoid hammering DB on transient error; retry after short backoff
		c.SetWithTTL(uomBaselineSentinelKey, true, 1, 30*time.Second)
		c.Wait()
		return &UoMBaselineLookup{cache: c}
	}

	for i := range entries {
		entry := entries[i]
		c.SetWithTTL(entry.Key, &entry, 1, uomBaselineTTL)
	}
	c.SetWithTTL(uomBaselineSentinelKey, true, 1, uomBaselineTTL)
	c.Wait()

	return &UoMBaselineLookup{cache: c}
}

// get retrieves a UoMBaselineStats entry from the bounded Ristretto cache.
func (l *UoMBaselineLookup) get(key string) (*UoMBaselineStats, bool) {
	if l == nil || l.cache == nil {
		return nil, false
	}
	val, found := l.cache.Get(key)
	if !found || val == nil {
		return nil, false
	}
	stats, ok := val.(*UoMBaselineStats)
	return stats, ok
}

// lookupHierarchical resolves the best available baseline for (clientID, category, metalType, uom)
// using O(1) Ristretto lookups: client+category -> global category+metal -> global metal.
func (l *UoMBaselineLookup) lookupHierarchical(clientID *uint, catLower, metalLower, uomLower string) *UoMBaselineStats {
	if l == nil || l.cache == nil {
		return nil
	}
	if clientID != nil && *clientID > 0 && catLower != "" {
		k := fmt.Sprintf("uom:c:%d:%s:%s", *clientID, catLower, uomLower)
		if s, ok := l.get(k); ok && s.SampleCount >= uomMinClientSamples {
			return s
		}
	}
	if catLower != "" {
		k := fmt.Sprintf("uom:g:%s:%s:%s", catLower, metalLower, uomLower)
		if s, ok := l.get(k); ok && s.SampleCount >= 3 {
			return s
		}
	}
	if metalLower != "" {
		k := fmt.Sprintf("uom:m:%s:%s", metalLower, uomLower)
		if s, ok := l.get(k); ok && s.SampleCount >= 3 {
			return s
		}
	}
	return nil
}

// loadUoMBaselinesFromRedisOrDB fetches pre-aggregated UoM baselines from Redis L2,
// falling back to a single PostgreSQL aggregation query on L2 miss.
func loadUoMBaselinesFromRedisOrDB(ctx context.Context, db *gorm.DB) ([]UoMBaselineStats, error) {
	rdb := pkgRedis.GetClient()
	if isRedisAvailable(rdb) {
		getCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		raw, err := rdb.Get(getCtx, uomBaselineRedisKey).Bytes()
		cancel()
		if err == nil && len(raw) > 0 {
			var entries []UoMBaselineStats
			if err := json.Unmarshal(raw, &entries); err == nil && len(entries) > 0 {
				return entries, nil
			}
		}
	}

	if db == nil {
		return nil, errors.New("db is nil")
	}
	if db.Dialector.Name() != "postgres" {
		// PERCENTILE_CONT and ::casts are PostgreSQL-specific; skip in SQLite unit tests.
		return nil, nil
	}

	const query = `
WITH base AS (
	SELECT
		client_id,
		LOWER(TRIM(COALESCE(category, ''))) AS cat,
		LOWER(TRIM(COALESCE(metal_type, ''))) AS metal,
		LOWER(TRIM(uo_m::text)) AS uom,
		COALESCE(NULLIF(weight_gross, 0), weight_netto)::double precision AS w_gross,
		COALESCE(NULLIF(weight_netto, 0), weight_gross)::double precision AS w_val,
		value_usd::double precision AS val_usd
	FROM activities
	WHERE deleted_at IS NULL
	  AND uo_m IN ('Kg', 'Gram')
	  AND COALESCE(NULLIF(weight_gross, 0), weight_netto) > 0
),
client_med AS (
	SELECT
		client_id, cat, uom,
		COUNT(*) AS sample_count,
		MIN(w_gross) AS min_w,
		MAX(w_gross) AS max_w,
		PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY LOG(10, w_gross)) AS med_log,
		COALESCE(PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY CASE WHEN w_val > 0 AND val_usd > 0 THEN val_usd / w_val END), 0) AS med_usd
	FROM base
	WHERE client_id IS NOT NULL AND cat != ''
	GROUP BY client_id, cat, uom
	HAVING COUNT(*) >= 5
),
client_mad AS (
	SELECT
		b.client_id, b.cat, b.uom,
		PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ABS(LOG(10, b.w_gross) - cm.med_log)) AS mad_log
	FROM base b
	JOIN client_med cm ON cm.client_id = b.client_id AND cm.cat = b.cat AND cm.uom = b.uom
	GROUP BY b.client_id, b.cat, b.uom
),
global_cat_med AS (
	SELECT
		cat, metal, uom,
		COUNT(*) AS sample_count,
		MIN(w_gross) AS min_w,
		MAX(w_gross) AS max_w,
		PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY LOG(10, w_gross)) AS med_log,
		COALESCE(PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY CASE WHEN w_val > 0 AND val_usd > 0 THEN val_usd / w_val END), 0) AS med_usd
	FROM base
	WHERE cat != ''
	GROUP BY cat, metal, uom
	HAVING COUNT(*) >= 3
),
global_cat_mad AS (
	SELECT
		b.cat, b.metal, b.uom,
		PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ABS(LOG(10, b.w_gross) - gm.med_log)) AS mad_log
	FROM base b
	JOIN global_cat_med gm ON gm.cat = b.cat AND gm.metal = b.metal AND gm.uom = b.uom
	GROUP BY b.cat, b.metal, b.uom
),
global_metal_med AS (
	SELECT
		metal, uom,
		COUNT(*) AS sample_count,
		MIN(w_gross) AS min_w,
		MAX(w_gross) AS max_w,
		PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY LOG(10, w_gross)) AS med_log,
		COALESCE(PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY CASE WHEN w_val > 0 AND val_usd > 0 THEN val_usd / w_val END), 0) AS med_usd
	FROM base
	WHERE metal != ''
	GROUP BY metal, uom
	HAVING COUNT(*) >= 3
),
global_metal_mad AS (
	SELECT
		b.metal, b.uom,
		PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY ABS(LOG(10, b.w_gross) - mm.med_log)) AS mad_log
	FROM base b
	JOIN global_metal_med mm ON mm.metal = b.metal AND mm.uom = b.uom
	GROUP BY b.metal, b.uom
)
SELECT
	'uom:c:' || cm.client_id || ':' || cm.cat || ':' || cm.uom AS key,
	cm.sample_count,
	cm.min_w AS min_weight,
	cm.max_w AS max_weight,
	cm.med_log AS median_log_weight,
	COALESCE(cmad.mad_log, 0.25) AS mad_log_weight,
	cm.med_usd AS median_usd_per_unit
FROM client_med cm
LEFT JOIN client_mad cmad ON cmad.client_id = cm.client_id AND cmad.cat = cm.cat AND cmad.uom = cm.uom
UNION ALL
SELECT
	'uom:g:' || gm.cat || ':' || gm.metal || ':' || gm.uom AS key,
	gm.sample_count,
	gm.min_w AS min_weight,
	gm.max_w AS max_weight,
	gm.med_log AS median_log_weight,
	COALESCE(gmad.mad_log, 0.25) AS mad_log_weight,
	gm.med_usd AS median_usd_per_unit
FROM global_cat_med gm
LEFT JOIN global_cat_mad gmad ON gmad.cat = gm.cat AND gmad.metal = gm.metal AND gmad.uom = gm.uom
UNION ALL
SELECT
	'uom:m:' || mm.metal || ':' || mm.uom AS key,
	mm.sample_count,
	mm.min_w AS min_weight,
	mm.max_w AS max_weight,
	mm.med_log AS median_log_weight,
	COALESCE(mmad.mad_log, 0.25) AS mad_log_weight,
	mm.med_usd AS median_usd_per_unit
FROM global_metal_med mm
LEFT JOIN global_metal_mad mmad ON mmad.metal = mm.metal AND mmad.uom = mm.uom
`
	var entries []UoMBaselineStats
	if err := db.WithContext(ctx).Raw(query).Scan(&entries).Error; err != nil {
		return nil, err
	}

	if isRedisAvailable(rdb) && len(entries) > 0 {
		if data, err := json.Marshal(entries); err == nil {
			setCtx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
			_ = rdb.Set(setCtx, uomBaselineRedisKey, data, uomBaselineTTL).Err()
			cancel()
		}
	}

	return entries, nil
}

// DetectActivityUoMAnomaly evaluates an activity using a Dual-Hypothesis check (Kg vs Gram).
// Auto-resolve is only enabled when the current UoM fails its checks AND the opposite UoM
// fits its corresponding baseline/physical constraints.
//
// Params:
//   - act: models.Activity record to evaluate.
//   - lookup: *UoMBaselineLookup backed by bounded Ristretto cache (may be nil for rule-only mode).
//
// Returns:
//   - *UoMAnomalyResult: nil if UoM is valid or unrecognized, otherwise details and resolved UoM.
func DetectActivityUoMAnomaly(act models.Activity, lookup *UoMBaselineLookup) *UoMAnomalyResult {
	origUoM := models.ActivityUoMKg
	if act.UoM != nil && *act.UoM != "" {
		switch {
		case strings.EqualFold(string(*act.UoM), string(models.ActivityUoMKg)):
			origUoM = models.ActivityUoMKg
		case strings.EqualFold(string(*act.UoM), string(models.ActivityUoMGram)):
			origUoM = models.ActivityUoMGram
		default:
			// Ignore non-Kg/Gram units
			return nil
		}
	}

	oppUoM := models.ActivityUoMGram
	if origUoM == models.ActivityUoMGram {
		oppUoM = models.ActivityUoMKg
	}

	wGross := act.WeightGross
	if wGross <= 0 {
		wGross = act.WeightNetto
	}
	if wGross <= 0 {
		return nil
	}

	wVal := act.WeightNetto
	if wVal <= 0 {
		wVal = act.WeightGross
	}
	usdPerUnit := 0.0
	if act.ValueUSD > 0 && wVal > 0 {
		usdPerUnit = act.ValueUSD / wVal
	}

	catLower := strings.ToLower(strings.TrimSpace(act.Category))
	metalLower := strings.ToLower(strings.TrimSpace(act.MetalType))
	methodLower := strings.ToLower(strings.TrimSpace(act.Method))

	isGold := metalLower == "gold" || strings.Contains(catLower, "gold")
	isSilver := metalLower == "silver" || strings.Contains(catLower, "silver")
	isDore := strings.Contains(catLower, "dore")

	origLower := strings.ToLower(string(origUoM))
	oppLower := strings.ToLower(string(oppUoM))

	var origStats, oppStats *UoMBaselineStats
	if lookup != nil {
		cid := act.ClientID
		if cid == nil {
			cid = act.QuotationClientID
		}
		origStats = lookup.lookupHierarchical(cid, catLower, metalLower, origLower)
		oppStats = lookup.lookupHierarchical(cid, catLower, metalLower, oppLower)
	}

	score := 0
	var reasons []string

	// Signal 1: Commodity Value-to-Weight ratio (strongest 1000x separator)
	if usdPerUnit > 0 {
		if isGold {
			if origUoM == models.ActivityUoMKg && usdPerUnit < 1000.0 {
				score += 3
				reasons = append(reasons, fmt.Sprintf("$%.2f/unit terlalu rendah untuk Gold Kg", usdPerUnit))
			} else if origUoM == models.ActivityUoMGram && usdPerUnit > 5000.0 {
				score += 3
				reasons = append(reasons, fmt.Sprintf("$%.2f/unit terlalu tinggi untuk Gold Gram", usdPerUnit))
			}
		} else if isSilver {
			if origUoM == models.ActivityUoMKg && usdPerUnit < 50.0 {
				score += 3
				reasons = append(reasons, fmt.Sprintf("$%.2f/unit terlalu rendah untuk Silver Kg", usdPerUnit))
			} else if origUoM == models.ActivityUoMGram && usdPerUnit > 250.0 {
				score += 3
				reasons = append(reasons, fmt.Sprintf("$%.2f/unit terlalu tinggi untuk Silver Gram", usdPerUnit))
			}
		} else if isDore {
			if origUoM == models.ActivityUoMKg && usdPerUnit < 500.0 {
				score += 3
				reasons = append(reasons, fmt.Sprintf("$%.2f/unit terlalu rendah untuk Dore Kg", usdPerUnit))
			} else if origUoM == models.ActivityUoMGram && usdPerUnit > 1000.0 {
				score += 3
				reasons = append(reasons, fmt.Sprintf("$%.2f/unit terlalu tinggi untuk Dore Gram", usdPerUnit))
			}
		} else if origStats != nil && origStats.MedianUSDPerUnit > 0 {
			ratio := math.Abs(math.Log10(usdPerUnit) - math.Log10(origStats.MedianUSDPerUnit))
			if ratio >= 2.2 {
				score += 3
				reasons = append(reasons, fmt.Sprintf("$%.2f/unit menyimpang jauh dari baseline $%.2f", usdPerUnit, origStats.MedianUSDPerUnit))
			}
		}
	}

	// Signal 2: Physical constraints (Hand Carried, per-box density, & extreme bullion weight)
	if origUoM == models.ActivityUoMKg {
		if strings.Contains(methodLower, "hand carried") && wGross > 100.0 {
			if wGross >= 1000.0 {
				score += 3
			} else {
				score += 2
			}
			reasons = append(reasons, fmt.Sprintf("Hand Carried %.2f Kg melebihi batas wajar", wGross))
		}
		if isGold || isSilver || isDore {
			if act.Box > 0 && (wGross/act.Box) >= 5000.0 {
				score += 3
				reasons = append(reasons, fmt.Sprintf("%.2f Kg/box mustahil untuk logam mulia Kg", wGross/act.Box))
			} else if wGross >= 10000.0 {
				score += 3
				reasons = append(reasons, fmt.Sprintf("Berat %.2f Kg (>=10 ton) tidak wajar untuk logam mulia Kg", wGross))
			} else if act.Box > 0 && (wGross/act.Box) > 500.0 {
				score += 2
				reasons = append(reasons, fmt.Sprintf("%.2f Kg/box melebihi batas wajar", wGross/act.Box))
			}
		}
	}

	// Signal 3: Hierarchical Log10 Modified Z-Score comparison
	logW := math.Log10(wGross)
	if origStats != nil && oppStats != nil {
		madOrig := math.Max(origStats.MADLogWeight, 0.25)
		madOpp := math.Max(oppStats.MADLogWeight, 0.25)
		zOrig := math.Abs(logW-origStats.MedianLogWeight) / madOrig
		zOpp := math.Abs(logW-oppStats.MedianLogWeight) / madOpp
		if zOrig >= 3.0 && zOpp+1.5 < zOrig {
			score += 2
			reasons = append(reasons, "distribusi berat lebih cocok ke "+string(oppUoM))
		}
	}

	if score < 3 {
		return nil
	}

	// Dual-Hypothesis Counterfactual Verification:
	// Verify that the opposite UoM actually FITS physical bounds and its UoMBaselineStats.
	oppFits := true
	convertedKg := wGross
	if oppUoM == models.ActivityUoMGram {
		convertedKg = wGross / 1000.0
		// Guard against false-positive Kg -> Gram on small shipments (e.g. 16 Kg / 50 Kg Gold Coin
		// where netto is in grams of coin but gross/chargeable package weight is legitimately in Kg).
		if wGross <= 100.0 {
			oppFits = false
		}
	}

	if strings.Contains(methodLower, "hand carried") {
		maxHandCarriedKg := 150.0
		if act.Box > 3 {
			maxHandCarriedKg = act.Box * 30.0
		}
		if convertedKg > maxHandCarriedKg {
			oppFits = false
		}
	}
	if oppFits && usdPerUnit > 0 {
		if isGold {
			if oppUoM == models.ActivityUoMGram && (usdPerUnit < 10.0 || usdPerUnit > 1000.0) {
				oppFits = false
			} else if oppUoM == models.ActivityUoMKg && usdPerUnit < 10000.0 {
				oppFits = false
			}
		} else if isSilver {
			if oppUoM == models.ActivityUoMGram && (usdPerUnit < 0.1 || usdPerUnit > 30.0) {
				oppFits = false
			} else if oppUoM == models.ActivityUoMKg && usdPerUnit < 200.0 {
				oppFits = false
			}
		} else if isDore {
			if oppUoM == models.ActivityUoMGram && (usdPerUnit < 1.0 || usdPerUnit > 200.0) {
				oppFits = false
			} else if oppUoM == models.ActivityUoMKg && usdPerUnit < 1000.0 {
				oppFits = false
			}
		} else if oppStats != nil && oppStats.MedianUSDPerUnit > 0 {
			if math.Abs(math.Log10(usdPerUnit)-math.Log10(oppStats.MedianUSDPerUnit)) >= 1.5 {
				oppFits = false
			}
		}
	}
	if oppFits && oppStats != nil {
		madOpp := math.Max(oppStats.MADLogWeight, 0.35)
		zOpp := math.Abs(logW-oppStats.MedianLogWeight) / madOpp
		if zOpp > 4.0 {
			oppFits = false
		}
	}

	if !oppFits {
		// Neither Kg nor Gram fits cleanly: do NOT auto-resolve to avoid corrupting valid extreme shipments.
		return &UoMAnomalyResult{
			EffectiveUoM:      origUoM,
			OriginalUoM:       origUoM,
			ShouldAutoResolve: false,
			Score:             score,
			Warning:           fmt.Sprintf("Peringatan UoM (%s): %s; namun nilai juga di luar rentang %s sehingga UoM tidak diubah otomatis.", origUoM, strings.Join(reasons, ", "), oppUoM),
		}
	}

	return &UoMAnomalyResult{
		EffectiveUoM:      oppUoM,
		OriginalUoM:       origUoM,
		ShouldAutoResolve: true,
		Score:             score,
		Warning:           fmt.Sprintf("UoM otomatis disesuaikan %s -> %s (%s).", origUoM, oppUoM, strings.Join(reasons, ", ")),
	}
}
