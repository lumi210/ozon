package httpapi

import "testing"

func TestAnalyticsEyeImportDerivesShareABCAndFilters(t *testing.T) {
	f := setup(t)
	payload := map[string]any{
		"company": "42", "period": "monthly", "date_from": "2026-11-01", "date_to": "2026-11-28",
		"source": "page_capture", "currency": "RUB", "complete": false,
		"items": []any{
			map[string]any{"sku": "12345", "title": "收纳盒", "category1": "住宅", "ordered_amount": 1000, "ordered_amount_min": 900, "total_views": 1000, "card_views": 100, "card_cart_rate": 9, "cart_count": 9, "ordered_qty": 40},
			map[string]any{"sku": "23456", "title": "台灯", "category1": "住宅", "ordered_amount": 200, "total_views": 0, "cart_count": 1},
		},
	}
	imported := dataMap(t, f.request(t, "POST", "/api.ozon_eye/import", payload, ""))
	if imported["count"].(float64) != 2 {
		t.Fatal(imported)
	}
	list := dataMap(t, f.request(t, "GET", "/api.ozon_eye/lists", nil, ""))
	if list["total"].(float64) != 2 || list["period"] != "monthly" {
		t.Fatal(list)
	}
	first := list["list"].([]any)[0].(map[string]any)
	if first["sku"] != "12345" || first["abc"] != "A" {
		t.Fatal(first)
	}
	// 平台未返回份额、ABC 与点击率时必须补齐，且不覆盖已有指标。
	if first["gmv_share"].(float64) != 83.33 || first["view_ctr"] != nil || first["card_cart_rate"].(float64) != 9 {
		t.Fatal(first)
	}
	if first["suggestion"] != "" {
		t.Fatal("missing conversion must not produce advice")
	}
	second := list["list"].([]any)[1].(map[string]any)
	if second["abc"] != "B" || second["ordered_amount_min"] != nil {
		t.Fatal(second)
	}
	if list["summary"].(map[string]any)["ordered_amount"].(float64) != 1200 {
		t.Fatal(list["summary"])
	}
	if list["abc_counts"].(map[string]any)["A"].(float64) != 1 {
		t.Fatal(list["abc_counts"])
	}
	for query, want := range map[string]int{"abc=A": 1, "keyword=灯": 1, "sku=23456": 1, "ordered_amount_min=500": 1, "card_cart_rate_min=5": 1} {
		got := dataMap(t, f.request(t, "GET", "/api.ozon_eye/lists?"+query, nil, ""))
		if int(got["total"].(float64)) != want {
			t.Fatal(query, got)
		}
	}
	asc := dataMap(t, f.request(t, "GET", "/api.ozon_eye/lists?sort_field=ordered_amount&sort_order=asc", nil, ""))
	if asc["list"].([]any)[0].(map[string]any)["sku"] != "23456" {
		t.Fatal(asc)
	}
	// 其它租户读不到本账号的商品透视快照。
	if other, e := readEye(f.app.DB, f.other.ID); e != nil || len(other.Rows) != 0 {
		t.Fatal("tenant leak", other, e)
	}
}

func TestEyePlatformPeriodKeepsDatedHistoryAndSkipsDateTrend(t *testing.T) {
	f := setup(t)
	payload := map[string]any{"company": "42", "period": "daily", "date_from": "2026-12-17", "date_to": "2026-12-17", "complete": true, "items": []any{map[string]any{"sku": "12345", "ordered_amount": 10}}}
	dataMap(t, f.request(t, "POST", "/api.ozon_eye/import", payload, ""))
	payload["period"] = "platform"
	payload["date_from"] = ""
	payload["date_to"] = ""
	for i := 0; i < 2; i++ {
		dataMap(t, f.request(t, "POST", "/api.ozon_eye/import", payload, ""))
	}
	data := dataMap(t, f.request(t, "GET", "/api.ozon_eye/lists", nil, ""))
	if data["date_from"] != "" || data["date_to"] != "" || data["complete"] != false || data["period"] != "platform" {
		t.Fatal(data)
	}
	options := data["snapshots"].([]any)
	if len(options) != 3 || options[0].(map[string]any)["id"] == options[1].(map[string]any)["id"] {
		t.Fatal(options)
	}
	trend := data["trend"].([]any)
	if len(trend) != 1 || trend[0].(map[string]any)["date"] != "2026-12-17" {
		t.Fatal(trend)
	}
	payload["date_from"] = "2026-12-17"
	if res := f.request(t, "POST", "/api.ozon_eye/import", payload, ""); res.Code == 200 {
		t.Fatal("accepted fabricated partial range")
	}
}

func TestEyeFunnelCoverageAndExport(t *testing.T) {
	f := setup(t)
	dataMap(t, f.request(t, "POST", "/api.ozon_eye/import", map[string]any{
		"company": "42", "date_from": "2026-12-10", "date_to": "2026-12-16",
		"items": []any{
			map[string]any{"sku": "23456", "ordered_amount": 0},
			map[string]any{"sku": "12345", "search_position": 5.25, "canceled_qty": 0, "returned_qty": 2},
		},
	}, ""))
	got := dataMap(t, f.request(t, "GET", "/api.ozon_eye/lists?sort_field=search_position&export=1", nil, ""))
	rows := got["list"].([]any)
	first := rows[0].(map[string]any)
	if first["sku"] != "12345" || first["search_position"] != 5.25 || first["canceled_qty"] != float64(0) || first["returned_qty"] != float64(2) || rows[1].(map[string]any)["returned_qty"] != nil {
		t.Fatal(rows)
	}
	if got["coverage"].(map[string]any)["canceled_qty"] != float64(1) {
		t.Fatal(got["coverage"])
	}
	filtered := dataMap(t, f.request(t, "GET", "/api.ozon_eye/lists?canceled_qty_max=0&returned_qty_min=1", nil, ""))
	if filtered["total"] != float64(1) {
		t.Fatal(filtered)
	}
}

func TestAnalyticsEyeRejectsUnsafeValues(t *testing.T) {
	f := setup(t)
	base := func() map[string]any {
		return map[string]any{"company": "42", "date_from": "2026-11-01", "date_to": "2026-11-28", "items": []any{map[string]any{"sku": "12345", "title": "盒", "ordered_amount": 10}}}
	}
	for name, mutate := range map[string]func(map[string]any){
		"空明细":   func(p map[string]any) { p["items"] = []any{} },
		"公司非法":  func(p map[string]any) { p["company"] = "abc" },
		"周期非法":  func(p map[string]any) { p["period"] = "hourly" },
		"日期逆序":  func(p map[string]any) { p["date_from"] = "2026-11-28"; p["date_to"] = "2026-11-01" },
		"SKU非法": func(p map[string]any) { p["items"] = []any{map[string]any{"sku": "1234"}} },
		"重复SKU": func(p map[string]any) {
			p["items"] = []any{map[string]any{"sku": "12345", "ordered_amount": 1}, map[string]any{"sku": "12345", "ordered_amount": 2}}
		},
		"负金额":    func(p map[string]any) { p["items"] = []any{map[string]any{"sku": "12345", "ordered_amount": -1}} },
		"比率超100": func(p map[string]any) { p["items"] = []any{map[string]any{"sku": "12345", "card_cart_rate": 101}} },
		"图片非HTTPS": func(p map[string]any) {
			p["items"] = []any{map[string]any{"sku": "12345", "image": "http://evil/x.jpg"}}
		},
		"币种非法": func(p map[string]any) { p["currency"] = "R" },
	} {
		payload := base()
		mutate(payload)
		if res := f.request(t, "POST", "/api.ozon_eye/import", payload, ""); res.Code == 200 {
			t.Fatalf("%s accepted", name)
		}
	}
	for _, query := range []string{"sort_field=evil", "abc=D", "ordered_amount_min=NaN", "card_cart_rate_min=5&card_cart_rate_max=1", "page_size=1000"} {
		if res := f.request(t, "GET", "/api.ozon_eye/lists?"+query, nil, ""); res.Code == 200 {
			t.Fatalf("%s accepted", query)
		}
	}
}

func TestAnalyticsEyeABCStaysPlatformProvided(t *testing.T) {
	f := setup(t)
	payload := map[string]any{"company": "42", "date_from": "2026-11-01", "date_to": "2026-11-28", "items": []any{
		map[string]any{"sku": "12345", "title": "盒", "ordered_amount": 1000, "abc": "C"},
		map[string]any{"sku": "23456", "title": "灯", "ordered_amount": 10, "abc": "A"},
	}}
	dataMap(t, f.request(t, "POST", "/api.ozon_eye/import", payload, ""))
	list := dataMap(t, f.request(t, "GET", "/api.ozon_eye/lists", nil, ""))
	rows := list["list"].([]any)
	if rows[0].(map[string]any)["abc"] != "C" || rows[1].(map[string]any)["abc"] != "A" {
		t.Fatal("platform ABC was overwritten", rows)
	}
}

func TestEyeHistoryFiltersCoverageAndMissingAdvice(t *testing.T) {
	f := setup(t)
	payload := map[string]any{"company": "42", "period": "daily", "date_from": "2026-11-28", "date_to": "2026-11-28", "currency": "RUB", "source": "page_capture", "complete": false, "items": []any{map[string]any{"sku": "12345", "ordered_amount": 100, "ordered_amount_min": 50, "conversion_rate": 5}, map[string]any{"sku": "23456"}}}
	dataMap(t, f.request(t, "POST", "/api.ozon_eye/import", payload, ""))
	list := dataMap(t, f.request(t, "GET", "/api.ozon_eye/lists", nil, ""))
	row := list["list"].([]any)[1].(map[string]any)
	if row["suggestion"] != "" || row["gmv_share"] != nil || row["abc"] != "" || list["summary"].(map[string]any)["ordered_qty"] != nil {
		t.Fatal("missing turned into zero or advice", list)
	}
	for query, want := range map[string]int{"ordered_amount_min_min=60": 0, "conversion_rate_min=3": 1, "gmv_share_min=0": 0} {
		r := dataMap(t, f.request(t, "GET", "/api.ozon_eye/lists?"+query, nil, ""))
		if int(r["total"].(float64)) != want {
			t.Fatal(query, r)
		}
	}
	payload["date_from"] = "2026-11-29"
	payload["date_to"] = "2026-11-29"
	payload["items"] = []any{map[string]any{"sku": "12345", "ordered_amount": 200, "ordered_qty": 0}}
	dataMap(t, f.request(t, "POST", "/api.ozon_eye/import", payload, ""))
	old := dataMap(t, f.request(t, "GET", "/api.ozon_eye/lists?snapshot_id=42%7C2026-11-28%7C2026-11-28%7Cdaily&export=1", nil, ""))
	if old["total"].(float64) != 2 || len(old["snapshots"].([]any)) != 2 || len(old["trend"].([]any)) != 2 {
		t.Fatal(old)
	}
	payload["company"] = "43"
	dataMap(t, f.request(t, "POST", "/api.ozon_eye/import", payload, ""))
	other := dataMap(t, f.request(t, "GET", "/api.ozon_eye/lists", nil, ""))
	if other["company"] != "43" || len(other["trend"].([]any)) != 1 {
		t.Fatal("company trend mixed", other)
	}
}
