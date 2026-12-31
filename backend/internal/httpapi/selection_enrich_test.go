package httpapi

import (
	"fmt"
	"ozon-erp/backend/internal/model"
	"testing"
)

func TestSelectionCategoryMergeBeyondThousandAndIsolation(t *testing.T) {
	f := setup(t)
	for batch := 0; batch < 2; batch++ {
		for offset := 0; offset < 1000; offset += 50 {
			// Exercise pagination without wall-clock waits; production clients pace writes.
			f.s.limiter = NewLimiter(nil, true)
			items := []any{}
			for i := 0; i < 50; i++ {
				items = append(items, map[string]any{"sku": fmt.Sprint(10000 + batch*500 + offset + i), "title": "盒子", "image": "https://ir.ozone.ru/box.jpg", "price": 123.45, "price_kind": "monthly_average", "category1": "家居", "category2": "收纳", "category3": "盒子"})
			}
			mode := "replace"
			if batch == 1 {
				mode = "merge"
			}
			response := f.request(t, "POST", "/api.selection.top/import", map[string]any{"company": "42", "scope": fmt.Sprint(batch + 10), "mode": mode, "offset": offset, "has_more": offset < 950, "source_total": 1000, "data_version": 2, "items": items}, "")
			if response.Code != 200 {
				t.Fatal(response.Body.String())
			}
		}
	}
	saved, err := readTop(f.app.DB, f.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Rows) != 1500 || saved.Complete || len(saved.CappedScopes) != 2 {
		t.Fatalf("wrong coverage: count=%d complete=%v capped=%v", len(saved.Rows), saved.Complete, saved.CappedScopes)
	}
	response := dataMap(t, f.request(t, "GET", "/api.selection.condition/lists?category2=收纳&category3=盒子", nil, ""))
	if response["total"].(float64) != 1500 {
		t.Fatal(response)
	}
	other, err := readTop(f.app.DB, f.other.ID)
	if err != nil || len(other.Rows) != 0 {
		t.Fatal("cross-account snapshot")
	}
	if f.request(t, "POST", "/api.selection.top/import", map[string]any{"company": "43", "scope": "10", "mode": "merge", "offset": 0, "items": []any{map[string]any{"sku": "99999"}}}, "").Code == 200 {
		t.Fatal("cross-company merge accepted")
	}
}
func TestSelectionEnrichmentScopeAndMissingValues(t *testing.T) {
	f := setup(t)
	dataMap(t, f.request(t, "POST", "/api.selection.top/import", map[string]any{"company": "42", "offset": 0, "items": []any{map[string]any{"sku": "12345", "price": 100}}}, ""))
	saved, _ := readTop(f.app.DB, f.user.ID)
	input := map[string]any{"sku": "12345", "synced_at": saved.SyncedAt, "source": "ozon_product", "weight_g": 320, "weight_basis": "package", "current_price": 99.5}
	dataMap(t, f.request(t, "POST", "/api.selection.condition/enrich", input, ""))
	saved, _ = readTop(f.app.DB, f.user.ID)
	weight, _ := conditionNumber(saved.Rows[0]["weight_g"])
	price, _ := conditionNumber(saved.Rows[0]["price"])
	if weight != 320 || price != 100 {
		t.Fatal(saved.Rows[0])
	}
	dataMap(t, f.request(t, "POST", "/api.selection.top/import", map[string]any{"company": "42", "scope": "10", "mode": "merge", "offset": 0, "items": []any{map[string]any{"sku": "12345", "price": 105}}}, ""))
	saved, _ = readTop(f.app.DB, f.user.ID)
	if saved.Rows[0]["weight_basis"] != "package" {
		t.Fatal("merged snapshot lost the verified weight basis")
	}
	input["sku"] = "99999"
	if f.request(t, "POST", "/api.selection.condition/enrich", input, "").Code == 200 {
		t.Fatal("unknown SKU accepted")
	}
	input["sku"] = "12345"
	input["synced_at"] = "old"
	if f.request(t, "POST", "/api.selection.condition/enrich", input, "").Code == 200 {
		t.Fatal("stale snapshot accepted")
	}
	input["synced_at"] = saved.SyncedAt
	input["weight_g"] = 0
	if f.request(t, "POST", "/api.selection.condition/enrich", input, "").Code == 200 {
		t.Fatal("zero weight accepted")
	}
	var other model.ConfigItem
	f.app.DB.Where("`key` = ?", topKey(f.other.ID)).Take(&other)
	if other.ID != 0 {
		t.Fatal("cross-account write")
	}
}
