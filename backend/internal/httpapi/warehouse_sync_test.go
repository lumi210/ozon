package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/platform/ozon"
)

func TestWarehouseV2TaskPaginationAndAtomicSnapshot(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "warehouses")
	other := f.shop(t, f.other.ID, "private")
	f.app.DB.Create(&model.ShopWarehouse{ShopID: shop.ID, WarehouseID: 9, Name: "stale"})
	f.app.DB.Create(&model.ShopWarehouse{ShopID: shop.ID, WarehouseID: 12, Name: "old", IsDefault: 1})
	f.app.DB.Create(&model.ShopWarehouse{ShopID: other.ID, WarehouseID: 99, Name: "private", IsDefault: 1})
	var mode atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/warehouse/list" {
			t.Errorf("obsolete or unexpected endpoint %s", r.URL.Path)
			http.Error(w, "obsolete", 400)
			return
		}
		var in struct {
			Limit  int    `json:"limit"`
			Cursor string `json:"cursor"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Limit != 200 {
			t.Error(in, err)
		}
		w.Header().Set("Content-Type", "application/json")
		if mode.Load() == 2 {
			fmt.Fprint(w, `{"warehouses":[],"has_next":false}`)
			return
		}
		if in.Cursor == "" {
			fmt.Fprint(w, `{"warehouses":[{"warehouse_id":11,"name":"FBS","is_rfbs":false}],"cursor":"next","has_next":"true"}`)
			return
		}
		if in.Cursor != "next" {
			t.Error(in.Cursor)
		}
		if mode.Load() == 1 {
			http.Error(w, `{"message":"permission denied"}`, 403)
			return
		}
		fmt.Fprint(w, `{"warehouses":[{"warehouse_id":12,"name":"OGL","is_rfbs":true}],"has_next":false}`)
	}))
	defer server.Close()
	f.app.Ozon = ozon.New(server.URL)
	run := func() model.AsyncTask {
		w := f.request(t, "POST", "/api.shop/sync_warehouse", map[string]any{"ids": []uint64{shop.ID}}, "")
		id := dataMap(t, w)["task_id"].(string)
		if err := f.app.RunTask(context.Background(), id); err != nil {
			t.Fatal(err)
		}
		var task model.AsyncTask
		f.app.DB.Where("task_id = ?", id).Take(&task)
		return task
	}
	if task := run(); task.Status != "success" {
		t.Fatal(task.Status)
	}
	var rows []model.ShopWarehouse
	f.app.DB.Where("shop_id = ?", shop.ID).Order("warehouse_id").Find(&rows)
	if len(rows) != 2 || rows[0].WarehouseID != 11 || rows[1].Name != "OGL" || rows[1].WarehouseType != "rfbs" || rows[1].IsDefault != 1 || rows[0].IsDefault != 0 {
		t.Fatal(rows)
	}
	mode.Store(1)
	if task := run(); task.Status != "failed" {
		t.Fatal(task.Status)
	}
	var count int64
	f.app.DB.Model(&model.ShopWarehouse{}).Where("shop_id = ?", shop.ID).Count(&count)
	if count != 2 {
		t.Fatal("partial response replaced snapshot", count)
	}
	mode.Store(2)
	if task := run(); task.Status != "success" {
		t.Fatal(task.Status)
	}
	f.app.DB.Model(&model.ShopWarehouse{}).Where("shop_id = ?", shop.ID).Count(&count)
	if count != 0 {
		t.Fatal("empty snapshot retained stale warehouses", count)
	}
	f.app.DB.Model(&model.ShopWarehouse{}).Where("shop_id = ?", other.ID).Count(&count)
	if count != 1 {
		t.Fatal("other tenant changed")
	}
}
