package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/platform/ozon"
	"testing"
	"time"
)

func TestManualDraftRoundTripAndTenantIsolation(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "manual-draft")
	editor := map[string]any{"form": map[string]any{"name": "Новый товар", "source_note": "private"}, "variants": []any{map[string]any{"offer_id": "A", "price": "20"}, map[string]any{"offer_id": "B", "price": "30"}}}
	w := f.request(t, "POST", "/api.product.listing/save_draft", map[string]any{"shop_ids": []uint64{shop.ID}, "editor": editor}, "manual-save")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	id := uint64(dataMap(t, w)["collect_id"].(float64))
	w = f.request(t, "GET", fmt.Sprintf("/api.product.collect/draft?collect_id=%d", id), nil, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	payload := dataMap(t, w)["payload_json"].(map[string]any)
	if len(payload["editor"].(map[string]any)["variants"].([]any)) != 2 {
		t.Fatal(payload)
	}
	if err := f.app.DB.Model(&model.CollectItem{}).Where("id = ?", id).Update("user_id", f.other.ID).Error; err != nil {
		t.Fatal(err)
	}
	w = f.request(t, "POST", "/api.product.listing/save_draft", map[string]any{"collect_id": id, "shop_ids": []uint64{shop.ID}, "editor": editor}, "manual-other")
	if w.Code != 404 {
		t.Fatal("foreign draft writable", w.Body.String())
	}
}
func TestListingCategoryTreeIsShopScoped(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "manual-category")
	other := f.shop(t, f.other.ID, "foreign-category")
	calls := 0
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/description-category/tree" {
			t.Error(r.URL.Path)
		}
		fmt.Fprint(w, `{"result":[{"description_category_id":123,"category_name":"Boxes","children":[{"type_id":456,"type_name":"Box"}]}]}`)
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	w := f.request(t, "GET", fmt.Sprintf("/api.ozon/category_tree?shop_id=%d", shop.ID), nil, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	w = f.request(t, "GET", fmt.Sprintf("/api.ozon/category_tree?shop_id=%d", other.ID), nil, "")
	if w.Code == 200 || calls != 1 {
		t.Fatal(w.Body.String(), calls)
	}
}

func TestManualVariantsReachPlatformIndividually(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "manual-variants")
	expires := time.Now().Add(time.Hour)
	f.app.DB.Model(f.user).Updates(map[string]any{"vip_level": 1, "vip_expire_at": expires})
	calls := 0
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v3/product/import":
			var body struct {
				Items []map[string]any `json:"items"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				return
			}
			calls++
			item := body.Items[0]
			if item["barcode"] != "123456" || len(item["complex_attributes"].([]any)) != 1 {
				t.Error(item)
			}
			if item["offer_id"] == "manual-A" && item["price"] != "99.0000" {
				t.Error(item)
			}
			fmt.Fprint(w, `{"result":{"task_id":123}}`)
		case "/v1/product/import/info":
			fmt.Fprint(w, `{"result":{"items":[{"offer_id":"manual-A","status":"imported"},{"offer_id":"manual-B","status":"imported"}]}}`)
		default:
			fmt.Fprint(w, `{"result":{"items":[]},"items":[]}`)
		}
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	items := []any{}
	for i, offer := range []string{"manual-A", "manual-B"} {
		items = append(items, map[string]any{"name": "Товар", "offer_id": offer, "price": fmt.Sprint(99 + i*30), "description_category_id": 123, "type_id": 456, "images": []string{"https://example.com/a.png"}, "barcode": "123456", "complex_attributes": []any{map[string]any{"attributes": []any{map[string]any{"id": 21841, "complex_id": 100001, "values": []any{map[string]any{"value": "https://example.com/video.mp4"}}}}}}})
	}
	w := f.request(t, "POST", "/api.product.ai/submit", map[string]any{"shop_ids": []uint64{shop.ID}, "items": items}, "manual-batch")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	id := dataMap(t, w)["task_id"].(string)
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	var task model.AsyncTask
	if err := f.app.DB.Where("task_id = ?", id).Take(&task).Error; err != nil {
		t.Fatal(err)
	}
	if task.Status != "success" || calls != 2 {
		t.Fatal(task.Status, calls)
	}
}

func TestRichContentUploadedMediaRenewsInsideJSONString(t *testing.T) {
	f := setup(t)
	f.app.Config.PublicURL = "https://erp.example.com"
	key := fmt.Sprintf("%d/upload/20261130/rich.png", f.user.ID)
	if err := f.app.DB.Create(&model.MediaRecord{UserID: f.user.ID, Source: "upload", Type: "image", URL: key}).Error; err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(time.Hour)
	shop := f.shop(t, f.user.ID, "rich-media")
	f.app.DB.Model(f.user).Updates(map[string]any{"vip_level": 1, "vip_expire_at": expires})
	original := `{"version":0.3,"content":[{"widgetName":"raShowcase","type":"roll","blocks":[{"img":{"src":"https://erp.example.com/files/` + key + `?expires=1&signature=old"}}]}]}`
	item := map[string]any{"name": "Rich", "offer_id": "rich-1", "price": "50", "description_category_id": 123, "type_id": 456, "images": []string{"https://example.com/a.png"}, "attributes": []any{map[string]any{"id": 11254, "values": []any{map[string]any{"value": original}}}}}
	w := f.request(t, "POST", "/api.product.ai/submit", map[string]any{"shop_ids": []uint64{shop.ID}, "items": []any{item}}, "rich-renew")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var detail model.ImportLogItem
	if err := f.app.DB.First(&detail).Error; err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(detail.RawJSON, &payload); err != nil {
		t.Fatal(err)
	}
	encoded := payload["attributes"].([]any)[0].(map[string]any)["values"].([]any)[0].(map[string]any)["value"].(string)
	var content map[string]any
	if err := json.Unmarshal([]byte(encoded), &content); err != nil {
		t.Fatal(err)
	}
	link := content["content"].([]any)[0].(map[string]any)["blocks"].([]any)[0].(map[string]any)["img"].(map[string]any)["src"].(string)
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Query().Get("expires") == "1" {
		t.Fatal("rich image was not renewed")
	}
	if _, err = f.app.VerifyFile(key, parsed.Query().Get("expires"), parsed.Query().Get("signature")); err != nil {
		t.Fatal(err)
	}
}
