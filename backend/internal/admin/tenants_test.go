package admin

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/cryptox"
)

func newTenantInput() map[string]any {
	return map[string]any{"mobile": "13800138000", "password": "new-user-password", "nickname": "New seller", "email": "seller@example.com", "reason": "Create customer account"}
}

func TestCreateTenantAndLogin(t *testing.T) {
	f := newFixture(t)
	input := newTenantInput()
	input["mobile"], input["nickname"], input["email"] = " 13800138000 ", " New seller ", " seller@example.com "
	// Creation must not accept membership or balance grants from extra fields.
	input["vip_level"], input["bean"], input["status"] = 10, 1000000, 0
	w := f.request("/admin.api.tenant/create", f.token1, input)
	result := data(t, w)
	if strings.Contains(w.Body.String(), input["password"].(string)) || result["password"] != nil || result["password_hash"] != nil {
		t.Fatal("creation response exposed credentials")
	}
	var id uint64
	if err := json.Unmarshal(result["id"], &id); err != nil || id == 0 {
		t.Fatal("missing created user ID")
	}
	var user model.User
	if err := f.app.DB.First(&user, id).Error; err != nil {
		t.Fatal(err)
	}
	if user.Mobile != "13800138000" || user.Nickname != "New seller" || user.Email != "seller@example.com" || user.Status != 1 || user.VipLevel != 0 || user.VipExpireAt != nil || user.Bean != 0 || user.DailyListingQuota != 0 || user.InviteCode == "" {
		t.Fatal("created user fields or defaults are incorrect")
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input["password"].(string))) != nil {
		t.Fatal("password was not hashed correctly")
	}
	if _, err := f.app.Login(context.Background(), user.Mobile, input["password"].(string), "new-user-device", "127.0.0.1", "test"); err != nil {
		t.Fatal("new user cannot log in", err)
	}
	if _, err := f.app.Login(context.Background(), user.Mobile, "wrong-password", "new-user-device", "127.0.0.1", "test"); err == nil {
		t.Fatal("incorrect password accepted")
	}
	listed := data(t, f.request("/admin.api.tenant/lists?keyword=13800138000", f.token1, nil))
	if string(listed["total"]) != "1" {
		t.Fatal("created user missing from management list")
	}
	var audit Audit
	if err := f.server.DB.Where("action = ? AND target_id = ?", "tenant.create", user.Mobile).Take(&audit).Error; err != nil || audit.Result != "success" {
		t.Fatal("admin creation audit missing")
	}
	expected := cryptox.Hash(string(model.Encode(map[string]any{"mobile": user.Mobile, "nickname": user.Nickname, "email": user.Email, "reason": input["reason"]})))
	var businessAudit model.AuditLog
	if err := f.app.DB.Where("action = ? AND target_id = ?", "tenant.create", user.Mobile).Take(&businessAudit).Error; err != nil || audit.RequestHash != expected || businessAudit.ReqDigest != expected {
		t.Fatal("audit must contain only the sanitized creation payload digest")
	}
	if w := f.request("/admin.api.tenant/create", f.token1, input); w.Code != 409 || !strings.Contains(w.Body.String(), "该手机号已注册") {
		t.Fatal("duplicate mobile was not rejected")
	}
	minimal := newTenantInput()
	minimal["mobile"], minimal["nickname"], minimal["email"] = "13800138001", "", ""
	created := data(t, f.request("/admin.api.tenant/create", f.token1, minimal))
	if string(created["nickname"]) != `"卖家8001"` {
		t.Fatal("blank nickname should get the usual seller default")
	}
}

func TestCreateTenantValidationAndPermission(t *testing.T) {
	f := newFixture(t)
	path, input := "/admin.api.tenant/create", newTenantInput()
	if w := f.request(path, "", input); w.Code != 401 {
		t.Fatal("unauthenticated creation accepted")
	}
	if err := f.server.DB.Model(&User{}).Where("username = ?", "operator2").Update("permissions", model.Encode([]string{"admin:tenant:read"})).Error; err != nil {
		t.Fatal(err)
	}
	if w := f.request(path, f.token2, input); w.Code != 403 {
		t.Fatal("read-only operator created a user")
	}
	for _, invalid := range []struct {
		field string
		value any
	}{
		{"mobile", "invalid-number"}, {"mobile", "1234567"}, {"mobile", "+12345678901234567890"},
		{"password", "short"}, {"password", strings.Repeat("a", 73)}, {"password", strings.Repeat("字", 25)},
		{"nickname", strings.Repeat("名", 21)}, {"email", "bad-email"}, {"email", "Name <seller@example.com>"},
		{"email", strings.Repeat("a", 121)}, {"reason", " "}, {"reason", strings.Repeat("a", 501)},
	} {
		candidate := maps.Clone(input)
		candidate[invalid.field] = invalid.value
		if w := f.request(path, f.token1, candidate); w.Code != 400 {
			t.Fatalf("invalid %s returned status %d", invalid.field, w.Code)
		}
	}
	var count int64
	f.app.DB.Model(&model.User{}).Count(&count)
	if count != 1 {
		t.Fatal("rejected creation changed user records")
	}
}

func TestCreateTenantRollsBackWhenBusinessAuditFails(t *testing.T) {
	f := newFixture(t)
	if err := f.app.DB.Exec("CREATE TRIGGER fail_tenant_audit BEFORE INSERT ON audit_log WHEN NEW.action = 'tenant.create' BEGIN SELECT RAISE(ABORT, 'test failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	w := f.request("/admin.api.tenant/create", f.token1, newTenantInput())
	if w.Code != 500 {
		t.Fatal("expected creation failure")
	}
	var count int64
	f.app.DB.Model(&model.User{}).Where("mobile = ?", "13800138000").Count(&count)
	if count != 0 {
		t.Fatal("unaudited creation committed")
	}
	var audit Audit
	if err := f.server.DB.Where("action = ?", "tenant.create").Take(&audit).Error; err != nil || audit.Result != "failed" {
		t.Fatal("failed creation audit missing")
	}
}
