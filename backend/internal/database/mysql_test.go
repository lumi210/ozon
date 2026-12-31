package database_test

import (
	"bytes"
	"context"
	"errors"
	"gorm.io/gorm"
	"os"
	"strings"
	"testing"

	driver "github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	mysqlmigrate "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"ozon-erp/backend/internal/config"
	"ozon-erp/backend/internal/database"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/migrations"
)

// Only runs against an explicitly configured, empty disposable *_test database.
// CI supplies a fresh MySQL 8 container; SQLite cannot validate MySQL DDL.
func TestMySQLMigrationsAndTransactions(t *testing.T) {
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN not configured")
	}
	parsed, err := driver.ParseDSN(dsn)
	if err != nil || !strings.HasSuffix(parsed.DBName, "_test") {
		t.Fatal("MYSQL_TEST_DSN must name a disposable *_test database")
	}
	parsed.MultiStatements = true
	parsed.ParseTime = true
	c := config.Config{Env: "test", Driver: "mysql", DSN: parsed.FormatDSN(), EncryptionKey: bytes.Repeat([]byte{2}, 32), JWTSecret: bytes.Repeat([]byte{1}, 32)}
	db, err := database.Open(c)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	var tables int64
	if err := db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = ?", parsed.DBName).Scan(&tables).Error; err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Fatal("refusing to migrate a non-empty test database")
	}
	source, err := iofs.New(migrations.Files, ".")
	if err != nil {
		t.Fatal(err)
	}
	migrationDriver, err := mysqlmigrate.WithInstance(sqlDB, &mysqlmigrate.Config{})
	if err != nil {
		t.Fatal(err)
	}
	m, err := migrate.NewWithInstance("iofs", source, parsed.DBName, migrationDriver)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	defer func() {
		if err := m.Down(); err != nil {
			t.Error(err)
		}
	}()
	if err := m.Up(); err != nil {
		t.Fatal(err)
	}
	version, dirty, err := m.Version()
	if err != nil || version != database.BusinessSchemaVersion || dirty {
		t.Fatalf("version=%d dirty=%v err=%v", version, dirty, err)
	}
	if err := db.Create(&model.PortalFeedback{Content: "希望可以批量导出订单"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := m.Up(); !errors.Is(err, migrate.ErrNoChange) {
		t.Fatal("repeated up", err)
	}
	app, err := service.New(c, db)
	if err != nil {
		t.Fatal(err)
	}
	user, err := app.CreateUser(db, "13800000000", "test-password", "tenant")
	if err != nil {
		t.Fatal(err)
	}
	shop := model.Shop{UserID: user.ID, APIClientID: "client", APIKeyEnc: []byte{}, Name: "shop"}
	if err := db.Create(&shop).Error; err != nil {
		t.Fatal(err)
	}
	duplicate := model.Shop{UserID: user.ID, APIClientID: "client", APIKeyEnc: []byte{}, Name: "duplicate"}
	if err := db.Create(&duplicate).Error; err == nil {
		t.Fatal("active shop uniqueness missing")
	}
	if err := db.Model(&shop).Update("deleted_at", service.Now()).Error; err != nil {
		t.Fatal(err)
	}
	duplicate.ID = 0
	if err := db.Create(&duplicate).Error; err != nil {
		t.Fatal("soft-deleted shop still blocks client ID", err)
	}
	if err := app.AdminExecute(context.Background(), "ci-command", "finance.bean_adjust", model.Encode(map[string]any{"user_id": user.ID, "amount": 100}), 1); err != nil {
		t.Fatal(err)
	}
	if err := app.AdminExecute(context.Background(), "ci-command", "finance.bean_adjust", model.Encode(map[string]any{"user_id": user.ID, "amount": 100}), 1); err != nil {
		t.Fatal(err)
	}
	var saved model.User
	if err := db.First(&saved, user.ID).Error; err != nil || saved.Bean != 100 {
		t.Fatal(saved.Bean, err)
	}
	// NULL JSON, millisecond time columns, unsigned IDs and outbox atomicity.
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, err := app.NewTask(tx, user.ID, "shop.warehouse", "shop", []uint64{duplicate.ID}, map[string]any{}, "ci")
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
