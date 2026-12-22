package models

import (
	"encoding/json"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestStringArray_ValueAndScan(t *testing.T) {
	arr := StringArray{"Silver", "Gold Bars", `Quote"Item`, `Back\Slash`}
	val, err := arr.Value()
	require.NoError(t, err)
	assert.Equal(t, `{"Silver","Gold Bars","Quote\"Item","Back\\Slash"}`, val)

	var scanned StringArray
	require.NoError(t, scanned.Scan(val))
	assert.Equal(t, arr, scanned)

	// Empty array
	emptyVal, err := StringArray{}.Value()
	require.NoError(t, err)
	assert.Equal(t, "{}", emptyVal)

	var emptyScanned StringArray
	require.NoError(t, emptyScanned.Scan("{}"))
	assert.Empty(t, emptyScanned)

	require.NoError(t, emptyScanned.Scan(nil))
	assert.Empty(t, emptyScanned)

	// []string direct scan
	require.NoError(t, scanned.Scan([]string{"Gold", " Silver "}))
	assert.Equal(t, StringArray{"Gold", "Silver"}, scanned)

	// Legacy comma/semicolon string fallback scan
	require.NoError(t, scanned.Scan("Gold, Silver; Bank Notes, gold"))
	assert.Equal(t, StringArray{"Gold", "Silver", "Bank Notes"}, scanned)

	// []byte scan
	require.NoError(t, scanned.Scan([]byte(`{"Gold Coin","Silver"}`)))
	assert.Equal(t, StringArray{"Gold Coin", "Silver"}, scanned)

	// Unsupported type
	err = scanned.Scan(12345)
	assert.Error(t, err)
}

func TestStringArray_JSONAndHelpers(t *testing.T) {
	arr := NormalizeStringArray([]string{"  Gold Bars ", "Silver", "gold bars", "", "  "})
	assert.Equal(t, StringArray{"Gold Bars", "Silver"}, arr)
	assert.Equal(t, "Gold Bars, Silver", arr.Join(", "))

	raw, err := json.Marshal(arr)
	require.NoError(t, err)
	assert.Equal(t, `["Gold Bars","Silver"]`, string(raw))

	var decoded StringArray
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, arr, decoded)

	parsed := ParseCommodities("Gold Jewellery, Gold Bars; Gold Granules, gold bars, ")
	assert.Equal(t, StringArray{"Gold Jewellery", "Gold Bars", "Gold Granules"}, parsed)

	normalizedTypo := ParseCommodities("Jewelry, jewelery, Gold Jewelry, Gold Jewelery, Jewellery")
	assert.Equal(t, StringArray{"Jewellery", "Gold Jewellery"}, normalizedTypo)
}

func TestStringArray_GormSQLiteRoundtrip(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Quotation{}))

	q := Quotation{
		ClientName:     "PT Test",
		QuotationNo:    "QUO-ARR-001",
		ShippingMethod: "Air Domestic",
		Commodity:      StringArray{"Gold Granules", "Silver"},
		Status:         QuotationStatusAccepted,
	}
	require.NoError(t, db.Create(&q).Error)

	var loaded []Quotation
	require.NoError(t, db.Find(&loaded).Error)
	require.Len(t, loaded, 1)
	assert.Equal(t, StringArray{"Gold Granules", "Silver"}, loaded[0].Commodity)
}
