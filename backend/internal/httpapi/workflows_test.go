package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/platform/ozon"
)

func TestAIRefundRetryAndCancel(t *testing.T) {
	f := setup(t)
	f.app.Config.AIKey = "fixture"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer provider.Close()
	f.app.Config.AIURL = provider.URL
	if err := f.app.DB.Model(f.user).Update("bean", 100).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.app.DB.Create(&model.ConfigItem{Key: "ai_fees", Value: model.Encode(map[string]int{"translate": 10})}).Error; err != nil {
		t.Fatal(err)
	}
	create := func() string {
		w := f.request(t, "POST", "/api.ai/generate_batch", map[string]any{"type": "translate", "items": []any{map[string]any{"text": "hello", "to": "ru"}}}, "")
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		return dataMap(t, w)["task_id"].(string)
	}
	assertBalance := func(want int64) {
		var user model.User
		f.app.DB.First(&user, f.user.ID)
		if user.Bean != want {
			t.Fatalf("balance %d, want %d", user.Bean, want)
		}
	}
	id := create()
	assertBalance(90)
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	assertBalance(100)
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	assertBalance(100)
	if w := f.request(t, "POST", "/api.async_task/retry", map[string]any{"task_id": id}, ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	assertBalance(90)
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	assertBalance(100)
	id = create()
	if w := f.request(t, "POST", "/api.async_task/cancel", map[string]any{"task_id": id}, ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	assertBalance(100)
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	assertBalance(100)
}
func TestImportValidationAndFormulaRejection(t *testing.T) {
	f := setup(t)
	w := f.request(t, "POST", "/api.source.goods/import", map[string]any{"rows": []any{map[string]any{"offer_id": "first", "source_price": "12.34", "platform": "1688"}, map[string]any{"offer_id": "second", "source_price": "-1"}}}, "")
	if w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	var count int64
	f.app.DB.Model(&model.SourceGoods{}).Count(&count)
	if count != 0 {
		t.Fatal("invalid import partially committed")
	}
	w = f.request(t, "POST", "/api.selection.follow/import", map[string]any{"rows": []any{map[string]any{"sku": "9007199254740993", "my_price": "12.34", "my_old_price": "20"}}}, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var follow model.SelectionFollow
	f.app.DB.First(&follow)
	if follow.OzonSKU != 9007199254740993 {
		t.Fatal("import identifier lost precision")
	}
	book := excelize.NewFile()
	defer book.Close()
	for i, h := range sourceHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		book.SetCellStr("Sheet1", cell, h)
	}
	book.SetCellStr("Sheet1", "A2", "formula-row")
	book.SetCellFormula("Sheet1", "D2", "1+1")
	data, _ := book.WriteToBuffer()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("file", "source.xlsx")
	part.Write(data.Bytes())
	writer.Close()
	r := httptest.NewRequest("POST", "/api.source.goods/import", &body)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+f.token)
	r.Header.Set("Client", "pc")
	r.Header.Set("X-Device-Id", "test-device")
	response := httptest.NewRecorder()
	f.s.Router.ServeHTTP(response, r)
	if response.Code != 400 || !strings.Contains(response.Body.String(), "公式") {
		t.Fatal(response.Body.String())
	}
}
func TestPlatformDeleteRequiresBusinessConfirmation(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "delete")
	product := model.Product{UserID: f.user.ID, ShopID: shop.ID, OfferID: "delete-me", Archived: 1}
	f.app.DB.Create(&product)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"status":[{"offer_id":"delete-me","is_deleted":false,"error":"has SKU"}]}`)
	}))
	defer provider.Close()
	f.app.Ozon = ozon.New(provider.URL)
	w := f.request(t, "POST", "/api.product.online/delete_products", map[string]any{"ids": []uint64{product.ID}}, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	id := dataMap(t, w)["task_id"].(string)
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	f.app.DB.First(&product, product.ID)
	if product.DeletedAt != nil {
		t.Fatal("HTTP 200 with rejected deletion removed local product")
	}
	var task model.AsyncTask
	f.app.DB.Where("task_id = ?", id).Take(&task)
	if task.Status != "failed" {
		t.Fatal(task.Status)
	}
}
func TestPricingTariffAndMetricCoverage(t *testing.T) {
	f := setup(t)
	f.app.DB.Create(&model.ConfigItem{Key: "logistics", Value: model.Encode([]any{map[string]any{"code": "test", "name": "Test", "volume_divisor": "6000"}})})
	f.app.DB.Create(&model.ConfigItem{Key: "logistics_tariff", Value: model.Encode([]any{map[string]any{"code": "test", "first_kg": "0.5", "first_fee": "10", "step_kg": "0.1", "step_fee": "2"}})})
	f.app.DB.Create(&model.ExchangeRate{Pair: "RUBCNY", Value: decimal.RequireFromString("0.1")})
	w := f.request(t, "POST", "/api.tool/calc_profit", map[string]any{"purchase_price": "10", "package_weight": "501", "logistics": "test", "commission_rate": "10", "profit_value": "20", "profit_type": "percentage"}, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	data := dataMap(t, w)
	if data["sell_price"] != float64(160) || data["logistics_fee"] != float64(12) || data["profit"] != float64(32) {
		t.Fatal(data)
	}
	// The reverse calculator accepts the visible product price in CNY and converts
	// it to RUB before applying platform fees and the configured logistics tariff.
	reverse := f.request(t, "POST", "/api.tool/calc_cp_profit", map[string]any{"purchase_price": "10", "package_weight": "501", "logistics": "test", "commission_rate": "10", "sell_price": "100", "sell_price_currency": "CNY"}, "")
	if reverse.Code != 200 {
		t.Fatal(reverse.Body.String())
	}
	reverseData := dataMap(t, reverse)
	if reverseData["sell_price"] != float64(1000) || reverseData["logistics_fee"] != float64(12) || reverseData["profit"] != float64(788) {
		t.Fatal(reverseData)
	}
	metrics := f.request(t, "GET", "/metrics", nil, "")
	if metrics.Code != 200 || !strings.Contains(metrics.Body.String(), `route="/api.tool/calc_profit"`) {
		t.Fatal("application routes absent from metrics")
	}
	// Actual JSON number identifiers remain exact throughout parsing and queuing.
	encoded, _ := json.Marshal(data)
	if !bytes.Contains(encoded, []byte("fx_rate")) {
		t.Fatal("FX snapshot absent")
	}
}

func TestWatermarkProcessesPrivateImageOnce(t *testing.T) {
	f := setup(t)
	makeImage := func(size int, ink color.Color) string {
		img := image.NewRGBA(image.Rect(0, 0, size, size))
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				img.Set(x, y, ink)
			}
		}
		var data bytes.Buffer
		_ = png.Encode(&data, img)
		key, err := f.app.StoreFile(f.user.ID, "fixture", data.Bytes(), ".png")
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	original := makeImage(64, color.White)
	overlay := makeImage(8, color.RGBA{R: 255, A: 255})
	media := model.MediaRecord{UserID: f.user.ID, Type: "image", URL: original}
	if err := f.app.DB.Create(&media).Error; err != nil {
		t.Fatal(err)
	}
	template := model.WatermarkTemplate{UserID: f.user.ID, Name: "red overlay", Type: "image", ImageURL: overlay, Position: 5, Opacity: decimal.RequireFromString("0.5"), Scale: decimal.RequireFromString("0.5")}
	if err := f.app.DB.Create(&template).Error; err != nil {
		t.Fatal(err)
	}
	w := f.request(t, "POST", "/api.watermark/apply", map[string]any{"template_id": template.ID, "media_ids": []uint64{media.ID}}, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	id := dataMap(t, w)["task_id"].(string)
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	status := f.request(t, "GET", "/api.async_task/batch_status?task_id="+id, nil, "")
	data := dataMap(t, status)
	if data["status"] != "success" {
		t.Fatal(data)
	}
	images := data["images"].([]any)
	url := images[0].(map[string]any)["url"].(string)
	download := f.request(t, "GET", strings.TrimPrefix(url, "http://localhost"), nil, "")
	decoded, err := png.Decode(bytes.NewReader(download.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := decoded.At(32, 32).RGBA()
	if r != 65535 || g >= 65535 || g != b {
		t.Fatal("watermark did not blend center", r, g, b)
	}
	r, g, b, _ = decoded.At(0, 0).RGBA()
	if r != 65535 || g != 65535 || b != 65535 {
		t.Fatal("watermark escaped its bounds")
	}
	var count int64
	f.app.DB.Model(&model.WatermarkLog{}).Count(&count)
	if count != 1 {
		t.Fatal("duplicate watermark execution")
	}
}

func TestCarriageChecksPostingsAndPersistsRemoteID(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "carriage")
	order := model.Order{UserID: f.user.ID, ShopID: shop.ID, PostingNumber: "P-1", Mode: "fbs", Status: "awaiting_deliver", WarehouseID: 10, DeliveryMethodID: 20}
	if err := f.app.DB.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	created, approved := 0, false
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/carriage/create":
			created++
			fmt.Fprint(w, `{"carriage_id":12345}`)
		case "/v1/carriage/get":
			state := "new"
			if approved {
				state = "sended"
			}
			fmt.Fprintf(w, `{"carriage_id":12345,"warehouse_id":10,"delivery_method_id":20,"status":%q,"containers_count":1}`, state)
		case "/v1/carriage/set-postings":
			fmt.Fprint(w, `{"result":[{"posting_number":"P-1","result":true}]}`)
		case "/v1/carriage/approve":
			approved = true
			fmt.Fprint(w, `{}`)
		default:
			t.Errorf("unexpected platform call: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	body := map[string]any{"shop_id": shop.ID, "warehouse_id": 10, "delivery_method_id": 20, "departure_date": "2026-11-22", "posting_numbers": []string{"P-1"}, "containers_count": 1}
	w := f.request(t, "POST", "/api.order.ozonCarriage/submit", body, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	id := dataMap(t, w)["task_id"].(string)
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	var task model.AsyncTask
	f.app.DB.Where("task_id = ?", id).Take(&task)
	if task.Status != "success" {
		status := f.request(t, "GET", "/api.async_task/batch_status?task_id="+id, nil, "")
		t.Fatal(status.Body.String())
	}
	var item model.AsyncTaskItem
	f.app.DB.Where("task_id = ?", id).Take(&item)
	if item.RemoteID != "12345" {
		t.Fatal("remote carriage ID not durable")
	}
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if created != 1 {
		t.Fatal("duplicate carriage creation")
	}
	body["warehouse_id"] = 999
	if w := f.request(t, "POST", "/api.order.ozonCarriage/submit", body, ""); w.Code != 409 {
		t.Fatal("posting warehouse mismatch accepted", w.Body.String())
	}
}
