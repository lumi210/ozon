package service

import (
	"context"
	"time"

	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/cryptox"
)

func (a *App) shopLease(ctx context.Context, shopID uint64) (context.Context, func(), error) {
	owner := cryptox.Random(16)
	db := a.DB.WithContext(ctx)
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&model.ShopLease{ShopID: shopID, ExpiresAt: time.Unix(0, 0).UTC()}).Error; err != nil {
		return ctx, nil, err
	}
	for {
		result := db.Model(&model.ShopLease{}).Where("shop_id = ? AND expires_at < ?", shopID, time.Now().UTC()).Updates(map[string]any{"owner": owner, "expires_at": time.Now().UTC().Add(time.Minute)})
		if result.Error != nil {
			return ctx, nil, result.Error
		}
		if result.RowsAffected == 1 {
			break
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx, nil, ctx.Err()
		case <-timer.C:
		}
	}
	locked, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-locked.Done():
				return
			case <-ticker.C:
				r := a.DB.WithContext(locked).Model(&model.ShopLease{}).Where("shop_id = ? AND owner = ?", shopID, owner).Update("expires_at", time.Now().UTC().Add(time.Minute))
				if r.Error != nil || r.RowsAffected != 1 {
					cancel()
					return
				}
			}
		}
	}()
	release := func() {
		close(done)
		cancel()
		<-exited
		cleanup, c := context.WithTimeout(context.Background(), 3*time.Second)
		defer c()
		_ = a.DB.WithContext(cleanup).Model(&model.ShopLease{}).Where("shop_id = ? AND owner = ?", shopID, owner).Updates(map[string]any{"expires_at": time.Unix(0, 0).UTC(), "owner": ""}).Error
	}
	return locked, release, nil
}
