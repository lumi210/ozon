package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
)

func (a *App) AdCall(ctx context.Context, db *gorm.DB, userID, shopID uint64, method, path string, payload, result any) error {
	shop, err := Shop(db, userID, shopID)
	if err != nil {
		return err
	}
	if len(shop.AdClientIDEnc) == 0 || len(shop.AdClientSecretEnc) == 0 {
		return apperr.Integration("Ozon 广告授权")
	}
	id, err := a.Vault.Decrypt(shop.AdClientIDEnc, fmt.Sprintf("shop:%d:ad_client_id", shop.ID))
	if err != nil {
		return err
	}
	secret, err := a.Vault.Decrypt(shop.AdClientSecretEnc, fmt.Sprintf("shop:%d:ad_client_secret", shop.ID))
	if err != nil {
		return err
	}
	return a.Performance.Call(ctx, id, secret, method, path, payload, result)
}
func (a *App) SaveAdCredentials(ctx context.Context, db *gorm.DB, p Principal, shopID uint64, id, secret string) error {
	if p.Delegated() {
		return apperr.Forbidden()
	}
	shop, err := Shop(db, p.UserID, shopID)
	if err != nil {
		return err
	}
	if id == "" || secret == "" {
		return apperr.Bad("广告 Client ID 和 Client Secret 必填")
	}
	var campaigns any
	if err := a.Performance.Call(ctx, id, secret, "GET", "/api/client/campaign", nil, &campaigns); err != nil {
		return err
	}
	encID, err := a.Vault.Encrypt(id, fmt.Sprintf("shop:%d:ad_client_id", shop.ID))
	if err != nil {
		return err
	}
	encSecret, err := a.Vault.Encrypt(secret, fmt.Sprintf("shop:%d:ad_client_secret", shop.ID))
	if err != nil {
		return err
	}
	return db.Model(shop).Updates(map[string]any{"ad_client_id_enc": encID, "ad_client_secret_enc": encSecret}).Error
}
func (a *App) executeAd(ctx context.Context, task model.AsyncTask, job Job, item *model.AsyncTaskItem) (any, error) {
	db := a.DB.WithContext(ctx)
	shopID := item.TargetID
	params := job.Params
	var campaign model.AdCampaign
	if job.Resource == "ad_campaign" {
		if err := Owned(db, "ad_campaign", task.UserID).Where("id = ?", item.TargetID).Take(&campaign).Error; err != nil {
			return nil, err
		}
		shopID = campaign.ShopID
	}
	ctx, release, err := a.shopLease(ctx, shopID)
	if err != nil {
		return nil, err
	}
	defer release()
	call := func(method, path string, payload, result any) error {
		return a.AdCall(ctx, db, task.UserID, shopID, method, path, payload, result)
	}
	if task.Biz == "ad.strategy" {
		return a.executeStrategy(ctx, db, task, campaign, params)
	}
	if task.Biz == "ad.sync" {
		var result struct {
			List []struct {
				ID           json.Number     `json:"id"`
				Title        string          `json:"title"`
				State        string          `json:"state"`
				Placement    string          `json:"placement"`
				Strategy     string          `json:"productAutopilotStrategy"`
				WeeklyBudget decimal.Decimal `json:"weeklyBudget"`
			} `json:"list"`
		}
		if err := call("GET", "/api/client/campaign", nil, &result); err != nil {
			return nil, err
		}
		for _, r := range result.List {
			record := model.AdCampaign{UserID: task.UserID, ShopID: shopID, CampaignID: r.ID.String(), Title: r.Title, State: r.State, Placement: r.Placement, Strategy: r.Strategy, WeeklyBudget: r.WeeklyBudget.Div(decimal.NewFromInt(1000000)), RawJSON: model.Encode(r), SyncedAt: Now()}
			if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "shop_id"}, {Name: "campaign_id"}}, DoUpdates: clause.AssignmentColumns([]string{"title", "state", "placement", "strategy", "weekly_budget", "raw_json", "synced_at"})}).Create(&record).Error; err != nil {
				return nil, err
			}
			if record.Strategy == "TARGET_BIDS" {
				if err := a.syncAdProducts(ctx, db, task.UserID, shopID, record.CampaignID); err != nil {
					return nil, err
				}
			}

		}
		return map[string]any{"synced": len(result.List)}, nil
	}
	path := "/api/client/campaign/" + url.PathEscape(campaign.CampaignID)
	switch task.Biz {
	case "ad.create":
		if item.RemoteID == "created" {
			var previous any
			if err := Decode(item.RawJSON, &previous); err != nil {
				return nil, err
			}
			return previous, nil
		}
		if item.RemoteID == "creating" {
			return nil, apperr.Conflict("上次广告创建结果不确定，请先同步活动并核对，避免重复创建")
		}
		payload := map[string]any{"title": Str(params["title"]), "placement": Str(params["placement"]), "productAutopilotStrategy": Str(params["strategy"])}
		if value, ok := params["weekly_budget"]; ok {
			budget, err := number(value)
			if err != nil || !budget.IsPositive() {
				return nil, apperr.Bad("预算必须大于零")
			}
			payload["weeklyBudget"] = budget.Mul(decimal.NewFromInt(1000000)).StringFixed(0)
		}
		var result map[string]any
		if err := db.Model(item).Update("remote_id", "creating").Error; err != nil {
			return nil, err
		}
		if err := call("POST", "/api/client/campaign/cpc/v2/product", payload, &result); err != nil {
			return nil, err
		}
		if err := db.Model(item).Updates(map[string]any{"remote_id": "created", "raw_json": model.Encode(result)}).Error; err != nil {
			return nil, err
		}
		return result, nil
	case "ad.switch":
		state := Str(params["state"])
		suffix := "/deactivate"
		if state == "running" || state == "active" || state == "CAMPAIGN_STATE_RUNNING" {
			suffix = "/activate"
		} else if !contains([]string{"paused", "inactive", "CAMPAIGN_STATE_INACTIVE"}, state) {
			return nil, apperr.Bad("广告状态无效")
		}
		if err := call("POST", path+suffix, map[string]any{}, nil); err != nil {
			return nil, err
		}
		return nil, db.Model(&campaign).Update("state", state).Error
	case "ad.budget":
		budget, err := number(params["weekly_budget"])
		if err != nil || !budget.IsPositive() {
			return nil, apperr.Bad("预算必须大于零")
		}
		if err := call("PATCH", path, map[string]any{"weeklyBudget": budget.Mul(decimal.NewFromInt(1000000)).StringFixed(0)}, nil); err != nil {
			return nil, err
		}
		return nil, db.Model(&campaign).Update("weekly_budget", budget).Error
	case "ad.product_add", "ad.product_bid":
		if campaign.Strategy != "TARGET_BIDS" && campaign.Strategy != "" {
			return nil, apperr.Conflict("托管策略不允许手动改出价")
		}
		skus := params["skus"]
		var values []uint64
		_ = Decode(model.Encode(skus), &values)
		if task.Biz == "ad.product_bid" {
			values = []uint64{Uint(params["sku"])}
		}
		if len(values) == 0 || len(values) > 500 {
			return nil, apperr.Bad("单次需要 1～500 个 SKU")
		}
		bid, err := number(params["bid"])
		if err != nil || !bid.IsPositive() {
			return nil, apperr.Bad("出价必须大于零")
		}
		bids := []any{}
		for _, sku := range values {
			if sku == 0 {
				return nil, apperr.Bad("SKU 无效")
			}
			bids = append(bids, map[string]any{"sku": fmt.Sprint(sku), "bid": bid.Mul(decimal.NewFromInt(1000000)).StringFixed(0)})
		}
		method := "POST"
		if task.Biz == "ad.product_bid" {
			method = "PUT"
		}
		return nil, call(method, path+"/products", map[string]any{"bids": bids}, nil)
	case "ad.product_remove":
		var values []uint64
		if err := Decode(model.Encode(params["skus"]), &values); err != nil || len(values) == 0 || len(values) > 500 {
			return nil, apperr.Bad("单次需要 1～500 个 SKU")
		}
		skus := []string{}
		for _, sku := range values {
			skus = append(skus, fmt.Sprint(sku))
		}
		return nil, call("POST", path+"/products/delete", map[string]any{"sku": skus}, nil)
	case "ad.cpo":
		mode := Str(params["operation"])
		endpoint := map[string]string{"cpo_enable": "/api/client/search_promo/product/enable", "cpo_disable": "/api/client/search_promo/product/disable", "cpo_carrots_enable": "/api/client/campaign/search_promo/carrots/enable", "cpo_carrots_disable": "/api/client/campaign/search_promo/carrots/disable", "cpo_remove": "/api/client/campaign/search_promo/v2/bids/delete"}[mode]
		if endpoint == "" {
			return nil, apperr.Bad("不支持的 CPO 操作")
		}
		key := "skus"
		if strings.HasSuffix(mode, "remove") {
			key = "sku"
		}
		return nil, call("POST", endpoint, map[string]any{key: params["skus"]}, nil)
	}
	return nil, apperr.Bad("不支持的广告任务")
}
