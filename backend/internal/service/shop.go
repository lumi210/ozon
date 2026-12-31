package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
	"ozon-erp/backend/pkg/platform/ozon"
)

type ShopInput struct {
	ID        uint64 `json:"id"`
	Name      string `json:"name"`
	ClientID  string `json:"clientId"`
	APIKey    string `json:"apiKey"`
	Currency  string `json:"currency"`
	Remark    string `json:"remark"`
	Cookie    string `json:"cookie"`
	IsDefault bool   `json:"is_default"`
	IsEdit    bool   `json:"is_edit"`
	ForceAdd  bool   `json:"force_add"`
}

func (a *App) SaveShop(ctx context.Context, db *gorm.DB, p Principal, input ShopInput) (any, error) {
	if p.Delegated() {
		return nil, apperr.Forbidden()
	}
	if strings.TrimSpace(input.Name) == "" || len([]rune(input.Name)) > 120 {
		return nil, apperr.Bad("店铺名称必填且最多 120 字符")
	}
	var shop *model.Shop
	var err error
	if input.ID > 0 {
		shop, err = Shop(db, p.UserID, input.ID)
		if err != nil {
			return nil, err
		}
		if input.ClientID == "" {
			input.ClientID = shop.APIClientID
		}
	}
	if input.ClientID == "" || len(input.ClientID) > 64 {
		return nil, apperr.Bad("Client-Id 必填且最多 64 字符")
	}
	if shop == nil && input.APIKey == "" {
		return nil, apperr.Bad("Api-Key 必填")
	}
	status := int64(2)
	block := ""
	if input.APIKey != "" {
		_, err := a.Ozon.SellerInfo(ctx, ozon.Credentials{ClientID: input.ClientID, APIKey: input.APIKey})
		if err != nil {
			var platformErr *ozon.Error
			if errors.As(err, &platformErr) && platformErr.Status == 403 && strings.Contains(strings.ToLower(platformErr.Message), "block") {
				block = "company_blocked"
				status = 0
				if !input.ForceAdd {
					return nil, &apperr.Error{Status: 422, Code: "SHOP_BLOCKED", Message: "店铺公司被封禁", Data: map[string]any{"raw_msg": platformErr.Message, "block_type": block, "allow_force_add": true}}
				}
			} else {
				return nil, &apperr.Error{Status: 422, Code: "SHOP_API_INVALID", Message: "店铺 API 校验失败", Data: map[string]any{"raw_msg": err.Error()}}
			}
		} else {
			status = 1
		}
	}
	var duplicate int64
	if err := Owned(db, "shop", p.UserID).Where("api_client_id = ? AND id <> ?", input.ClientID, input.ID).Count(&duplicate).Error; err != nil {
		return nil, err
	}
	if duplicate > 0 {
		return nil, apperr.Conflict("此店铺已添加")
	}
	if input.Currency == "" {
		input.Currency = "RUB"
	}
	if !contains([]string{"RUB", "CNY", "USD", "EUR", "KZT", "BYN"}, input.Currency) {
		return nil, apperr.Bad("不支持的币种")
	}
	if shop == nil {
		shop = &model.Shop{UserID: p.UserID, Name: input.Name, APIClientID: input.ClientID, APIKeyEnc: []byte{}, Currency: input.Currency, APIStatus: status}
		if err := db.Create(shop).Error; err != nil {
			return nil, err
		}
	}
	changes := map[string]any{"name": input.Name, "api_client_id": input.ClientID, "currency": input.Currency, "remark": input.Remark, "is_default": input.IsDefault}
	if input.APIKey != "" {
		enc, err := a.Vault.Encrypt(input.APIKey, fmt.Sprintf("shop:%d:api_key", shop.ID))
		if err != nil {
			return nil, err
		}
		changes["api_key_enc"] = enc
		changes["api_key_safe"] = cryptox.Mask(input.APIKey)
		changes["api_status"] = status
		changes["cred_key_id"] = a.Vault.KeyID
		changes["block_type"] = block
	}
	if input.Cookie != "" {
		enc, err := a.Vault.Encrypt(input.Cookie, fmt.Sprintf("shop:%d:cookie", shop.ID))
		if err != nil {
			return nil, err
		}
		changes["cookie_enc"] = enc
		changes["cookie_status"] = 2
	}
	if input.IsDefault {
		if err := Owned(db, "shop", p.UserID).Update("is_default", false).Error; err != nil {
			return nil, err
		}
	}
	if err := db.Model(shop).Updates(changes).Error; err != nil {
		return nil, err
	}
	if err := db.First(shop, shop.ID).Error; err != nil {
		return nil, err
	}
	return shop, nil
}
func (a *App) CheckAPI(ctx context.Context, db *gorm.DB, p Principal, id uint64) (any, error) {
	shop, err := Shop(db, p.UserID, id)
	if err != nil {
		return nil, err
	}
	cred, err := a.Credentials(shop)
	if err != nil {
		return nil, err
	}
	_, err = a.Ozon.SellerInfo(ctx, cred)
	status := int64(1)
	message := "API 正常"
	if err != nil {
		status = 0
		message = err.Error()
	}
	if e := db.Model(shop).Update("api_status", status).Error; e != nil {
		return nil, e
	}
	if e := db.Create(&model.ShopCheckLog{ShopID: id, CheckType: "api", Ok: status, Message: truncate(message, 500)}).Error; e != nil {
		return nil, e
	}
	return map[string]any{"ok": status == 1, "api_status": status, "message": message}, nil
}
