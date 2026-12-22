package sqlite

import (
	"logistic_bgs/pkg/database"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func init() {
	database.RegisterDialector("sqlite", func(dsn string) gorm.Dialector {
		return sqlite.Open(dsn)
	})
}
