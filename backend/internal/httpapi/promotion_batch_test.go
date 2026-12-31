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
)

func TestPromotionBatchPerProductPrices(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "promotion")
	products := []model.Product{
		{UserID: f.user.ID, ShopID: shop.ID, OzonProductID: 101, OfferID: "A", Price: decimal.NewFromInt(100), Currency: "CNY"},
		{UserID: f.user.ID, ShopID: shop.ID, OzonProductID: 102, OfferID: "B", Price: decimal.NewFromInt(200), MinPrice: decimal.NewFromInt(100), Currency: "CNY"},
	}
	if err := f.app.DB.Create(&products).Error; err != nil {
		t.Fatal(err)
	}
	endpoint := "/api.product.ozon_action/activate"
	body := map[string]any{"shop_id": shop.ID, "action_id": 77, "ids": []uint64{products[0].ID, products[1].ID}}
	entry := func(id uint64, price string, stock any) map[string]any {
		return map[string]any{"id": fmt.Sprint(id), "action_price": price, "stock": stock}
	}
	for _, invalid := range [][]any{
		{entry(products[0].ID, "90", 3)},
		{entry(products[0].ID, "90", 3), entry(products[0].ID, "180", 4)},
		{entry(products[0].ID, "90", 3), entry(products[1].ID+99, "180", 4)},
		{entry(products[0].ID, "101", 3), entry(products[1].ID, "180", 4)},
		{entry(products[0].ID, "90", 3.5), entry(products[1].ID, "180", 4)},
		{entry(products[0].ID, "90", 3), entry(products[1].ID, "99", 4)},
	} {
		body["items"] = invalid
		if w := f.request(t, "POST", endpoint, body, ""); w.Code == 200 {
			t.Fatal("invalid batch accepted", invalid)
		}
	}
	var calls int
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/v1/actions/products/update" {
			t.Error(r.URL.Path)
			http.Error(w, "unexpected", 400)
			return
		}
		var payload struct {
			ActionID uint64 `json:"action_id"`
			Products []struct {
				ID    uint64 `json:"product_id"`
				Price struct {
					Amount   string `json:"amount"`
					Currency string `json:"currency"`
				} `json:"action_price"`
				Stock int `json:"stock"`
			} `json:"products"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if len(payload.Products) != 1 {
			t.Error(payload)
			http.Error(w, "invalid", 400)
			return
		}
		item := payload.Products[0]
		expectedPrice, expectedStock := "90.0000", 3
		if item.ID == 102 {
			expectedPrice, expectedStock = "180.0000", 7
		}
		if payload.ActionID != 77 || item.Price.Amount != expectedPrice || item.Price.Currency != "CNY" || item.Stock != expectedStock {
			t.Error(payload)
		}
		calls++
		if item.ID == 101 {
			fmt.Fprintf(w, "{\"active_product_ids\":[%d]}", item.ID)
		} else {
			fmt.Fprintf(w, "{\"active_product_ids\":[\"%d\"]}", item.ID)
		}
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	body["items"] = []any{entry(products[0].ID, "90", 3), entry(products[1].ID, "180", 7)}
	w := f.request(t, "POST", endpoint, body, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	taskID := dataMap(t, w)["task_id"].(string)
	if err := f.app.RunTask(context.Background(), taskID); err != nil {
		t.Fatal(err)
	}
	var task model.AsyncTask
	f.app.DB.Where("task_id = ?", taskID).Take(&task)
	if calls != 2 || task.Success != 2 || task.Failed != 0 {
		t.Fatalf("calls=%d task=%+v", calls, task)
	}
}
