package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
)

func Schedule(ctx context.Context, app *service.App) error {
	scheduler := cron.New(cron.WithLocation(time.UTC))
	defer scheduler.Stop()
	for _, job := range []struct {
		spec, name, biz string
		period          time.Duration
	}{{"*/5 * * * *", "order-sync", "order.sync_shop", 5 * time.Minute}, {"*/30 * * * *", "product-sync", "product.sync_shop", 30 * time.Minute}} {
		job := job
		if _, err := scheduler.AddFunc(job.spec, func() {
			if err := enqueueScheduled(ctx, app, job.name, job.biz, job.period); err != nil {
				slog.Error("scheduled job failed", "job", job.name, "error", err)
			}
		}); err != nil {
			return err
		}
	}
	if _, err := scheduler.AddFunc("* * * * *", func() {
		if err := Recover(ctx, app); err != nil {
			slog.Error("recovery failed", "error", err)
		}
		if err := Strategies(ctx, app); err != nil {
			slog.Error("strategy scheduling failed", "error", err)
		}

	}); err != nil {
		return err
	}
	if _, err := scheduler.AddFunc("20 3 * * *", func() {
		if err := Cleanup(ctx, app); err != nil {
			slog.Error("cleanup failed", "error", err)
		}
	}); err != nil {
		return err
	}
	if _, err := scheduler.AddFunc("*/30 * * * *", func() {
		if err := AutoStock(ctx, app); err != nil {
			slog.Error("auto stock scheduling failed", "error", err)
		}
	}); err != nil {
		return err
	}

	scheduler.Start()
	<-ctx.Done()
	stop := scheduler.Stop()
	<-stop.Done()
	return nil
}
func enqueueScheduled(ctx context.Context, app *service.App, name, biz string, period time.Duration) error {
	var shops []model.Shop
	if err := app.DB.WithContext(ctx).Where("deleted_at IS NULL AND api_status = 1 AND user_id IN (?)", app.DB.Model(&model.User{}).Select("id").Where("status = 1 AND deleted_at IS NULL")).Find(&shops).Error; err != nil {
		return err
	}
	slot := time.Now().UTC().Truncate(period).Format(time.RFC3339)
	for _, shop := range shops {
		err := app.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			key := model.ScheduledRun{Key: name + ":" + slot + ":" + service.Str(shop.ID)}
			result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&key)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return nil
			}
			var active int64
			if err := tx.Model(&model.AsyncTask{}).Where("user_id = ? AND biz = ? AND status IN ? AND task_id IN (?)", shop.UserID, biz, []string{"queued", "running"}, tx.Model(&model.AsyncTaskItem{}).Select("task_id").Where("target_id = ?", shop.ID)).Count(&active).Error; err != nil {
				return err
			}
			if active > 0 {
				return nil
			}
			_, err := app.NewTask(tx, shop.UserID, biz, "shop", []uint64{shop.ID}, map[string]any{"scheduled": true}, "")
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}
func Cleanup(ctx context.Context, app *service.App) error {
	now := time.Now().UTC()
	return app.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, step := range []struct {
			model     any
			condition string
			cutoff    time.Time
		}{{&model.Idempotency{}, "expire_at < ?", now}, {&model.RefreshHistory{}, "expires_at < ?", now}, {&model.SMSCode{}, "expire_at < ?", now.Add(-24 * time.Hour)}, {&model.ScheduledRun{}, "created_at < ?", now.Add(-7 * 24 * time.Hour)}, {&model.AuditLog{}, "created_at < ?", now.Add(-180 * 24 * time.Hour)}} {
			if err := tx.Where(step.condition, step.cutoff).Delete(step.model).Error; err != nil {
				return err
			}
		}
		return tx.Model(&model.Order{}).Where("status IN ? AND updated_at < ?", []string{"delivered", "cancelled"}, now.Add(-180*24*time.Hour)).Updates(map[string]any{"customer_name": "", "customer_phone": "", "customer_address": nil}).Error
	})
}
