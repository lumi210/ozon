package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/platform/ozon"
)

func TestCollectDraftRecoveryIsTenantScoped(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "draft-browser")
	item := model.CollectItem{UserID: f.user.ID, Title: "source"}
	if err := f.app.DB.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api.product.collect/draft?collect_id=%d", item.ID)
	w := f.request(t, "GET", path, nil, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	payload := map[string]any{"name": "Товар", "offer_id": "draft-1", "price": "100", "attributes": []any{}}
	w = f.request(t, "POST", "/api.product.collect/save_draft", map[string]any{"collect_id": item.ID, "shop_ids": []uint64{shop.ID}, "payload": payload}, "draft-save")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	w = f.request(t, "GET", path, nil, "")
	if w.Code != 200 || dataMap(t, w)["payload_json"].(map[string]any)["offer_id"] != "draft-1" {
		t.Fatal(w.Body.String())
	}
	if err := f.app.DB.Model(&item).Update("user_id", f.other.ID).Error; err != nil {
		t.Fatal(err)
	}
	if w = f.request(t, "GET", path, nil, ""); w.Code != 403 {
		t.Fatal("cross tenant draft exposed", w.Body.String())
	}
}

func TestBrowserListingStringIdentifiersReachPlatformExactly(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "browser-listing")
	expires := time.Now().Add(time.Hour)
	if err := f.app.DB.Model(f.user).Updates(map[string]any{"vip_level": 1, "vip_expire_at": expires}).Error; err != nil {
		t.Fatal(err)
	}
	called := false
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v3/product/import":
			var payload struct {
				Items []map[string]json.RawMessage `json:"items"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
				return
			}
			if len(payload.Items) != 1 || string(payload.Items[0]["description_category_id"]) != "9007199254740993" || string(payload.Items[0]["type_id"]) != "123" {
				t.Errorf("platform IDs changed: %v", payload)
			}
			called = true
			_, _ = w.Write([]byte(`{"result":{"task_id":123}}`))
		case "/v1/product/import/info":
			_, _ = w.Write([]byte(`{"result":{"items":[{"offer_id":"browser-1","status":"imported"}]}}`))
		default:
			t.Error("unexpected platform path", r.URL.Path)
			http.Error(w, "unexpected", 400)
		}
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	w := f.request(t, "POST", "/api.product.ai/submit", map[string]any{"shop_ids": []uint64{shop.ID}, "items": []any{map[string]any{"offer_id": "browser-1", "name": "Test", "description_category_id": "9007199254740993", "type_id": "123", "price": "10", "images": []string{"https://example.com/product.png"}}}}, "browser-listing")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	id := dataMap(t, w)["task_id"].(string)
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	w = f.request(t, "GET", "/api.async_task/batch_status?task_id="+id, nil, "")
	if !called || dataMap(t, w)["status"] != "success" {
		t.Fatal(w.Body.String())
	}
	var log model.ImportLog
	if err := f.app.DB.Where("task_id = ?", id).Take(&log).Error; err != nil || !strings.EqualFold(log.ImportStatus, "success") {
		t.Fatal("import log not completed", log, err)
	}
}

func TestBrowserSplitPreservesStringSKUAndRejectsQuantityLoss(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "split-browser")
	order := model.Order{UserID: f.user.ID, ShopID: shop.ID, PostingNumber: "split-1", Status: "awaiting_packaging", Mode: "fbs"}
	if err := f.app.DB.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	item := model.OrderItem{OrderID: order.ID, ShopID: shop.ID, OzonSKU: 9007199254740993, OfferID: "split", Quantity: 3}
	if err := f.app.DB.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	pack := func(q int) any {
		return map[string]any{"products": []any{map[string]any{"product_id": "9007199254740993", "quantity": q}}}
	}
	w := f.request(t, "POST", "/api.order.ozon/split_order", map[string]any{"id": order.ID, "postings": []any{pack(1), pack(2)}}, "browser-split")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	id := dataMap(t, w)["task_id"]
	var task model.AsyncTask
	if err := f.app.DB.Where("task_id = ?", id).Take(&task).Error; err != nil {
		t.Fatal(err)
	}
	var job service.Job
	if err := service.Decode(task.PayloadJSON, &job); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SplitPackages([]model.OrderItem{item}, job.Params["postings"]); err != nil {
		t.Fatal(err)
	}
	w = f.request(t, "POST", "/api.order.ozon/split_order", map[string]any{"id": order.ID, "postings": []any{pack(1), pack(1)}}, "browser-bad-split")
	if w.Code != 400 {
		t.Fatal("lost quantity accepted", w.Body.String())
	}
}
