package admin

import (
	"gorm.io/gorm"
	"ozon-erp/backend/internal/config"
	"ozon-erp/backend/internal/database"
	"ozon-erp/backend/internal/service"
)

func Open(app *service.App) (*gorm.DB, []byte, error) {
	c := app.Config
	if err := config.AdminSettings(&c); err != nil {
		return nil, nil, err
	}
	c.DSN = c.AdminDSN
	db, err := database.Open(c)
	if err != nil {
		return nil, nil, err
	}
	if c.Env == "local" && c.Driver == "sqlite" {
		if err := db.AutoMigrate(Models()...); err != nil {
			return nil, nil, err
		}
	}
	if c.Driver == "mysql" {
		if err := database.CheckSchema(db, database.AdminSchemaVersion); err != nil {
			return nil, nil, err
		}
	}
	return db, c.AdminJWTSecret, nil
}
