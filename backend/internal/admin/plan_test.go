package admin

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
)

func planInput(code string) map[string]any {
	return map[string]any{
		"code": code, "name": "Original", "level": 1, "days": 30,
		"price": "19.90", "origin_price": "29.90", "join_wb": 1,
		"device_limit": 2, "listing_quota": 100, "sort": 5, "status": 1,
		"privileges": []string{"First benefit", "Second benefit"}, "reason": "test plan",
	}
}

func planByCode(t *testing.T, f *adminFixture, code string) model.VipPlan {
	t.Helper()
	var plan model.VipPlan
	if err := f.app.DB.Where("code = ?", code).Take(&plan).Error; err != nil {
		t.Fatal(err)
	}
	return plan
}

func planCodes(t *testing.T, f *adminFixture, code string) []model.VipCode {
	t.Helper()
	result := data(t, f.request("/admin.api.vip/generate_codes", f.token1, map[string]any{"plan_code": code, "count": 2, "valid_days": 30, "reason": "test"}))
	var codes []model.VipCode
	if err := json.Unmarshal(result["list"], &codes); err != nil || len(codes) != 2 {
		t.Fatalf("invalid codes: %v %s", err, result["list"])
	}
	return codes
}

func redeemPlanCode(t *testing.T, f *adminFixture, code string) {
	t.Helper()
	if err := f.app.DB.Transaction(func(tx *gorm.DB) error {
		_, err := f.app.RedeemVIP(tx, service.Principal{UserID: f.tenant.ID, ActorID: f.tenant.ID}, code)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPlanCanEditAllFieldsAndRenameReferences(t *testing.T) {
	f := newFixture(t)
	input := planInput("original")
	data(t, f.request("/admin.api.vip/save_plan", f.token1, input))
	plan := planByCode(t, f, "original")
	if !plan.OriginPrice.Equal(decimal.RequireFromString("29.90")) || plan.JoinWb != 1 || string(plan.Privileges) != `["First benefit","Second benefit"]` {
		t.Fatalf("new fields were not stored: %+v", plan)
	}
	codes := planCodes(t, f, plan.Code)
	redeemPlanCode(t, f, codes[0].Code)
	var before model.User
	if err := f.app.DB.First(&before, f.tenant.ID).Error; err != nil {
		t.Fatal(err)
	}
	updated := map[string]any{
		"id": plan.ID, "code": "renamed", "name": "Updated", "level": 2, "days": 45,
		"price": "9.50", "origin_price": 0, "join_wb": 0, "device_limit": 3,
		"listing_quota": 0, "sort": 0, "status": 0, "privileges": []string{}, "reason": "edit all fields",
	}
	data(t, f.request("/admin.api.vip/save_plan", f.token1, updated))
	plan = planByCode(t, f, "renamed")
	if plan.Name != "Updated" || plan.Level != 2 || plan.Days != 45 || !plan.Price.Equal(decimal.RequireFromString("9.50")) || !plan.OriginPrice.IsZero() || plan.JoinWb != 0 || plan.DeviceLimit != 3 || plan.ListingQuota != 0 || plan.Sort != 0 || plan.Status != 0 || string(plan.Privileges) != "[]" {
		t.Fatalf("not all fields can be edited/cleared: %+v", plan)
	}
	var codeCount, recordCount int64
	f.app.DB.Model(&model.VipCode{}).Where("plan_code = ?", "renamed").Count(&codeCount)
	f.app.DB.Model(&model.VipRedeemRecord{}).Where("plan_code = ?", "renamed").Count(&recordCount)
	if codeCount != 2 || recordCount != 1 {
		t.Fatalf("rename lost linked records: codes=%d records=%d", codeCount, recordCount)
	}
	var after model.User
	f.app.DB.First(&after, f.tenant.ID)
	if after.VipLevel != before.VipLevel || after.DailyListingQuota != before.DailyListingQuota || !after.VipExpireAt.Equal(*before.VipExpireAt) {
		t.Fatal("editing a plan altered an existing membership")
	}

	// A duplicate rename must roll back the plan and all reference changes.
	data(t, f.request("/admin.api.vip/save_plan", f.token1, planInput("occupied")))
	duplicate := maps.Clone(updated)
	duplicate["code"] = "occupied"
	if w := f.request("/admin.api.vip/save_plan", f.token1, duplicate); w.Code != 409 || !strings.Contains(w.Body.String(), "套餐编码已存在") {
		t.Fatalf("duplicate rename accepted or unclear: %d %s", w.Code, w.Body.String())
	}
	planByCode(t, f, "renamed")

	for _, invalid := range []struct {
		field string
		value any
	}{
		{"origin_price", -1}, {"origin_price", "1.001"}, {"join_wb", 2},
		{"privileges", map[string]any{"bad": true}}, {"privileges", []string{" "}},
		{"sort", int64(2147483648)}, {"level", 0}, {"code", " "},
	} {
		candidate := maps.Clone(updated)
		candidate[invalid.field] = invalid.value
		if w := f.request("/admin.api.vip/save_plan", f.token1, candidate); w.Code != 400 {
			t.Fatalf("invalid %s accepted: %d %s", invalid.field, w.Code, w.Body.String())
		}
	}
	updated["status"] = 1
	updated["privileges"] = []string{"Restored benefit"}
	data(t, f.request("/admin.api.vip/save_plan", f.token1, updated))
	// Older clients that omit privileges must preserve the saved benefits.
	delete(updated, "privileges")
	data(t, f.request("/admin.api.vip/save_plan", f.token1, updated))
	if string(planByCode(t, f, "renamed").Privileges) != `["Restored benefit"]` {
		t.Fatal("omitted privileges were erased")
	}
	redeemPlanCode(t, f, codes[1].Code)
	f.app.DB.First(&after, f.tenant.ID)
	if after.VipLevel != 2 || after.DailyListingQuota != 0 || !after.VipExpireAt.Equal(before.VipExpireAt.AddDate(0, 0, 45)) {
		t.Fatal("renamed activation code did not apply updated plan")
	}
}

func TestDeletePlanIsAuditedAndPreservesMembershipHistory(t *testing.T) {
	f := newFixture(t)
	data(t, f.request("/admin.api.vip/save_plan", f.token1, planInput("delete-me")))
	plan := planByCode(t, f, "delete-me")
	codes := planCodes(t, f, plan.Code)
	redeemPlanCode(t, f, codes[0].Code)
	var before model.User
	f.app.DB.First(&before, f.tenant.ID)
	request := map[string]any{"id": plan.ID, "reason": "retire plan"}
	path := "/admin.api.vip/delete_plan"
	if w := f.request(path, "", request); w.Code != 401 {
		t.Fatal("unauthenticated deletion accepted")
	}
	if w := f.request(path, f.token1, map[string]any{"id": plan.ID, "reason": " "}); w.Code != 400 {
		t.Fatal("delete without a reason accepted")
	}
	if err := f.server.DB.Model(&User{}).Where("username = ?", "operator2").Update("permissions", model.Encode([]string{"admin:config:read"})).Error; err != nil {
		t.Fatal(err)
	}
	if w := f.request(path, f.token2, request); w.Code != 403 {
		t.Fatal("read-only operator deleted plan")
	}
	// A failed deletion must not leave its activation codes disabled.
	if err := f.app.DB.Exec("CREATE TRIGGER fail_plan_delete BEFORE DELETE ON vip_plan BEGIN SELECT RAISE(ABORT, 'test failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	if w := f.request(path, f.token1, request); w.Code != 409 {
		t.Fatal("expected delete failure", w.Body.String())
	}
	var unused model.VipCode
	f.app.DB.First(&unused, codes[1].ID)
	if unused.Status != 0 {
		t.Fatal("failed deletion disabled an activation code")
	}
	planByCode(t, f, plan.Code)
	if err := f.app.DB.Exec("DROP TRIGGER fail_plan_delete").Error; err != nil {
		t.Fatal(err)
	}
	data(t, f.request(path, f.token1, request))
	var count int64
	f.app.DB.Model(&model.VipPlan{}).Where("id = ?", plan.ID).Count(&count)
	if count != 0 {
		t.Fatal("plan still exists")
	}
	f.app.DB.First(&unused, codes[1].ID)
	var used model.VipCode
	f.app.DB.First(&used, codes[0].ID)
	if unused.Status != 2 || used.Status != 1 {
		t.Fatalf("wrong activation code states: unused=%d used=%d", unused.Status, used.Status)
	}
	var after model.User
	f.app.DB.First(&after, f.tenant.ID)
	if after.VipLevel != before.VipLevel || after.DailyListingQuota != before.DailyListingQuota || !after.VipExpireAt.Equal(*before.VipExpireAt) {
		t.Fatal("deletion changed existing membership")
	}
	f.app.DB.Model(&model.VipRedeemRecord{}).Where("plan_code = ?", plan.Code).Count(&count)
	if count != 1 {
		t.Fatal("deletion removed membership history")
	}
	f.server.DB.Model(&Audit{}).Where("action = ? AND result = ?", "vip.plan.delete", "success").Count(&count)
	if count != 1 {
		t.Fatal("successful deletion was not audited")
	}
	f.app.DB.Model(&model.AuditLog{}).Where("action = ? AND result = ?", "vip.plan.delete", "success").Count(&count)
	if count != 1 {
		t.Fatal("business audit missing")
	}
	if w := f.request(path, f.token1, request); w.Code != 409 {
		t.Fatal("repeated deletion accepted")
	}
	if result := data(t, f.request("/admin.api.vip/plans", f.token1, nil)); string(result["list"]) != "[]" {
		t.Fatal("deleted plan still listed")
	}
}
