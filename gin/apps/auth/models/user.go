package models

import (
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// User represents an authenticated entity in the system, corresponding to the "users" table.
// Stores account credentials, roles, profile metadata, and soft-delete state.
type User struct {
	ID            uint           `gorm:"primaryKey;autoIncrement" json:"id"`
	Username      string         `gorm:"type:varchar(64);uniqueIndex:idx_users_username;not null" json:"username"`
	PasswordHash  string         `gorm:"type:varchar(255);not null" json:"-"`
	FullName      string         `gorm:"type:varchar(128)" json:"full_name"`
	Role          string         `gorm:"type:varchar(32);default:'user';index:idx_users_role" json:"role"`
	IsActive      bool           `gorm:"default:true;index:idx_users_active_deleted,priority:1" json:"is_active"`
	RefreshTokens []RefreshToken `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE;" json:"refresh_tokens,omitempty"`
	Roles         []Role         `gorm:"many2many:user_roles;foreignKey:ID;joinForeignKey:UserID;references:ID;joinReferences:RoleID" json:"roles,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index:idx_users_active_deleted,priority:2;index:idx_users_deleted" json:"-"`
}

// TableName explicitly specifies the database table name for User.
func (User) TableName() string {
	return "users"
}

// GetID returns the primary key ID for JWT claim generation.
func (u *User) GetID() uint {
	return u.ID
}

// GetUsername returns the username for JWT claim generation.
func (u *User) GetUsername() string {
	return u.Username
}

// GetRole returns the role string for JWT claim generation.
func (u *User) GetRole() string {
	return u.Role
}

// SetPassword computes a secure bcrypt hash of the provided plaintext password
// and assigns it to the User's PasswordHash field.
//
// Params:
//   - password: plaintext password string to hash with bcrypt default cost.
//
// Returns:
//   - error: bcrypt hashing failure error if any.
func (u *User) SetPassword(password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u.PasswordHash = string(hash)
	return nil
}

// CheckPassword compares a plaintext password against the stored bcrypt PasswordHash,
// returning true if the password matches and false otherwise.
//
// Params:
//   - password: plaintext password string to compare against the stored hash.
//
// Returns:
//   - bool: true if password matches bcrypt hash, false otherwise.
func (u *User) CheckPassword(password string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password))
	return err == nil
}

// EagerLoadUserWithTokens loads a user along with active refresh tokens in an eager preload query.
//
// Params:
//   - db: *gorm.DB active database transaction or query handle.
//   - userID: uint identifier of the target user.
//
// Returns:
//   - *User: user record with populated RefreshTokens slice.
//   - error: query execution error if any.
func EagerLoadUserWithTokens(db *gorm.DB, userID uint) (*User, error) {
	var user User
	err := db.Preload("RefreshTokens", "revoked = ? AND expires_at > ?", false, time.Now()).
		First(&user, userID).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// LazyLoadTokens loads related refresh tokens on-demand for an existing User instance.
//
// Params:
//   - db: *gorm.DB active database handle.
//
// Returns:
//   - error: association query error if any.
func (u *User) LazyLoadTokens(db *gorm.DB) error {
	return db.Model(u).Association("RefreshTokens").Find(&u.RefreshTokens)
}
