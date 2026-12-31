package bootstrap

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"ozon-erp/backend/internal/config"
	"ozon-erp/backend/internal/database"
	"ozon-erp/backend/internal/service"
)

func Open() (context.Context, context.CancelFunc, *service.App, error) {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	c, err := config.Load()
	if err != nil {
		cancel()
		return nil, nil, nil, err
	}
	db, err := database.Open(c)
	if err != nil {
		cancel()
		return nil, nil, nil, err
	}
	if c.Env == "local" && c.Driver == "sqlite" {
		if err := database.MigrateLocal(db); err != nil {
			cancel()
			return nil, nil, nil, err
		}
	}
	if c.Driver == "mysql" {
		if err := database.CheckSchema(db, database.BusinessSchemaVersion); err != nil {
			sqlDB, _ := db.DB()
			if sqlDB != nil {
				sqlDB.Close()
			}
			cancel()
			return nil, nil, nil, err
		}
	}
	app, err := service.New(c, db)
	if err != nil {
		cancel()
		return nil, nil, nil, err
	}
	return ctx, cancel, app, nil
}
