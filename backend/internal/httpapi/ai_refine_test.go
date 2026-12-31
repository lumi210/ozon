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

func TestAIRefineMatchesLiveCategoryValidatesAttributesAndPersistsDraft(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "refine-complete")
	f.app.DB.Model(f.user).Update("bean", 100)
	f.app.DB.Create(&model.ConfigItem{Key: "ai_fees", Value: model.Encode(map[string]int64{"refine_goods": 9})})
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/description-category/tree":
			fmt.Fprint(w, `{"result":[{"description_category_id":123,"category_name":"宠物用品","children":[{"type_id":456,"type_name":"宠物烘干袋"}]}]}`)
		case "/v1/description-category/attribute":
			fmt.Fprint(w, `{"result":[{"id":4191,"name":"描述","is_required":true},{"id":11254,"name":"富内容"},{"id":10,"name":"材质","dictionary_id":1},{"id":11,"name":"HS Code","is_required":true},{"id":12,"name":"认证","is_required":true}]}`)
		case "/v1/description-category/attribute/values/search":
			fmt.Fprint(w, `{"result":[{"id":77,"value":"Нейлон"}]}`)
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	rejectCategory := false
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input map[string]any
		json.NewDecoder(r.Body).Decode(&input)
		if r.URL.Path != "/v1/chat/completions" || input["model"] != "text-fixture" {
			t.Error("wrong text provider")
		}
		user := input["messages"].([]any)[1].(map[string]any)["content"].(string)
		var message map[string]any
		json.Unmarshal([]byte(user), &message)
		var out any
		if message["stage"] == "category" {
			if rejectCategory {
				out = map[string]any{"match": true, "index": 999}
			} else {
				out = map[string]any{"match": true, "index": 1}
			}
		} else {
			out = map[string]any{"title": "Мешок для сушки домашних животных", "description": "Мешок из нейлона для сушки питомцев.", "attributes": []any{map[string]any{"id": 10, "value": "Нейлон", "evidence": "尼龙"}, map[string]any{"id": 11, "value": "9999999999", "evidence": "宠物"}, map[string]any{"id": 12, "value": "CE", "evidence": "not-in-source"}}, "variants": []any{map[string]any{"key": "v1", "title": "Мешок синий"}}}
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(model.Encode(out))}, "finish_reason": "stop"}}})
	}))
	defer provider.Close()
	f.app.Config.AIURL = provider.URL
	f.app.Config.AIKey = "fixture"
	f.app.Config.AIModel = "text-fixture"
	collect := model.CollectItem{UserID: f.user.ID, Platform: "1688", Title: "宠物烘干袋", DetailJSON: model.Encode(map[string]any{})}
	f.app.DB.Create(&collect)
	editor := map[string]any{"form": map[string]any{"name": "宠物烘干袋"}, "variants": []any{map[string]any{"key": "v1", "name": "蓝色", "price": "89.9", "weight": "380", "images": "https://example.com/a.png"}}, "attributes": []any{}}
	dataMap(t, f.request(t, "POST", "/api.chrome/refine_draft", map[string]any{"collect_id": collect.ID, "shop_id": shop.ID, "editor": editor}, ""))
	in := map[string]any{"source": map[string]any{"title": "宠物烘干袋", "attributes": map[string]string{"材质": "尼龙"}}, "mode": "complete", "shop_id": shop.ID, "collect_id": collect.ID, "editor": editor, "confirmed": true, "expected_fee": "8"}
	if w := f.request(t, "POST", "/api.chrome/refine_prepare", in, ""); w.Code != 409 {
		t.Fatal("fee changed accepted", w.Code)
	}
	in["expected_fee"] = "9"
	id := dataMap(t, f.request(t, "POST", "/api.chrome/refine_prepare", in, ""))["task_id"].(string)
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	result := dataMap(t, f.request(t, "GET", "/api.ai/image_results?task_id="+id, nil, ""))
	row := result["results"].([]any)[0].(map[string]any)
	if row["status"] != "success" {
		t.Fatal(row)
	}
	out := row["output"].(map[string]any)
	if out["draft_saved"] != true {
		t.Fatal(out)
	}
	var draft model.CollectDraft
	f.app.DB.Where("collect_id = ?", collect.ID).Take(&draft)
	var payload map[string]any
	json.Unmarshal(draft.PayloadJSON, &payload)
	saved := payload["editor"].(map[string]any)
	if saved["form"].(map[string]any)["type_id"] != "456" || saved["variants"].([]any)[0].(map[string]any)["price"] != "89.9" {
		t.Fatal(saved)
	}
	raw := string(draft.PayloadJSON)
	if !strings.Contains(raw, "dictionary_value_id") || !strings.Contains(raw, "raTextBlock") || strings.Contains(raw, "9999999999") || strings.Contains(raw, `"CE"`) {
		t.Fatal("unchecked content saved")
	}
	// The unchanged submitted snapshot is now stale: a second successful result
	// must not overwrite edits made after the first task.
	id = dataMap(t, f.request(t, "POST", "/api.chrome/refine_prepare", in, ""))["task_id"].(string)
	f.app.RunTask(context.Background(), id)
	second := dataMap(t, f.request(t, "GET", "/api.ai/image_results?task_id="+id, nil, ""))["results"].([]any)[0].(map[string]any)
	if second["output"].(map[string]any)["draft_saved"] != false {
		t.Fatal("stale AI result overwrote current draft")
	}
	rejectCategory = true
	id = dataMap(t, f.request(t, "POST", "/api.chrome/refine_prepare", in, ""))["task_id"].(string)
	f.app.RunTask(context.Background(), id)
	var user model.User
	f.app.DB.First(&user, f.user.ID)
	if user.Bean != 82 {
		t.Fatal("failed category did not refund", user.Bean)
	}
	foreign := f.shop(t, f.other.ID, "other")
	in["shop_id"] = foreign.ID
	if w := f.request(t, "POST", "/api.chrome/refine_prepare", in, ""); w.Code == 200 {
		t.Fatal("foreign shop accepted")
	}
}
