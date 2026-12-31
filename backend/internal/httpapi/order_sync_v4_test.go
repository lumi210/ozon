package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/platform/ozon"
)

func TestOrderSyncV4AndDashboard(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "orders-v4")
	day := time.Now().UTC().AddDate(0, 0, -12)
	calls := 0
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v4/posting/fbs/list" {
			t.Errorf("obsolete endpoint: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		var in struct {
			Cursor string                        `json:"cursor"`
			Sort   string                        `json:"sort_dir"`
			Limit  int                           `json:"limit"`
			Filter struct{ Since, To time.Time } `json:"filter"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		if in.Sort != "ASC" || in.Limit != 100 || in.Filter.To.Sub(in.Filter.Since) != 90*24*time.Hour {
			t.Errorf("invalid request: %+v", in)
		}
		calls++
		w.Header().Set("Content-Type", "application/json")
		if in.Cursor == "" {
			fmt.Fprintf(w, `{"postings":[{"posting_number":"one","in_process_at":%q,"status":"delivered","products":[{"sku":123,"offer_id":"A","name":"A","quantity":2,"price":{"amount":"12.50","currency":"CNY"}}]}],"has_next":true,"cursor":"next"}`, day.Format(time.RFC3339))
		} else if in.Cursor == "next" {
			fmt.Fprintf(w, `{"postings":[{"posting_number":"two","created_at":%q,"status":"awaiting_packaging","products":[{"sku":456,"offer_id":"B","quantity":1,"price":"15","currency_code":"CNY"}]}],"has_next":false}`, day.Format(time.RFC3339))
		} else {
			t.Errorf("unexpected cursor %q", in.Cursor)
		}
	}))
	defer mock.Close()
	f.app.Ozon = ozon.New(mock.URL)
	for i := 0; i < 2; i++ {
		w := f.request(t, "POST", "/api.order.ozon/sync_shop_order", map[string]any{"shop_ids": []uint64{shop.ID}}, "")
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		id := dataMap(t, w)["task_id"].(string)
		if err := f.app.RunTask(context.Background(), id); err != nil {
			t.Fatal(err)
		}
		status := f.request(t, "GET", "/api.async_task/batch_status?task_id="+id, nil, "")
		if dataMap(t, status)["status"] != "success" {
			t.Fatal(status.Body.String())
		}
	}
	var orders []model.Order
	f.app.DB.Where("shop_id = ?", shop.ID).Find(&orders)
	if len(orders) != 2 || calls != 4 {
		t.Fatalf("resync duplicated orders or skipped pages: %d/%d", len(orders), calls)
	}
	for _, order := range orders {
		if order.InProcessAt == nil || order.InProcessAt.Format("2006-01-02") != day.Format("2006-01-02") {
			t.Fatalf("lost order date: %+v", order)
		}
	}
	// A different tenant must not contribute to the authenticated dashboard.
	foreign := f.shop(t, f.other.ID, "foreign-orders")
	f.app.DB.Create(&model.Order{UserID: f.other.ID, ShopID: foreign.ID, PostingNumber: "foreign", Currency: "CNY"})
	response := f.request(t, "GET", "/api.dashboard/index", nil, "")
	rows := dataMap(t, response)["currencies"].([]any)
	row := rows[0].(map[string]any)
	if len(rows) != 1 || row["orders"] != float64(2) || row["revenue"] != float64(40) {
		t.Fatal(response.Body.String())
	}
	trends := f.request(t, "GET", "/api.datascreen/trends?days=30", nil, "")
	var result struct {
		Data []struct {
			Date   string
			Orders int
		}
	}
	if err := json.Unmarshal(trends.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Data) != 1 || result.Data[0].Date != day.Format("2006-01-02") || result.Data[0].Orders != 2 {
		t.Fatal(trends.Body.String())
	}
}

func TestOrderSyncRejectsInvalidRangeAndIncompletePages(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "invalid-orders")
	for _, params := range []map[string]any{{"since": "invalid"}, {"since": "2020-01-01T00:00:00Z", "to": "2026-01-01T00:00:00Z"}} {
		params["shop_ids"] = []uint64{shop.ID}
		if w := f.request(t, "POST", "/api.order.ozon/sync_shop_order", params, ""); w.Code == 200 {
			t.Fatal("invalid date accepted")
		}
	}
	for _, body := range []string{`{}`, `{"postings":[{"posting_number":"one"}],"has_next":true,"cursor":"same"}`} {
		mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, body)
		}))
		f.app.Ozon = ozon.New(mock.URL)
		w := f.request(t, "POST", "/api.order.ozon/sync_shop_order", map[string]any{"shop_ids": []uint64{shop.ID}}, "")
		id := dataMap(t, w)["task_id"].(string)
		if err := f.app.RunTask(context.Background(), id); err != nil {
			t.Fatal(err)
		}
		status := f.request(t, "GET", "/api.async_task/batch_status?task_id="+id, nil, "")
		if dataMap(t, status)["status"] != "failed" {
			t.Fatal(status.Body.String())
		}
		mock.Close()
	}
}
