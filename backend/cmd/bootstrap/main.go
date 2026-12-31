package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"ozon-erp/backend/internal/bootstrap"
)

func main() {
	mobile := flag.String("mobile", "", "account mobile number")
	nickname := flag.String("nickname", "", "display name")
	flag.Parse()
	password := os.Getenv("BOOTSTRAP_PASSWORD")
	if *mobile == "" || password == "" {
		fmt.Fprintln(os.Stderr, "Usage: set BOOTSTRAP_PASSWORD and run bootstrap -mobile <mobile> [-nickname <name>]")
		os.Exit(2)
	}
	_, cancel, app, err := bootstrap.Open()
	if err != nil {
		slog.Error("startup failed", "error", err)
		os.Exit(1)
	}
	defer cancel()
	user, err := app.CreateUser(app.DB, *mobile, password, *nickname)
	if err != nil {
		slog.Error("account creation failed", "error", err)
		os.Exit(1)
	}
	fmt.Printf("Created account id=%d (no default password, no membership or balance granted).\n", user.ID)
}
