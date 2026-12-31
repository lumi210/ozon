package httpapi

import (
	"fmt"
	"testing"
)

func TestSelectionProgressResumesPersistsAndCountsNewSKUs(t *testing.T) {
	f := setup(t)
	items := []any{}
	for i := 0; i < 50; i++ {
		items = append(items, map[string]any{"sku": fmt.Sprint(10000 + i)})
	}
	payload := map[string]any{"company": "42", "scope": "10", "mode": "replace", "offset": 0, "has_more": true, "source_total": 1000, "items": items}
	result := dataMap(t, f.request(t, "POST", "/api.selection.top/import", payload, ""))
	if result["added_count"] != float64(50) || result["updated_count"] != float64(0) {
		t.Fatal(result)
	}
	progress := dataMap(t, f.request(t, "GET", "/api.selection.top/progress", nil, ""))
	scope := progress["scope_progress"].(map[string]any)["10"].(map[string]any)
	if progress["active_scope"] != "10" || progress["import_mode"] != "replace" || scope["next_offset"] != float64(50) || scope["finished"] != false || scope["limited"] != true {
		t.Fatal(progress)
	}
	payload["offset"] = 50
	payload["has_more"] = false
	payload["items"] = []any{map[string]any{"sku": "20000"}}
	if w := f.request(t, "POST", "/api.selection.top/import", payload, ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	payload["offset"] = 0
	payload["mode"] = "merge"
	payload["scope"] = "20"
	payload["items"] = []any{map[string]any{"sku": "20000"}, map[string]any{"sku": "30000"}}
	result = dataMap(t, f.request(t, "POST", "/api.selection.top/import", payload, ""))
	if result["count"] != float64(52) || result["added_count"] != float64(1) || result["updated_count"] != float64(1) {
		t.Fatal(result)
	}
	progress = dataMap(t, f.request(t, "GET", "/api.selection.top/progress", nil, ""))
	scopes := progress["scope_progress"].(map[string]any)
	if scopes["10"].(map[string]any)["finished"] != true || scopes["20"].(map[string]any)["finished"] != true {
		t.Fatal(progress)
	}
	f.token = ""
	if w := f.request(t, "GET", "/api.selection.top/progress", nil, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	login := f.request(t, "POST", "/api.auth/login", map[string]any{"account": f.other.Mobile, "password": "test-password-456", "device_id": "test-device"}, "")
	f.token = dataMap(t, login)["access_token"].(string)
	progress = dataMap(t, f.request(t, "GET", "/api.selection.top/progress", nil, ""))
	if progress["count"] != float64(0) || len(progress["scope_progress"].(map[string]any)) != 0 {
		t.Fatal("cross-account progress", progress)
	}
}

func TestSelectionProgressLegacyOnlyTrustsLastBatch(t *testing.T) {
	saved := selectionTopSnapshot{Company: "42", Scope: "20", NextOffset: 50, BatchEnded: true, Scopes: []string{"10", "20"}}
	progress := topScopeProgress(saved)
	if len(progress) != 1 || !progress["20"].Finished {
		t.Fatal(progress)
	}
}
