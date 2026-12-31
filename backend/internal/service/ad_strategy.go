package service

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
)

func (a *App) executeStrategy(ctx context.Context, db *gorm.DB, task model.AsyncTask, campaign model.AdCampaign, p map[string]any) (any, error) {
	var binding model.AdStrategyCampaign
	if err := db.Where("id = ? AND shop_id = ? AND campaign_id = ?", Uint(p["binding_id"]), campaign.ShopID, campaign.CampaignID).Take(&binding).Error; err != nil {
		return nil, apperr.Missing()
	}
	var strategy model.AdStrategy
	if err := Owned(db, "ad_strategy", task.UserID).Where("id = ? AND enabled = 1", binding.StrategyID).Take(&strategy).Error; err != nil {
		return nil, apperr.Conflict("策略已停用")
	}
	var slots []Slot
	if err := Decode(strategy.Slots, &slots); err != nil {
		return nil, err
	}
	zone, _ := time.LoadLocation("Europe/Moscow")
	index, slot := MatchSlot(slots, time.Now().In(zone))
	if slot == nil {
		return map[string]any{"skipped": "当前不在策略时段"}, nil
	}
	signature := cryptox.Hash(string(model.Encode(slot)) + string(binding.BaseBidJSON))
	path := "/api/client/campaign/" + url.PathEscape(campaign.CampaignID)
	action := "bid"
	var output any
	run := func() error {
		if campaign.Strategy != "TARGET_BIDS" {
			return apperr.Conflict("仅手动出价策略支持分时调整")
		}
		if slot.Off {
			action = "pause"
			return a.AdCall(ctx, db, task.UserID, campaign.ShopID, "POST", path+"/deactivate", map[string]any{}, nil)
		}
		var base []model.AdCampaignProduct
		if err := Decode(binding.BaseBidJSON, &base); err != nil {
			return err
		}
		if len(base) == 0 || len(base) > 200 {
			return apperr.Bad("策略需要 1～200 个商品的基础出价快照")
		}
		bids := []any{}
		for _, product := range base {
			bid := product.Bid.Mul(slot.Factor).Round(2)
			if !bid.IsPositive() {
				return apperr.Bad("计算后的出价必须大于零")
			}
			bids = append(bids, map[string]any{"sku": fmt.Sprint(product.OzonSKU), "bid": bid.Mul(decimal.NewFromInt(1000000)).StringFixed(0)})
		}
		if err := a.AdCall(ctx, db, task.UserID, campaign.ShopID, "PUT", path+"/products", map[string]any{"bids": bids}, nil); err != nil {
			return err
		}
		var last model.AdStrategyLog
		if db.Where("strategy_id = ? AND shop_id = ? AND campaign_id = ? AND ok = 1", strategy.ID, campaign.ShopID, campaign.CampaignID).Order("id DESC").Take(&last).Error == nil && last.Action == "pause" {
			if err := a.AdCall(ctx, db, task.UserID, campaign.ShopID, "POST", path+"/activate", map[string]any{}, nil); err != nil {
				return err
			}
		}
		output = bids
		return nil
	}
	err := run()
	ok := int64(1)
	message := ""
	if err != nil {
		ok = 0
		message = truncate(err.Error(), 500)
	}
	if saveErr := db.Model(&model.AdStrategyLog{}).Create(map[string]any{"strategy_id": strategy.ID, "shop_id": campaign.ShopID, "campaign_id": campaign.CampaignID, "slot_index": index, "action": action, "before_json": binding.BaseBidJSON, "after_json": model.Encode(map[string]any{"signature": signature, "bids": output}), "ok": ok, "message": message, "created_at": Now()}).Error; saveErr != nil {
		return nil, saveErr
	}
	return output, err
}
