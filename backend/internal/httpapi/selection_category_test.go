package httpapi

import (
	"net/url"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"ozon-erp/backend/internal/model"
)

func TestCategorySnapshotFiltersAndHierarchy(t *testing.T) {
	f := setup(t)
	day := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	previous := day.AddDate(0, 0, -1)
	for _, row := range []model.SelCategory{
		{CategoryID: 1, Name: "汽车用品", StatDate: &day},
		{CategoryID: 2, ParentID: 1, Name: "汽车内饰", StatDate: &day},
		{CategoryID: 3, ParentID: 2, Name: "车内扶手", StatDate: &day, Sales: 100, AvgPrice: decimal.NewFromInt(200), GmvGrowth: decimal.NewFromInt(-9)},
		{CategoryID: 4, ParentID: 2, Name: "车内灯", StatDate: &day, Sales: 300, AvgPrice: decimal.NewFromInt(50), GmvGrowth: decimal.NewFromInt(5)},
		{CategoryID: 5, Name: "食品", StatDate: &day, Sales: 900},
		{CategoryID: 3, ParentID: 2, Name: "车内扶手旧数据", StatDate: &previous, Sales: 99999},
	} {
		if err := f.app.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	tree := dataMap(t, f.request(t, "GET", "/api.selection.category/tree", nil, ""))
	if tree["stat_date"] != "2026-11-26" || len(tree["list"].([]any)) != 5 {
		t.Fatal(tree)
	}
	query := func(params string) map[string]any {
		return dataMap(t, f.request(t, "GET", "/api.selection.category/lists?"+params, nil, ""))
	}
	data := query("category_id=2&sales_min=1&sort_field=sales&sort_order=desc&page_size=1")
	if data["total"].(float64) != 2 || data["list"].([]any)[0].(map[string]any)["category_id"].(float64) != 4 {
		t.Fatal(data)
	}
	data = query("category_id=1&sales_min=1&avg_price_min=100&gmv_growth_max=0")
	if data["total"].(float64) != 1 {
		t.Fatal(data)
	}
	data = query("category_id=3")
	if data["total"].(float64) != 1 || data["list"].([]any)[0].(map[string]any)["sales"].(float64) != 100 {
		t.Fatal(data)
	}
	data = query("stat_date=2026-11-25")
	if data["total"].(float64) != 1 {
		t.Fatal(data)
	}
	for _, bad := range []string{"sales_min=9&sales_max=1", "avg_price_min=-1", "sales_min=NaN", "sort_field=" + url.QueryEscape("sales DESC; DROP TABLE sel_category"), "sort_order=invalid", "category_id=999", "stat_date=invalid", "page_size=1000"} {
		if w := f.request(t, "GET", "/api.selection.category/lists?"+bad, nil, ""); w.Code == 200 {
			t.Fatal("invalid query accepted", bad, w.Body.String())
		}
	}
}
