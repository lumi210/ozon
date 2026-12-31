package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/platform/ozon"
)

// Opt-in browser acceptance fixture. It only uses a disposable database and a
// local platform stub. Never point this fixture at a business database.
func TestWorkflowBrowserFixture(t *testing.T) {
	addr := os.Getenv("OZON_UI_TEST_ADDR")
	if addr == "" {
		t.Skip("set OZON_UI_TEST_ADDR to run the isolated browser fixture")
	}
	f := setup(t)
	f.app.DB.Create(&model.ConfigItem{Key: topKey(f.user.ID), Value: model.Encode(selectionTopSnapshot{Company: "42", SyncedAt: time.Now().UTC().Format(time.RFC3339), Complete: true, Rows: []map[string]any{
		{"sku": "12345", "title": "收纳盒（模拟榜单）", "category": "住宅 / 收纳", "category1": "住宅", "brand": "测试品牌", "sales": 100, "revenue": 20000, "price": 200, "growth": 12.5, "weight_g": 150},
		{"sku": "23456", "title": "台灯（模拟榜单）", "category": "住宅 / 灯具", "category1": "住宅", "sales": 0, "revenue": 0, "price": 80, "growth": -5},
	}})})
	for _, day := range []string{"2026-11-28", "2026-11-29"} {
		rows := []map[string]any{{"sku": "12345", "title": "商品分析验收（模拟）", "ordered_amount": float64(100), "ordered_qty": float64(0), "card_views": float64(100), "card_cart_rate": float64(8)}, {"sku": "23456", "title": "缺失指标（模拟）"}}
		deriveEye(rows)
		snapshot := eyeSnapshot{Company: "42", Period: "daily", DateFrom: day, DateTo: day, Currency: "RUB", Source: "page_capture", Rows: rows, SyncedAt: time.Now().UTC().Format(time.RFC3339), Complete: false}
		key := eyeHistoryKey(f.user.ID)
		var current model.ConfigItem
		f.app.DB.Where("`key` = ?", key).Take(&current)
		var history eyeHistory
		if current.ID > 0 {
			service.Decode(current.Value, &history)
		}
		history.Snapshots = append([]eyeSnapshot{snapshot}, history.Snapshots...)
		if current.ID > 0 {
			f.app.DB.Model(&current).Update("value", model.Encode(history))
		} else {
			f.app.DB.Create(&model.ConfigItem{Key: key, Value: model.Encode(history)})
		}
	}
	categoryDay := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	for _, row := range []model.SelCategory{
		{CategoryID: 1, Name: "汽车用品（模拟）", StatDate: &categoryDay},
		{CategoryID: 2, ParentID: 1, Name: "汽车内饰（模拟）", StatDate: &categoryDay},
		{CategoryID: 3, ParentID: 2, Name: "车内扶手（模拟）", StatDate: &categoryDay, Sales: 100, SalesAmount: decimal.NewFromInt(20000), AvgPrice: decimal.NewFromInt(200), GmvGrowth: decimal.NewFromInt(-9), TotalSellers: 30, TotalBrands: 4, ReturnRate: decimal.NewFromInt(10)},
		{CategoryID: 4, ParentID: 2, Name: "车内灯（模拟）", StatDate: &categoryDay, Sales: 300, SalesAmount: decimal.NewFromInt(15000), AvgPrice: decimal.NewFromInt(50), GmvGrowth: decimal.NewFromInt(5), TotalSellers: 50, TotalBrands: 8},
	} {
		if err := f.app.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	shop := f.shop(t, f.user.ID, "workflow-test")
	f.app.DB.Create(&model.ShopWarehouse{ShopID: shop.ID, WarehouseID: 88, Name: "OGL 验收仓库", WarehouseType: "fbs"})
	f.app.DB.Create(&model.WatermarkTemplate{UserID: f.user.ID, Name: "验收文字水印", Type: "text", Content: "TEST", Position: 9, FontSize: 24, Color: "#FFFFFF"})
	if err := f.app.DB.Model(shop).Update("name", "流程验收店铺（模拟）").Error; err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(time.Hour)
	if err := f.app.DB.Model(f.user).Updates(map[string]any{"vip_level": 1, "vip_expire_at": expires}).Error; err != nil {
		t.Fatal(err)
	}
	order := model.Order{UserID: f.user.ID, ShopID: shop.ID, PostingNumber: "TEST-001", Mode: "fbs", Status: "awaiting_packaging", WarehouseID: 10, DeliveryMethodID: 20}
	if err := f.app.DB.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.app.DB.Create(&model.OrderItem{OrderID: order.ID, ShopID: shop.ID, OzonSKU: 9007199254740993, OfferID: "TEST-SKU", Name: "验收商品", Quantity: 3}).Error; err != nil {
		t.Fatal(err)
	}
	collect := model.CollectItem{UserID: f.user.ID, Platform: "1688", ItemID: "TEST", Title: "验收采集商品"}
	if err := f.app.DB.Create(&collect).Error; err != nil {
		t.Fatal(err)
	}
	testImage := image.NewRGBA(image.Rect(0, 0, 400, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 400; x++ {
			testImage.Set(x, y, color.White)
		}
	}
	for y := 100; y < 350; y++ {
		for x := 160; x < 280; x++ {
			testImage.Set(x, y, color.RGBA{220, 30, 20, 255})
		}
	}
	var imageBuffer bytes.Buffer
	png.Encode(&imageBuffer, testImage)
	imageKey, _ := f.app.StoreFile(f.user.ID, "upload", imageBuffer.Bytes(), ".png")
	for i, title := range []string{"便携咖啡杯（验收模拟）", "桌面收纳盒（验收模拟）"} {
		_, err := saveFavorite(f.app.DB, f.user.ID, "ozon", fmt.Sprint(123456+i), title, imageKey, decimal.NewFromInt(40+int64(i)), map[string]any{"detail": map[string]any{"currency": "CNY", "metrics": map[string]any{"weight_g": 150 + i*20, "length_mm": 200, "width_mm": 150, "height_mm": 50}, "collection_rule": map[string]any{"name": "轻小商品", "tag": "001", "auto_favorite": true}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	payload := map[string]any{"name": "Тестовый товар", "offer_id": "DRAFT-TEST", "price": "99", "description_category_id": 123, "type_id": 456, "images": []string{"https://example.com/image.png"}, "weight": 100, "depth": 100, "width": 100, "height": 100, "attributes": []any{map[string]any{"id": 4191, "values": []any{map[string]any{"value": "Сохраненное описание"}}}}}
	if err := f.app.DB.Create(&model.CollectDraft{UserID: f.user.ID, CollectID: collect.ID, ShopIds: model.Encode([]uint64{shop.ID}), PayloadJSON: model.Encode(payload)}).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.app.DB.Create(&model.Product{UserID: f.user.ID, ShopID: shop.ID, OzonProductID: 100, OfferID: "TEST-SKU", Name: "验收商品", Price: decimal.NewFromInt(99), Status: "selling"}).Error; err != nil {
		t.Fatal(err)
	}
	f.app.DB.Create(&model.Product{UserID: f.user.ID, ShopID: shop.ID, OzonProductID: 101, OfferID: "PROMO-SECOND", Name: "促销验收商品二（模拟）", Price: decimal.NewFromInt(200), PromoPrice: decimal.NewFromInt(160), Currency: "RUB", Status: "selling"})
	f.app.DB.Create(&model.PromotionAction{UserID: f.user.ID, ShopID: shop.ID, ActionID: 77, Title: "促销折扣验收（模拟）", Status: "active"})
	var shipped atomic.Bool
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v3/product/info/list":
			fmt.Fprint(w, `{"items":[{"id":100,"offer_id":"TEST-SKU","name":"Тестовый товар","price":"99","currency_code":"RUB","statuses":{"status":"price_sent","status_name":"Продаётся"},"sku":9007199254740993,"description_category_id":123,"type_id":456}]}`)
		case "/v4/product/info/attributes":
			fmt.Fprint(w, `{"result":[{"id":100,"offer_id":"TEST-SKU","name":"Тестовый товар","description_category_id":123,"type_id":456,"weight":150,"weight_unit":"g","depth":200,"width":100,"height":80,"dimension_unit":"mm","images":["https://example.com/image.png"],"attributes":[{"id":85,"values":[{"dictionary_value_id":7,"value":"Без бренда"}]},{"id":9048,"values":[{"value":"Model X"}]},{"id":4191,"values":[{"value":"Описание товара"}]}],"complex_attributes":[]}]}`)
		case "/v1/description-category/tree":
			fmt.Fprint(w, `{"result":[{"description_category_id":100,"category_name":"居家（模拟）","children":[{"description_category_id":123,"category_name":"收纳用品","children":[{"type_id":456,"type_name":"收纳盒"}]}]}]}`)
		case "/v1/description-category/attribute":
			fmt.Fprint(w, `{"result":[{"id":85,"name":"品牌","is_required":true,"dictionary_id":1},{"id":9048,"name":"型号名称","is_required":true},{"id":10096,"name":"颜色","dictionary_id":2},{"id":11254,"name":"JSON富内容"},{"id":4191,"name":"简介"}]}`)
		case "/v1/description-category/attribute/values", "/v1/description-category/attribute/values/search":
			fmt.Fprint(w, `{"result":[{"id":7,"value":"Без бренда"},{"id":8,"value":"Red"}]}`)
		case "/v3/posting/fbs/get":
			status := "awaiting_packaging"
			if shipped.Load() {
				status = "awaiting_deliver"
			}
			fmt.Fprintf(w, `{"result":{"posting_number":"TEST-001","status":%q,"delivery_method":{"id":20,"warehouse_id":10},"products":[{"sku":9007199254740993,"offer_id":"TEST-SKU","name":"验收商品","quantity":3,"price":"99","currency_code":"RUB"}]}}`, status)
		case "/v4/posting/fbs/ship":
			shipped.Store(true)
			fmt.Fprint(w, `{"result":["TEST-001"]}`)
		case "/v2/posting/fbs/package-label":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF-1.4\n%%EOF"))
		case "/v1/product/import-by-sku", "/v3/product/import":
			fmt.Fprint(w, `{"result":{"task_id":123}}`)
		case "/v1/product/import/info":
			fmt.Fprint(w, `{"result":{"items":[{"offer_id":"UI-SKU","status":"imported"},{"offer_id":"DRAFT-TEST","status":"imported"}]}}`)
		default:
			http.Error(w, "mock endpoint unavailable", 400)
		}
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	f.app.Config.PublicURL = "http://" + addr
	f.app.DB.Model(&model.FavoriteItem{}).Where("user_id = ?", f.user.ID).Update("image", f.app.ListingMediaURL(f.user.ID, imageKey))
	f.app.Config.Origins = []string{"http://" + addr}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: f.s.Router, ReadHeaderTimeout: 5 * time.Second}
	go server.Serve(listener)
	defer server.Close()
	t.Log("Isolated browser fixture at", f.app.Config.PublicURL, "login 13800000001 / test-password-123")
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(10 * time.Minute)
	defer deadline.Stop()
	for {
		select {
		case <-deadline.C:
			return
		case <-ticker.C:
			if stop := os.Getenv("OZON_UI_TEST_STOP"); stop != "" {
				if _, err := os.Stat(stop); err == nil {
					return
				}
			}
			var tasks []model.AsyncTask
			if err := f.app.DB.Where("status = ?", "queued").Find(&tasks).Error; err != nil {
				t.Fatal(err)
			}
			for _, task := range tasks {
				if err := f.app.RunTask(context.Background(), task.TaskID); err != nil {
					t.Error(err)
				}
			}
		}
	}
}
