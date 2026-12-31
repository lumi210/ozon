package database

import (
	"fmt"
	"gorm.io/gorm"
)

const BusinessSchemaVersion = 6
const AdminSchemaVersion = 2

func CheckSchema(db *gorm.DB, expected uint) error {
	var row struct {
		Version uint
		Dirty   bool
	}
	result := db.Table("schema_migrations").Take(&row)
	if result.Error != nil {
		return fmt.Errorf("database schema unavailable; run migrator before startup")
	}
	if row.Dirty || row.Version != expected {
		return fmt.Errorf("database schema version=%d dirty=%t, expected=%d", row.Version, row.Dirty, expected)
	}
	return nil
}
