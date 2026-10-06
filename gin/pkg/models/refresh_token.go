package models

import (
	"time"

	"gorm.io/gorm"
)

// RefreshToken stores persistent cryptographic hashes of issued refresh tokens,
// corresponding to the "refresh_tokens" table.
type RefreshToken struct {
	ID        uint           `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID    uint           `gorm:"index:idx_refresh_user_id;not null" json:"user_id"`
	User      User           `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE;" json:"user,omitempty"`
	TokenHash string         `gorm:"type:varchar(255);uniqueIndex:idx_token_hash;index:idx_refresh_active_lookup,priority:1;not null" json:"-"`
	Revoked   bool           `gorm:"default:false;index:idx_refresh_active_lookup,priority:2" json:"revoked"`
	ExpiresAt time.Time      `gorm:"not null;index:idx_refresh_active_lookup,priority:3" json:"expires_at"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index:idx_refresh_deleted" json:"-"`
}

// TableName explicitly specifies the database table name for RefreshToken.
func (RefreshToken) TableName() string {
	return "refresh_tokens"
}

// WhereHasActiveRefreshToken returns a GORM scope that filters users using an EXISTS subquery
// on active, non-revoked, and unexpired refresh tokens, eliminating N+1 queries.
func WhereHasActiveRefreshToken(db *gorm.DB) *gorm.DB {
	subQuery := db.Model(&RefreshToken{}).
		Select("1").
		Where("refresh_tokens.user_id = users.id").
		Where("refresh_tokens.revoked = false").
		Where("refresh_tokens.expires_at > ?", time.Now()).
		Where("refresh_tokens.deleted_at IS NULL")

	return db.Where("EXISTS (?)", subQuery)
}
