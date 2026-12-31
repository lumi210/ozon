package jobs

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"ozon-erp/backend/internal/config"
	"ozon-erp/backend/internal/database"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
)

func TestSchedulesEveryShopAndDeduplicates(t *testing.T) {
	c := config.Config{Env: "local", Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "cron.db"), EncryptionKey: make([]byte, 32)}
	db, err := database.Open(c)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	if err := database.MigrateLocal(db); err != nil {
		t.Fatal(err)
	}
	app, err := service.New(c, db)
	if err != nil {
		t.Fatal(err)
	}
	user, err := app.CreateUser(db, "13800000000", "test-password", "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, client := range []string{"one", "two"} {
		if err := db.Create(&model.Shop{UserID: user.ID, APIClientID: client, APIStatus: 1}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := enqueueScheduled(context.Background(), app, "test", "order.sync_shop", time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	var tasks, outboxes int64
	db.Model(&model.AsyncTask{}).Count(&tasks)
	db.Model(&model.Outbox{}).Count(&outboxes)
	if tasks != 2 || outboxes != 2 {
		t.Fatalf("expected one task per shop, tasks=%d outbox=%d", tasks, outboxes)
	}
}
