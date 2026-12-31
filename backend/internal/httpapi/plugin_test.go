package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/shopspring/decimal"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/cryptox"
)

func ticketFor(t *testing.T, f *fixture, path string, body any) (string, string) {
	t.Helper()
	data, _ := json.Marshal(body)
	params := Params{}
	_ = json.Unmarshal(data, &params)
	method := "POST"
	if path == "/api.selection.plugin/rule_list" {
		method = "GET"
	}
	result := f.request(t, "POST", "/api.chrome/ticket", map[string]any{"path": path, "method": method, "body_hash": cryptox.Hash(string(data)), "shop_id": params["shop_id"], "resource_id": params["task_id"]}, "")
	if result.Code != 200 {
		t.Fatalf("ticket: %s", result.Body.String())
	}
	return dataMap(t, result)["ticket"].(string), string(data)
}
func executeTicket(t *testing.T, f *fixture, ticket, payload string) *httptest.ResponseRecorder {
	return f.request(t, "POST", "/api.chrome/execute", map[string]any{"ticket": ticket, "payload": payload}, "")
}

func TestPluginTicketPayloadReplayExpiryAndRevocation(t *testing.T) {
	f := setup(t)
	body := map[string]any{"platform": "ozon", "item_id": "123456", "title": "产品", "price": "1299.9123", "sku_count": 1, "url": "https://www.ozon.ru/product/123456/", "detail": map[string]any{"currency": "RUB"}}
	ticket, payload := ticketFor(t, f, "/api.chrome/collect", body)
	// Ticket authorization, not the request's normal bearer, determines owner.
	previous := f.token
	f.token = ""
	altered := executeTicket(t, f, ticket, strings.Replace(payload, "1299.9123", "0", 1))
	if altered.Code != 403 {
		t.Fatal(altered.Body.String())
	}
	first := executeTicket(t, f, ticket, payload)
	if first.Code != 200 {
		t.Fatal(first.Body.String())
	}
	replay := executeTicket(t, f, ticket, payload)
	if replay.Code != 409 {
		t.Fatal(replay.Body.String())
	}
	var row model.CollectItem
	if err := f.app.DB.First(&row, dataMap(t, first)["id"]).Error; err != nil {
		t.Fatal(err)
	}
	if row.UserID != f.user.ID || !row.Price.Equal(decimal.RequireFromString("1299.9123")) || !strings.Contains(string(row.DetailJSON), "https://www.ozon.ru") {
		t.Fatalf("lost precision or scope: %+v", row)
	}
	f.token = previous
	ticket, payload = ticketFor(t, f, "/api.chrome/collect", body)
	var claims pluginTicket
	if _, err := jwt.ParseWithClaims(ticket, &claims, func(_ *jwt.Token) (any, error) { return f.app.Config.JWTSecret, nil }); err != nil {
		t.Fatal(err)
	}
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))
	expired, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(f.app.Config.JWTSecret)
	if w := executeTicket(t, f, expired, payload); w.Code != 401 {
		t.Fatal(w.Body.String())
	}
	if err := f.app.DB.Model(&model.UserSession{}).Where("user_id = ?", f.user.ID).Update("revoked_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	if w := executeTicket(t, f, ticket, payload); w.Code != 401 {
		t.Fatal(w.Body.String())
	}
}

func TestPluginCollectIndependentShopWithSourceAndCurrency(t *testing.T) {
	f := setup(t)
	body := map[string]any{"platform": "other", "item_id": "url-12345678", "title": "独立站商品", "price": "29.99", "url": "http://shop.example/products/chair", "detail": map[string]any{"currency": "USD", "source": "page-card"}}
	ticket, payload := ticketFor(t, f, "/api.chrome/collect", body)
	w := executeTicket(t, f, ticket, payload)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var row model.CollectItem
	if err := f.app.DB.First(&row, dataMap(t, w)["id"]).Error; err != nil {
		t.Fatal(err)
	}
	if row.UserID != f.user.ID || row.Platform != "other" || !strings.Contains(string(row.DetailJSON), "USD") || !strings.Contains(string(row.DetailJSON), "shop.example/products/chair") {
		t.Fatalf("lost collected source: %+v", row)
	}
}

func TestPluginCollectPDDRejectsPlatformDefaultsAndPreservesProductFacts(t *testing.T) {
	f := setup(t)
	body := map[string]any{"platform": "pdd", "item_id": "962151955433", "title": "拼多多商城", "price": "14.85", "url": "https://mobile.yangkeduo.com/goods.html?goods_id=962151955433"}
	ticket, payload := ticketFor(t, f, "/api.chrome/collect", body)
	if w := executeTicket(t, f, ticket, payload); w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	var count int64
	f.app.DB.Model(&model.CollectItem{}).Count(&count)
	if count != 0 {
		t.Fatal("saved platform placeholder as product")
	}
	body["title"] = "适用于 Eclipse Cross 三菱挡泥板"
	body["cover_image"] = "https://img.pddpic.com/goods/main.jpg"
	body["detail"] = map[string]any{"currency": "CNY", "images": []string{body["cover_image"].(string), "https://img.pddpic.com/goods/side.jpg"}, "attributes": map[string]any{"材质": "塑料"}, "description": "四片装，附安装螺丝"}
	ticket, payload = ticketFor(t, f, "/api.chrome/collect", body)
	w := executeTicket(t, f, ticket, payload)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var row model.CollectItem
	if err := f.app.DB.First(&row, dataMap(t, w)["id"]).Error; err != nil {
		t.Fatal(err)
	}
	if row.Title != body["title"] || row.CoverImage != body["cover_image"] || !strings.Contains(string(row.DetailJSON), "塑料") || !strings.Contains(string(row.DetailJSON), "side.jpg") {
		t.Fatal("lost product images or facts")
	}
}

func TestCollectionBoxFiltersByMarketplacePlatform(t *testing.T) {
	f := setup(t)
	for _, platform := range []string{"1688", "pdd"} {
		row := model.CollectItem{UserID: f.user.ID, Platform: platform, ItemID: "source-" + platform, Title: "来源商品 " + platform, Price: decimal.RequireFromString("14.85"), DetailJSON: model.Encode(map[string]any{"currency": "CNY"})}
		if err := f.app.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	w := f.request(t, "GET", "/api.product.collect/lists?platform=pdd&page=1&page_size=20", nil, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	data := dataMap(t, w)
	if data["total"] != float64(1) {
		t.Fatalf("expected one filtered row, got %v", data["total"])
	}
	rows, ok := data["list"].([]any)
	if !ok || len(rows) != 1 || rows[0].(map[string]any)["platform"] != "pdd" {
		t.Fatalf("unexpected filtered rows: %#v", data["list"])
	}
}

func TestPluginCollectionRuleMetadataAndAutomaticFavorite(t *testing.T) {
	f := setup(t)
	body := map[string]any{"platform": "other", "item_id": "rule-lamp", "title": "灯具", "price": "40", "detail": map[string]any{"currency": "CNY", "collection_rule": map[string]any{"name": "杂货跟卖", "tag": "001", "color": "#8f3d3d", "auto_favorite": true}}}
	for i := 0; i < 2; i++ {
		ticket, payload := ticketFor(t, f, "/api.chrome/collect", body)
		w := executeTicket(t, f, ticket, payload)
		if w.Code != 200 || dataMap(t, w)["favorited"] != true {
			t.Fatal(w.Body.String())
		}
	}
	var count int64
	f.app.DB.Model(&model.FavoriteItem{}).Where("user_id = ? AND item_id = ?", f.user.ID, "rule-lamp").Count(&count)
	if count != 1 {
		t.Fatalf("automatic favorite must not toggle or duplicate: %d", count)
	}
	var row model.CollectItem
	f.app.DB.Where("user_id = ? AND item_id = ?", f.user.ID, "rule-lamp").First(&row)
	if !strings.Contains(string(row.DetailJSON), "001") || !strings.Contains(string(row.DetailJSON), "#8f3d3d") {
		t.Fatal(string(row.DetailJSON))
	}
}

func TestPluginShopIsolationAndEncryptedCookies(t *testing.T) {
	f := setup(t)
	own := f.shop(t, f.user.ID, "one")
	other := f.shop(t, f.other.ID, "two")
	bad := f.request(t, "POST", "/api.chrome/ticket", map[string]any{"method": "POST", "path": "/api.shop/set_cookies", "shop_id": other.ID, "body_hash": cryptox.Hash("{}")}, "")
	if bad.Code != 403 {
		t.Fatal(bad.Body.String())
	}
	cookie := "session=test-secret-never-echo"
	ticket, payload := ticketFor(t, f, "/api.shop/set_cookies", map[string]any{"shop_id": own.ID, "cookie": cookie})
	result := executeTicket(t, f, ticket, payload)
	if result.Code != 200 || strings.Contains(result.Body.String(), cookie) {
		t.Fatal(result.Body.String())
	}
	var saved model.Shop
	f.app.DB.First(&saved, own.ID)
	plain, err := f.app.Vault.Decrypt(saved.CookieEnc, "shop:"+Params{"id": own.ID}.String("id")+":cookie")
	if err != nil || plain != cookie || strings.Contains(string(saved.CookieEnc), cookie) || saved.CookieStatus != 2 {
		t.Fatalf("cookie encryption/state: %v", err)
	}
	for _, path := range []string{"/api.selection.plugin/add_rule", "/api.selection.plugin/toggle_rule", "/api.selection.plugin/delete_rule"} {
		if w := f.request(t, "POST", path, map[string]any{}, ""); w.Code != 403 {
			t.Fatal(w.Body.String())
		}
	}
	if w := f.request(t, "POST", "/api.chrome/ticket", map[string]any{"method": "POST", "path": "/api.user/change_password", "body_hash": cryptox.Hash("{}")}, ""); w.Code != 400 {
		t.Fatal(w.Body.String())
	}
}

func TestPluginFailedTicketsAreConsumedAndSummaryIsBounded(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "one")
	ticket, payload := ticketFor(t, f, "/api.chrome/collect", map[string]any{"platform": "ozon", "title": "产品", "price": "-2"})
	if w := executeTicket(t, f, ticket, payload); w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	if w := executeTicket(t, f, ticket, payload); w.Code != 409 {
		t.Fatal(w.Body.String())
	}
	created := f.request(t, "POST", "/api.kick_follow_sell/create", map[string]any{"shop_id": shop.ID, "skus": []string{"12345"}, "kick_mode": "instant"}, "")
	if created.Code != 200 {
		t.Fatal(created.Body.String())
	}
	task := dataMap(t, created)["task_id"]
	body := map[string]any{"task_id": task, "shop_id": shop.ID, "done": 1, "summary": map[string]any{"checked": 1, "failed": 0, "seller_count": 2, "min_price": "123.11", "max_price": "200.25", "sellers": []any{"SHOULD_NOT_PERSIST"}}}
	ticket, payload = ticketFor(t, f, "/api.kick_follow_sell/refresh", body)
	if w := executeTicket(t, f, ticket, payload); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var saved model.PatrolTask
	f.app.DB.Where("task_id = ?", task).Take(&saved)
	if strings.Contains(string(saved.ResultJSON), "SHOULD_NOT_PERSIST") || !strings.Contains(string(saved.ResultJSON), "shop_id") || saved.Status != "success" {
		t.Fatal(string(saved.ResultJSON))
	}
}

func TestExtensionOriginOnlyPermittedOnTicketExecution(t *testing.T) {
	f := setup(t)
	for _, check := range []struct {
		path   string
		status int
	}{{"/api.chrome/execute", 204}, {"/api.user/info", 403}} {
		r := httptest.NewRequest("OPTIONS", check.path, nil)
		r.Header.Set("Origin", "chrome-extension://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
		w := httptest.NewRecorder()
		f.s.Router.ServeHTTP(w, r)
		if w.Code != check.status {
			t.Fatalf("%s: %d %s", check.path, w.Code, w.Body.String())
		}
	}
}

func TestBrowserListingUsesQuotaAndCreatesRetrievableDraft(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "browser")
	payload := map[string]any{"shop_id": shop.ID, "items": []any{map[string]any{"name": "测试商品", "price": "299.90", "offer_id": "BROWSER-1", "description_category_id": 1, "type_id": 2, "images": []any{"https://example.com/product.jpg"}}}}
	if w := f.request(t, "POST", "/api.chrome/listing_draft", payload, ""); w.Code != 403 {
		t.Fatal(w.Body.String())
	}
	expiry := time.Now().Add(24 * time.Hour)
	f.app.DB.Model(f.user).Updates(map[string]any{"vip_level": 1, "vip_expire_at": expiry, "daily_listing_quota": 1})
	result := f.request(t, "POST", "/api.chrome/listing_draft", payload, "browser-create")
	if result.Code != 200 {
		t.Fatal(result.Body.String())
	}
	var row model.ImportLog
	f.app.DB.Where("user_id = ?", f.user.ID).Take(&row)
	if row.ImportType != "cookie" || row.ImportStatus != "pending" {
		t.Fatalf("wrong browser state: %+v", row)
	}
	var tasks int64
	f.app.DB.Model(&model.AsyncTask{}).Count(&tasks)
	if tasks != 0 {
		t.Fatal("browser draft must not enqueue an API listing")
	}
	if w := f.request(t, "GET", "/api.product.import_logs/cookie_payload?id="+Params{"id": row.ID}.String("id"), nil, ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := f.request(t, "POST", "/api.product.import_logs/cookie_result", map[string]any{"id": row.ID, "success": true}, ""); w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	if w := f.request(t, "POST", "/api.product.import_logs/cookie_result", map[string]any{"id": row.ID, "success": true, "confirmed": true, "message": "平台已返回商品编号 12345，人工确认"}, ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := f.request(t, "POST", "/api.chrome/listing_draft", payload, ""); w.Code != 429 {
		t.Fatal(w.Body.String())
	}
	f.app.DB.Model(&model.ImportLog{}).Where("id = ?", row.ID).Update("created_at", time.Now().UTC().Add(-5*time.Minute))
	if w := f.request(t, "POST", "/api.chrome/listing_draft", payload, ""); w.Code != 403 {
		t.Fatal(w.Body.String())
	}
}

func TestPluginDetailProfitAndSingleShopPublishTickets(t *testing.T) {
	f := setup(t)
	f.app.DB.Create(&model.ConfigItem{Key: "logistics", Value: model.Encode([]any{map[string]any{"code": "test", "name": "Test", "base_fee": "10", "volume_divisor": "6000"}})})
	f.app.DB.Create(&model.ExchangeRate{Pair: "RUBCNY", Value: decimal.RequireFromString("0.1")})
	body := map[string]any{"purchase_price": "10", "package_weight": "150", "logistics": "test", "commission_rate": "10", "sell_price": "200"}
	ticket, payload := ticketFor(t, f, "/api.tool/calc_cp_profit", body)
	if w := executeTicket(t, f, ticket, payload); w.Code != 200 {
		t.Fatal(w.Body.String())
	} else {
		d := dataMap(t, w)
		if d["profit"] != float64(70) || d["profit_rate"] != float64(0.35) {
			t.Fatal(d)
		}
	}
	shop := f.shop(t, f.user.ID, "one-click")
	f.app.DB.Model(&shop).Update("api_status", 1)
	body = map[string]any{"shop_id": shop.ID, "sku": "123456789", "price": "299.90"}
	ticket, payload = ticketFor(t, f, "/api.chrome/publish_sku", body)
	if w := executeTicket(t, f, ticket, payload); w.Code != 403 {
		t.Fatal(w.Body.String())
	}
	expiry := time.Now().Add(24 * time.Hour)
	f.app.DB.Model(f.user).Updates(map[string]any{"vip_level": 1, "vip_expire_at": expiry, "daily_listing_quota": 10})
	ticket, payload = ticketFor(t, f, "/api.chrome/publish_sku", body)
	altered := strings.Replace(payload, `"shop_id":`+Params{"id": shop.ID}.String("id"), `"shop_id":999999`, 1)
	if w := executeTicket(t, f, ticket, altered); w.Code != 403 {
		t.Fatal(w.Body.String())
	}
	if w := executeTicket(t, f, ticket, payload); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := executeTicket(t, f, ticket, payload); w.Code != 409 {
		t.Fatal(w.Body.String())
	}
	var log model.ImportLog
	f.app.DB.Where("shop_id = ?", shop.ID).Take(&log)
	if log.SourceSKU != "123456789" || log.ImportType != "api" {
		t.Fatalf("wrong listing: %+v", log)
	}
}
