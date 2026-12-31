package service

import (
	"context"
	"fmt"
	"strings"

	"ozon-erp/backend/pkg/platform/ozon"
)

// Resolve category-specific attribute and dictionary IDs, never invent a brand
// ID or use a fuzzy search result as the merchant's chosen brand.
func (a *App) listingBrandValue(ctx context.Context, cred ozon.Credentials, category, kind uint64, mode, name string) (uint64, uint64, string, error) {
	var schema struct {
		Result []struct {
			ID         uint64 `json:"id"`
			Name       string `json:"name"`
			Dictionary uint64 `json:"dictionary_id"`
		} `json:"result"`
	}
	if err := a.Ozon.Call(ctx, cred, "/v1/description-category/attribute", map[string]any{"description_category_id": category, "type_id": kind, "language": "DEFAULT"}, &schema); err != nil {
		return 0, 0, "", err
	}
	var attribute uint64
	for _, row := range schema.Result {
		if row.Dictionary > 0 && strings.EqualFold(strings.TrimSpace(row.Name), "Бренд") {
			if attribute != 0 && attribute != row.ID {
				return 0, 0, "", taskError("平台类目返回多个品牌属性，无法安全选择")
			}
			attribute = row.ID
		}
	}
	if attribute == 0 {
		return 0, 0, "", taskError("平台类目未返回品牌字典属性")
	}
	queries := []string{strings.TrimSpace(name)}
	if mode == "none" {
		queries = []string{"Нет бренда", "Без бренда"}
	}
	for _, query := range queries {
		var values struct {
			Result []struct {
				ID    uint64 `json:"id"`
				Value string `json:"value"`
			} `json:"result"`
		}
		if err := a.Ozon.Call(ctx, cred, "/v1/description-category/attribute/values/search", map[string]any{"description_category_id": category, "type_id": kind, "attribute_id": attribute, "value": query, "limit": 100, "language": "DEFAULT"}, &values); err != nil {
			return 0, 0, "", err
		}
		for _, v := range values.Result {
			for _, exact := range queries {
				if v.ID > 0 && strings.EqualFold(strings.TrimSpace(v.Value), exact) {
					return attribute, v.ID, v.Value, nil
				}
			}
		}
	}
	return 0, 0, "", taskError(fmt.Sprintf("平台品牌字典未找到精确匹配：%s", strings.Join(queries, " / ")))
}
