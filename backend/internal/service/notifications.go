package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/platform/ozon"
)

func (a *App) callbackToken(shopID uint64) string {
	h := hmac.New(sha256.New, a.Config.EncryptionKey)
	h.Write([]byte(fmt.Sprintf("ozon-callback:%d", shopID)))
	return hex.EncodeToString(h.Sum(nil))
}
func (a *App) CallbackURL(shopID uint64) string {
	return fmt.Sprintf("%s/notify/ozon?shop_id=%d&token=%s", strings.TrimRight(a.Config.PublicURL, "/"), shopID, a.callbackToken(shopID))
}
func (a *App) VerifyCallback(shopID uint64, token string) bool {
	return shopID > 0 && hmac.Equal([]byte(token), []byte(a.callbackToken(shopID)))
}

func (a *App) executeNotify(ctx context.Context, db *gorm.DB, shop *model.Shop, cred ozon.Credentials, p map[string]any) (any, error) {
	if len(a.Config.WebhookCIDRs) == 0 {
		return nil, apperr.Integration("Ozon Webhook 来源白名单")
	}
	callback := a.CallbackURL(shop.ID)
	type subscription struct {
		ID      uint64 `json:"id"`
		URL     string `json:"url"`
		Enabled bool   `json:"enable"`
	}
	list := func() ([]subscription, error) {
		var response struct {
			URLs []subscription `json:"urls"`
		}
		err := a.Ozon.Call(ctx, cred, "/v1/notification/list", map[string]any{"limit": 100, "offset": 0}, &response)
		return response.URLs, err
	}
	rows, err := list()
	if err != nil {
		return nil, err
	}
	var current *subscription
	for i := range rows {
		if rows[i].URL == callback {
			current = &rows[i]
			break
		}
	}
	if Bool(p["check_only"]) {
		var response struct {
			Active bool `json:"is_active"`
		}
		if err := a.Ozon.Call(ctx, cred, "/v1/notification/check", map[string]any{"url": callback}, &response); err != nil {
			return nil, err
		}
		enabled := int64(0)
		id := ""
		if current != nil {
			id = fmt.Sprint(current.ID)
			if current.Enabled && response.Active {
				enabled = 1
			}
		}
		return response, db.Model(shop).Updates(map[string]any{"notify_id": id, "notify_enabled": enabled}).Error
	}
	enabled := Bool(p["enabled"])
	if current == nil && enabled {
		if err := a.Ozon.Call(ctx, cred, "/v1/notification/set", map[string]any{"url": callback, "types": []string{"TYPE_NEW_POSTING", "TYPE_POSTING_CANCELLED", "TYPE_STATE_CHANGED", "TYPE_CREATE_OR_UPDATE_ITEM", "TYPE_STOCKS_CHANGED"}}, nil); err != nil {
			return nil, err
		}
		rows, err = list()
		if err != nil {
			return nil, err
		}
		for i := range rows {
			if rows[i].URL == callback {
				current = &rows[i]
				break
			}
		}
		if current == nil {
			return nil, taskError("订阅已提交，平台暂未返回订阅 ID，请稍后校验")
		}
	}
	if current == nil {
		return nil, db.Model(shop).Update("notify_enabled", 0).Error
	}
	if err := a.Ozon.Call(ctx, cred, "/v1/notification/enable", map[string]any{"id": current.ID, "enabled": enabled}, nil); err != nil {
		return nil, err
	}
	return nil, db.Model(shop).Updates(map[string]any{"notify_id": fmt.Sprint(current.ID), "notify_enabled": enabled}).Error
}
