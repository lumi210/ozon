package admin

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ozon-erp/backend/internal/httpapi"
	"ozon-erp/backend/internal/model"
)

func TestPortalFeedback(t *testing.T) {
	f := newFixture(t)
	portal, err := httpapi.New(f.app)
	if err != nil {
		t.Fatal(err)
	}
	submit := func(payload map[string]any, key string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest("POST", "/api.feedback/submit", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("X-Device-Id", "portal-test")
		w := httptest.NewRecorder()
		portal.Router.ServeHTTP(w, req)
		return w
	}
	first := map[string]any{"content": "  请支持按店铺筛选\n再导出订单。 ", "contact": " test@example.org "}
	for i := 0; i < 2; i++ {
		result := data(t, submit(first, "same-message"))
		if string(result["submitted"]) != "true" || result["contact"] != nil {
			t.Fatal("missing confirmation or exposed contact")
		}
	}
	data(t, submit(map[string]any{"content": "优化选品页面"}, "second-message"))
	for _, invalid := range []map[string]any{{"content": "  \n"}, {"content": strings.Repeat("字", 1001)}} {
		if w := submit(invalid, ""); w.Code != 400 {
			t.Fatalf("invalid submission: HTTP %d", w.Code)
		}
	}
	if w := submit(first, ""); w.Code != 429 {
		t.Fatalf("frequent submission: HTTP %d", w.Code)
	}
	const path = "/admin.api.feedback/lists"
	if w := f.request(path, "", nil); w.Code != 401 {
		t.Fatalf("anonymous read: HTTP %d", w.Code)
	}
	if err := f.server.DB.Model(&User{}).Where("username = ?", "operator2").Update("permissions", model.Encode([]string{"admin:config:read"})).Error; err != nil {
		t.Fatal(err)
	}
	if w := f.request(path, f.token2, nil); w.Code != 403 {
		t.Fatalf("unauthorized read: HTTP %d", w.Code)
	}
	latest := data(t, f.request(path+"?page_size=1", f.token1, nil))
	if string(latest["total"]) != "2" || !bytes.Contains(latest["list"], []byte("优化选品页面")) || bytes.Contains(latest["list"], []byte("test@example.org")) {
		t.Fatal("unexpected order, page size or duplicate feedback", string(latest["list"]))
	}
	for _, search := range []string{"导出订单", "example.org"} {
		filtered := data(t, f.request(path+"?keyword="+url.QueryEscape(search), f.token1, nil))
		var entries []model.PortalFeedback
		if err := json.Unmarshal(filtered["list"], &entries); err != nil || len(entries) != 1 || string(filtered["total"]) != "1" {
			t.Fatalf("unexpected result for %s: %s", search, filtered["list"])
		}
		if entries[0].Content != "请支持按店铺筛选\n再导出订单。" || entries[0].Contact != "test@example.org" || entries[0].CreatedAt.IsZero() {
			t.Fatalf("incomplete message: %+v", entries[0])
		}
	}
}
