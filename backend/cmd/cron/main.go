package main

import (
	"flag"
	"log/slog"
	"os"
	"ozon-erp/backend/internal/bootstrap"
	"ozon-erp/backend/internal/jobs"
)

func main() {
	once := flag.Bool("once", false, "run task recovery and cleanup once")
	flag.Parse()
	ctx, cancel, app, err := bootstrap.Open()
	if err != nil {
		slog.Error("startup failed", "error", err)
		os.Exit(1)
	}
	defer cancel()
	if *once {
		err = jobs.Recover(ctx, app)
		if err == nil {
			err = jobs.Cleanup(ctx, app)
		}
	} else {
		err = jobs.Schedule(ctx, app)
	}
	if err != nil {
		slog.Error("scheduler failed", "error", err)
		os.Exit(1)
	}
}
