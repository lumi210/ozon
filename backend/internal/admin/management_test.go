package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
)

func TestAuditedSaveCancellationRollsBackAndRecordsFailure(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/admin.api.vip/save_plan", nil).WithContext(ctx)
	c.Set("admin", User{ID: 1})
	err := f.server.audited(c, "vip.plan.save", "cancelled", map[string]any{}, func(tx *gorm.DB) error {
		deadline, ok := tx.Statement.Context.Deadline()
		if !ok || time.Until(deadline) > 15*time.Second {
			t.Fatal("mutation has no bounded deadline")
		}
		if err := tx.Create(&model.VipPlan{Code: "cancelled", Name: "Cancelled", Level: 1}).Error; err != nil {
			return err
		}
		cancel()
		return tx.Statement.Context.Err()
	})
	if err == nil || !strings.Contains(err.Error(), "核对结果") {
		t.Fatalf("unclear cancellation result: %v", err)
	}
	var count int64
	f.app.DB.Model(&model.VipPlan{}).Where("code = ?", "cancelled").Count(&count)
	if count != 0 {
		t.Fatal("cancelled save committed")
	}
	var audit Audit
	if err := f.server.DB.Where("target_id = ?", "cancelled").Take(&audit).Error; err != nil || audit.Result != "failed" {
		t.Fatalf("failure audit missing: %v, %+v", err, audit)
	}
}

func data(t *testing.T, w *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	if w.Code != 200 {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Data
}
func requestAndApprove(t *testing.T, f *adminFixture, action string, payload map[string]any) {
	t.Helper()
	r := data(t, f.request("/admin.api.approval/request", f.token1, map[string]any{"action": action, "payload": payload, "reason": "test change"}))
	var id uint64
	_ = json.Unmarshal(r["id"], &id)
	if w := f.request("/admin.api.approval/approve", f.token1, map[string]any{"id": id, "approve": true}); w.Code != 409 {
		t.Fatal("self approval accepted")
	}
	data(t, f.request("/admin.api.approval/approve", f.token2, map[string]any{"id": id, "approve": true}))
}

func TestAdminMembershipDevicesAndFreeze(t *testing.T) {
	f := newFixture(t)
	plan := map[string]any{"code": "monthly", "name": "月度会员", "days": 30, "price": "19.90", "device_limit": 3, "listing_quota": 200, "level": 1, "status": 1, "reason": "publish plan"}
	data(t, f.request("/admin.api.vip/save_plan", f.token1, plan))
	requestAndApprove(t, f, "tenant.membership", map[string]any{"user_id": f.tenant.ID, "plan_code": "monthly"})
	var user model.User
	f.app.DB.First(&user, f.tenant.ID)
	if user.VipLevel != 1 || user.DailyListingQuota != 200 || user.VipExpireAt == nil || user.VipExpireAt.Before(time.Now().Add(29*24*time.Hour)) {
		t.Fatal("membership not granted")
	}
	requestAndApprove(t, f, "tenant.profile", map[string]any{"user_id": f.tenant.ID, "nickname": "updated", "email": "test@example.com"})
	tokens, err := f.app.Login(context.Background(), f.tenant.Mobile, "test-password-999", "device-to-remove", "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	requestAndApprove(t, f, "tenant.remove_device", map[string]any{"user_id": f.tenant.ID, "device_id": "device-to-remove"})
	if _, err := f.app.Authenticate(context.Background(), tokens.AccessToken, "device-to-remove"); err == nil {
		t.Fatal("removed device session still valid")
	}
	requestAndApprove(t, f, "tenant.freeze", map[string]any{"user_id": f.tenant.ID})
	if _, err := f.app.Login(context.Background(), f.tenant.Mobile, "test-password-999", "another", "127.0.0.1", "test"); err == nil {
		t.Fatal("frozen user can log in")
	}
	requestAndApprove(t, f, "tenant.unfreeze", map[string]any{"user_id": f.tenant.ID})
	requestAndApprove(t, f, "tenant.membership_revoke", map[string]any{"user_id": f.tenant.ID})
	user = model.User{}
	f.app.DB.First(&user, f.tenant.ID)
	if user.Status != 1 || user.VipLevel != 0 || user.VipExpireAt != nil || user.DailyListingQuota != 0 {
		t.Fatal("unfreeze/revoke failed")
	}
	data(t, f.request("/admin.api.tenant/detail?id=1", f.token1, nil))
	if w := f.request("/admin.api.approval/request", f.token1, map[string]any{"action": "tenant.membership", "payload": map[string]any{"user_id": f.tenant.ID, "plan_code": "missing"}, "reason": "test"}); w.Code != 400 {
		t.Fatal("missing plan accepted")
	}
}

func TestAdminPlansCodesPermissionsAndPrivacy(t *testing.T) {
	f := newFixture(t)
	data(t, f.request("/admin.api.vip/save_plan", f.token1, map[string]any{"code": "disabled", "name": "disabled", "level": 2, "days": 30, "price": 0, "device_limit": 2, "listing_quota": 0, "status": 0, "reason": "disabled test"}))
	var disabled model.VipPlan
	f.app.DB.Where("code = ?", "disabled").Take(&disabled)
	if disabled.Status != 0 {
		t.Fatal("disabled plan became active")
	}
	data(t, f.request("/admin.api.vip/save_plan", f.token1, map[string]any{"code": "basic", "name": "Basic", "level": 1, "days": 7, "price": "9.90", "device_limit": 2, "listing_quota": 20, "status": 1, "reason": "test"}))
	r := data(t, f.request("/admin.api.vip/generate_codes", f.token1, map[string]any{"plan_code": "basic", "count": 2, "valid_days": 30, "reason": "test batch"}))
	var codes []model.VipCode
	_ = json.Unmarshal(r["list"], &codes)
	if len(codes) != 2 || len(codes[0].Code) != 24 {
		t.Fatal("bad generated codes")
	}
	data(t, f.request("/admin.api.vip/disable_code", f.token1, map[string]any{"id": codes[0].ID, "reason": "test stop"}))
	err := f.app.DB.Transaction(func(tx *gorm.DB) error {
		_, e := f.app.RedeemVIP(tx, service.Principal{UserID: f.tenant.ID, ActorID: f.tenant.ID}, codes[0].Code)
		return e
	})
	if err == nil {
		t.Fatal("disabled code redeemed")
	}
	err = f.app.DB.Transaction(func(tx *gorm.DB) error {
		_, e := f.app.RedeemVIP(tx, service.Principal{UserID: f.tenant.ID, ActorID: f.tenant.ID}, codes[1].Code)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	if w := f.request("/admin.api.vip/disable_code", f.token1, map[string]any{"id": codes[1].ID, "reason": "used code"}); w.Code != 409 {
		t.Fatal("used code disabled")
	}
	// Operator creation and its audit commit together, and never return secrets.
	w := f.request("/admin.api.operator/create", f.token1, map[string]any{"username": "operator3", "password": "test-admin-password"})
	data(t, w)
	if strings.Contains(w.Body.String(), "totp_secret") || strings.Contains(w.Body.String(), "password_hash") {
		t.Fatal("operator secrets leaked")
	}
	f.server.DB.Model(&User{}).Where("username = ?", "operator1").Update("permissions", model.Encode([]string{"admin:tenant:read"}))
	if w := f.request("/admin.api.vip/generate_codes", f.token1, map[string]any{"plan_code": "basic", "count": 1, "valid_days": 1, "reason": "unauthorized"}); w.Code != 403 {
		t.Fatal("permission bypass")
	}
	response := f.request("/admin.api.tenant/lists?keyword=1380000", f.token1, nil)
	data(t, response)
	if strings.Contains(response.Body.String(), "password_hash") {
		t.Fatal("user password hash leaked")
	}
	if w := f.request("/admin.api.dashboard/index", "", nil); w.Code != 401 {
		t.Fatal("unauthenticated dashboard")
	}
}

func TestAdminConsoleSetupAndOrigin(t *testing.T) {
	f := newFixture(t)
	// Remove fixture operators to exercise the first-use flow in an isolated DB.
	f.server.DB.Exec("DELETE FROM admin_session")
	f.server.DB.Exec("DELETE FROM admin_user")
	status := data(t, f.request("/admin.api.setup/status", "", nil))
	if string(status["enabled"]) != "true" || status["secret"] != nil {
		t.Fatal("setup should require only account and password")
	}
	data(t, f.request("/admin.api.setup/create", "", map[string]any{"username": "owner", "password": "strong-owner-password"}))
	if w := f.request("/admin.api.setup/create", "", map[string]any{"username": "attacker", "password": "strong-owner-password"}); w.Code != 403 {
		t.Fatal("setup reopened")
	}
	status = data(t, f.request("/admin.api.setup/status", "", nil))
	if string(status["enabled"]) != "false" || status["secret"] != nil {
		t.Fatal("setup secret exposed after creation")
	}
	for _, path := range []string{"/", "/login", "/admin/users"} {
		w := f.request(path, "", nil)
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "text/html") {
			t.Fatal("console route not served", path)
		}
	}
	if w := f.request("/not-a-route", "", nil); w.Code != 404 {
		t.Fatal("unknown route swallowed")
	}
	req := httptest.NewRequest("POST", "/admin.api.auth/login", bytes.NewBufferString(`{}`))
	req.RemoteAddr = "127.0.0.1:1000"
	req.Header.Set("Origin", "https://untrusted.example")
	w := httptest.NewRecorder()
	f.server.Router.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal("cross-origin mutation accepted")
	}
	f.app.Config.Env = "production"
	f.server.DB.Exec("DELETE FROM admin_user")
	status = data(t, f.request("/admin.api.setup/status", "", nil))
	if string(status["enabled"]) != "false" {
		t.Fatal("production browser setup enabled")
	}
}

func TestMembershipApprovalRejectsChangedPlan(t *testing.T) {
	f := newFixture(t)
	data(t, f.request("/admin.api.vip/save_plan", f.token1, map[string]any{"code": "snapshot", "name": "Snapshot", "level": 1, "days": 30, "price": 0, "device_limit": 2, "listing_quota": 100, "status": 1, "reason": "test"}))
	r := data(t, f.request("/admin.api.approval/request", f.token1, map[string]any{"action": "tenant.membership", "payload": map[string]any{"user_id": f.tenant.ID, "plan_code": "snapshot"}, "reason": "test"}))
	var id uint64
	_ = json.Unmarshal(r["id"], &id)
	f.app.DB.Model(&model.VipPlan{}).Where("code = ?", "snapshot").Update("days", 10)
	w := f.request("/admin.api.approval/approve", f.token2, map[string]any{"id": id, "approve": true})
	if w.Code != 409 || !strings.Contains(w.Body.String(), "套餐权益已变化") {
		t.Fatal("changed plan was silently granted", w.Body.String())
	}
	var user model.User
	f.app.DB.First(&user, f.tenant.ID)
	if user.VipLevel != 0 {
		t.Fatal("failed approval granted membership")
	}
}
