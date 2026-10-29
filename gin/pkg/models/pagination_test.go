package models

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenericPagination_MarshalJSON_IncludesBothDataAndItems(t *testing.T) {
	activities := []Activity{
		{Client: "PT Antam", InstructionNo: "INS-001"},
		{Client: "PT Freeport", InstructionNo: "INS-002"},
	}

	p := NewPagination(100, 1, 10, activities)
	bytes, err := json.Marshal(p)
	require.NoError(t, err)

	var raw map[string]any
	err = json.Unmarshal(bytes, &raw)
	require.NoError(t, err)

	assert.Equal(t, float64(100), raw["total"])
	assert.Equal(t, float64(1), raw["page"])
	assert.Equal(t, float64(10), raw["limit"])

	// Must contain both "data" and "items" with identical length
	dataArr, ok := raw["data"].([]any)
	require.True(t, ok, "expected 'data' array in JSON")
	assert.Len(t, dataArr, 2)

	itemsArr, ok := raw["items"].([]any)
	require.True(t, ok, "expected 'items' array in JSON")
	assert.Len(t, itemsArr, 2)
}

func TestGenericPagination_UnmarshalJSON_FromDataKey(t *testing.T) {
	jsonInput := `{"total": 50, "page": 2, "limit": 25, "data": [{"client": "Client A", "instruction_no": "INS-A"}]}`

	var p Pagination[Activity]
	err := json.Unmarshal([]byte(jsonInput), &p)
	require.NoError(t, err)

	assert.Equal(t, int64(50), p.Total)
	assert.Equal(t, 2, p.Page)
	assert.Equal(t, 25, p.Limit)
	require.Len(t, p.Data, 1)
	assert.Equal(t, "Client A", p.Data[0].Client)
}

func TestGenericPagination_UnmarshalJSON_FromItemsKey(t *testing.T) {
	jsonInput := `{"total": 12, "page": 1, "limit": 10, "items": [{"quotation_no": "QUO-001", "commodity": "Gold"}]}`

	var p Pagination[Quotation]
	err := json.Unmarshal([]byte(jsonInput), &p)
	require.NoError(t, err)

	assert.Equal(t, int64(12), p.Total)
	assert.Equal(t, 1, p.Page)
	assert.Equal(t, 10, p.Limit)
	require.Len(t, p.Data, 1)
	assert.Equal(t, "QUO-001", p.Data[0].QuotationNo)
}

func TestGenericPagination_EntitiesConstraintCompatibility(t *testing.T) {
	// Verify compile-time type constraint satisfaction for all 5 entities
	_ = Pagination[Activity]{}
	_ = Pagination[Invoice]{}
	_ = Pagination[Quotation]{}
	_ = Pagination[Client]{}
	_ = Pagination[User]{}
}

