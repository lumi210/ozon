package httpapi

import (
	"fmt"
	"strings"
	"testing"
)

func TestSelectionTopOutOfRangeRatesKeepProductsLinksAndPagination(t *testing.T) {
	f := setup(t)
	fields := []string{"click_rate", "card_cart_rate", "search_cart_rate", "conversion_rate", "return_cancel_rate"}
	values := []float64{-0.01, 0, 12.5, 100, 100.01}
	items := []any{}
	for _, field := range fields {
		for _, value := range values {
			sku := fmt.Sprint(10000 + len(items))
			items = append(items, map[string]any{"sku": sku, "title": "比例异常回归商品", "price": 123.45, "growth": 250, "url": "https://www.ozon.ru/product/test-" + sku + "/", field: value})
		}
	}
	for len(items) < 50 {
		items = append(items, map[string]any{"sku": fmt.Sprint(10000 + len(items)), "price": 100})
	}
	payload := map[string]any{"company": "42", "offset": 0, "has_more": true, "mode": "merge", "items": items}
	result := dataMap(t, f.request(t, "POST", "/api.selection.top/import", payload, ""))
	if result["count"] != float64(50) || result["omitted_rate_count"] != float64(10) {
		t.Fatal(result)
	}
	saved, err := readTop(f.app.DB, f.user.ID)
	if err != nil || saved.NextOffset != 50 || saved.Complete {
		t.Fatal(saved, err)
	}
	for i, field := range fields {
		for j, value := range values {
			row := saved.Rows[i*len(values)+j]
			price, _ := conditionNumber(row["price"])
			growth, _ := conditionNumber(row["growth"])
			rate, _ := conditionNumber(row[field])
			if price != 123.45 || growth != 250 || !strings.Contains(row["url"].(string), row["sku"].(string)) {
				t.Fatal("product information was lost", row)
			}
			if value < 0 || value > 100 {
				if row[field] != nil {
					t.Fatal("out-of-range rate must remain missing", row)
				}
			} else if rate != value {
				t.Fatal("valid rate changed", row)
			}
		}
	}
	payload["offset"] = 50
	payload["has_more"] = false
	payload["items"] = []any{map[string]any{"sku": "88888", "price": 99, "url": "https://www.ozon.ru/product/88888/", "card_cart_rate": 200}}
	result = dataMap(t, f.request(t, "POST", "/api.selection.top/import", payload, ""))
	if result["count"] != float64(51) || result["omitted_rate_count"] != float64(1) || result["complete"] != true {
		t.Fatal(result)
	}
	list := dataMap(t, f.request(t, "GET", "/api.selection.condition/lists?keyword=88888", nil, ""))
	row := list["list"].([]any)[0].(map[string]any)
	if row["url"] != "https://www.ozon.ru/product/88888/" || row["card_cart_rate"] != nil {
		t.Fatal(row)
	}
	filtered := dataMap(t, f.request(t, "GET", "/api.selection.condition/lists?keyword=88888&card_cart_rate_min=0", nil, ""))
	if filtered["total"] != float64(0) {
		t.Fatal("missing rate was treated as zero", filtered)
	}
}

func TestSelectionTopInvalidMetricsStillRejectWithoutReplacingSnapshot(t *testing.T) {
	f := setup(t)
	dataMap(t, f.request(t, "POST", "/api.selection.top/import", map[string]any{"company": "42", "items": []any{map[string]any{"sku": "12345", "price": 100}}}, ""))
	for _, fields := range []map[string]any{{"card_cart_rate": "NaN"}, {"conversion_rate": "Inf"}, {"sales": -1}, {"rating": 6}, {"review_count": 1.5}, {"sku": "invalid"}} {
		f.s.limiter = NewLimiter(nil, true)
		row := map[string]any{"sku": "23456"}
		for key, value := range fields {
			row[key] = value
		}
		if f.request(t, "POST", "/api.selection.top/import", map[string]any{"company": "42", "items": []any{row}}, "").Code == 200 {
			t.Fatal("invalid metric accepted", fields)
		}
		saved, err := readTop(f.app.DB, f.user.ID)
		if err != nil || len(saved.Rows) != 1 || saved.Rows[0]["sku"] != "12345" {
			t.Fatal("invalid page replaced the previous snapshot", saved, err)
		}
	}
}

func TestSelectionTopPrivatePaginationFiltersAndMissingMetrics(t *testing.T) {
	f := setup(t)
	payload := map[string]any{"company": "42", "offset": 0, "has_more": false, "items": []any{
		map[string]any{"sku": "12345", "title": "收纳盒", "category1": "住宅", "brand": "无品牌", "sales": 100, "revenue": 20000, "growth": -5, "price": 200, "weight_g": 150, "listing_date": "2026-11-01"},
		map[string]any{"sku": "23456", "title": "灯", "category1": "住宅", "sales": 0, "revenue": 0},
	}}
	dataMap(t, f.request(t, "POST", "/api.selection.top/import", payload, ""))
	list := dataMap(t, f.request(t, "GET", "/api.selection.top/lists", nil, ""))
	if list["total"].(float64) != 2 || list["complete"] != true {
		t.Fatal(list)
	}
	row := list["list"].([]any)[0].(map[string]any)
	if row["sku"] != "12345" || row["daily_sales"] != nil || row["sales"].(float64) != 100 {
		t.Fatal(row)
	}
	other, e := readTop(f.app.DB, f.other.ID)
	if e != nil || len(other.Rows) != 0 {
		t.Fatal("tenant leak", other, e)
	}
	for query, want := range map[string]int{"sales_max=0": 1, "weight_g_min=0": 1, "title=收纳": 1, "board=blue": 0, "date_from=2026-11-02": 0} {
		r := dataMap(t, f.request(t, "GET", "/api.selection.top/lists?"+query, nil, ""))
		if int(r["total"].(float64)) != want {
			t.Fatal(query, r)
		}
	}
	for _, query := range []string{"sales_min=NaN", "sales_min=3&sales_max=2", "sort_field=evil", "board=invalid", "date_from=2026-20-20"} {
		if f.request(t, "GET", "/api.selection.top/lists?"+query, nil, "").Code == 200 {
			t.Fatal(query)
		}
	}
	bad := map[string]any{"company": "42", "offset": 50, "items": []any{map[string]any{"sku": "34567"}}}
	if f.request(t, "POST", "/api.selection.top/import", bad, "").Code == 200 {
		t.Fatal("out of order accepted")
	}
	items := []any{}
	for i := 0; i < 50; i++ {
		items = append(items, map[string]any{"sku": fmt.Sprint(10000 + i), "sales": i})
	}
	payload["items"] = items
	payload["has_more"] = true
	dataMap(t, f.request(t, "POST", "/api.selection.top/import", payload, ""))
	payload["offset"] = 50
	payload["items"] = []any{map[string]any{"sku": "88888", "sales": 88}}
	payload["has_more"] = false
	dataMap(t, f.request(t, "POST", "/api.selection.top/import", payload, ""))
	r := dataMap(t, f.request(t, "GET", "/api.selection.top/lists?sort_field=sales&sort_order=asc&page_size=100", nil, ""))
	if r["total"].(float64) != 51 || r["list"].([]any)[0].(map[string]any)["sales"].(float64) != 0 {
		t.Fatal(r)
	}
	payload["company"] = "43"
	payload["offset"] = 100
	if f.request(t, "POST", "/api.selection.top/import", payload, "").Code == 200 {
		t.Fatal("company mixing accepted")
	}
}
