package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"ozon-erp/backend/migrations"
)

func main() {
	direction := flag.String("direction", "up", "up, down-one, or version")
	admin := flag.Bool("admin", false, "use the separate admin database migrations")
	flag.Parse()
	url := os.Getenv("MIGRATION_URL")
	if url == "" {
		fmt.Fprintln(os.Stderr, "MIGRATION_URL is required (mysql://...?...&multiStatements=true)")
		os.Exit(2)
	}
	root := "."
	if *admin {
		root = "admin"
	}
	source, err := iofs.New(migrations.Files, root)
	if err != nil {
		fail(err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, url)
	if err != nil {
		fail(err)
	}
	defer m.Close()
	switch *direction {
	case "up":
		err = m.Up()
	case "down-one":
		err = m.Steps(-1)
	case "version":
		version, dirty, e := m.Version()
		err = e
		if e == nil {
			fmt.Printf("version=%d dirty=%t\n", version, dirty)
		}
	default:
		fail(fmt.Errorf("invalid direction"))
	}
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		fail(err)
	}
}
func fail(err error) { fmt.Fprintln(os.Stderr, "migration failed:", err); os.Exit(1) }
