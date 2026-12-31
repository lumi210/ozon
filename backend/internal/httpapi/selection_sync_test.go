package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/platform/ozon"
)

func TestSelectionCatalogSyncIsolatedAndAtomic(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "catalog")
	foreign := f.shop(t, f.other.ID, "foreign")
	broken := false
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/description-category/tree" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["language"] != "ZH_HANS" {
			t.Error(body)
		}
		w.Header().Set("Content-Type", "application/json")
		if broken {
			fmt.Fprint(w, `{"result":[]}`)
			return
		}
		fmt.Fprint(w, `{"result":[{"description_category_id":1,"category_name":"汽车用品","children":[{"description_category_id":2,"category_name":"内饰","children":[{"type_id":3,"type_name":"扶手"}]}]},{"description_category_id":4,"category_name":"停用","disabled":true}]}`)
	}))
	defer upstream.Close()
	f.app.Ozon = ozon.New(upstream.URL)
	if w := f.request(t, "POST", "/api.selection.category/sync_catalog", map[string]any{"shop_id": foreign.ID}, ""); w.Code == 200 || calls != 0 {
		t.Fatal("foreign credentials accessed", w.Body.String())
	}
	result := dataMap(t, f.request(t, "POST", "/api.selection.category/sync_catalog", map[string]any{"shop_id": shop.ID}, ""))
	if result["count"].(float64) != 3 || result["metrics_synced"] != false {
		t.Fatal(result)
	}
	tree := dataMap(t, f.request(t, "GET", "/api.selection.category/tree", nil, ""))
	if len(tree["list"].([]any)) != 3 || tree["metrics_available"] != false {
		t.Fatal(tree)
	}
	leaf := tree["list"].([]any)[2].(map[string]any)
	if leaf["parent_id"].(float64) != 2 || leaf["name"] != "扶手" || leaf["category_id"].(float64) != 1000000000002 {
		t.Fatal("terminal product type missing", leaf)
	}
	lists := dataMap(t, f.request(t, "GET", "/api.selection.category/lists?category_id=2", nil, ""))
	if lists["total"].(float64) != 0 {
		t.Fatal("catalog invented metrics", lists)
	}
	var stats int64
	f.app.DB.Model(&model.SelCategory{}).Count(&stats)
	if stats != 0 {
		t.Fatal("catalog polluted market snapshots")
	}
	isolated, err := readSelectionCatalog(f.app.DB, f.other.ID)
	if err != nil || len(isolated.Nodes) != 0 {
		t.Fatal("catalog leaked", isolated, err)
	}
	broken = true
	if w := f.request(t, "POST", "/api.selection.category/sync_catalog", map[string]any{"shop_id": shop.ID}, ""); w.Code == 200 {
		t.Fatal("empty upstream accepted")
	}
	tree = dataMap(t, f.request(t, "GET", "/api.selection.category/tree", nil, ""))
	if len(tree["list"].([]any)) != 3 {
		t.Fatal("failed sync destroyed catalog", tree)
	}
}
