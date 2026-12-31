package jobs

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/cryptox"
)

func AutoStock(ctx context.Context, app *service.App) error {
	var groups []model.ShopGroup
	if err := app.DB.WithContext(ctx).Where("auto_stock_enabled = 1 AND default_stock > 0 AND user_id IN (?)", app.DB.Model(&model.User{}).Select("id").Where("status = 1 AND deleted_at IS NULL")).Find(&groups).Error; err != nil {
		return err
	}
	for _, group := range groups {
		var shops []model.Shop
		if err := service.Owned(app.DB.WithContext(ctx), "shop", group.UserID).Where("group_id = ? AND api_status = 1", group.ID).Find(&shops).Error; err != nil {
			return err
		}
		for _, shop := range shops {
			if err := app.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				key := model.ScheduledRun{Key: fmt.Sprintf("stock:%d:%s", shop.ID, time.Now().UTC().Truncate(30*time.Minute).Format(time.RFC3339))}
				result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&key)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected == 0 {
					return nil
				}
				var active int64
				if err := tx.Model(&model.AsyncTask{}).Where("user_id = ? AND biz = 'product.auto_stock' AND status IN ? AND task_id IN (?)", shop.UserID, []string{"queued", "running"}, tx.Model(&model.AsyncTaskItem{}).Select("task_id").Where("target_id IN (?)", service.Owned(tx, "product", shop.UserID).Select("id").Where("shop_id = ?", shop.ID))).Count(&active).Error; err != nil {
					return err
				}
				if active > 0 {
					return nil
				}
				var ids []uint64
				if err := service.Owned(tx, "product", shop.UserID).Where("shop_id = ? AND stock = 0 AND archived = 0", shop.ID).Order("id").Limit(5000).Pluck("id", &ids).Error; err != nil {
					return err
				}
				if len(ids) == 0 {
					return nil
				}
				_, err := app.NewTask(tx, shop.UserID, "product.auto_stock", "product", ids, map[string]any{"stock": group.DefaultStock, "group_id": group.ID}, "")
				return err
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func Strategies(ctx context.Context, app *service.App) error {
	zone, _ := time.LoadLocation("Europe/Moscow")
	now := time.Now().In(zone)
	var bindings []model.AdStrategyCampaign
	if err := app.DB.WithContext(ctx).Where("strategy_id IN (?)", app.DB.Model(&model.AdStrategy{}).Select("id").Where("enabled = 1")).Order("id").Find(&bindings).Error; err != nil {
		return err
	}
	changes := 0
	for _, binding := range bindings {
		var strategy model.AdStrategy
		if err := app.DB.First(&strategy, binding.StrategyID).Error; err != nil {
			return err
		}
		var slots []service.Slot
		if err := service.Decode(strategy.Slots, &slots); err != nil {
			return err
		}
		index, slot := service.MatchSlot(slots, now)
		if slot == nil {
			continue
		}
		signature := cryptox.Hash(string(model.Encode(slot)) + string(binding.BaseBidJSON))
		var last model.AdStrategyLog
		if err := app.DB.Where("strategy_id = ? AND shop_id = ? AND campaign_id = ? AND ok = 1", strategy.ID, binding.ShopID, binding.CampaignID).Order("id DESC").Take(&last).Error; err == nil {
			var after map[string]any
			_ = service.Decode(last.AfterJSON, &after)
			if service.Str(after["signature"]) == signature {
				continue
			}
		} else if err != gorm.ErrRecordNotFound {
			return err
		}
		var base []model.AdCampaignProduct
		if err := service.Decode(binding.BaseBidJSON, &base); err != nil {
			return err
		}
		units := len(base)
		if slot.Off {
			units = 1
		}
		if units == 0 {
			continue
		}
		if changes+units > 200 {
			continue
		}
		var campaign model.AdCampaign
		if err := service.Owned(app.DB, "ad_campaign", strategy.UserID).Where("shop_id = ? AND campaign_id = ?", binding.ShopID, binding.CampaignID).Take(&campaign).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				continue
			}
			return err
		}
		err := app.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			key := model.ScheduledRun{Key: fmt.Sprintf("strategy:%d:%s", binding.ID, now.Format("200601021504"))}
			result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&key)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return nil
			}
			var active int64
			if err := tx.Model(&model.AsyncTask{}).Where("biz = 'ad.strategy' AND status IN ? AND task_id IN (?)", []string{"queued", "running"}, tx.Model(&model.AsyncTaskItem{}).Select("task_id").Where("target_id = ?", campaign.ID)).Count(&active).Error; err != nil {
				return err
			}
			if active > 0 {
				return nil
			}
			_, err := app.NewTask(tx, strategy.UserID, "ad.strategy", "ad_campaign", []uint64{campaign.ID}, map[string]any{"binding_id": binding.ID, "slot_index": index}, "")
			return err
		})
		if err != nil {
			return err
		}
		changes += units
	}
	return nil
}
