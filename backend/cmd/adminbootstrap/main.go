package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"ozon-erp/backend/internal/admin"
	"ozon-erp/backend/internal/bootstrap"
)

func main() {
	username := flag.String("username", "", "admin username")
	flag.Parse()
	password := os.Getenv("ADMIN_BOOTSTRAP_PASSWORD")
	if *username == "" || password == "" {
		fmt.Fprintln(os.Stderr, "Set ADMIN_BOOTSTRAP_PASSWORD, then run adminbootstrap -username <username>.")
		os.Exit(2)
	}
	_, cancel, app, err := bootstrap.Open()
	if err != nil {
		exit(err)
	}
	defer cancel()
	db, _, err := admin.Open(app)
	if err != nil {
		exit(err)
	}
	user, _, err := admin.CreateUser(app, db, *username, password, "")
	if err != nil {
		exit(err)
	}
	fmt.Printf("Created administrator id=%d. Sign in with the administrator username and password.\n", user.ID)
}
func exit(err error) { slog.Error("admin bootstrap failed", "error", err); os.Exit(1) }
