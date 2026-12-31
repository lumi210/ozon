package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"ozon-erp/backend/internal/config"
	"ozon-erp/backend/internal/database"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
)

type adminFixture struct {
	server         *Server
	app            *service.App
	tenant         *model.User
	token1, token2 string
}

func newFixture(t *testing.T) *adminFixture {
	t.Helper()
	dir := t.TempDir()
	c := config.Config{Env: "local", Driver: "sqlite", DSN: filepath.Join(dir, "app.db"), JWTSecret: bytes.Repeat([]byte{1}, 32), EncryptionKey: bytes.Repeat([]byte{2}, 32), AdminCIDRs: []string{"127.0.0.1/32"}}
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
	user, err := app.CreateUser(db, "13800009999", "test-password-999", "tenant")
	if err != nil {
		t.Fatal(err)
	}
	c.DSN = filepath.Join(dir, "admin.db")
	adminDB, err := database.Open(c)
	if err != nil {
		t.Fatal(err)
	}
	adminSQL, _ := adminDB.DB()
	t.Cleanup(func() { adminSQL.Close() })
	if err := adminDB.AutoMigrate(Models()...); err != nil {
		t.Fatal(err)
	}
	server, err := New(app, adminDB, bytes.Repeat([]byte{3}, 32))
	if err != nil {
		t.Fatal(err)
	}
	f := &adminFixture{server: server, app: app, tenant: user}
	for i, name := range []string{"operator1", "operator2"} {
		_, _, err := CreateUser(app, adminDB, name, "a-strong-admin-password", "")
		if err != nil {
			t.Fatal(err)
		}
		response := f.request("/admin.api.auth/login", "", map[string]any{"username": name, "password": "a-strong-admin-password"})
		if response.Code != 200 {
			t.Fatal(response.Body.String())
		}
		var output struct {
			Data struct {
				Token string `json:"access_token"`
			} `json:"data"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &output); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			f.token1 = output.Data.Token
		} else {
			f.token2 = output.Data.Token
		}
	}
	return f
}
func TestPasswordLoginAndLockout(t *testing.T) {
	f := newFixture(t)
	credentials := map[string]any{"username": "operator1", "password": "a-strong-admin-password"}
	// Existing enrolled accounts can log in repeatedly without a code, including
	// when an old client still sends an obsolete TOTP field.
	credentials["totp"] = "invalid-unused-code"
	if w := f.request("/admin.api.auth/login", "", credentials); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	credentials["password"] = "wrong-password"
	for i := 0; i < 5; i++ {
		if w := f.request("/admin.api.auth/login", "", credentials); w.Code != 401 {
			t.Fatal("invalid password accepted", w.Body.String())
		}
	}
	credentials["password"] = "a-strong-admin-password"
	if w := f.request("/admin.api.auth/login", "", credentials); w.Code != 401 {
		t.Fatal("locked account accepted")
	}
	past := time.Now().UTC().Add(-time.Minute)
	f.server.DB.Model(&User{}).Where("username = ?", "operator1").Update("locked_until", past)
	if w := f.request("/admin.api.auth/login", "", credentials); w.Code != 200 {
		t.Fatal("expired lock still blocks login", w.Body.String())
	}
	f.server.DB.Model(&User{}).Where("username = ?", "operator1").Update("status", 0)
	if w := f.request("/admin.api.auth/login", "", credentials); w.Code != 401 {
		t.Fatal("disabled account accepted")
	}
}
func (f *adminFixture) request(path, token string, body any) *httptest.ResponseRecorder {
	method := "POST"
	if body == nil {
		method = "GET"
	}
	encoded, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(encoded))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token)
	r.RemoteAddr = "127.0.0.1:1234"
	w := httptest.NewRecorder()
	f.server.Router.ServeHTTP(w, r)
	return w
}
func TestTOTPAndNetworkIsolation(t *testing.T) {
	// RFC 6238 SHA-1 vector (8-digit result 94287082 reduced to six digits).
	code, err := TOTP("GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 59/30)
	if err != nil || code != "287082" {
		t.Fatalf("RFC vector: %s %v", code, err)
	}
	f := newFixture(t)
	if _, err := New(f.app, f.server.DB, f.app.Config.JWTSecret); err == nil {
		t.Fatal("shared JWT key accepted")
	}
	tokens, err := f.app.Login(context.Background(), f.tenant.Mobile, "test-password-999", "device", "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	if response := f.request("/admin.api.auth/info", tokens.AccessToken, nil); response.Code != 401 {
		t.Fatal("app token accepted by admin")
	}
	if _, err := f.app.Authenticate(context.Background(), f.token1, "device"); err == nil {
		t.Fatal("admin token accepted by app")
	}
	r := httptest.NewRequest("GET", "/healthz", nil)
	r.RemoteAddr = "192.0.2.10:1234"
	w := httptest.NewRecorder()
	f.server.Router.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("network restriction bypassed")
	}
}
func TestDualApprovalAndCommandIdempotency(t *testing.T) {
	f := newFixture(t)
	payload := map[string]any{"user_id": f.tenant.ID, "amount": 100, "reason": "test adjustment"}
	response := f.request("/admin.api.approval/request", f.token1, map[string]any{"action": "finance.bean_adjust", "payload": payload, "reason": "test"})
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	var output struct {
		Data Approval `json:"data"`
	}
	_ = json.Unmarshal(response.Body.Bytes(), &output)
	id := output.Data.ID
	if w := f.request("/admin.api.approval/approve", f.token1, map[string]any{"id": id, "approve": true}); w.Code != 409 {
		t.Fatal("self approval accepted")
	}
	if w := f.request("/admin.api.approval/approve", f.token2, map[string]any{"id": id, "approve": true}); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := f.request("/admin.api.approval/approve", f.token2, map[string]any{"id": id, "approve": true}); w.Code != 409 {
		t.Fatal("approval replay accepted")
	}
	// Simulate the admin database commit failing after the business command commits.
	var approval Approval
	f.server.DB.First(&approval, id)
	if err := f.app.AdminExecute(context.Background(), "approval:1", approval.Action, approval.Payload, 2); err != nil {
		t.Fatal(err)
	}
	var tenant model.User
	f.app.DB.First(&tenant, f.tenant.ID)
	if tenant.Bean != 100 {
		t.Fatalf("duplicate financial command: %d", tenant.Bean)
	}
	var count int64
	f.app.DB.Model(&model.ScoreLog{}).Count(&count)
	if count != 1 {
		t.Fatal("duplicate ledger")
	}
	if err := f.app.AdminExecute(context.Background(), "bad-negative", "finance.bean_adjust", model.Encode(map[string]any{"user_id": f.tenant.ID, "amount": -101}), 2); err == nil {
		t.Fatal("negative balance accepted")
	}
	f.app.DB.First(&tenant, f.tenant.ID)
	if tenant.Bean != 100 {
		t.Fatal("failed adjustment changed balance")
	}
}
func TestConfigCompareAndSwap(t *testing.T) {
	f := newFixture(t)
	body := map[string]any{"key": "ai_fees", "value": map[string]int{"translate": 2}, "expected_version": 0, "reason": "set fees"}
	if w := f.request("/admin.api.config/save", f.token1, body); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := f.request("/admin.api.config/save", f.token2, body); w.Code != 409 {
		t.Fatal("stale config version accepted")
	}
	var count int64
	f.server.DB.Model(&ConfigRevision{}).Count(&count)
	if count != 1 {
		t.Fatal("configuration revision missing")
	}
}
