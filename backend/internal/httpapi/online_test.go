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
	"strings"
	"testing"
)

func TestOnlineCatalogueFiltersAndCounts(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "online")
	foreign := f.shop(t, f.other.ID, "foreign")
	products := []model.Product{
		{UserID: f.user.ID, ShopID: shop.ID, OfferID: "SKU-A", Name: "Coffee cup", Status: "selling", Price: decimal.NewFromInt(120), WeightG: 150},
		{UserID: f.user.ID, ShopID: shop.ID, OfferID: "SKU-B", Name: "Coffee cup large", Status: "price_sent", Price: decimal.NewFromInt(200), WeightG: 300},
		{UserID: f.user.ID, ShopID: shop.ID, OfferID: "SKU-C", Name: "Box", Status: "error", HasError: 1},
		{UserID: f.user.ID, ShopID: shop.ID, OfferID: "SKU-D", Name: "Archived", Status: "selling", Archived: 1},
		{UserID: f.other.ID, ShopID: foreign.ID, OfferID: "SECRET", Name: "Coffee cup", Status: "selling"},
	}
	if e := f.app.DB.Create(&products).Error; e != nil {
		t.Fatal(e)
	}
	f.app.DB.Create(&model.ProductSKU{ProductID: products[0].ID, ShopID: shop.ID, OzonSKU: 9007199254740993})
	for _, tc := range []struct {
		query string
		total float64
	}{{"keyword=Coffee", 2}, {"keyword=Coffee%20cup&search_mode=exact", 1}, {"code=9007199254740993", 1}, {"code=SECRET", 0}, {"status_group=ready", 1}, {"status_group=archived", 1}, {"weight_min=200&price_max=250", 1}} {
		w := f.request(t, "GET", "/api.product.online/lists?"+tc.query, nil, "")
		if w.Code != 200 || dataMap(t, w)["total"] != tc.total {
			t.Fatalf("%s: %s", tc.query, w.Body)
		}
		if tc.query == "code=9007199254740993" && !strings.Contains(w.Body.String(), `"9007199254740993"`) {
			t.Fatal("SKU precision lost")
		}
	}
	w := f.request(t, "GET", "/api.product.online/get_counts?status_group=ready", nil, "")
	m := dataMap(t, w)
	if m["all"] != float64(4) || m["selling"] != float64(1) || m["archived"] != float64(1) || m["ready"] != float64(1) {
		t.Fatal(w.Body)
	}
	w = f.request(t, "GET", "/api.product.online/get_counts?keyword=Coffee", nil, "")
	if dataMap(t, w)["all"] != float64(2) {
		t.Fatal(w.Body)
	}
	w = f.request(t, "GET", "/api.product.online/lists?price_min=30&price_max=10", nil, "")
	if w.Code != 400 {
		t.Fatal(w.Body)
	}
}
func TestOnlineStockWarehouseAndTaskResults(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "online")
	other := f.shop(t, f.user.ID, "second")
	products := []model.Product{{UserID: f.user.ID, ShopID: shop.ID, OzonProductID: 1, OfferID: "A", Stock: 10}, {UserID: f.user.ID, ShopID: other.ID, OzonProductID: 2, OfferID: "B", Stock: 20}}
	f.app.DB.Create(&products)
	f.app.DB.Create(&model.ShopWarehouse{ShopID: shop.ID, WarehouseID: 88})
	f.app.DB.Create(&model.ShopWarehouse{ShopID: other.ID, WarehouseID: 99})
	for _, params := range []map[string]any{{"ids": []uint64{products[0].ID}, "stock": 5, "warehouse_id": 99}, {"ids": []uint64{products[0].ID, products[1].ID}, "stock": 5, "warehouse_id": 88}, {"ids": []uint64{products[0].ID}, "stock": 1.5, "warehouse_id": 88}} {
		w := f.request(t, "POST", "/api.product.online/batch_update_stock", params, "")
		if w.Code != 400 {
			t.Fatal(w.Body)
		}
	}
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Stocks []struct {
				Warehouse uint64 `json:"warehouse_id"`
				Stock     int64  `json:"stock"`
			}
		}
		json.NewDecoder(r.Body).Decode(&req)
		if r.URL.Path != "/v2/products/stocks" || len(req.Stocks) != 1 || req.Stocks[0].Warehouse != 88 || req.Stocks[0].Stock != 7 {
			t.Errorf("wrong stock payload: %+v", req)
		}
		fmt.Fprint(w, `{"result":[{"updated":true}]}`)
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	w := f.request(t, "POST", "/api.product.online/batch_update_stock", map[string]any{"ids": []uint64{products[0].ID}, "mode": "diff", "delta": -3, "warehouse_id": 88}, "")
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	id := dataMap(t, w)["task_id"].(string)
	if e := f.app.RunTask(context.Background(), id); e != nil {
		t.Fatal(e)
	}
	var row model.Product
	f.app.DB.First(&row, products[0].ID)
	if row.Stock != 7 {
		t.Fatal(row.Stock)
	}
	var task model.AsyncTask
	f.app.DB.Where("task_id = ?", id).Take(&task)
	if task.Status != "success" {
		t.Fatal(task)
	}
}
