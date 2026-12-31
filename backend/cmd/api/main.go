package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"ozon-erp/backend/internal/bootstrap"
	"ozon-erp/backend/internal/httpapi"
	"ozon-erp/backend/internal/jobs"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}
func run() error {
	ctx, cancel, app, err := bootstrap.Open()
	if err != nil {
		return err
	}
	defer cancel()
	db, _ := app.DB.DB()
	defer db.Close()
	router, err := httpapi.New(app)
	if err != nil {
		return err
	}
	if router.Redis != nil {
		defer router.Redis.Close()
	}
	server := &http.Server{Addr: app.Config.Address, Handler: router.Router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	var workers sync.WaitGroup
	if app.Config.RunWorker {
		workers.Add(2)
		go func() {
			defer workers.Done()
			if err := jobs.Run(ctx, app); err != nil {
				slog.Error("worker stopped", "error", err)
			}
		}()
		go func() {
			defer workers.Done()
			if err := jobs.Schedule(ctx, app); err != nil {
				slog.Error("scheduler stopped", "error", err)
			}
		}()
	}
	stopped := make(chan struct{})
	go func() {
		<-ctx.Done()
		shutdown, c := context.WithTimeout(context.Background(), 30*time.Second)
		defer c()
		if err := server.Shutdown(shutdown); err != nil {
			slog.Error("http shutdown failed", "error", err)
		}
		close(stopped)
	}()
	slog.Info("api listening", "address", app.Config.Address, "environment", app.Config.Env)
	err = server.ListenAndServe()
	cancel()
	<-stopped
	workers.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
