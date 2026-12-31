package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/shopspring/decimal"
	"net/http"
	"net/http/httptest"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/platform/ozon"
	"testing"
	"time"
)

func TestFavoritesAutomaticSnapshotFiltersIsolationAndDraft(t *testing.T) {
	f := setup(t)
	body := map[string]any{"platform": "ozon", "item_id": "123456", "title": "收藏测试商品", "price": "40", "detail": map[string]any{"currency": "CNY", "metrics": map[string]any{"weight_g": 150}, "collection_rule": map[string]any{"name": "杂货", "tag": "001", "auto_favorite": true}}}
	for i := 0; i < 2; i++ {
		ticket, payload := ticketFor(t, f, "/api.chrome/favorite", body)
		w := executeTicket(t, f, ticket, payload)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	var count int64
	f.app.DB.Model(&model.CollectItem{}).Count(&count)
	if count != 0 {
		t.Fatal("automatic favorites must not create collection duplicates")
	}
	f.app.DB.Model(&model.FavoriteItem{}).Count(&count)
	if count != 1 {
		t.Fatal(count)
	}
	w := f.request(t, "GET", "/api.product.favorite/lists?keyword=123456&rule_tag=001&is_imported=0", nil, "")
	if w.Code != 200 || dataMap(t, w)["total"] != float64(1) {
		t.Fatal(w.Body.String())
	}
	rows := dataMap(t, w)["list"].([]any)
	row := rows[0].(map[string]any)
	id := row["id"]
	detail := row["detail"].(map[string]any)
	if detail["currency"] != "CNY" || detail["metrics"].(map[string]any)["weight_g"] != float64(150) {
		t.Fatal(detail)
	}
	if w = f.request(t, "GET", "/api.product.favorite/lists?rule_tag=other", nil, ""); dataMap(t, w)["total"] != float64(0) {
		t.Fatal(w.Body.String())
	}
	foreign := model.FavoriteItem{UserID: f.other.ID, Platform: "ozon", ItemID: "other", Title: "其他账号"}
	f.app.DB.Create(&foreign)
	if w = f.request(t, "POST", "/api.product.favorite/prepare_edit", map[string]any{"id": foreign.ID}, ""); w.Code != 404 {
		t.Fatal(w.Body.String())
	}
	for i := 0; i < 2; i++ {
		w = f.request(t, "POST", "/api.product.favorite/prepare_edit", map[string]any{"id": id}, "")
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	f.app.DB.Model(&model.CollectItem{}).Count(&count)
	if count != 1 {
		t.Fatal(count)
	}
	if w = f.request(t, "DELETE", "/api.product.favorite/del", map[string]any{"ids": []any{id, foreign.ID}}, ""); w.Code == 200 {
		t.Fatal("cross tenant delete allowed")
	}
	if w = f.request(t, "POST", "/api.product.favorite/export", map[string]any{"keyword": "123456", "rule_tag": "001"}, ""); w.Code != 200 || w.Header().Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Fatal(w.Body.String())
	}
	if w = f.request(t, "POST", "/api.product.favorite/clear", map[string]any{}, ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	f.app.DB.Model(&model.FavoriteItem{}).Where("user_id = ?", f.other.ID).Count(&count)
	if count != 1 {
		t.Fatal("clear affected other tenant")
	}
}
func TestFavoriteListingRequiresExplicitPricesCurrencyAndAtomicTask(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "one")
	f.app.DB.Model(shop).Updates(map[string]any{"platform": "ozon", "currency": "RUB"})
	expires := time.Now().Add(24 * time.Hour)
	f.app.DB.Model(f.user).Updates(map[string]any{"vip_level": 1, "vip_expire_at": expires})
	now := time.Now().Add(-time.Minute)
	fav := model.FavoriteItem{UserID: f.user.ID, Platform: "ozon", ItemID: "123456", Title: "标题", CreatedAt: &now}
	f.app.DB.Create(&fav)
	body := map[string]any{"ids": []uint64{fav.ID}, "shop_ids": []uint64{shop.ID}, "currency": "RUB", "prices": []any{map[string]any{"id": fmt.Sprint(fav.ID), "price": "1299.99"}}, "confirmed": true}
	for _, bad := range []string{"confirmation", "currency", "price"} {
		copy := map[string]any{}
		raw, _ := json.Marshal(body)
		json.Unmarshal(raw, &copy)
		switch bad {
		case "confirmation":
			copy["confirmed"] = false
		case "currency":
			copy["currency"] = "CNY"
		case "price":
			copy["prices"] = []any{}
		}
		if w := f.request(t, "POST", "/api.product.favorite/edit_import", copy, ""); w.Code == 200 {
			t.Fatal(bad, w.Body.String())
		}
	}
	w := f.request(t, "POST", "/api.product.favorite/edit_import", body, "listing-favorite-once")
	if w.Code != 200 || dataMap(t, w)["task_id"] == nil {
		t.Fatal(w.Body.String())
	}
	replay := f.request(t, "POST", "/api.product.favorite/edit_import", body, "listing-favorite-once")
	if replay.Code != 200 {
		t.Fatal(replay.Body.String())
	}
	var logs []model.ImportLog
	f.app.DB.Find(&logs)
	if len(logs) != 1 || logs[0].SourceSKU != "123456" || logs[0].Price.String() != "1299.99" {
		t.Fatal(fmt.Sprint(logs))
	}
	f.app.DB.First(&fav, fav.ID)
	if fav.IsImported != 1 {
		t.Fatal("not marked submitted")
	}
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/product/import-by-sku":
			var payload struct {
				Items []map[string]any `json:"items"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Items) != 1 {
				t.Error("invalid platform payload")
				w.WriteHeader(400)
				return
			}
			item := payload.Items[0]
			amount, priceErr := decimal.NewFromString(fmt.Sprint(item["price"]))
			if item["sku"] != float64(123456) || priceErr != nil || !amount.Equal(decimal.RequireFromString("1299.99")) || item["name"] != nil {
				t.Error(item)
			}
			fmt.Fprint(w, `{"result":{"task_id":123}}`)
		case "/v1/product/import/info":
			fmt.Fprintf(w, `{"result":{"items":[{"offer_id":%q,"status":"imported"}]}}`, logs[0].OfferID)
		default:
			w.WriteHeader(400)
		}
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	if err := f.app.RunTask(context.Background(), dataMap(t, w)["task_id"].(string)); err != nil {
		t.Fatal(err)
	}
	listed := f.request(t, "GET", "/api.product.favorite/lists?is_imported=1", nil, "")
	result := dataMap(t, listed)
	if result["total"] != float64(1) || result["list"].([]any)[0].(map[string]any)["listing_status"] != "success" {
		t.Fatal(listed.Body.String())
	}
}

func TestFavoriteEditedListingTracksSourceAndOwnership(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "edited")
	expires := time.Now().Add(time.Hour)
	f.app.DB.Model(f.user).Updates(map[string]any{"vip_level": 1, "vip_expire_at": expires})
	now := time.Now().Add(-time.Minute)
	favorite := model.FavoriteItem{UserID: f.user.ID, Platform: "ozon", ItemID: "888123", CreatedAt: &now}
	f.app.DB.Create(&favorite)
	foreign := model.FavoriteItem{UserID: f.other.ID, Platform: "ozon", ItemID: "888456"}
	f.app.DB.Create(&foreign)
	item := map[string]any{"name": "Тест", "offer_id": "EDITED-TEST", "price": "499", "description_category_id": 123, "type_id": 456, "images": []string{"https://example.com/image.png"}, "weight": 150, "depth": 200, "width": 150, "height": 50}
	body := map[string]any{"shop_ids": []uint64{shop.ID}, "items": []any{item}, "favorite_id": foreign.ID}
	if w := f.request(t, "POST", "/api.product.ai/submit", body, ""); w.Code != 404 {
		t.Fatal(w.Body.String())
	}
	body["favorite_id"] = favorite.ID
	if w := f.request(t, "POST", "/api.product.ai/submit", body, ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var log model.ImportLog
	f.app.DB.First(&log)
	if log.SourceSKU != favorite.ItemID {
		t.Fatal(log.SourceSKU)
	}
	w := f.request(t, "GET", "/api.product.favorite/lists?is_imported=1", nil, "")
	data := dataMap(t, w)
	if data["total"] != float64(1) || data["list"].([]any)[0].(map[string]any)["listing_status"] != "pending" {
		t.Fatal(w.Body.String())
	}
}
