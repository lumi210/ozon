package httpapi

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"ozon-erp/backend/internal/model"
)

func TestSelectionConditionFiltersKnownValuesAndCurrency(t *testing.T) {
	saved := selectionTopSnapshot{Company: "42", Complete: true, Rows: []map[string]any{
		{"sku": "12345", "title": "Лампа", "brand": "Без бренда", "category": "住宅 / 灯具", "category1": "住宅", "price": 2000, "sales": 20, "growth": 1200, "rating": 4.8, "review_count": 0, "weight_g": 500, "card_cart_rate": 12, "return_cancel_rate": 0, "listing_date": "2026-12-01", "fulfillment": "FBO / rFBS", "url": "https://www.ozon.ru/product/lampa-12345/"},
		{"sku": "23456", "title": "Missing values", "brand": "", "price": 100, "sales": 0, "listing_date": "2027-01-01"},
		{"sku": "34567", "title": "Brand lamp", "brand": "Test", "price": 300, "growth": -8, "rating": 0, "review_count": 10, "listing_date": "2026-10-01", "fulfillment": "FBS"},
	}}
	fx := model.ExchangeRate{Value: decimal.RequireFromString("0.08")}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	run := func(in Params) map[string]any {
		t.Helper()
		data, e := conditionLists(saved, in, fx, now)
		if e != nil {
			t.Fatal(e)
		}
		return data.(map[string]any)
	}
	data := run(Params{"brand_mode": "unbranded", "weight_g_max": "2000", "growth_min": "100", "listing_days_max": "90", "fulfillments": "FBS,rFBS", "review_count_max": "0", "return_cancel_rate_max": "0"})
	rows := data["list"].([]map[string]any)
	if len(rows) != 1 || rows[0]["sku"] != "12345" || rows[0]["price_cny"] != "160.00" || rows[0]["listing_days"] != 23 {
		t.Fatal(data)
	}
	if rows[0]["url"] != "https://www.ozon.ru/product/lampa-12345/" {
		t.Fatal(rows[0])
	}
	for _, in := range []Params{{"sales_max": "0"}, {"rating_max": "0"}, {"brand_mode": "unknown"}, {"keyword": "лампа"}, {"price_cny_min": "160"}} {
		if run(in)["total"] != 1 {
			t.Fatal(in, run(in))
		}
	}
	if run(Params{"listing_days_max": "0"})["total"] != 0 {
		t.Fatal("future date passed age filter")
	}
	if run(Params{"copyable": "true"})["total"] != 0 {
		t.Fatal("missing eligibility treated as allowed")
	}
	for _, in := range []Params{{"rating_min": "6"}, {"growth_min": "NaN"}, {"price_min": "20", "price_max": "10"}, {"fulfillments": "bad"}, {"brand_mode": "bad"}, {"sort_field": "evil"}} {
		if _, e := conditionLists(saved, in, fx, now); e == nil {
			t.Fatal(in)
		}
	}
	if _, e := conditionLists(saved, Params{"price_cny_min": "1"}, model.ExchangeRate{}, now); e == nil {
		t.Fatal("missing FX allowed")
	}
	if _, ok := saved.Rows[0]["price_cny"]; ok {
		t.Fatal("query mutated saved facts")
	}
}
func TestSelectionConditionSaveIsPrivateAndPreservesExistingFavorite(t *testing.T) {
	f := setup(t)
	payload := map[string]any{"company": "42", "offset": 0, "items": []any{map[string]any{"sku": "12345", "title": "Test lamp", "price": 200, "rating": 4.5, "review_count": 0, "return_cancel_rate": 5}, map[string]any{"sku": "23456", "title": "Missing price"}}}
	dataMap(t, f.request(t, "POST", "/api.selection.top/import", payload, ""))
	dataMap(t, f.request(t, "POST", "/api.selection.condition/save", map[string]any{"skus": []string{"12345"}}, ""))
	var favorite model.FavoriteItem
	f.app.DB.Where("user_id = ?", f.user.ID).Take(&favorite)
	if favorite.Title != "Test lamp" || !favorite.Price.Equal(decimal.NewFromInt(200)) {
		t.Fatal(favorite)
	}
	if favoriteDetails(favorite)["currency"] != "RUB" {
		t.Fatal("currency lost")
	}
	f.app.DB.Model(&favorite).Update("title", "User edited title")
	result := dataMap(t, f.request(t, "POST", "/api.selection.condition/save", map[string]any{"skus": []string{"12345"}}, ""))
	if result["existing"] != float64(1) {
		t.Fatal(result)
	}
	f.app.DB.First(&favorite, favorite.ID)
	if favorite.Title != "User edited title" {
		t.Fatal("overwrote existing favorite")
	}
	for _, skus := range [][]string{{"99999"}, {"23456"}, {"12345", "12345"}} {
		if f.request(t, "POST", "/api.selection.condition/save", map[string]any{"skus": skus}, "").Code == 200 {
			t.Fatal(skus)
		}
	}
	other, e := readTop(f.app.DB, f.other.ID)
	if e != nil || len(other.Rows) != 0 {
		t.Fatal("tenant isolation failed")
	}
}
