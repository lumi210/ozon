package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"ozon-erp/backend/internal/config"
	"ozon-erp/backend/internal/database"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/platform/ozon"
)

type fixture struct {
	s           *Server
	app         *service.App
	user, other *model.User
	token       string
}

func setup(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	c := config.Config{Env: "local", Driver: "sqlite", DSN: filepath.Join(dir, "test.db"), DataDir: dir, PublicURL: "http://localhost", JWTSecret: bytes.Repeat([]byte{1}, 32), EncryptionKey: bytes.Repeat([]byte{2}, 32), Origins: []string{"http://localhost:5173"}, OzonURL: "https://api-seller.ozon.ru", WebhookCIDRs: []string{"127.0.0.1/32"}}
	db, err := database.Open(c)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { sqlDB.Close() })
	if err := database.MigrateLocal(db); err != nil {
		t.Fatal(err)
	}
	app, err := service.New(c, db)
	if err != nil {
		t.Fatal(err)
	}
	u, err := app.CreateUser(db, "13800000001", "test-password-123", "A")
	if err != nil {
		t.Fatal(err)
	}
	other, err := app.CreateUser(db, "13800000002", "test-password-456", "B")
	if err != nil {
		t.Fatal(err)
	}
	server, err := New(app)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{s: server, app: app, user: u, other: other}
	response := f.request(t, "POST", "/api.auth/login", map[string]any{"account": u.Mobile, "password": "test-password-123", "device_id": "test-device"}, "")
	if response.Code != 200 {
		t.Fatalf("login failed: %s", response.Body.String())
	}
	f.token = dataMap(t, response)["access_token"].(string)
	return f
}
func (f *fixture) request(t *testing.T, method, path string, body any, key string) *httptest.ResponseRecorder {
	t.Helper()
	encoded, _ := json.Marshal(body)
	if body == nil {
		encoded = nil
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(encoded))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Client", "pc")
	r.Header.Set("X-Device-Id", "test-device")
	if f.token != "" {
		r.Header.Set("Authorization", "Bearer "+f.token)
	}
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	r.RemoteAddr = "127.0.0.1:12345"
	w := httptest.NewRecorder()
	f.s.Router.ServeHTTP(w, r)
	return w
}
func dataMap(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope.Data
}
func (f *fixture) shop(t *testing.T, owner uint64, client string) *model.Shop {
	t.Helper()
	shop := &model.Shop{UserID: owner, Name: "Shop " + client, APIClientID: client, APIKeyEnc: []byte{}, APIStatus: 1}
	if err := f.app.DB.Create(shop).Error; err != nil {
		t.Fatal(err)
	}
	enc, err := f.app.Vault.Encrypt("secret-api-key-"+client, fmt.Sprintf("shop:%d:api_key", shop.ID))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.app.DB.Model(shop).Update("api_key_enc", enc).Error; err != nil {
		t.Fatal(err)
	}
	return shop
}

func TestLocalConsoleBrowserOrigin(t *testing.T) {
	f := setup(t)
	for _, path := range []string{"/", "/login", "/dashboard", "/shop/list", "/product/online", "/dev/api"} {
		w := f.request(t, "GET", path, nil, "")
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("browser page %s failed: %d", path, w.Code)
		}
	}
	if w := f.request(t, "GET", "/api.missing/lists", nil, ""); w.Code != 404 {
		t.Fatalf("missing API must not be hidden by SPA fallback: %d", w.Code)
	}
	f.app.Config.Env = "production"
	if w := f.request(t, "GET", "/dev/api", nil, ""); w.Code != 404 {
		t.Fatalf("development console exposed outside local: %d", w.Code)
	}
	if w := f.request(t, "GET", "/dashboard", nil, ""); w.Code != 200 {
		t.Fatalf("business frontend unavailable outside local: %d", w.Code)
	}
	f.app.Config.Env = "local"
	for _, origin := range []string{f.app.Config.PublicURL, "https://untrusted.example"} {
		r := httptest.NewRequest("POST", "/api.auth/login", strings.NewReader(`{"account":"13800000001","password":"test-password-123","device_id":"console-test"}`))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		f.s.Router.ServeHTTP(w, r)
		if origin == f.app.Config.PublicURL {
			if w.Code != 200 || dataMap(t, w)["access_token"] == nil {
				t.Fatalf("browser same-origin login failed: %s", w.Body.String())
			}
		} else if w.Code != 403 {
			t.Fatalf("untrusted origin accepted: %d", w.Code)
		}
	}
}

func TestTenantIsolationAndInputValidation(t *testing.T) {
	f := setup(t)
	a := f.shop(t, f.user.ID, "one")
	b := f.shop(t, f.other.ID, "two")
	products := []model.Product{{UserID: f.user.ID, ShopID: a.ID, OfferID: "own", Price: decimal.NewFromInt(100)}, {UserID: f.other.ID, ShopID: b.ID, OfferID: "other", Price: decimal.NewFromInt(200)}}
	if err := f.app.DB.Create(&products).Error; err != nil {
		t.Fatal(err)
	}
	w := f.request(t, "GET", "/api.product.online/lists?page_size=999&sort_field=price%3BDROP%20TABLE%20product", nil, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	data := dataMap(t, w)
	if data["total"] != float64(1) || data["page_size"] != float64(200) {
		t.Fatal(data)
	}
	if strings.Contains(w.Body.String(), "secret-api-key") {
		t.Fatal("credential leaked")
	}
	w = f.request(t, "POST", "/api.product.online/update_prices", map[string]any{"ids": []uint64{products[1].ID}, "price": 5}, "")
	if w.Code != 403 {
		t.Fatalf("foreign product: %d %s", w.Code, w.Body)
	}
	w = f.request(t, "GET", fmt.Sprintf("/api.product.online/lists?shop_ids[]=%d", b.ID), nil, "")
	if w.Code != 403 {
		t.Fatalf("foreign shop: %d", w.Code)
	}
	w = f.request(t, "GET", "/api.product.online/lists?price_range[]=100&price_range[]=1", nil, "")
	if w.Code != 400 {
		t.Fatalf("reversed range: %d", w.Code)
	}
	w = f.request(t, "GET", "/api.shop/lists", nil, "")
	if strings.Contains(w.Body.String(), "secret-api-key") || strings.Contains(w.Body.String(), "api_key_enc") {
		t.Fatal("credential leaked")
	}
}
func TestIdempotencyAndPartialTask(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "one")
	products := []model.Product{{UserID: f.user.ID, ShopID: shop.ID, OzonProductID: 1, OfferID: "good", Price: decimal.NewFromInt(100), OldPrice: decimal.NewFromInt(200)}, {UserID: f.user.ID, ShopID: shop.ID, OzonProductID: 2, OfferID: "bad", Price: decimal.NewFromInt(100), OldPrice: decimal.NewFromInt(200)}}
	if err := f.app.DB.Create(&products).Error; err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Api-Key") != "secret-api-key-one" {
			t.Error("platform credential missing")
		}
		calls.Add(1)
		var body struct {
			Prices []struct {
				OfferID string `json:"offer_id"`
			} `json:"prices"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Prices[0].OfferID == "bad" {
			_, _ = w.Write([]byte(`{"result":[{"offer_id":"bad","updated":false,"errors":[{"message":"price below platform limit"}]}]}`))
		} else {
			_, _ = w.Write([]byte(`{"result":[{"offer_id":"good","updated":true,"errors":[]}]}`))
		}
	}))
	defer platform.Close()
	f.app.Ozon = ozon.New(platform.URL)
	body := map[string]any{"ids": []uint64{products[0].ID, products[1].ID}, "mode": "fixed", "price": "110"}
	first := f.request(t, "POST", "/api.product.online/update_prices", body, "same-key")
	if first.Code != 200 {
		t.Fatal(first.Body.String())
	}
	again := f.request(t, "POST", "/api.product.online/update_prices", body, "same-key")
	if first.Body.String() != again.Body.String() {
		t.Fatalf("idempotent result changed: %s %s", first.Body, again.Body)
	}
	var count int64
	f.app.DB.Model(&model.AsyncTask{}).Count(&count)
	if count != 1 {
		t.Fatal("duplicate task")
	}
	f.app.DB.Model(&model.Outbox{}).Count(&count)
	if count != 1 {
		t.Fatal("duplicate outbox")
	}
	conflict := f.request(t, "POST", "/api.product.online/update_prices", map[string]any{"ids": []uint64{products[0].ID}, "price": 999}, "same-key")
	if conflict.Code != 409 {
		t.Fatal(conflict.Code)
	}
	id := dataMap(t, first)["task_id"].(string)
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("duplicate execution: %d", calls.Load())
	}
	status := f.request(t, "GET", "/api.async_task/batch_status?task_id="+id, nil, "")
	d := dataMap(t, status)
	if d["status"] != "partial" || d["success"] != float64(1) || d["failed"] != float64(1) || d["progress"] != float64(100) {
		t.Fatal(d)
	}
}
func TestRefreshRotationAndReuseRevokesSession(t *testing.T) {
	f := setup(t)
	login := f.request(t, "POST", "/api.auth/login", map[string]any{"account": f.user.Mobile, "password": "test-password-123", "device_id": "test-device"}, "")
	old := dataMap(t, login)["refresh_token"].(string)
	first := f.request(t, "POST", "/api.auth/refresh", map[string]any{"refresh_token": old, "device_id": "test-device"}, "")
	if first.Code != 200 {
		t.Fatal(first.Body.String())
	}
	current := dataMap(t, first)
	reused := f.request(t, "POST", "/api.auth/refresh", map[string]any{"refresh_token": old, "device_id": "test-device"}, "")
	if reused.Code != 401 {
		t.Fatal("refresh reuse accepted")
	}
	f.token = current["access_token"].(string)
	if w := f.request(t, "GET", "/api.user/info", nil, ""); w.Code != 401 {
		t.Fatalf("reused session still active: %d", w.Code)
	}
}
func TestWebhookDedupAndAtomicOutbox(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "one")
	if err := f.app.DB.Model(shop).Updates(map[string]any{"notify_id": "known-notify", "notify_enabled": 1}).Error; err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"notify_id": "known-notify", "type": "TYPE_NEW_POSTING", "payload": map[string]any{"posting_number": "A-1", "private": "PII"}}
	for i := 0; i < 2; i++ {
		w := f.request(t, "POST", "/notify/ozon", body, "")
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	for _, table := range []any{&model.OzonEvent{}, &model.AsyncTask{}, &model.Outbox{}} {
		var count int64
		f.app.DB.Model(table).Count(&count)
		if count != 1 {
			t.Fatalf("dedup failed for %T: %d", table, count)
		}
	}
	var event model.OzonEvent
	f.app.DB.First(&event)
	if bytes.Contains(event.PayloadJSON, []byte("PII")) {
		t.Fatal("event plaintext PII persisted")
	}
}
func TestImageUploadAndSignedDownload(t *testing.T) {
	f := setup(t)
	var imageData bytes.Buffer
	_ = png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("file", "misleading.php.jpg")
	part.Write(imageData.Bytes())
	writer.Close()
	r := httptest.NewRequest("POST", "/api.upload/user", &body)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+f.token)
	r.Header.Set("Client", "pc")
	r.Header.Set("X-Device-Id", "test-device")
	w := httptest.NewRecorder()
	f.s.Router.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	data := dataMap(t, w)
	if data["mime"] != "image/png" {
		t.Fatal(data)
	}
	url := strings.TrimPrefix(data["url"].(string), "http://localhost")
	download := f.request(t, "GET", url, nil, "")
	if download.Code != 200 || !bytes.HasPrefix(download.Body.Bytes(), []byte{137, 80, 78, 71}) {
		t.Fatalf("download: %d", download.Code)
	}
	tampered := f.request(t, "GET", strings.Replace(url, "signature=", "signature=bad", 1), nil, "")
	if tampered.Code != 403 {
		t.Fatal("tampered signature accepted")
	}
}
func TestPaymentCallbackCreditsOnce(t *testing.T) {
	f := setup(t)
	f.app.Config.PaymentWebhookSecret = "test-webhook-secret"
	order := model.PayOrder{UserID: f.user.ID, PayNo: "PAY-test", Channel: "wechat", Amount: decimal.RequireFromString("12.34"), BeanAmount: 1234}
	if err := f.app.DB.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"pay_no":"PAY-test","trade_no":"verified-trade","amount":"12.34","currency":"CNY","status":"paid"}`)
	for i := 0; i < 2; i++ {
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		h := hmac.New(sha256.New, []byte(f.app.Config.PaymentWebhookSecret))
		h.Write([]byte(timestamp + "."))
		h.Write(body)
		r := httptest.NewRequest("POST", "/notify/pay", bytes.NewReader(body))
		r.Header.Set("X-Pay-Timestamp", timestamp)
		r.Header.Set("X-Pay-Signature", hex.EncodeToString(h.Sum(nil)))
		w := httptest.NewRecorder()
		f.s.Router.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	var user model.User
	f.app.DB.First(&user, f.user.ID)
	if user.Bean != 1234 {
		t.Fatalf("wrong credited balance: %d", user.Bean)
	}
	var count int64
	f.app.DB.Model(&model.ScoreLog{}).Where("biz_type = 'pay'").Count(&count)
	if count != 1 {
		t.Fatal("duplicate payment ledger entry")
	}
}
