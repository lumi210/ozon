package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/platform/ozon"
)

// Ozon normally returns product ids as JSON numbers. Some endpoints/proxies
// return the same identifiers as strings, so accept both wire representations.
type promotionProductID uint64

func (id *promotionProductID) UnmarshalJSON(data []byte) error {
	var numeric uint64
	if err := json.Unmarshal(data, &numeric); err == nil {
		*id = promotionProductID(numeric)
		return nil
	}
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return fmt.Errorf("product id must be a JSON number or numeric string")
	}
	numeric, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		return fmt.Errorf("product id must be a JSON number or numeric string")
	}
	*id = promotionProductID(numeric)
	return nil
}

func (a *App) executePromotion(ctx context.Context, db *gorm.DB, cred ozon.Credentials, product model.Product, p map[string]any) (any, error) {
	action := Uint(p["action_id"])
	if action == 0 {
		return nil, apperr.Bad("action_id 必填")
	}
	operation := Str(p["operation"])
	payload := map[string]any{"action_id": action}
	path := ""
	key := "product_id"
	switch operation {
	case "activate":
		path = "/v1/actions/products/update"
	case "deactivate":
		path = "/v2/actions/products/deactivate"
	case "auto_update":
		path = "/v2/actions/auto-add/products/update"
		key = "id"
	case "auto_delete":
		path = "/v2/actions/auto-add/products/delete"
	default:
		return nil, apperr.Bad("促销操作无效")
	}
	if strings.HasPrefix(operation, "auto_") {
		payload["auto_add_date"] = Str(p["auto_add_date"])
	}
	if strings.HasSuffix(operation, "delete") || operation == "deactivate" {
		payload["product_ids"] = []string{fmt.Sprint(product.OzonProductID)}
	} else {
		setting := p
		if raw, ok := p["product_settings"]; ok {
			settings := Map(raw)
			setting = Map(settings[fmt.Sprint(product.ID)])
			if len(setting) == 0 {
				return nil, apperr.Bad("缺少当前商品的活动参数")
			}
		}
		price, err := number(setting["action_price"])
		if err != nil || !price.IsPositive() {
			return nil, apperr.Bad("促销价必须大于零")
		}
		if product.MinPrice.IsPositive() && price.LessThan(product.MinPrice) {
			return nil, apperr.Bad("促销价不能低于已配置最低价")
		}
		payload["products"] = []any{map[string]any{key: product.OzonProductID, "action_price": map[string]any{"amount": price.StringFixed(4), "currency": product.Currency}, "stock": Uint(setting["stock"])}}
	}
	var response struct {
		Active     []promotionProductID `json:"active_product_ids"`
		Deleted    []promotionProductID `json:"deactivated_product_ids"`
		ProductIDs []promotionProductID `json:"product_ids"`
		Rejected   []struct {
			ID     uint64 `json:"product_id"`
			Reason string `json:"reason"`
		} `json:"rejected"`
	}
	if err := a.Ozon.Call(ctx, cred, path, payload, &response); err != nil {
		return nil, err
	}
	for _, r := range response.Rejected {
		if r.ID == product.OzonProductID {
			return nil, taskError(r.Reason)
		}
	}
	confirmed := false
	for _, id := range append(append(response.Active, response.Deleted...), response.ProductIDs...) {
		if uint64(id) == product.OzonProductID {
			confirmed = true
		}
	}
	if !confirmed {
		return nil, taskError("平台未确认商品的促销操作")
	}
	return response, nil
}
func (a *App) exitAllPromotions(ctx context.Context, cred ozon.Credentials) (any, error) {
	var actions struct {
		Result []struct {
			ID uint64 `json:"id"`
		} `json:"result"`
	}
	if err := a.Ozon.Call(ctx, cred, "/v1/actions", map[string]any{}, &actions); err != nil {
		return nil, err
	}
	removed := 0
	for _, action := range actions.Result {
		for page := 0; page < 10000; page++ {
			var response struct {
				Products []struct {
					ID uint64 `json:"id"`
				} `json:"products"`
			}
			if err := a.Ozon.Call(ctx, cred, "/v2/actions/products", map[string]any{"action_id": action.ID, "limit": 100}, &response); err != nil {
				return nil, err
			}
			if len(response.Products) == 0 {
				break
			}
			ids := []string{}
			for _, p := range response.Products {
				ids = append(ids, fmt.Sprint(p.ID))
			}
			var result struct {
				IDs []string `json:"product_ids"`
			}
			if err := a.Ozon.Call(ctx, cred, "/v2/actions/products/deactivate", map[string]any{"action_id": action.ID, "product_ids": ids}, &result); err != nil {
				return nil, err
			}
			if len(result.IDs) != len(ids) {
				return nil, taskError("平台未确认全部退出；重试会重新读取剩余商品")
			}
			removed += len(ids)
			if page == 9999 {
				return nil, taskError("活动商品分页超限")
			}
		}
	}
	return map[string]any{"removed": removed}, nil
}
