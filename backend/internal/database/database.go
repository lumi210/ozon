package database

import (
	"context"
	"fmt"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"ozon-erp/backend/internal/config"
	"ozon-erp/backend/internal/model"
)

func Open(c config.Config) (*gorm.DB, error) {
	var dialector gorm.Dialector
	switch c.Driver {
	case "sqlite":
		dialector = sqlite.Open(c.DSN)
	case "mysql":
		dialector = mysql.Open(c.DSN)
	default:
		return nil, fmt.Errorf("unsupported DB_DRIVER %q", c.Driver)
	}
	db, err := gorm.Open(dialector, &gorm.Config{TranslateError: true, Logger: logger.Default.LogMode(logger.Silent), NowFunc: func() time.Time { return time.Now().UTC() }})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	if c.Driver == "sqlite" {
		sqlDB.SetMaxOpenConns(1)
		if err := db.Exec("PRAGMA journal_mode=WAL").Error; err != nil {
			return nil, err
		}
		if err := db.Exec("PRAGMA busy_timeout=5000").Error; err != nil {
			return nil, err
		}
	} else {
		sqlDB.SetMaxOpenConns(40)
		sqlDB.SetMaxIdleConns(10)
		sqlDB.SetConnMaxLifetime(5 * time.Minute)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		return nil, err
	}
	return db, nil
}

// Local schema creation is deliberately unavailable in production.
func MigrateLocal(db *gorm.DB) error {
	models := append(model.BusinessModels(), &model.SyncCursor{}, &model.ScheduledRun{}, &model.BeanHold{}, &model.RefreshHistory{}, &model.PaymentReceipt{}, &model.ShopLease{}, &model.AdminCommand{}, &model.DistributorLevel{}, &model.Distributor{}, &model.DistributorMember{}, &model.AdminViewTicket{}, &model.PortalFeedback{})
	if err := db.AutoMigrate(models...); err != nil {
		return err
	}
	indexes := []string{
		"CREATE UNIQUE INDEX IF NOT EXISTS shop_live_client ON shop(user_id, api_client_id) WHERE deleted_at IS NULL",
		"CREATE UNIQUE INDEX IF NOT EXISTS event_dedup ON ozon_event(notify_id,event_type,payload_hash)",
		"CREATE UNIQUE INDEX IF NOT EXISTS task_target ON async_task_item(task_id,target_id)",
		"CREATE INDEX IF NOT EXISTS task_status_lease ON async_task(status,lease_until)",
		"CREATE INDEX IF NOT EXISTS idem_expire ON idempotency(expire_at)",
	}
	for _, sql := range indexes {
		if err := db.Exec(sql).Error; err != nil {
			return err
		}
	}
	return nil
}
