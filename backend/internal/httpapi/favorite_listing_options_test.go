package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/shopspring/decimal"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/platform/ozon"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFavoriteListingOptionsEndToEndAndRetry(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(fmt.Sprint("brandMissing=", missing), func(t *testing.T) { favoriteListingOptionsFlow(t, missing, false) })
	}
}
func TestCompletedListingSyncWarning(t *testing.T) { favoriteListingOptionsFlow(t, false, true) }
func favoriteListingOptionsFlow(t *testing.T, missingBrand, brokenSync bool) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "options")
	foreign := f.shop(t, f.other.ID, "foreign")
	expires := time.Now().Add(time.Hour)
	f.app.DB.Model(f.user).Updates(map[string]any{"vip_level": 1, "vip_expire_at": expires})
	f.app.DB.Create(&model.ShopWarehouse{ShopID: shop.ID, WarehouseID: 88, Name: "OGL"})
	f.app.DB.Create(&model.ShopWarehouse{ShopID: foreign.ID, WarehouseID: 99, Name: "foreign"})
	f.app.DB.Create(&model.WatermarkTemplate{UserID: f.other.ID, Name: "private"})
	favorite := model.FavoriteItem{UserID: f.user.ID, Platform: "ozon", ItemID: "123456", Title: "test", CreatedAt: service.Now()}
	f.app.DB.Create(&favorite)
	options := map[string]any{"brand_mode": "none", "image_order": "reverse", "shops": []any{map[string]any{"shop_id": fmt.Sprint(shop.ID), "warehouse_id": "88", "stock": 50}}}
	body := map[string]any{"ids": []uint64{favorite.ID}, "shop_ids": []uint64{shop.ID}, "currency": shop.Currency, "confirmed": true, "prices": []any{map[string]any{"id": fmt.Sprint(favorite.ID), "price": "20", "old_price": "30", "offer_id": "TEST-OPTIONS"}}, "listing_options": options}
	w := f.request(t, "GET", "/api.product.favorite/listing_options", nil, "")
	data := dataMap(t, w)
	if len(data["warehouses"].([]any)) != 1 || len(data["watermarks"].([]any)) != 0 {
		t.Fatal(w.Body.String())
	}
	for _, bad := range []map[string]any{{"brand_mode": "fake"}, {"brand_mode": "custom"}, {"image_order": "fake"}, {"watermark_id": 1}, {"shops": []any{map[string]any{"shop_id": shop.ID, "warehouse_id": 99, "stock": 50}}}, {"shops": []any{map[string]any{"shop_id": shop.ID, "warehouse_id": 88, "stock": 1.5}}}} {
		body["listing_options"] = bad
		if w := f.request(t, "POST", "/api.product.favorite/edit_import", body, ""); w.Code == 200 {
			t.Fatal("invalid options allowed", bad)
		}
	}
	body["listing_options"] = options
	var creates, brands, pictures, stocks atomic.Int32
	var allowBrand atomic.Bool
	allowBrand.Store(!missingBrand)
	var allowStock atomic.Bool
	var allowImages atomic.Bool
	var validationReady atomic.Bool
	var validationPending atomic.Bool
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		switch r.URL.Path {
		case "/v1/product/import-by-sku":
			creates.Add(1)
			item := payload["items"].([]any)[0].(map[string]any)
			if item["_listing"] != nil || item["offer_id"] != "TEST-OPTIONS" || item["old_price"] != "30.0000" || item["price"] != "20.0000" {
				t.Error(item)
			}
			fmt.Fprint(w, `{"result":{"task_id":123}}`)
		case "/v1/product/import/info":
			if payload["task_id"] == float64(125) && !allowImages.Load() {
				fmt.Fprint(w, `{"result":{"items":[{"offer_id":"TEST-OPTIONS","status":"processing"}]}}`)
				return
			}
			fmt.Fprint(w, `{"result":{"items":[{"offer_id":"TEST-OPTIONS","product_id":777,"status":"imported"}]}}`)
		case "/v3/product/info/list":
			if brokenSync && payload["product_id"] != nil {
				fmt.Fprint(w, `{"items":[{"id":777,"offer_id":"TEST-OPTIONS","price":"invalid"}]}`)
				return
			}
			validation := "failed"
			readyStatus := ""
			if validationPending.Load() {
				validation = "pending"
			}
			if validationReady.Load() {
				validation = "pending"
				readyStatus = `,"is_created":true,"moderate_status":"approved","status":"price_sent"`
			}
			fmt.Fprintf(w, `{"items":[{"id":777,"offer_id":"TEST-OPTIONS","statuses":{"validation_status":%q%s},"name":"test","price":"20","currency_code":%q,"old_price":"","min_price":"","stocks":{"stocks":[{"present":50,"reserved":0}]},"description_category_id":10,"type_id":20,"images":["https://example.com/a.png","https://example.com/b.png"]}]}`, validation, readyStatus, shop.Currency)
		case "/v1/description-category/attribute":
			fmt.Fprint(w, `{"result":[{"id":85,"name":"Other","dictionary_id":1},{"id":31,"name":"Бренд","dictionary_id":28732849}]}`)
		case "/v1/description-category/attribute/values/search":
			if payload["attribute_id"] != float64(31) {
				t.Error("wrong brand attribute", payload)
			}
			if !allowBrand.Load() {
				fmt.Fprint(w, `{"result":[{"id":901,"value":"Unrelated Brand"}]}`)
			} else {
				fmt.Fprint(w, `{"result":[{"id":126745801,"value":"Нет бренда"}]}`)
			}
		case "/v1/product/attributes/update":
			brands.Add(1)
			attrs := payload["items"].([]any)[0].(map[string]any)["attributes"].([]any)[0].(map[string]any)
			value := attrs["values"].([]any)[0].(map[string]any)
			if attrs["id"] != float64(31) || value["dictionary_value_id"] != float64(126745801) || value["value"] != "Нет бренда" {
				t.Error(attrs)
			}
			fmt.Fprint(w, `{"task_id":124}`)
		case "/v2/product/pictures/import":
			pictures.Add(1)
			item := payload["items"].([]any)[0].(map[string]any)
			if item["offer_id"] != "TEST-OPTIONS" || payload["product_id"] != nil {
				t.Error(payload)
			}
			images := item["images"].([]any)
			if images[0] != "https://example.com/b.png" || images[1] != "https://example.com/a.png" {
				t.Error(images)
			}
			fmt.Fprint(w, `{"task_id":125}`)
		case "/v2/product/pictures/info":
			fmt.Fprint(w, `{"items":[{"product_id":777,"primary_photo":["https://cdn.example.com/b.png"],"photo":["https://cdn.example.com/a.png"]}]}`)
		case "/v2/products/stocks":
			stocks.Add(1)
			stock := payload["stocks"].([]any)[0].(map[string]any)
			if stock["warehouse_id"] != float64(88) || stock["stock"] != float64(50) || stock["product_id"] != float64(777) || stock["offer_id"] != nil {
				t.Error(stock)
			}
			if !allowStock.Load() {
				fmt.Fprint(w, `{"result":[{"updated":false,"errors":[{"code":"WAREHOUSE_BLOCKED","message":"warehouse unavailable"}]}]}`)
			} else {
				fmt.Fprint(w, `{"result":[{"updated":true}]}`)
			}
		default:
			t.Error("unexpected", r.URL.Path)
			w.WriteHeader(400)
		}
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	w = f.request(t, "POST", "/api.product.favorite/edit_import", body, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	id := dataMap(t, w)["task_id"].(string)
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	var task model.AsyncTask
	f.app.DB.Where("task_id = ?", id).Take(&task)
	if task.Status != "failed" {
		t.Fatal(task.Status)
	}
	if pictures.Load() != 0 || brands.Load() != 0 || stocks.Load() != 0 {
		t.Fatal("post steps ran before catalogue validation")
	}
	validationPending.Store(true)
	if _, err := f.app.RetryTask(f.app.DB, f.user.ID, id, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	f.app.DB.Where("task_id = ?", id).Take(&task)
	if task.Status != "running" || task.Pending != 1 || task.Failed != 0 || task.LeaseOwner != "" || task.LeaseUntil == nil || !task.LeaseUntil.After(time.Now()) {
		t.Fatal("catalogue wait must remain scheduled, not failed", task)
	}
	if pictures.Load() != 0 || stocks.Load() != 0 {
		t.Fatal("post steps ran before readiness")
	}
	// A duplicate delivery before the scheduled time cannot execute the task.
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	validationReady.Store(true)
	f.app.DB.Model(&model.AsyncTask{}).Where("task_id = ?", id).Update("lease_until", time.Now().UTC().Add(-time.Second))
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if pictures.Load() != 1 || stocks.Load() != 1 {
		t.Fatal("independent stock step did not run", pictures.Load(), stocks.Load(), task)
	}
	f.app.DB.Where("task_id = ?", id).Take(&task)
	if task.Status != "running" || task.Failed != 0 {
		t.Fatal("image wait must auto-resume", task)
	}
	allowImages.Store(true)
	f.app.DB.Model(&model.AsyncTask{}).Where("task_id = ?", id).Update("lease_until", time.Now().UTC().Add(-time.Second))
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	f.app.DB.Where("task_id = ?", id).Take(&task)
	if task.Status != "failed" || stocks.Load() != 2 || pictures.Load() != 1 {
		t.Fatal("image task resubmitted or stock failure lost")
	}
	var failedDetail model.ImportLogItem
	f.app.DB.Where("offer_id = ?", "TEST-OPTIONS").Take(&failedDetail)
	if !strings.Contains(failedDetail.Message, "WAREHOUSE_BLOCKED") || !strings.Contains(failedDetail.Message, "warehouse unavailable") {
		t.Fatal("stock rejection reason lost", failedDetail.Message)
	}
	if missingBrand && !strings.Contains(failedDetail.Message, "平台品牌字典未找到精确匹配") {
		t.Fatal("brand failure lost", failedDetail.Message)
	}
	allowBrand.Store(true)
	allowStock.Store(true)
	if _, err := f.app.RetryTask(f.app.DB, f.user.ID, id, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	f.app.DB.Where("task_id = ?", id).Take(&task)
	if task.Status != "success" || creates.Load() != 1 || brands.Load() != 1 || pictures.Load() != 1 || stocks.Load() != 3 {
		t.Fatal(task.Status, creates.Load(), brands.Load(), pictures.Load(), stocks.Load())
	}
	if brokenSync {
		result, err := f.app.TaskStatus(f.app.DB, f.user.ID, id)
		if err != nil || len(service.Map(result)["warnings"].([]any)) != 1 {
			t.Fatal("successful listing lost sync warning", result, err)
		}
	} else {
		var product model.Product
		if err := f.app.DB.Where("shop_id = ? AND offer_id = ?", shop.ID, "TEST-OPTIONS").Take(&product).Error; err != nil || !product.MinPrice.IsZero() || !product.OldPrice.IsZero() || product.Stock != 50 {
			t.Fatal("empty optional prices prevented sync", product, err)
		}
		// Reproduce historical task 21: all platform steps completed, then the
		// old decoder failed on min_price="". Reconcile ERP only.
		failure := `invalid Ozon JSON response: error decoding string '""': can't convert "" to decimal`
		f.app.DB.Model(&model.AsyncTask{}).Where("task_id = ?", id).Updates(map[string]any{"status": "failed", "success": 0, "failed": 1})
		f.app.DB.Model(&model.AsyncTaskItem{}).Where("task_id = ?", id).Updates(map[string]any{"status": 2, "message": failure})
		f.app.DB.Model(&model.ImportLog{}).Where("task_id = ?", id).Updates(map[string]any{"import_status": "failed", "fail_reason": failure})
		if err := f.app.ReconcileListingSyncFailure(context.Background(), id); err != nil {
			t.Fatal(err)
		}
		f.app.DB.Where("task_id = ?", id).Take(&task)
		if task.Status != "success" || task.Failed != 0 || task.Success != 1 || creates.Load() != 1 || stocks.Load() != 3 || pictures.Load() != 1 {
			t.Fatal("reconciliation mutated platform or lost status", task)
		}
	}

}

func TestListingWatermarkUsesSharedRendererAndScopedDownload(t *testing.T) {
	f := setup(t)
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			img.Set(x, y, color.White)
		}
	}
	var data bytes.Buffer
	_ = png.Encode(&data, img)
	key, err := f.app.StoreFile(f.user.ID, "fixture", data.Bytes(), ".png")
	if err != nil {
		t.Fatal(err)
	}
	template := model.WatermarkTemplate{UserID: f.user.ID, Name: "text", Type: "text", Content: "TEST", FontSize: 12, Position: 5, Color: "#FF0000", Opacity: decimal.NewFromInt(1)}
	f.app.DB.Create(&template)
	keys, err := f.app.ApplyWatermarkImages(context.Background(), f.user.ID, template, []string{key})
	if err != nil || len(keys) != 1 {
		t.Fatal(keys, err)
	}
	// The listing signature has its own purpose and cannot authorize another file.
	expires := fmt.Sprint(time.Now().Add(24 * time.Hour).Unix())
	// Public task downloads retain the regular short-lived signature.
	link := f.app.SignedURL(f.user.ID, keys[0])
	parsed, _ := url.Parse(link)
	if _, err = f.app.VerifyFile(keys[0], parsed.Query().Get("expires"), parsed.Query().Get("signature")); err != nil {
		t.Fatal(err)
	}
	if _, err = f.app.VerifyFile(key, expires, parsed.Query().Get("signature")); err == nil {
		t.Fatal("signature escaped its file")
	}
	result, err := f.app.ReadImage(context.Background(), f.user.ID, keys[0])
	if err != nil {
		t.Fatal(err)
	}
	changed := false
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			_, g, _, _ := result.At(x, y).RGBA()
			if g < 65535 {
				changed = true
			}
		}
	}
	if !changed {
		t.Fatal("watermark not rendered")
	}
	if !strings.Contains(keys[0], "/watermark/") {
		t.Fatal(keys)
	}
}
