package validator

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type TestClient struct {
	ID        uint           `gorm:"primaryKey;column:client_id"`
	Nama      string         `gorm:"column:nama"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

type TestRole struct {
	ID   uint   `gorm:"primaryKey;column:id"`
	Name string `gorm:"column:name"`
}

type SampleRequest struct {
	ClientID    *uint    `json:"client_id" validate:"omitempty,db_exists=test_clients.client_id"`
	RoleIDs     []uint   `json:"role_ids" validate:"omitempty,db_exists=test_roles.id"`
	Name        string   `json:"name" validate:"required,min=3,max=50"`
	Age         int      `json:"age" validate:"gte=18,lte=100"`
	Score       *float64 `json:"score" validate:"omitempty,gte=0,lte=100"`
	Status      string   `json:"status" validate:"required,oneof=active inactive pending"`
	StartDate   string   `json:"start_date" validate:"required,date,date_min=2020-01-01"`
	DueDate     string   `json:"due_date" validate:"required,date,date_gte_field=StartDate,date_max=2030-12-31"`
	OptionalEnd *string  `json:"optional_end" validate:"omitempty,date,date_gt_field=DueDate"`
}

func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, db.Table("test_clients").AutoMigrate(&TestClient{}))
	require.NoError(t, db.Table("test_roles").AutoMigrate(&TestRole{}))

	// Seed test clients
	c1 := TestClient{ID: 1, Nama: "Active Client"}
	c2 := TestClient{ID: 2, Nama: "Deleted Client", DeletedAt: gorm.DeletedAt{Time: time.Now(), Valid: true}}
	require.NoError(t, db.Table("test_clients").Create(&c1).Error)
	require.NoError(t, db.Table("test_clients").Create(&c2).Error)

	// Seed test roles
	r1 := TestRole{ID: 10, Name: "Admin"}
	r2 := TestRole{ID: 20, Name: "User"}
	require.NoError(t, db.Table("test_roles").Create(&r1).Error)
	require.NoError(t, db.Table("test_roles").Create(&r2).Error)

	SetDefaultDB(db)
	return db
}

func TestValidator_ValidPayload(t *testing.T) {
	db := setupTestDB(t)
	ctx := WithDB(context.Background(), db)

	cid := uint(1)
	score := 85.5
	optEnd := "2026-08-10"

	req := SampleRequest{
		ClientID:    &cid,
		RoleIDs:     []uint{10, 20},
		Name:        "Alice Wonder",
		Age:         25,
		Score:       &score,
		Status:      "active",
		StartDate:   "2026-07-01",
		DueDate:     "2026-07-15",
		OptionalEnd: &optEnd,
	}

	errMap := ValidateStruct(ctx, &req)
	assert.Nil(t, errMap, "Expected valid struct to produce no errors")
}

func TestValidator_MinMaxAndTypeRules(t *testing.T) {
	ctx := context.Background()

	// Short name, age under 18, score > 100, invalid enum status
	score := 150.0
	req := SampleRequest{
		Name:      "Al",
		Age:       16,
		Score:     &score,
		Status:    "unknown_status",
		StartDate: "2026-01-01",
		DueDate:   "2026-01-02",
	}

	errMap := ValidateStruct(ctx, &req)
	require.NotNil(t, errMap)

	assert.Contains(t, errMap, "name")
	assert.Contains(t, errMap["name"][0], "at least 3 characters")

	assert.Contains(t, errMap, "age")
	assert.Contains(t, errMap["age"][0], "greater than or equal to 18")

	assert.Contains(t, errMap, "score")
	assert.Contains(t, errMap["score"][0], "less than or equal to 100")

	assert.Contains(t, errMap, "status")
	assert.Contains(t, errMap["status"][0], "must be one of")
}

func TestValidator_DateAndDateRangeRules(t *testing.T) {
	ctx := context.Background()

	// Invalid date format, due date before start date, date before date_min, date after date_max
	req := SampleRequest{
		Name:      "Valid Name",
		Age:       30,
		Status:    "active",
		StartDate: "2019-12-31", // before date_min 2020-01-01
		DueDate:   "2019-11-01", // before StartDate (fails date_gte_field)
	}

	errMap := ValidateStruct(ctx, &req)
	require.NotNil(t, errMap)

	assert.Contains(t, errMap, "start_date")
	assert.Contains(t, errMap["start_date"][0], "not be before 2020-01-01")

	assert.Contains(t, errMap, "due_date")
	assert.Contains(t, errMap["due_date"][0], "on or after StartDate")

	// Invalid date format check
	req2 := SampleRequest{
		Name:      "Valid Name",
		Age:       30,
		Status:    "active",
		StartDate: "not-a-date",
		DueDate:   "2026-02-30", // Feb 30 does not exist
	}
	errMap2 := ValidateStruct(ctx, &req2)
	require.NotNil(t, errMap2)
	assert.Contains(t, errMap2, "start_date")
	assert.Contains(t, errMap2, "due_date")
}

func TestValidator_LinkedTableID_DbExists(t *testing.T) {
	db := setupTestDB(t)
	ctx := WithDB(context.Background(), db)

	// 1. Non-existent client ID
	invalidCID := uint(999)
	req1 := SampleRequest{
		ClientID:  &invalidCID,
		Name:      "Bob Builder",
		Age:       40,
		Status:    "active",
		StartDate: "2026-05-01",
		DueDate:   "2026-05-10",
	}
	errMap1 := ValidateStruct(ctx, &req1)
	require.NotNil(t, errMap1)
	assert.Contains(t, errMap1, "client_id")
	assert.Contains(t, errMap1["client_id"][0], "does not exist in test_clients")

	// 2. Soft-deleted client ID should fail existence check
	deletedCID := uint(2)
	req2 := SampleRequest{
		ClientID:  &deletedCID,
		Name:      "Bob Builder",
		Age:       40,
		Status:    "active",
		StartDate: "2026-05-01",
		DueDate:   "2026-05-10",
	}
	errMap2 := ValidateStruct(ctx, &req2)
	require.NotNil(t, errMap2)
	assert.Contains(t, errMap2, "client_id")

	// 3. Nil client ID is allowed (empty linked ID allowed)
	req3 := SampleRequest{
		ClientID:  nil,
		Name:      "Bob Builder",
		Age:       40,
		Status:    "active",
		StartDate: "2026-05-01",
		DueDate:   "2026-05-10",
	}
	errMap3 := ValidateStruct(ctx, &req3)
	assert.Nil(t, errMap3)

	// 4. RoleIDs with a non-existent role
	req4 := SampleRequest{
		RoleIDs:   []uint{10, 9999},
		Name:      "Bob Builder",
		Age:       40,
		Status:    "active",
		StartDate: "2026-05-01",
		DueDate:   "2026-05-10",
	}
	errMap4 := ValidateStruct(ctx, &req4)
	require.NotNil(t, errMap4)
	assert.Contains(t, errMap4, "role_ids")
}

func TestFormatBindError_UnmarshalTypeError(t *testing.T) {
	var target struct {
		IsIncludeVAT bool `json:"is_include_vat"`
	}
	err := json.Unmarshal([]byte(`{"is_include_vat": "1_1"}`), &target)
	require.Error(t, err)

	errMap := FormatBindError(err)
	require.NotNil(t, errMap)
	assert.Contains(t, errMap, "is_include_vat")
	for _, msgs := range errMap {
		for _, msg := range msgs {
			assert.NotContains(t, msg, "cannot unmarshal")
		}
	}
}

func TestFormatBindError_NestedStructError(t *testing.T) {
	err := errors.New("json: cannot unmarshal string into Go struct field UpdateQuotationRequest.routes.0.pricing_items.0.is_include_vat of type bool")
	errMap := FormatBindError(err)
	require.NotNil(t, errMap)
	_, hasIndexed := errMap["routes.0.pricing_items.0.is_include_vat"]
	_, hasNamed := errMap["routes.pricing_items.is_include_vat"]
	assert.True(t, hasIndexed || hasNamed, "expected errMap to contain field path")
	for _, msgs := range errMap {
		for _, msg := range msgs {
			assert.NotContains(t, msg, "cannot unmarshal")
		}
	}
}

func TestFormatBindError_EOF(t *testing.T) {
	errMap := FormatBindError(io.EOF)
	require.NotNil(t, errMap)
	assert.Contains(t, errMap, "body")
	assert.Equal(t, "Request body cannot be empty", errMap["body"][0])
}

func TestFormatBindError_SyntaxError(t *testing.T) {
	var target struct{}
	err := json.Unmarshal([]byte(`{invalid`), &target)
	require.Error(t, err)

	errMap := FormatBindError(err)
	require.NotNil(t, errMap)
	assert.Contains(t, errMap, "body")
	assert.Contains(t, errMap["body"][0], "Invalid JSON syntax")
}

func TestFormatBindError_NestedUnmarshalTypeError(t *testing.T) {
	type Item struct {
		IsIncludeVAT bool `json:"is_include_vat"`
	}
	type Route struct {
		PricingItems []Item `json:"pricing_items"`
	}
	type Req struct {
		Routes []Route `json:"routes"`
	}
	var req Req
	err := json.Unmarshal([]byte(`{"routes":[{"pricing_items":[{"is_include_vat":"1_1"}]}]}`), &req)
	require.Error(t, err)

	errMap := FormatBindError(err)
	require.NotNil(t, errMap)
	_, hasIndexed := errMap["routes.0.pricing_items.0.is_include_vat"]
	_, hasNamed := errMap["routes.pricing_items.is_include_vat"]
	assert.True(t, hasIndexed || hasNamed, "expected errMap to contain field path")
	for _, msgs := range errMap {
		for _, msg := range msgs {
			assert.NotContains(t, msg, "cannot unmarshal")
		}
	}
}

func TestValidateStruct_DateMaxDaysField(t *testing.T) {
	type DateRange struct {
		StartDate string `json:"start_date" validate:"required,date"`
		DueDate   string `json:"due_date" validate:"required,date,date_gte_field=StartDate,date_max_days_field=StartDate:31"`
	}

	t.Run("valid 31 days range", func(t *testing.T) {
		dr := DateRange{
			StartDate: "2026-05-01",
			DueDate:   "2026-06-01", // exactly 31 days
		}
		errs := ValidateStruct(context.Background(), dr)
		assert.Empty(t, errs)
	})

	t.Run("valid 10 days range", func(t *testing.T) {
		dr := DateRange{
			StartDate: "2026-05-01",
			DueDate:   "2026-05-11",
		}
		errs := ValidateStruct(context.Background(), dr)
		assert.Empty(t, errs)
	})

	t.Run("invalid 32 days range", func(t *testing.T) {
		dr := DateRange{
			StartDate: "2026-05-01",
			DueDate:   "2026-06-02", // 32 days
		}
		errs := ValidateStruct(context.Background(), dr)
		assert.NotEmpty(t, errs)
		assert.Contains(t, errs["due_date"][0], "cannot exceed 31 days")
	})
}
