package admin

import (
	"net"
	"net/http"
	"os"
	"ozon-erp/backend/internal/httpapi"
	"ozon-erp/backend/internal/model"
	"testing"
	"time"
)

// Opt-in UI fixture. All records live in t.TempDir, never backend/data.
func TestDistributorBrowserFixture(t *testing.T) {
	if os.Getenv("DISTRIBUTOR_BROWSER_FIXTURE") != "1" {
		t.Skip("manual browser fixture")
	}
	f := newFixture(t)
	f.app.Config.PublicURL = "http://127.0.0.1:18080"
	f.app.Config.Origins = []string{f.app.Config.PublicURL}
	level := model.DistributorLevel{Name: "金牌渠道", DiscountPercent: 80, Status: 1}
	if err := f.app.DB.Create(&level).Error; err != nil {
		t.Fatal(err)
	}
	d := model.Distributor{Name: "示例渠道", Code: "demo", LevelID: level.ID, Status: 1}
	if err := f.app.DB.Create(&d).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.app.DB.Create(&model.DistributorMember{UserID: f.tenant.ID, DistributorID: d.ID}).Error; err != nil {
		t.Fatal(err)
	}
	data(t, f.request("/admin.api.distributor/account", f.token1, map[string]any{"distributor_id": d.ID, "username": "demo-channel", "password": "demo-channel-password", "status": 1, "reason": "isolated UI fixture"}))
	app, err := httpapi.New(f.app)
	if err != nil {
		t.Fatal(err)
	}
	for addr, handler := range map[string]http.Handler{"127.0.0.1:18080": app.Router, "127.0.0.1:18081": f.server.Router} {
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
		t.Cleanup(func() { srv.Close() })
		go srv.Serve(listener)
	}
	t.Log("Isolated admin http://127.0.0.1:18081; app http://127.0.0.1:18080")
	<-time.NewTimer(10 * time.Minute).C
}
