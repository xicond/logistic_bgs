package services

import (
	"context"
	"regexp"
	"strings"

	"gorm.io/gorm"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/tasks"
)

// Supported carrier AWB prefixes
// 618: Singapore Airlines Cargo
// 126 or 888: Garuda Indonesia
// 160: Cathay Pacific
// 176: Emirates SkyCargo
// 235: Turkish Cargo
var supportedPrefixes = []string{"618", "126", "888", "160", "176", "235"}

var awbPrefixCarrierMap = map[string]string{
	"618": "sq",
	"126": "ga",
	"888": "ga",
	"160": "cx",
	"176": "ek",
	"235": "tk",
}

// ExtractPreferredCarrierCodes extracts unique lowercase preferred carrier codes (sq, ga, cx, ek, tk)
// from an awbsmu string based on supported AWB prefixes (618, 126, 888, 160, 176, 235).
func ExtractPreferredCarrierCodes(raw string) []string {
	awbs := ExtractSupportedAWBs(raw)
	if len(awbs) == 0 {
		return nil
	}
	var carriers []string
	seen := make(map[string]bool, len(awbs))
	for _, awb := range awbs {
		prefix := awb
		if idx := strings.Index(awb, "-"); idx > 0 {
			prefix = awb[:idx]
		} else if len(awb) >= 3 {
			prefix = awb[:3]
		}
		if carrier, ok := awbPrefixCarrierMap[prefix]; ok && !seen[carrier] {
			seen[carrier] = true
			carriers = append(carriers, carrier)
		}
	}
	return carriers
}

var awbSplitRegex = regexp.MustCompile(`[,;/ \t]+`)

// ExtractSupportedAWBs parses an awbsmu string and extracts any AWBs matching supported carrier prefixes.
func ExtractSupportedAWBs(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}

	parts := awbSplitRegex.Split(raw, -1)
	var matched []string
	seen := make(map[string]bool)

	for _, p := range parts {
		cleaned := strings.TrimSpace(p)
		if cleaned == "" {
			continue
		}
		// Strip common punctuation
		cleaned = strings.Trim(cleaned, "()[]{}:.")

		// Normalize: check prefix before first hyphen or first 3 digits
		prefix := ""
		if idx := strings.Index(cleaned, "-"); idx > 0 {
			prefix = cleaned[:idx]
		} else if len(cleaned) >= 3 {
			prefix = cleaned[:3]
		}

		for _, sp := range supportedPrefixes {
			if prefix == sp {
				if !seen[cleaned] {
					seen[cleaned] = true
					matched = append(matched, cleaned)
				}
				break
			}
		}
	}

	return matched
}

// ShouldCrawlActivity evaluates the user's 3 filtering conditions:
// 1. client (weight_type=gross)
// 2. ada awb (prefix: 618, 126, 888, 160, 176, 235)
// 3. ada matrix (per_kg, per_additional_kg, per_excess_weight)
func ShouldCrawlActivity(ctx context.Context, db *database.DBInstance, act *models.Activity) (bool, []string) {
	if act == nil || db == nil || db.DB == nil {
		return false, nil
	}

	// 1. Check AWB prefix
	validAWBs := ExtractSupportedAWBs(act.AWBSMU)
	if len(validAWBs) == 0 {
		return false, nil
	}

	// 2. Check Client weight_type == 'gross' for the activity's shipment type
	var client models.Client
	clientID := uint(0)
	if act.ClientID != nil && *act.ClientID > 0 {
		clientID = *act.ClientID
		if err := db.DB.WithContext(ctx).Preload("Shipments").First(&client, "client_id = ?", clientID).Error; err != nil {
			return false, nil
		}
	} else if strings.TrimSpace(act.Client) != "" {
		if err := db.DB.WithContext(ctx).Preload("Shipments").First(&client, "LOWER(nama) = LOWER(?)", strings.TrimSpace(act.Client)).Error; err != nil {
			return false, nil
		}
		clientID = client.ClientID
	} else {
		return false, nil
	}

	shipmentCfg := resolveClientShipment(&client, act.Shipment)
	if shipmentCfg == nil || (shipmentCfg.WeightType != models.WeightGross &&
		!strings.EqualFold(string(shipmentCfg.WeightType), "gross")) {
		return false, nil
	}

	// 3. Check if quotation route contains matrix: per_kg, per_additional_kg, per_excess_weight
	var count int64
	query := db.DB.WithContext(ctx).
		Table("quotation_routes qr").
		Where("qr.deleted_at IS NULL").
		Where("EXISTS (SELECT 1 FROM quotations q WHERE q.quotation_id = qr.quotation_id AND q.deleted_at IS NULL AND (q.client_id = ? OR LOWER(q.client_name) = LOWER(?)) AND q.status NOT IN ('Rejected', 'Archived', 'Archieved'))", clientID, client.Nama).
		Where("EXISTS (SELECT 1 FROM quotation_pricing_items qpi WHERE qpi.route_id = qr.route_id AND qpi.deleted_at IS NULL AND qpi.charge_matrix IN ('per_kg', 'per_additional_kg', 'per_excess_weight'))")

	// If activity specifies from_location & to_location, prioritize matching routes
	fromLoc := strings.TrimSpace(act.FromLocation)
	toLoc := strings.TrimSpace(act.ToLocation)
	if fromLoc != "" && toLoc != "" {
		var routeCount int64
		_ = query.Session(&gorm.Session{}).
			Where("((LOWER(qr.origin_name) = LOWER(?) AND LOWER(qr.destination_name) = LOWER(?)) OR (qr.viseverse = TRUE AND LOWER(qr.origin_name) = LOWER(?) AND LOWER(qr.destination_name) = LOWER(?)))", fromLoc, toLoc, toLoc, fromLoc).
			Count(&routeCount).Error
		if routeCount > 0 {
			return true, validAWBs
		}
	}

	if err := query.Count(&count).Error; err != nil || count == 0 {
		return false, nil
	}

	return true, validAWBs
}

// FindActivitiesSharingAWB finds all non-deleted activities whose awbsmu contains the exact AWB token.
// Returns the matching activities (ordered by id ASC) and whether multiple distinct instruction_no values share this AWB.
func FindActivitiesSharingAWB(ctx context.Context, db *database.DBInstance, awb string) ([]models.Activity, bool) {
	trimmedAWB := strings.TrimSpace(awb)
	if trimmedAWB == "" || db == nil || db.DB == nil {
		return nil, false
	}

	var candidates []models.Activity
	if err := db.DB.WithContext(ctx).
		Where("deleted_at IS NULL AND LOWER(awbsmu) LIKE LOWER(?)", "%"+trimmedAWB+"%").
		Order("id ASC").
		Find(&candidates).Error; err != nil {
		return nil, false
	}

	matched := make([]models.Activity, 0, len(candidates))
	distinctInstructions := make(map[string]bool)
	for _, cand := range candidates {
		extracted := ExtractSupportedAWBs(cand.AWBSMU)
		hasExactAWB := false
		for _, item := range extracted {
			if strings.EqualFold(item, trimmedAWB) {
				hasExactAWB = true
				break
			}
		}
		if !hasExactAWB {
			continue
		}
		matched = append(matched, cand)
		insKey := strings.ToUpper(strings.TrimSpace(cand.InstructionNo))
		if insKey != "" {
			distinctInstructions[insKey] = true
		}
	}

	return matched, len(distinctInstructions) > 1
}

// TriggerCargoTrackForActivity evaluates crawl eligibility for an activity and enqueues
// one debounced task per supported AWB, detecting multi-instruction shared AWBs.
func TriggerCargoTrackForActivity(ctx context.Context, db *database.DBInstance, act *models.Activity) {
	if act == nil {
		return
	}
	should, awbs := ShouldCrawlActivity(ctx, db, act)
	if !should {
		return
	}
	debouncer := tasks.GetCargoTrackDebouncer()
	for _, awb := range awbs {
		matched, isMulti := FindActivitiesSharingAWB(ctx, db, awb)
		ids := make([]uint, 0, len(matched))
		for _, m := range matched {
			ids = append(ids, m.ID)
		}
		if len(ids) == 0 && act.ID > 0 {
			ids = []uint{act.ID}
		}
		debouncer.TriggerMulti(ids, awb, isMulti)
	}
}

// TriggerCargoTrackForActivities evaluates crawl eligibility for a batch of activities
// and enqueues at most one debounced task per unique AWB.
func TriggerCargoTrackForActivities(ctx context.Context, db *database.DBInstance, acts []models.Activity) {
	if len(acts) == 0 {
		return
	}
	debouncer := tasks.GetCargoTrackDebouncer()
	triggeredAWBs := make(map[string]bool)
	for i := range acts {
		should, awbs := ShouldCrawlActivity(ctx, db, &acts[i])
		if !should {
			continue
		}
		for _, awb := range awbs {
			awbKey := strings.ToUpper(strings.TrimSpace(awb))
			if triggeredAWBs[awbKey] {
				continue
			}
			triggeredAWBs[awbKey] = true

			matched, isMulti := FindActivitiesSharingAWB(ctx, db, awb)
			ids := make([]uint, 0, len(matched))
			for _, m := range matched {
				ids = append(ids, m.ID)
			}
			if len(ids) == 0 && acts[i].ID > 0 {
				ids = []uint{acts[i].ID}
			}
			debouncer.TriggerMulti(ids, awb, isMulti)
		}
	}
}
