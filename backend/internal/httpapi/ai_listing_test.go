package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/platform/ozon"
)

func TestAIListingFieldsUseLiveTaxonomyReturnProposalsAndRefundFailures(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "listing-ai")
	f.app.DB.Model(f.user).Update("bean", 100)
	f.app.DB.Create(&model.ConfigItem{Key: "ai_fees", Value: model.Encode(map[string]int64{"refine_goods": 7})})
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/description-category/tree":
			fmt.Fprint(w, `{"result":[{"description_category_id":123,"category_name":"家居","children":[{"type_id":456,"type_name":"靠枕"},{"type_id":999,"type_name":"禁用","disabled":true}]}]}`)
		case "/v1/description-category/attribute":
			fmt.Fprint(w, `{"result":[{"id":77,"name":"#主题标签","complex_id":0,"is_collection":false}]}`)
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	badTags, rejectCategory := false, false
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["model"] != "listing-fixture" {
			t.Error("wrong model")
		}
		var in map[string]any
		json.Unmarshal([]byte(body["messages"].([]any)[1].(map[string]any)["content"].(string)), &in)
		var out any
		switch in["stage"] {
		case "category":
			if rejectCategory {
				out = map[string]any{"match": true, "index": 999}
			} else {
				out = map[string]any{"match": true, "index": 1}
			}
		case "tags":
			if badTags {
				out = map[string]any{"tags": []string{"#unrelated words"}}
			} else {
				out = map[string]any{"tags": []string{"#подушка", "#опора_для_спины", "#подушка"}}
			}
		case "description":
			out = map[string]any{"description": "Подушка для удобной поддержки спины."}
		case "title":
			out = map[string]any{"title": "Подушка для спины"}
		default:
			t.Error(in)
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(model.Encode(out))}, "finish_reason": "stop"}}})
	}))
	defer provider.Close()
	f.app.Config.AIURL = provider.URL
	f.app.Config.AIKey = "fixture"
	f.app.Config.AIModel = "listing-fixture"
	collect := model.CollectItem{UserID: f.user.ID, Title: "靠枕", Platform: "1688", DetailJSON: model.Encode(map[string]any{})}
	f.app.DB.Create(&collect)
	caps := dataMap(t, f.request(t, "GET", "/api.product.listing/ai_capabilities", nil, ""))
	if caps["configured"] != true || caps["model"] != "listing-fixture" || strings.Contains(string(model.Encode(caps)), "api_key") {
		t.Fatal(caps)
	}
	editor := map[string]any{"form": map[string]any{"name": "靠枕", "category_id": "123", "type_id": "456", "description": "人工保留"}, "variants": []any{map[string]any{"key": "v1", "price": "99", "images": "https://example.com/a.png"}}, "attributes": []any{}}
	in := map[string]any{"source": map[string]any{"title": "靠枕"}, "editor": editor, "collect_id": collect.ID, "shop_id": shop.ID, "mode": "title", "confirmed": false, "expected_fee": "7"}
	if w := f.request(t, "POST", "/api.product.listing/ai_prepare", in, ""); w.Code == 200 {
		t.Fatal("missing confirmation accepted")
	}
	in["confirmed"] = true
	in["expected_fee"] = "8"
	if w := f.request(t, "POST", "/api.product.listing/ai_prepare", in, ""); w.Code != 409 {
		t.Fatal("stale fee accepted")
	}
	in["expected_fee"] = "7"
	run := func(mode string) map[string]any {
		in["mode"] = mode
		id := dataMap(t, f.request(t, "POST", "/api.product.listing/ai_prepare", in, ""))["task_id"].(string)
		if e := f.app.RunTask(context.Background(), id); e != nil {
			t.Fatal(e)
		}
		return dataMap(t, f.request(t, "GET", "/api.ai/image_results?task_id="+id, nil, ""))["results"].([]any)[0].(map[string]any)
	}
	for _, mode := range []string{"title", "description", "tags", "category"} {
		row := run(mode)
		if row["status"] != "success" {
			t.Fatal(mode, row)
		}
		out := row["output"].(map[string]any)
		if mode == "category" && (out["category_id"] != "123" || out["type_id"] != "456") {
			t.Fatal(out)
		}
		if mode == "tags" && (len(out["tags"].([]any)) != 2 || out["attribute_id"] != float64(77)) {
			t.Fatal(out)
		}
	}
	var count int64
	f.app.DB.Model(&model.CollectDraft{}).Where("collect_id = ?", collect.ID).Count(&count)
	if count != 0 {
		t.Fatal("field generation automatically saved a draft")
	}
	badTags = true
	if row := run("tags"); row["status"] != "failed" {
		t.Fatal("invalid tags accepted", row)
	}
	rejectCategory = true
	if row := run("category"); row["status"] != "failed" {
		t.Fatal("invented category accepted", row)
	}
	var user model.User
	f.app.DB.First(&user, f.user.ID)
	if user.Bean != 72 {
		t.Fatal("failed fields did not refund", user.Bean)
	}
	foreign := f.shop(t, f.other.ID, "foreign-listing-ai")
	in["shop_id"] = foreign.ID
	if w := f.request(t, "POST", "/api.product.listing/ai_prepare", in, ""); w.Code == 200 {
		t.Fatal("foreign shop accepted")
	}
	in["mode"] = "complete"
	if w := f.request(t, "POST", "/api.product.listing/ai_prepare", in, ""); w.Code == 200 {
		t.Fatal("full draft mutation allowed through field endpoint")
	}
}
