package main

import (
	"log/slog"
	"os"
	"ozon-erp/backend/internal/bootstrap"
	"ozon-erp/backend/internal/jobs"
)

func main() {
	ctx, cancel, app, err := bootstrap.Open()
	if err != nil {
		slog.Error("startup failed", "error", err)
		os.Exit(1)
	}
	defer cancel()
	db, _ := app.DB.DB()
	defer db.Close()
	if err := jobs.Run(ctx, app); err != nil {
		slog.Error("worker failed", "error", err)
		os.Exit(1)
	}
}
