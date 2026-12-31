package admin

import (
	"encoding/json"
	"testing"

	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/cryptox"
)

func TestApprovalPayloadDatabaseFormatting(t *testing.T) {
	original := model.JSON(`{"user_id":9007199254740993,"device_id":"web-old"}`)
	stored := model.JSON(`{"device_id": "web-old", "user_id": 9007199254740993}`)
	digest, err := approvalPayloadHash(original)
	if err != nil || !validApprovalPayload(stored, digest) {
		t.Fatalf("database formatting changed signature: %v", err)
	}
	if !validApprovalPayload(stored, cryptox.Hash(string(original))) {
		t.Fatal("existing web request cannot be verified after MySQL JSON formatting")
	}
	for _, changed := range []model.JSON{
		model.JSON(`{"device_id":"web-other","user_id":9007199254740993}`),
		model.JSON(`{"device_id":"web-old","user_id":9007199254740992}`),
		model.JSON(`{"device_id":"web-old","user_id":9007199254740993,"extra":true}`),
	} {
		if validApprovalPayload(changed, digest) || validApprovalPayload(changed, cryptox.Hash(string(original))) {
			t.Fatal("changed payload passed integrity validation")
		}
	}
}

func TestApproveExistingDeviceRequestAfterMySQLFormatting(t *testing.T) {
	f := newFixture(t)
	payload := model.JSON(`{"user_id":1,"device_id":"web-old"}`)
	r := data(t, f.request("/admin.api.approval/request", f.token1, map[string]any{"action": "tenant.remove_device", "payload": payload, "reason": "remove unused browser"}))
	var id uint64
	_ = json.Unmarshal(r["id"], &id)
	stored := model.JSON(`{"device_id": "web-old", "user_id": 1}`)
	if err := f.server.DB.Model(&Approval{}).Where("id = ?", id).Updates(map[string]any{"payload": stored, "payload_hash": cryptox.Hash(string(payload))}).Error; err != nil {
		t.Fatal(err)
	}
	if w := f.request("/admin.api.approval/approve", f.token1, map[string]any{"id": id, "approve": true}); w.Code != 409 {
		t.Fatal("self approval accepted")
	}
	data(t, f.request("/admin.api.approval/approve", f.token2, map[string]any{"id": id, "approve": true}))
	var row Approval
	f.server.DB.First(&row, id)
	if row.Status != "executed" {
		t.Fatal("legacy request was not executed")
	}
}
