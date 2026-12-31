package httpapi

import (
	"context"
	"encoding/json"
	"fmt"

	"net/http"
	"net/http/httptest"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/platform/ozon"
	"strings"
	"testing"
)

func TestCompleteCatalogueAndOnlineEditor(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "catalogue")
	f.app.DB.Model(shop).Update("currency", "CNY")
	product := model.Product{UserID: f.user.ID, ShopID: shop.ID, OzonProductID: 777, OfferID: "ORIGINAL", Name: "old", Status: "price_sent", WeightG: 22}
	f.app.DB.Create(&product)
	seenFull := false
	var submitted map[string]any
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v3/product/list":
			fmt.Fprint(w, `{"result":{"items":[{"product_id":777}],"last_id":"","total":1}}`)
		case "/v3/product/info/list":
			fmt.Fprint(w, `{"items":[{"id":777,"offer_id":"ORIGINAL","name":"Товар","sku":9007199254740993,"price":"199","old_price":"299","min_price":"100","currency_code":"CNY","vat":"0.1","statuses":{"status":"price_sent","status_name":"Продаётся","is_created":true,"moderate_status":"approved"},"stocks":{"stocks":[{"present":50,"reserved":2}]},"images":["https://example.com/a.jpg"],"description_category_id":10}]}`)
		case "/v4/product/info/attributes":
			seenFull = true
			fmt.Fprint(w, `{"result":[{"id":777,"offer_id":"ORIGINAL","name":"Товар","sku":9007199254740993,"description_category_id":10,"type_id":20,"weight":1.5,"weight_unit":"kg","depth":20,"width":15,"height":10,"dimension_unit":"cm","images":["https://example.com/a.jpg"],"attributes":[{"id":85,"values":[{"dictionary_value_id":3,"value":"Brand"}]}],"complex_attributes":[],"pdf_list":[{"name":"Manual","src_url":"https://example.com/manual.pdf"}],"color_image":"https://example.com/color.jpg"}]}`)
		case "/v3/product/import":
			var body struct{ Items []map[string]any }
			json.NewDecoder(r.Body).Decode(&body)
			submitted = body.Items[0]
			fmt.Fprint(w, `{"result":{"task_id":555}}`)
		case "/v1/product/import/info":
			fmt.Fprint(w, `{"result":{"items":[{"offer_id":"ORIGINAL","product_id":777,"status":"imported"}]}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.Error(w, "missing", 404)
		}
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	w := f.request(t, "POST", "/api.product.online/sync_shop", map[string]any{"shop_ids": []uint64{shop.ID}}, "")
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	id := dataMap(t, w)["task_id"].(string)
	if e := f.app.RunTask(context.Background(), id); e != nil {
		t.Fatal(e)
	}
	var row model.Product
	f.app.DB.First(&row, product.ID)
	if row.Status != "selling" || row.WeightG != 1500 || row.DepthMm != 200 || row.Stock != 48 || !seenFull {
		t.Fatalf("bad full sync %+v", row)
	}
	var sku model.ProductSKU
	f.app.DB.Where("product_id = ?", row.ID).Take(&sku)
	if sku.OzonSKU != 9007199254740993 || sku.WeightG != 1500 {
		t.Fatal(sku)
	}
	// Repeated sync updates the SKU record rather than accumulating copies.
	w = f.request(t, "POST", "/api.product.online/sync_product_now", map[string]any{"ids": []uint64{row.ID}}, "")
	f.app.RunTask(context.Background(), dataMap(t, w)["task_id"].(string))
	var count int64
	f.app.DB.Model(&model.ProductSKU{}).Where("product_id = ?", row.ID).Count(&count)
	if count != 1 {
		t.Fatal(count)
	}
	w = f.request(t, "GET", fmt.Sprintf("/api.product.online/editor?id=%d", row.ID), nil, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Manual") {
		t.Fatal(w.Body)
	}
	item := map[string]any{"name": "Изменено", "offer_id": "ORIGINAL", "description_category_id": 10, "type_id": 20, "price": "210", "old_price": "300", "weight": 1500, "weight_unit": "g", "depth": 200, "width": 150, "height": 100, "dimension_unit": "mm", "images": []string{"https://example.com/a.jpg"}, "attributes": []any{map[string]any{"id": 85, "values": []any{map[string]any{"dictionary_value_id": 3, "value": "Brand"}}}}, "complex_attributes": []any{}}
	item["offer_id"] = "OTHER"
	w = f.request(t, "POST", "/api.product.online/save_product", map[string]any{"id": row.ID, "item": item, "confirmed": true}, "")
	if w.Code != 400 {
		t.Fatal(w.Body)
	}
	item["offer_id"] = "ORIGINAL"
	w = f.request(t, "POST", "/api.product.online/save_product", map[string]any{"id": row.ID, "item": item, "confirmed": true, "source_price": "10"}, "")
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	f.app.RunTask(context.Background(), dataMap(t, w)["task_id"].(string))
	if submitted["offer_id"] != "ORIGINAL" || submitted["vat"] != "0.1" || submitted["pdf_list"] == nil || submitted["color_image"] != "https://example.com/color.jpg" {
		t.Fatalf("payload lost values %+v", submitted)
	}
	f.app.DB.Model(&model.Product{}).Where("shop_id = ?", shop.ID).Count(&count)
	if count != 1 {
		t.Fatal(count)
	}
	var task model.AsyncTask
	f.app.DB.Where("task_id = ?", dataMap(t, w)["task_id"]).Take(&task)
	if task.Status != "success" {
		t.Fatal(task)
	}
}
