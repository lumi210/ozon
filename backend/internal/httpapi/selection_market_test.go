package httpapi

import (
	"testing"
	"time"
)

func TestMarketImportIsolatedAtomicAndRealMetricMeanings(t *testing.T) {
	f := setup(t)
	to := time.Now().UTC().AddDate(0, 0, -1)
	from := to.AddDate(0, 0, -27)
	payload := map[string]any{"company": "6310265", "period": "28_days", "date_from": from.Format("2006-01-02"), "date_to": to.Format("2006-01-02"), "scope_id": 1, "scope_name": "汽车用品", "nodes": []any{map[string]any{"category_id": 1, "parent_id": 0, "name": "汽车用品"}, map[string]any{"category_id": 2, "parent_id": 1, "name": "乘用车配件"}}, "items": []any{map[string]any{"key": "2", "metric_gmv": 14138184209.03, "metric_gmv_growth": -1.26, "metric_items": "10035470", "metric_aiv": 1408.8213, "metric_sellers": "46948", "metric_brands": "9352", "metric_buyout": 85.45, "metric_leader_share": 7.86}}}
	result := dataMap(t, f.request(t, "POST", "/api.selection.category/import_market", payload, ""))
	if result["count"].(float64) != 1 {
		t.Fatal(result)
	}
	list := dataMap(t, f.request(t, "GET", "/api.selection.category/lists?category_id=1&sales_min=100&sort_field=buyout_rate", nil, ""))
	row := list["list"].([]any)[0].(map[string]any)
	if row["sales"].(float64) != 10035470 || row["buyout_rate"].(float64) != 85.45 || row["return_rate"] != nil || row["fbs_rate"] != nil || row["brand_rate"] != nil {
		t.Fatal(row)
	}
	other, err := readSelectionMarket(f.app.DB, f.other.ID)
	if err != nil || len(other.Rows) != 0 {
		t.Fatal("data leaked", other, err)
	}
	for _, bad := range []string{"has_more", "company", "items"} {
		copy := map[string]any{}
		for k, v := range payload {
			copy[k] = v
		}
		switch bad {
		case "has_more":
			copy[bad] = true
		case "company":
			copy[bad] = ""
		case "items":
			copy[bad] = []any{map[string]any{"key": "999"}}
		}
		if w := f.request(t, "POST", "/api.selection.category/import_market", copy, ""); w.Code == 200 {
			t.Fatal("bad input accepted", bad)
		}
	}
	saved, err := readSelectionMarket(f.app.DB, f.user.ID)
	if err != nil || len(saved.Rows) != 1 {
		t.Fatal("failed import replaced data", err)
	}
	for _, bad := range []string{"sales_min=NaN", "sort_field=evil", "sales_min=2&sales_max=1"} {
		if w := f.request(t, "GET", "/api.selection.category/lists?"+bad, nil, ""); w.Code == 200 {
			t.Fatal("bad filter accepted", bad)
		}
	}
}

func TestMarketScopesRetainIndependentViews(t *testing.T) {
	f := setup(t)
	to := time.Now().UTC().AddDate(0, 0, -1)
	payload := map[string]any{"company": "6310265", "period": "28_days", "date_from": to.AddDate(0, 0, -27).Format("2006-01-02"), "date_to": to.Format("2006-01-02"), "nodes": []any{
		map[string]any{"category_id": 1, "parent_id": 0, "name": "汽车用品"},
		map[string]any{"category_id": 2, "parent_id": 1, "name": "汽车配件"},
		map[string]any{"category_id": 3, "parent_id": 2, "name": "汽车芳香剂"},
		map[string]any{"category_id": 4, "parent_id": 2, "name": "车贴"},
		map[string]any{"category_id": 5, "parent_id": 0, "name": "宠物"},
	}, "scope_id": 0, "items": []any{map[string]any{"key": "5", "metric_items": "900"}}}
	submit := func(scope int, items []any) {
		t.Helper()
		payload["scope_id"] = scope
		payload["items"] = items
		dataMap(t, f.request(t, "POST", "/api.selection.category/import_market", payload, ""))
	}
	dataMap(t, f.request(t, "POST", "/api.selection.category/import_market", payload, ""))
	list := func(cat string) map[string]any {
		t.Helper()
		return dataMap(t, f.request(t, "GET", "/api.selection.category/lists?category_id="+cat, nil, ""))
	}
	if list("2")["scope_available"] != false {
		t.Fatal("default scope falsely covers accessories")
	}
	submit(1, []any{map[string]any{"key": "2", "metric_items": "500"}})
	submit(2, []any{map[string]any{"key": "3", "metric_items": "100"}, map[string]any{"key": "4", "metric_items": "200"}})
	if r := list("2"); r["total"].(float64) != 2 || r["scope_available"] != true {
		t.Fatal(r)
	}
	if r := list("1"); r["total"].(float64) != 1 || r["list"].([]any)[0].(map[string]any)["sales"].(float64) != 500 {
		t.Fatal("parent total mixed with descendants", r)
	}
	if r := list("3"); r["total"].(float64) != 1 || r["scope_available"] != true {
		t.Fatal("leaf metric missing", r)
	}
	submit(2, []any{map[string]any{"key": "3", "metric_items": "111"}})
	if r := list("2"); r["total"].(float64) != 1 {
		t.Fatal("stale scope rows retained", r)
	}
	if r := list(""); r["total"].(float64) != 1 || r["list"].([]any)[0].(map[string]any)["category_id"].(float64) != 5 {
		t.Fatal("default view lost", r)
	}
	saved, err := readSelectionMarket(f.app.DB, f.user.ID)
	if err != nil || len(saved.Scopes) != 3 || len(saved.Rows) != 3 {
		t.Fatal(saved, err)
	}
	payload["company"] = "999"
	submit(2, []any{map[string]any{"key": "4", "metric_items": "42"}})
	saved, err = readSelectionMarket(f.app.DB, f.user.ID)
	if err != nil || len(saved.Scopes) != 1 || len(saved.Rows) != 1 || saved.Company != "999" {
		t.Fatal("companies mixed", saved, err)
	}
}

func TestMarketSupplementSharesScopedAndPersisted(t *testing.T) {
	f := setup(t)
	to := time.Now().UTC().AddDate(0, 0, -1)
	from := to.AddDate(0, 0, -27)
	base := map[string]any{"company": "42", "period": "28_days", "date_from": from.Format("2006-01-02"), "date_to": to.Format("2006-01-02"), "nodes": []any{map[string]any{"category_id": 1, "parent_id": 0, "name": "家居"}}, "items": []any{map[string]any{"key": "1", "metric_items": "100"}}}
	dataMap(t, f.request(t, "POST", "/api.selection.category/import_market", base, ""))
	payload := map[string]any{"company": "42", "date_from": base["date_from"], "date_to": base["date_to"], "items": []any{map[string]any{"category_id": 1, "source": map[string]any{"items": []any{map[string]any{"key": "fbs", "metric_category_share": 24.4}}}, "brand": map[string]any{"items": []any{map[string]any{"key": "0", "metric_items": "25"}}}}}}
	dataMap(t, f.request(t, "POST", "/api.selection.category/import_shares", payload, ""))
	list := dataMap(t, f.request(t, "GET", "/api.selection.category/lists", nil, ""))
	r := list["list"].([]any)[0].(map[string]any)
	if r["fbs_rate"].(float64) != 24.4 || r["brand_rate"].(float64) != 75 || r["return_rate"] != nil || r["brand_rate_source"] == nil {
		t.Fatal(r)
	}
	payload["company"] = "43"
	if f.request(t, "POST", "/api.selection.category/import_shares", payload, "").Code == 200 {
		t.Fatal("company mismatch accepted")
	}
	payload["company"] = "42"
	payload["date_to"] = "2000-01-01"
	if f.request(t, "POST", "/api.selection.category/import_shares", payload, "").Code == 200 {
		t.Fatal("period mismatch accepted")
	}
	payload["date_to"] = base["date_to"]
	payload["items"] = []any{map[string]any{"category_id": 1, "source": map[string]any{"items": []any{map[string]any{"key": "fbs", "metric_category_share": 101}}}}}
	if f.request(t, "POST", "/api.selection.category/import_shares", payload, "").Code == 200 {
		t.Fatal("invalid ratio accepted")
	}
	// Missing exact buckets never mean zero and do not erase an earlier valid share.
	payload["items"] = []any{map[string]any{"category_id": 1, "source": map[string]any{"items": []any{}}, "brand": map[string]any{"items": []any{}}}}
	dataMap(t, f.request(t, "POST", "/api.selection.category/import_shares", payload, ""))
	m, err := readSelectionMarket(f.app.DB, f.user.ID)
	if err != nil || m.Rows[0]["brand_rate"] == nil {
		t.Fatal(m, err)
	}
	list = dataMap(t, f.request(t, "GET", "/api.selection.category/lists", nil, ""))
	r = list["list"].([]any)[0].(map[string]any)
	if r["brand_rate"].(float64) != 75 || r["fbs_rate"].(float64) != 24.4 || r["brand_rate_reason"] == nil {
		t.Fatal(r)
	}
}
