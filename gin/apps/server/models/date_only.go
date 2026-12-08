package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"log"
	"reflect"
	"strings"
	"time"

	"logistic_bgs/pkg/validator"
)

func init() {
	validator.RegisterCustomTypeFunc(func(field reflect.Value) interface{} {
		if d, ok := field.Interface().(DateOnly); ok {
			if d.IsZero() {
				return nil
			}
			return d.Time
		}
		return nil
	}, DateOnly{})
}

// DateString formats DateOnly as YYYY-MM-DD to satisfy validator.DateValuer.
func (d DateOnly) DateString() string {
	if d.IsZero() {
		return ""
	}
	return d.Format("2006-01-02")
}

// DateOnly represents a calendar date without time component (YYYY-MM-DD).
// Serializes to and from JSON as a formatted string "YYYY-MM-DD",
// and implements database/sql Scanner and Valuer interfaces for SQL DATE columns.
type DateOnly struct {
	time.Time
}

// NewDateOnly constructs a DateOnly instance from a time.Time value truncated to calendar date.
func NewDateOnly(t time.Time) DateOnly {
	return DateOnly{Time: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}
}

// DateOnlyPtr constructs a *DateOnly pointer from a time.Time value.
func DateOnlyPtr(t time.Time) *DateOnly {
	d := NewDateOnly(t)
	return &d
}

// DateOnlyFromTimePtr constructs a *DateOnly pointer from an optional *time.Time.
func DateOnlyFromTimePtr(t *time.Time) *DateOnly {
	if t == nil {
		return nil
	}
	return DateOnlyPtr(*t)
}

// ParseDateOnly parses an ISO date string (YYYY-MM-DD) into *DateOnly.
func ParseDateOnly(s string) (*DateOnly, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil //nolint:nilnil // empty date string represents nil DateOnly
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil, err
	}
	d := NewDateOnly(t)
	return &d, nil
}

// Scan implements sql.Scanner to deserialize date values from database records.
//
// Parameters:
//   - value: database value (time.Time, string, []byte).
//
// Returns:
//   - error: non-nil if type assertion or date parsing fails.
func (d *DateOnly) Scan(value any) error {
	if value == nil {
		return nil
	}
	switch v := value.(type) {
	case time.Time:
		d.Time = time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, time.UTC)
		return nil
	case string:
		return d.parseString(v)
	case []byte:
		return d.parseString(string(v))
	default:
		log.Printf("[ERROR] cannot scan type %T into DateOnly", value)
		return fmt.Errorf("cannot scan type %T into DateOnly", value)
	}
}

// parseString parses common ISO date formats into calendar date.
func (d *DateOnly) parseString(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	layouts := []string{
		"2006-01-02",
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02 15:04:05",
		time.RFC3339,
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			d.Time = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
			return nil
		}
	}
	log.Printf("[ERROR] cannot parse date string %q into DateOnly", s)
	return fmt.Errorf("cannot parse date string %q into DateOnly", s)
}

// Value implements driver.Valuer to serialize DateOnly into a SQL DATE string (YYYY-MM-DD).
//
// Returns:
//   - driver.Value: "YYYY-MM-DD" formatted string or nil if zero time.
//   - error: nil.
func (d DateOnly) Value() (driver.Value, error) {
	if d.IsZero() {
		return nil, nil //nolint:nilnil // driver.Valuer contract: nil, nil represents SQL NULL
	}
	return d.Format("2006-01-02"), nil
}

// MarshalJSON serializes DateOnly into a JSON string formatted as "YYYY-MM-DD".
//
// Returns:
//   - []byte: JSON-encoded string or "null" if zero.
//   - error: nil.
func (d DateOnly) MarshalJSON() ([]byte, error) {
	if d.IsZero() {
		return json.Marshal(nil)
	}
	return json.Marshal(d.Format("2006-01-02"))
}

// UnmarshalJSON parses JSON date string formatted as "YYYY-MM-DD" or RFC3339 into DateOnly.
//
// Parameters:
//   - b: raw JSON bytes.
//
// Returns:
//   - error: non-nil if date parsing fails.
func (d *DateOnly) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		return nil
	}
	return d.parseString(s)
}

// String returns the date formatted as YYYY-MM-DD, or an empty string if zero.
func (d DateOnly) String() string {
	if d.IsZero() {
		return ""
	}
	return d.Format("2006-01-02")
}
