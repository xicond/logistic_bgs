package services

import (
	"context"
	"regexp"
	"strings"

	"gorm.io/gorm"

	"logistic_bgs/pkg/database"
	"logistic_bgs/apps/server/models"
)

// Supported carrier AWB prefixes
// 618: Singapore Airlines Cargo
// 126 or 888: Garuda Indonesia
// 160: Cathay Pacific
// 176: Emirates SkyCargo
// 235: Turkish Cargo
var supportedPrefixes = []string{"618", "126", "888", "160", "176", "235"}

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

	// 2. Check Client weight_type == 'gross'
	var client models.Client
	clientID := uint(0)
	if act.ClientID != nil && *act.ClientID > 0 {
		clientID = *act.ClientID
		if err := db.DB.WithContext(ctx).First(&client, "client_id = ?", clientID).Error; err != nil {
			return false, nil
		}
	} else if strings.TrimSpace(act.Client) != "" {
		if err := db.DB.WithContext(ctx).First(&client, "LOWER(nama) = LOWER(?)", strings.TrimSpace(act.Client)).Error; err != nil {
			return false, nil
		}
		clientID = client.ClientID
	} else {
		return false, nil
	}

	if client.WeightType != models.WeightGross &&
		!strings.EqualFold(string(client.WeightType), "gross") {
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
