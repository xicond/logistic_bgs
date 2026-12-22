package database

import (
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func init() {
	RegisterDialector("sqlite", func(dsn string) gorm.Dialector {
		return sqlite.Open(dsn)
	})
}
