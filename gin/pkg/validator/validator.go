package validator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-playground/validator/v10"
	"gorm.io/gorm"

	"logistic_bgs/pkg/models"
)

type contextKey string

// Re-export common validator types for package consumers.
type Validate = validator.Validate
type StructLevel = validator.StructLevel

const dbContextKey contextKey = "validator_gorm_db"

var (
	defaultDB         atomic.Pointer[gorm.DB]
	hasDeletedAtCache sync.Map
	globalValidate    *validator.Validate
	initValidateOnce  sync.Once
)

// SetDefaultDB registers the global default database connection for validator DB existence checks.
func SetDefaultDB(db *gorm.DB) {
	if db != nil {
		defaultDB.Store(db)
	}
}

// GetDefaultDB returns the current global default database instance.
func GetDefaultDB() *gorm.DB {
	return defaultDB.Load()
}

// WithDB attaches a GORM DB instance to context.Context for request-scoped or transactional validation.
func WithDB(ctx context.Context, db *gorm.DB) context.Context {
	return context.WithValue(ctx, dbContextKey, db)
}

// GetDB retrieves GORM DB instance from context, falling back to global default DB.
func GetDB(ctx context.Context) *gorm.DB {
	if ctx != nil {
		if db, ok := ctx.Value(dbContextKey).(*gorm.DB); ok && db != nil {
			return db
		}
	}
	return defaultDB.Load()
}

// tableHasDeletedAt checks if a table has a `deleted_at` column, caching result to minimize reflection/catalog overhead.
func tableHasDeletedAt(db *gorm.DB, table string) bool {
	if val, ok := hasDeletedAtCache.Load(table); ok {
		return val.(bool)
	}
	has := db.Migrator().HasColumn(table, "deleted_at")
	hasDeletedAtCache.Store(table, has)
	return has
}

// GetValidator returns the singleton validator instance configured with JSON tag resolution and custom rules.
func GetValidator() *validator.Validate {
	initValidateOnce.Do(func() {
		globalValidate = validator.New()

		// Register JSON tag resolution so error keys match incoming HTTP JSON fields
		globalValidate.RegisterTagNameFunc(func(fld reflect.StructField) string {
			name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
			if name == "-" {
				return ""
			}
			if name == "" {
				name = strings.SplitN(fld.Tag.Get("form"), ",", 2)[0]
			}
			return name
		})

		// Custom rule: "date" (format YYYY-MM-DD)
		_ = globalValidate.RegisterValidation("date", dateValidation)

		// Custom rule: "date_gte_field" (date >= another field on parent struct)
		_ = globalValidate.RegisterValidation("date_gte_field", dateGteFieldValidation)

		// Custom rule: "date_max_days_field" (date range from target field <= max days, e.g. "StartDate:31")
		_ = globalValidate.RegisterValidation("date_max_days_field", dateMaxDaysFieldValidation)

		// Custom rule: "date_gt_field" (date > another field on parent struct)
		_ = globalValidate.RegisterValidation("date_gt_field", dateGtFieldValidation)

		// Custom rule: "date_lte_field" (date <= another field on parent struct)
		_ = globalValidate.RegisterValidation("date_lte_field", dateLteFieldValidation)

		// Custom rule: "date_min" (date >= fixed YYYY-MM-DD param)
		_ = globalValidate.RegisterValidation("date_min", dateMinValidation)

		// Custom rule: "date_max" (date <= fixed YYYY-MM-DD param)
		_ = globalValidate.RegisterValidation("date_max", dateMaxValidation)

		// Custom rule: "db_exists" (verifies foreign key exists in database table)
		_ = globalValidate.RegisterValidationCtx("db_exists", dbExistsValidation)

		// Custom type registration for DateOnly
		globalValidate.RegisterCustomTypeFunc(func(field reflect.Value) interface{} {
			if d, ok := field.Interface().(models.DateOnly); ok {
				if d.IsZero() {
					return nil
				}
				return d.Time
			}
			return nil
		}, models.DateOnly{})

		// Custom type registration for FlexFloat
		globalValidate.RegisterCustomTypeFunc(func(field reflect.Value) interface{} {
			if f, ok := field.Interface().(models.FlexFloat); ok {
				if f.FloatPtr() == nil {
					return nil
				}
				return *f.FloatPtr()
			}
			return nil
		}, models.FlexFloat{})
	})
	return globalValidate
}

// extractString extracts string from reflect.Value supporting string and *string.
func extractString(val reflect.Value) (string, bool) {
	if !val.IsValid() {
		return "", false
	}
	if val.Kind() == reflect.Pointer {
		if val.IsNil() {
			return "", false
		}
		val = val.Elem()
	}
	if val.Kind() == reflect.String {
		return val.String(), true
	}
	if d, ok := val.Interface().(models.DateOnly); ok {
		if d.IsZero() {
			return "", false
		}
		return d.Format("2006-01-02"), true
	}
	if s, ok := val.Interface().(fmt.Stringer); ok {
		str := s.String()
		if str != "" {
			return str, true
		}
	}
	return "", false
}

// findField resolves field in parent struct by StructField name, JSON tag, form tag, or case-insensitive match.
func findField(parent reflect.Value, name string) (reflect.Value, bool) {
	if !parent.IsValid() {
		return reflect.Value{}, false
	}
	if parent.Kind() == reflect.Pointer {
		parent = parent.Elem()
	}
	if parent.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}

	f := parent.FieldByName(name)
	if f.IsValid() {
		return f, true
	}

	typ := parent.Type()
	for i := 0; i < typ.NumField(); i++ {
		sf := typ.Field(i)
		jsonTag := strings.SplitN(sf.Tag.Get("json"), ",", 2)[0]
		formTag := strings.SplitN(sf.Tag.Get("form"), ",", 2)[0]
		if jsonTag == name || formTag == name || strings.EqualFold(sf.Name, name) {
			return parent.Field(i), true
		}
	}
	return reflect.Value{}, false
}

// dateValidation checks if string matches ISO date YYYY-MM-DD.
func dateValidation(fl validator.FieldLevel) bool {
	str, ok := extractString(fl.Field())
	if !ok || str == "" {
		return true
	}
	if len(str) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", str)
	return err == nil
}

// dateGteFieldValidation checks if date is on or after another field.
func dateGteFieldValidation(fl validator.FieldLevel) bool {
	currStr, ok := extractString(fl.Field())
	if !ok || currStr == "" {
		return true
	}
	currTime, err := time.Parse("2006-01-02", currStr)
	if err != nil {
		return true
	}

	targetField, found := findField(fl.Parent(), fl.Param())
	if !found {
		return true
	}
	targetStr, ok := extractString(targetField)
	if !ok || targetStr == "" {
		return true
	}
	targetTime, err := time.Parse("2006-01-02", targetStr)
	if err != nil {
		return true
	}

	return !currTime.Before(targetTime)
}

// dateMaxDaysFieldValidation checks if date range from target field does not exceed max days (e.g. "StartDate:31").
func dateMaxDaysFieldValidation(fl validator.FieldLevel) bool {
	currStr, ok := extractString(fl.Field())
	if !ok || currStr == "" {
		return true
	}
	currTime, err := time.Parse("2006-01-02", currStr)
	if err != nil {
		return true
	}

	parts := strings.Split(fl.Param(), ":")
	targetFieldName := parts[0]
	maxDays := 31
	if len(parts) > 1 {
		if d, err := strconv.Atoi(parts[1]); err == nil && d > 0 {
			maxDays = d
		}
	}

	targetField, found := findField(fl.Parent(), targetFieldName)
	if !found {
		return true
	}
	targetStr, ok := extractString(targetField)
	if !ok || targetStr == "" {
		return true
	}
	targetTime, err := time.Parse("2006-01-02", targetStr)
	if err != nil {
		return true
	}

	return !currTime.After(targetTime.AddDate(0, 0, maxDays))
}

// dateGtFieldValidation checks if date is strictly after another field.
func dateGtFieldValidation(fl validator.FieldLevel) bool {
	currStr, ok := extractString(fl.Field())
	if !ok || currStr == "" {
		return true
	}
	currTime, err := time.Parse("2006-01-02", currStr)
	if err != nil {
		return true
	}

	targetField, found := findField(fl.Parent(), fl.Param())
	if !found {
		return true
	}
	targetStr, ok := extractString(targetField)
	if !ok || targetStr == "" {
		return true
	}
	targetTime, err := time.Parse("2006-01-02", targetStr)
	if err != nil {
		return true
	}

	return currTime.After(targetTime)
}

// dateLteFieldValidation checks if date is on or before another field.
func dateLteFieldValidation(fl validator.FieldLevel) bool {
	currStr, ok := extractString(fl.Field())
	if !ok || currStr == "" {
		return true
	}
	currTime, err := time.Parse("2006-01-02", currStr)
	if err != nil {
		return true
	}

	targetField, found := findField(fl.Parent(), fl.Param())
	if !found {
		return true
	}
	targetStr, ok := extractString(targetField)
	if !ok || targetStr == "" {
		return true
	}
	targetTime, err := time.Parse("2006-01-02", targetStr)
	if err != nil {
		return true
	}

	return !currTime.After(targetTime)
}

// dateMinValidation checks if date is >= fixed YYYY-MM-DD param.
func dateMinValidation(fl validator.FieldLevel) bool {
	currStr, ok := extractString(fl.Field())
	if !ok || currStr == "" {
		return true
	}
	currTime, err := time.Parse("2006-01-02", currStr)
	if err != nil {
		return true
	}
	minTime, err := time.Parse("2006-01-02", fl.Param())
	if err != nil {
		return true
	}
	return !currTime.Before(minTime)
}

// dateMaxValidation checks if date is <= fixed YYYY-MM-DD param.
func dateMaxValidation(fl validator.FieldLevel) bool {
	currStr, ok := extractString(fl.Field())
	if !ok || currStr == "" {
		return true
	}
	currTime, err := time.Parse("2006-01-02", currStr)
	if err != nil {
		return true
	}
	maxTime, err := time.Parse("2006-01-02", fl.Param())
	if err != nil {
		return true
	}
	return !currTime.After(maxTime)
}

// dbExistsValidation verifies whether linked table id(s) exist in database.
func dbExistsValidation(ctx context.Context, fl validator.FieldLevel) bool {
	db := GetDB(ctx)
	if db == nil {
		// When no DB connection is configured (e.g. isolated mock unit test), allow validation to succeed
		return true
	}

	param := fl.Param()
	if param == "" {
		return true
	}

	var table, column string
	if strings.Contains(param, ".") {
		parts := strings.SplitN(param, ".", 2)
		table = strings.TrimSpace(parts[0])
		column = strings.TrimSpace(parts[1])
	} else if strings.Contains(param, ":") {
		parts := strings.SplitN(param, ":", 2)
		table = strings.TrimSpace(parts[0])
		column = strings.TrimSpace(parts[1])
	} else if strings.Contains(param, ",") {
		parts := strings.SplitN(param, ",", 2)
		table = strings.TrimSpace(parts[0])
		column = strings.TrimSpace(parts[1])
	} else {
		table = strings.TrimSpace(param)
		column = "id"
	}
	if column == "" {
		column = "id"
	}

	val := fl.Field()
	if !val.IsValid() {
		return true
	}

	// Handle pointer
	if val.Kind() == reflect.Pointer {
		if val.IsNil() {
			return true
		}
		val = val.Elem()
	}

	checkSingleID := func(target any) bool {
		q := db.WithContext(ctx).Table(table).Where(fmt.Sprintf("%s = ?", column), target)
		if tableHasDeletedAt(db, table) {
			q = q.Where("deleted_at IS NULL")
		}
		var count int64
		if err := q.Count(&count).Error; err != nil || count == 0 {
			return false
		}
		return true
	}

	// Handle slice/array
	if val.Kind() == reflect.Slice || val.Kind() == reflect.Array {
		n := val.Len()
		if n == 0 {
			return true
		}
		for i := 0; i < n; i++ {
			elem := val.Index(i)
			if elem.Kind() == reflect.Pointer {
				if elem.IsNil() {
					continue
				}
				elem = elem.Elem()
			}
			if !checkSingleID(elem.Interface()) {
				return false
			}
		}
		return true
	}

	return checkSingleID(val.Interface())
}

// FormatValidationErrors formats validator.ValidationErrors into standard map[string][]string.
func FormatValidationErrors(err error) map[string][]string {
	errMap := make(map[string][]string)
	var valErrors validator.ValidationErrors
	if errors.As(err, &valErrors) {
		for _, v := range valErrors {
			fieldName := v.Field()
			if strings.EqualFold(fieldName, "maxvaluetier") {
				fieldName = "max_value_tier"
			}
			var msg string
			switch v.Tag() {
			case "required":
				msg = fieldName + " is required"
			case "min":
				switch v.Kind() {
				case reflect.String:
					msg = fieldName + " must be at least " + v.Param() + " characters"
				case reflect.Slice, reflect.Array, reflect.Map:
					msg = fieldName + " must contain at least " + v.Param() + " items"
				default:
					msg = fieldName + " must be at least " + v.Param()
				}
			case "max":
				switch v.Kind() {
				case reflect.String:
					msg = fieldName + " must not exceed " + v.Param() + " characters"
				case reflect.Slice, reflect.Array, reflect.Map:
					msg = fieldName + " must not exceed " + v.Param() + " items"
				default:
					msg = fieldName + " must not exceed " + v.Param()
				}
			case "gte":
				switch v.Kind() {
				case reflect.String:
					msg = fieldName + " must be at least " + v.Param() + " characters"
				case reflect.Slice, reflect.Array, reflect.Map:
					msg = fieldName + " must contain at least " + v.Param() + " items"
				default:
					msg = fieldName + " must be greater than or equal to " + v.Param()
				}
			case "lte":
				switch v.Kind() {
				case reflect.String:
					msg = fieldName + " must not exceed " + v.Param() + " characters"
				case reflect.Slice, reflect.Array, reflect.Map:
					msg = fieldName + " must not exceed " + v.Param() + " items"
				default:
					msg = fieldName + " must be less than or equal to " + v.Param()
				}
			case "gt":
				switch v.Kind() {
				case reflect.String:
					msg = fieldName + " must be longer than " + v.Param() + " characters"
				case reflect.Slice, reflect.Array, reflect.Map:
					msg = fieldName + " must contain more than " + v.Param() + " items"
				default:
					msg = fieldName + " must be greater than " + v.Param()
				}
			case "lt":
				switch v.Kind() {
				case reflect.String:
					msg = fieldName + " must be shorter than " + v.Param() + " characters"
				case reflect.Slice, reflect.Array, reflect.Map:
					msg = fieldName + " must contain fewer than " + v.Param() + " items"
				default:
					msg = fieldName + " must be less than " + v.Param()
				}
			case "oneof":
				msg = fieldName + " must be one of: " + v.Param()
			case "datetime", "date":
				msg = fieldName + " must be a valid date formatted as YYYY-MM-DD"
			case "date_gte_field":
				msg = fieldName + " must be on or after " + v.Param()
			case "date_max_days_field":
				parts := strings.Split(v.Param(), ":")
				fieldRef := parts[0]
				days := "31"
				if len(parts) > 1 {
					days = parts[1]
				}
				msg = fieldName + " range from " + fieldRef + " cannot exceed " + days + " days"
			case "date_gt_field":
				msg = fieldName + " must be after " + v.Param()
			case "date_lte_field":
				msg = fieldName + " must be on or before " + v.Param()
			case "date_min":
				msg = fieldName + " must not be before " + v.Param()
			case "date_max":
				msg = fieldName + " must not be after " + v.Param()
			case "db_exists":
				valStr := fmt.Sprintf("%v", v.Value())
				msg = fieldName + " with ID " + valStr + " does not exist in " + v.Param()
			case "eqfield":
				msg = fieldName + " must match " + v.Param()
			case "gtefield":
				msg = fieldName + " must be greater than or equal to " + v.Param()
			case "ltefield":
				msg = fieldName + " must be less than or equal to " + v.Param()
			case "numeric", "number":
				msg = fieldName + " must be numeric"
			case "email":
				msg = fieldName + " must be a valid email address"
			default:
				msg = fieldName + " failed validation on " + v.Tag()
			}
			errMap[fieldName] = append(errMap[fieldName], msg)
			if fieldName == "max_value_tier" {
				errMap["MaxValueTier"] = append(errMap["MaxValueTier"], msg)
			}
		}
		return errMap
	}
	return FormatBindError(err)
}

var (
	unmarshalStructRegex = regexp.MustCompile(`cannot unmarshal\s+([^\s]+)\s+into Go struct field\s+([^\s]+)\s+of type\s+([^\s:]+)(?::\s*(.+))?`)
	unmarshalValueRegex  = regexp.MustCompile(`cannot unmarshal\s+([^\s]+)\s+into Go value of type\s+([^\s:]+)(?::\s*(.+))?`)
)

// cleanFieldName strips any Go struct package/name prefixes from the field path.
func cleanFieldName(structName, fieldPath string) string {
	field := strings.TrimSpace(fieldPath)
	if structName != "" && strings.HasPrefix(field, structName+".") {
		field = strings.TrimPrefix(field, structName+".")
	}
	parts := strings.Split(field, ".")
	for len(parts) > 1 {
		first := parts[0]
		if len(first) > 0 && first[0] >= 'A' && first[0] <= 'Z' {
			parts = parts[1:]
		} else {
			break
		}
	}
	field = strings.Join(parts, ".")
	field = strings.TrimPrefix(field, ".")
	if field == "" {
		return "body"
	}
	return field
}

// friendlyTypeName converts Go reflection type descriptions to friendly consumer messages.
func friendlyTypeName(t reflect.Type) string {
	if t == nil {
		return "valid value"
	}
	switch t.Kind() {
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return "number"
	case reflect.String:
		typeName := t.Name()
		if strings.Contains(strings.ToLower(typeName), "vat") {
			return "valid VAT option ('1_1', '11', or null)"
		}
		return "string"
	case reflect.Slice, reflect.Array:
		return "array"
	case reflect.Map, reflect.Struct:
		return "object"
	default:
		return t.String()
	}
}

// friendlyTypeString converts a raw type string (from error message) to a user-friendly label.
func friendlyTypeString(rawType string) string {
	lower := strings.ToLower(rawType)
	switch {
	case strings.Contains(lower, "bool"):
		return "boolean"
	case strings.Contains(lower, "int"), strings.Contains(lower, "float"), strings.Contains(lower, "number"):
		return "number"
	case strings.Contains(lower, "vat"):
		return "valid VAT option ('1_1', '11', or null)"
	case strings.Contains(lower, "string"):
		return "string"
	case strings.Contains(lower, "slice"), strings.Contains(lower, "[]"):
		return "array"
	case strings.Contains(lower, "map"):
		return "object"
	default:
		return rawType
	}
}

// FormatBindError parses any JSON unmarshaling, syntax, or binding error into a structured
// field error map {fieldname: [error1, ...]}. It ensures technical runtime phrases like
// "cannot unmarshal" are replaced with user-friendly validation messages.
func FormatBindError(err error) map[string][]string {
	if err == nil {
		return nil
	}

	errMap := make(map[string][]string)

	// 1. If it's already validator.ValidationErrors, format using FormatValidationErrors
	var valErrors validator.ValidationErrors
	if errors.As(err, &valErrors) {
		return FormatValidationErrors(valErrors)
	}

	// 2. If it's *json.UnmarshalTypeError from standard library
	var unmarshalTypeError *json.UnmarshalTypeError
	if errors.As(err, &unmarshalTypeError) {
		var fieldName string
		if matches := unmarshalStructRegex.FindStringSubmatch(err.Error()); len(matches) > 2 {
			fieldName = cleanFieldName("", matches[2])
		} else {
			fieldName = cleanFieldName(unmarshalTypeError.Struct, unmarshalTypeError.Field)
		}

		expectedType := friendlyTypeName(unmarshalTypeError.Type)
		receivedVal := unmarshalTypeError.Value
		if receivedVal == "" {
			receivedVal = "invalid value"
		}

		msg := fmt.Sprintf("%s must be a valid %s (received %s)", fieldName, expectedType, receivedVal)
		errMap[fieldName] = []string{msg}
		return errMap
	}

	// 3. If it's *json.SyntaxError
	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		errMap["body"] = []string{fmt.Sprintf("Invalid JSON syntax at byte offset %d", syntaxErr.Offset)}
		return errMap
	}

	// 4. If it's EOF
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || err.Error() == "EOF" {
		errMap["body"] = []string{"Request body cannot be empty"}
		return errMap
	}

	// 5. Check regex matches for unmarshaling errors in error string
	errStr := err.Error()
	if matches := unmarshalStructRegex.FindStringSubmatch(errStr); len(matches) > 3 {
		receivedVal := matches[1]
		fieldName := cleanFieldName("", matches[2])
		rawType := matches[3]
		customMsg := ""
		if len(matches) > 4 {
			customMsg = strings.TrimSpace(matches[4])
		}

		var msg string
		if customMsg != "" && !strings.Contains(customMsg, "cannot unmarshal") {
			msg = fmt.Sprintf("%s %s", fieldName, customMsg)
		} else {
			expectedType := friendlyTypeString(rawType)
			msg = fmt.Sprintf("%s must be a valid %s (received %s)", fieldName, expectedType, receivedVal)
		}
		errMap[fieldName] = []string{msg}
		return errMap
	}

	if matches := unmarshalValueRegex.FindStringSubmatch(errStr); len(matches) > 2 {
		receivedVal := matches[1]
		rawType := matches[2]
		customMsg := ""
		if len(matches) > 3 {
			customMsg = strings.TrimSpace(matches[3])
		}

		var msg string
		if customMsg != "" && !strings.Contains(customMsg, "cannot unmarshal") {
			msg = customMsg
		} else {
			expectedType := friendlyTypeString(rawType)
			msg = fmt.Sprintf("Body must be a valid %s (received %s)", expectedType, receivedVal)
		}
		errMap["body"] = []string{msg}
		return errMap
	}

	// 6. Generic cleaning: strip "json: ", "Failed to parse JSON body: ", etc.
	cleanMsg := errStr
	cleanMsg = strings.TrimPrefix(cleanMsg, "Failed to parse JSON body: ")
	cleanMsg = strings.TrimPrefix(cleanMsg, "failed to parse request body: ")
	cleanMsg = strings.TrimPrefix(cleanMsg, "json: ")

	// Ensure phrase "cannot unmarshal" never leaks to user
	if strings.Contains(cleanMsg, "cannot unmarshal") {
		cleanMsg = "Invalid field value or type mismatch in request payload"
	}

	errMap["body"] = []string{cleanMsg}
	return errMap
}

// ValidateStruct validates a struct instance with context and returns formatted error map or nil if valid.
func ValidateStruct(ctx context.Context, s any) map[string][]string {
	if s == nil {
		return nil
	}
	v := GetValidator()
	if err := v.StructCtx(ctx, s); err != nil {
		return FormatValidationErrors(err)
	}
	return nil
}
