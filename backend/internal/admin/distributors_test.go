package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"ozon-erp/backend/internal/httpapi"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/cryptox"
)

func jsonID(t *testing.T, result map[string]json.RawMessage) uint64 {
	t.Helper()
	var id uint64
	if json.Unmarshal(result["id"], &id) != nil || id == 0 {
		t.Fatalf("missing ID: %s", result)
	}
	return id
}
func TestDistributorsIsolationAndMembership(t *testing.T) {
	f := newFixture(t)
	level := jsonID(t, data(t, f.request("/admin.api.distributor/save_level", f.token1, map[string]any{"name": "金牌", "discount_percent": 80, "status": 1, "reason": "new level"})))
	for _, discount := range []int{0, 101} {
		if w := f.request("/admin.api.distributor/save_level", f.token1, map[string]any{"name": "invalid", "discount_percent": discount, "status": 1, "reason": "invalid"}); w.Code != 400 {
			t.Fatal("bad discount accepted", w.Body.String())
		}
	}
	create := func(name string) uint64 {
		return jsonID(t, data(t, f.request("/admin.api.distributor/save", f.token1, map[string]any{"name": name, "code": name, "level_id": level, "status": 1, "reason": "new channel"})))
	}
	a, b := create("channel-a"), create("channel-b")
	data(t, f.request("/admin.api.distributor/account", f.token1, map[string]any{"distributor_id": a, "username": "channel-a-user", "password": "a-private-channel-password", "status": 1, "reason": "account"}))
	login := data(t, f.request("/admin.api.auth/login", "", map[string]any{"username": "channel-a-user", "password": "a-private-channel-password"}))
	var token string
	_ = json.Unmarshal(login["access_token"], &token)
	assign := func(id uint64) {
		data(t, f.request("/admin.api.tenant/distributor", f.token1, map[string]any{"user_id": f.tenant.ID, "distributor_id": id, "reason": "move user"}))
	}
	assign(a)
	info := data(t, f.request("/admin.api.distributor/me", token, nil))
	var discount int
	_ = json.Unmarshal(info["discount_percent"], &discount)
	if discount != 80 {
		t.Fatal("discount not inherited")
	}
	readCount := func() int {
		r := data(t, f.request("/admin.api.distributor/users?distributor_id=999&user_id=999", token, nil))
		var count int
		_ = json.Unmarshal(r["total"], &count)
		return count
	}
	if readCount() != 1 {
		t.Fatal("assigned user missing")
	}
	userList := data(t, f.request("/admin.api.tenant/lists?distributor_id="+stringID(a), f.token1, nil))
	if string(userList["total"]) != "1" || !bytes.Contains(userList["list"], []byte("channel-a")) {
		t.Fatal("admin membership view missing")
	}
	for _, path := range []string{"/admin.api.tenant/lists", "/admin.api.tenant/detail?id=1", "/admin.api.tenant/records?kind=shops", "/admin.api.dashboard/index", "/admin.api.operator/lists", "/admin.api.distributor/lists", "/admin.api.audit/lists", "/admin.api.feedback/lists"} {
		if w := f.request(path, token, nil); w.Code != 403 {
			t.Fatal("distributor accessed platform", path, w.Body.String())
		}
	}
	if w := f.request("/admin.api.tenant/enter", token, map[string]any{"user_id": f.tenant.ID}); w.Code != 403 {
		t.Fatal("distributor entered user")
	}
	if w := f.request("/admin.api.distributor/delete_level", f.token1, map[string]any{"id": level, "reason": "delete"}); w.Code != 409 {
		t.Fatal("used level deleted")
	}
	assign(b)
	if readCount() != 0 {
		t.Fatal("former distributor retained user")
	}
	assign(0)
	if w := f.request("/admin.api.tenant/distributor", f.token1, map[string]any{"user_id": f.tenant.ID, "distributor_id": 999, "reason": "invalid"}); w.Code != 409 {
		t.Fatal("nonexistent distributor accepted")
	}
	var auditCount int64
	f.server.DB.Model(&Audit{}).Where("action = ? AND result = ?", "tenant.distributor", "success").Count(&auditCount)
	if auditCount != 3 {
		t.Fatal("membership audit missing")
	}
	data(t, f.request("/admin.api.distributor/save", f.token1, map[string]any{"id": a, "name": "channel-a", "code": "channel-a", "level_id": level, "status": 0, "reason": "disable"}))
	if w := f.request("/admin.api.distributor/users", token, nil); w.Code != 403 {
		t.Fatal("disabled distributor session remained usable")
	}
}
func stringID(id uint64) string { return fmt.Sprint(id) }

func TestAdminViewOneUseReadOnlyAndExpiry(t *testing.T) {
	f := newFixture(t)
	entry := data(t, f.request("/admin.api.tenant/enter", f.token1, map[string]any{"user_id": f.tenant.ID}))
	var link string
	_ = json.Unmarshal(entry["url"], &link)
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.TrimPrefix(parsed.Fragment, "admin_view=")
	api, err := httpapi.New(f.app)
	if err != nil {
		t.Fatal(err)
	}
	request := func(path, method string, body any, token string) *httptest.ResponseRecorder {
		encoded, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(encoded))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Client", "pc")
		r.Header.Set("X-Device-Id", "admin-view-device")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		api.Router.ServeHTTP(w, r)
		return w
	}
	result := data(t, request("/api.auth/admin_view", "POST", map[string]any{"ticket": raw}, ""))
	encoded, _ := json.Marshal(result)
	var tokens service.Tokens
	_ = json.Unmarshal(encoded, &tokens)
	if tokens.AccessToken == "" || tokens.RefreshToken != "" || tokens.ExpiresIn != 1800 {
		t.Fatal("unsafe view tokens")
	}
	p, err := f.app.Authenticate(context.Background(), tokens.AccessToken, "admin-view-device")
	if err != nil || p.UserID != f.tenant.ID || p.AdminID == 0 || p.CanWrite() {
		t.Fatalf("invalid view principal: %+v %v", p, err)
	}
	if _, err := f.app.ConsumeAdminView(context.Background(), raw, "other", "127.0.0.1"); err == nil {
		t.Fatal("ticket replay accepted")
	}
	if w := request("/api.user/info", "GET", nil, tokens.AccessToken); w.Code != 200 {
		t.Fatal("cannot view user", w.Body.String())
	}
	for _, path := range []string{"/api.user/edit", "/api.chrome/ticket", "/api.delegation/switch_account", "/api.user/change_password"} {
		if w := request(path, "POST", map[string]any{}, tokens.AccessToken); w.Code != 403 && w.Code != 404 {
			t.Fatal("view session could write", path, w.Code, w.Body.String())
		}
	}
	if w := request("/api.user/logout", "POST", map[string]any{}, tokens.AccessToken); w.Code != 200 {
		t.Fatal("view logout failed", w.Body.String())
	}
	if _, err := f.app.Authenticate(context.Background(), tokens.AccessToken, "admin-view-device"); err == nil {
		t.Fatal("logout did not revoke view")
	}
	expiredRaw := strings.Repeat("a", 64)
	ticket := model.AdminViewTicket{TicketHash: cryptox.Hash(expiredRaw), AdminID: 1, UserID: f.tenant.ID, ExpiresAt: time.Now().UTC().Add(-time.Minute)}
	if err := f.app.DB.Create(&ticket).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.ConsumeAdminView(context.Background(), expiredRaw, "admin-view-device", "127.0.0.1"); err == nil {
		t.Fatal("expired ticket accepted")
	}
	var deviceCount int64
	f.app.DB.Model(&model.UserDevice{}).Count(&deviceCount)
	if deviceCount != 0 {
		t.Fatal("admin view consumed a user device slot")
	}
}
