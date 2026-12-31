package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"ozon-erp/backend/internal/admin"
	"ozon-erp/backend/internal/bootstrap"
)

func main() {
	if err := run(); err != nil {
		slog.Error("admin api stopped", "error", err)
		os.Exit(1)
	}
}
func run() error {
	ctx, cancel, app, err := bootstrap.Open()
	if err != nil {
		return err
	}
	defer cancel()
	db, key, err := admin.Open(app)
	if err != nil {
		return err
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	server, err := admin.New(app, db, key)
	if err != nil {
		return err
	}
	httpServer := &http.Server{Addr: app.Config.AdminAddress, Handler: server.Router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		shutdown, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		_ = httpServer.Shutdown(shutdown)
		close(done)
	}()
	slog.Info("admin api listening", "address", app.Config.AdminAddress)
	err = httpServer.ListenAndServe()
	cancel()
	<-done
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
