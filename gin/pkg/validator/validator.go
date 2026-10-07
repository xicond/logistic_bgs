package validator

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-playground/validator/v10"
	"gorm.io/gorm"
)

type contextKey string

const dbContextKey contextKey = "validator_gorm_db"

var (
	defaultDB          atomic.Pointer[gorm.DB]
	hasDeletedAtCache  sync.Map
	globalValidate     *validator.Validate
	initValidateOnce   sync.Once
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
	})
	return globalValidate
}

// extractString extracts string from reflect.Value supporting string and *string.
func extractString(val reflect.Value) (string, bool) {
	if !val.IsValid() {
		return "", false
	}
	if val.Kind() == reflect.Ptr {
		if val.IsNil() {
			return "", false
		}
		val = val.Elem()
	}
	if val.Kind() == reflect.String {
		return val.String(), true
	}
	return "", false
}

// findField resolves field in parent struct by StructField name, JSON tag, form tag, or case-insensitive match.
func findField(parent reflect.Value, name string) (reflect.Value, bool) {
	if !parent.IsValid() {
		return reflect.Value{}, false
	}
	if parent.Kind() == reflect.Ptr {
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
	if val.Kind() == reflect.Ptr {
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
			if elem.Kind() == reflect.Ptr {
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
			case "numeric", "number":
				msg = fieldName + " must be numeric"
			case "email":
				msg = fieldName + " must be a valid email address"
			default:
				msg = fieldName + " failed validation on " + v.Tag()
			}
			errMap[fieldName] = append(errMap[fieldName], msg)
		}
		return errMap
	}
	errMap["request"] = []string{err.Error()}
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
