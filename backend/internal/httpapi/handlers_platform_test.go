package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"ozon-erp/backend/pkg/platform/ozon"
)

func TestAttributeDictionarySearchUsesPlatformLanguageAndExactKeyword(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "dictionary-search")
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/description-category/attribute/values/search" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if payload["language"] != "DEFAULT" || payload["attribute_id"] != float64(871) || payload["value"] != "8708299009" || payload["limit"] != float64(100) {
			t.Errorf("dictionary search payload = %#v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"result": []any{map[string]any{"id": 991, "value": "8708299009"}}}); err != nil {
			t.Error(err)
		}
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	path := fmt.Sprintf("/api.ozon/brand_search?shop_id=%d&description_category_id=123&type_id=456&attribute_id=871&keyword=8708299009", shop.ID)
	w := f.request(t, "GET", path, nil, "")
	if w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	result := dataMap(t, w)["result"].([]any)
	if len(result) != 1 || result[0].(map[string]any)["value"] != "8708299009" {
		t.Fatal(result)
	}
}
