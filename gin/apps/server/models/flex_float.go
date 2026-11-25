package models

import (
	"encoding/json"
	"fmt"
	"log"
	"reflect"
	"strconv"
	"strings"

	"logistic_bgs/pkg/validator"
)

func init() {
	validator.RegisterCustomTypeFunc(func(field reflect.Value) interface{} {
		if f, ok := field.Interface().(FlexFloat); ok {
			if f.FloatPtr() == nil {
				return nil
			}
			return *f.FloatPtr()
		}
		return nil
	}, FlexFloat{})
}

// FlexFloat handles unmarshaling numbers, null, and empty string ("") gracefully into *float64.
type FlexFloat struct {
	val *float64
}

// NewFlexFloat creates a new FlexFloat from a float64 pointer.
func NewFlexFloat(v *float64) *FlexFloat {
	return &FlexFloat{val: v}
}

// UnmarshalJSON implements custom JSON deserialization allowing null and empty string.
func (f *FlexFloat) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" || s == `""` || s == "" {
		f.val = nil
		return nil
	}
	var num float64
	if err := json.Unmarshal(b, &num); err == nil {
		f.val = &num
		return nil
	}
	var str string
	if err := json.Unmarshal(b, &str); err == nil {
		str = strings.TrimSpace(str)
		if str == "" {
			f.val = nil
			return nil
		}
		if parsed, err2 := strconv.ParseFloat(str, 64); err2 == nil {
			f.val = &parsed
			return nil
		}
	}
	log.Printf("[ERROR] invalid float value: %s", s)
	return fmt.Errorf("invalid float value: %s", s)
}

// MarshalJSON implements custom JSON serialization.
func (f FlexFloat) MarshalJSON() ([]byte, error) {
	if f.val == nil {
		return []byte("null"), nil
	}
	return json.Marshal(*f.val)
}

// FloatPtr returns the underlying *float64 value.
func (f *FlexFloat) FloatPtr() *float64 {
	if f == nil {
		return nil
	}
	return f.val
}
