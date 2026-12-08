package validator_test

import (
	"testing"
	"unicode/utf8"

	"logistic_bgs/pkg/validator"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeUTF8(t *testing.T) {
	assert.Equal(t, "PT Aneka Tambang", validator.SanitizeUTF8("PT Aneka Tambang"))
	assert.Equal(t, "Line1\tLine2\n", validator.SanitizeUTF8("Line1\tLine2\n"))
	assert.Equal(t, "PTTest", validator.SanitizeUTF8("PT\x00Test"))
	assert.Equal(t, "admin", validator.SanitizeUTF8("admin\u200b\ufeff\u202e"))
	assert.Equal(t, "Café Zürich 東京", validator.SanitizeUTF8("Café Zürich\u200d 東京"))
	assert.Equal(t, "ValidPart", validator.SanitizeUTF8("Valid\xff\xfePart"))
	assert.True(t, utf8.ValidString(validator.SanitizeUTF8("bad\x80\xff\x00\u202e")))
}

func TestTruncateUTF8(t *testing.T) {
	// 20 x 4-byte emoji = 80 bytes
	emojiStr := "🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢🏢"
	truncated := validator.TruncateUTF8(emojiStr, 50)
	assert.LessOrEqual(t, len(truncated), 50)
	assert.Equal(t, 48, len(truncated))
	assert.True(t, utf8.ValidString(truncated))

	assert.Equal(t, "Jakarta", validator.TruncateUTF8("Jakarta", 50))
	assert.Equal(t, "", validator.TruncateUTF8("Jakarta", 0))
}
