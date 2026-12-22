package models

import (
	"database/sql/driver"
	"fmt"
	"regexp"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

var jewelryTypoRe = regexp.MustCompile(`(?i)jewel(?:e)?ry`)

// StringArray represents a PostgreSQL TEXT[] column with cross-driver support
// (native text[] on PostgreSQL, serialized text literal on SQLite for unit tests).
type StringArray []string

// GormDataType returns the default GORM data type for StringArray.
func (StringArray) GormDataType() string {
	return "text[]"
}

// GormDBDataType returns the database-specific column type for GORM AutoMigrate.
//
// Params:
//   - db: *gorm.DB active database handle.
//   - field: *schema.Field model field metadata.
//
// Returns:
//   - string: "text[]" for PostgreSQL, "text" for SQLite/other drivers.
func (StringArray) GormDBDataType(db *gorm.DB, _ *schema.Field) string {
	if db != nil && db.Name() == "postgres" {
		return "text[]"
	}
	return "text"
}

// Value implements driver.Valuer by formatting StringArray as a PostgreSQL array literal.
//
// Returns:
//   - driver.Value: PostgreSQL array literal string (e.g. `{"Gold","Silver"}` or `{}`).
//   - error: always nil.
func (a StringArray) Value() (driver.Value, error) {
	if len(a) == 0 {
		return "{}", nil
	}
	var b strings.Builder
	b.Grow(len(a) * 16)
	b.WriteByte('{')
	for i, item := range a {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('"')
		for j := 0; j < len(item); j++ {
			ch := item[j]
			if ch == '\\' || ch == '"' {
				b.WriteByte('\\')
			}
			b.WriteByte(ch)
		}
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String(), nil
}

// Scan implements sql.Scanner by decoding PostgreSQL TEXT[] values, []string, or legacy text strings.
//
// Params:
//   - src: any raw database column value.
//
// Returns:
//   - error: non-nil if src has an unsupported type.
func (a *StringArray) Scan(src any) error {
	if src == nil {
		*a = StringArray{}
		return nil
	}

	switch v := src.(type) {
	case []string:
		out := make(StringArray, 0, len(v))
		for _, s := range v {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		*a = out
		return nil
	case []byte:
		return a.scanString(string(v))
	case string:
		return a.scanString(v)
	default:
		return fmt.Errorf("cannot scan %T into StringArray", src)
	}
}

func (a *StringArray) scanString(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" {
		*a = StringArray{}
		return nil
	}

	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		*a = parsePgTextArray(trimmed)
		return nil
	}

	*a = ParseCommodities(trimmed)
	return nil
}

// parsePgTextArray parses a PostgreSQL array literal like `{"Gold Bars",Silver}` into a StringArray.
func parsePgTextArray(literal string) StringArray {
	inner := literal[1 : len(literal)-1]
	if strings.TrimSpace(inner) == "" {
		return StringArray{}
	}

	res := make(StringArray, 0, 4)
	var cur strings.Builder
	inQuotes := false
	escaped := false

	flush := func() {
		val := strings.TrimSpace(cur.String())
		cur.Reset()
		if val != "" && !strings.EqualFold(val, "NULL") {
			res = append(res, val)
		}
	}

	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if escaped {
			cur.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' && inQuotes {
			escaped = true
			continue
		}
		if ch == '"' {
			inQuotes = !inQuotes
			continue
		}
		if ch == ',' && !inQuotes {
			flush()
			continue
		}
		cur.WriteByte(ch)
	}
	flush()
	return res
}

// ParseCommodities splits a comma/semicolon-delimited commodity string into a normalized StringArray
// (trimmed, non-empty, case-insensitively deduplicated while preserving original case).
//
// Params:
//   - raw: string comma/semicolon-separated commodity string.
//
// Returns:
//   - StringArray: normalized slice of commodity names.
func ParseCommodities(raw string) StringArray {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return StringArray{}
	}
	parts := strings.Split(strings.ReplaceAll(trimmed, ";", ","), ",")
	return NormalizeStringArray(parts)
}

// NormalizeStringArray trims elements, drops empty strings, and deduplicates case-insensitively
// while preserving the first-seen original trimmed casing.
//
// Params:
//   - items: []string raw string slice.
//
// Returns:
//   - StringArray: normalized slice.
func NormalizeStringArray(items []string) StringArray {
	if len(items) == 0 {
		return StringArray{}
	}
	seen := make(map[string]struct{}, len(items))
	out := make(StringArray, 0, len(items))
	for _, item := range items {
		t := strings.TrimSpace(item)
		if t == "" {
			continue
		}
		t = jewelryTypoRe.ReplaceAllString(t, "Jewellery")
		key := strings.ToLower(t)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
	}
	return out
}

// Join joins elements of StringArray using sep.
//
// Params:
//   - sep: string separator.
//
// Returns:
//   - string: joined string.
func (a StringArray) Join(sep string) string {
	return strings.Join(a, sep)
}
