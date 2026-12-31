package httpapi

import (
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

// Category comparisons use one dated snapshot, never a mixture of periods.
func categorySnapshot(db *gorm.DB, in Params) (string, []string, error) {
	dates := []string{}
	if err := db.Model(&model.SelCategory{}).Where("stat_date IS NOT NULL").Distinct("DATE(stat_date)").Order("DATE(stat_date) DESC").Limit(366).Pluck("DATE(stat_date)", &dates).Error; err != nil {
		return "", nil, err
	}
	date := in.String("stat_date")
	if date == "" && len(dates) > 0 {
		date = dates[0]
	}
	if date != "" {
		if len(date) != 10 {
			return "", nil, apperr.Bad("统计日期格式无效")
		}
		if _, err := parseInputTime(date); err != nil {
			return "", nil, err
		}
	}
	return date, dates, nil
}

func categoryRows(db *gorm.DB, date string) *gorm.DB {
	q := db.Model(&model.SelCategory{})
	if date == "" {
		return q.Where("1 = 0")
	}
	return q.Where("stat_date >= ? AND stat_date < ?", date, nextCategoryDate(date))
}

func nextCategoryDate(date string) string {
	t, _ := time.Parse("2006-01-02", date)
	// Only the calendar day is used by both SQL DATE() and the range predicate.
	return t.AddDate(0, 0, 1).Format("2006-01-02")
}

func (s *Server) selectionCategoryTree(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	market, marketErr := readSelectionMarket(db, p.UserID)
	if marketErr != nil {
		return nil, marketErr
	}
	if len(market.Rows) > 0 {
		meta := marketMetadata(market)
		meta["list"] = market.Nodes
		return meta, nil
	}
	date, dates, err := categorySnapshot(db, in)
	if err != nil {
		return nil, err
	}
	rows := []model.SelCategory{}
	if err := categoryRows(db, date).Select("category_id,parent_id,name").Order("name, category_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		catalog, err := readSelectionCatalog(db, p.UserID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"list": catalog.Nodes, "stat_date": date, "dates": dates, "currency": "RUB", "source": "Ozon 官方类目目录（不含市场指标）", "catalog_synced_at": catalog.SyncedAt, "catalog_shop_id": catalog.ShopID, "metrics_available": false}, nil
	}
	return map[string]any{"list": rows, "stat_date": date, "dates": dates, "currency": "RUB", "source": "已同步的类目统计快照", "metrics_available": true}, nil
}

var categoryMetrics = []string{"sales", "sales_amount", "gmv_growth", "avg_price", "total_sellers", "total_brands", "brand_rate", "fbs_rate", "return_rate", "leader_rate"}

func (s *Server) selectionCategories(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	market, marketErr := readSelectionMarket(db, p.UserID)
	if marketErr != nil {
		return nil, marketErr
	}
	if len(market.Rows) > 0 {
		return marketLists(market, in)
	}
	date, _, err := categorySnapshot(db, in)
	if err != nil {
		return nil, err
	}
	if date == "" {
		return map[string]any{"list": []any{}, "total": 0, "stat_date": "", "currency": "RUB", "metrics_available": false}, nil
	}
	q := categoryRows(db, date)
	if keyword := strings.TrimSpace(in.String("keyword")); keyword != "" {
		q = q.Where("name LIKE ?", "%"+escapeLike(keyword)+"%")
	}
	if raw := in.String("category_id"); raw != "" {
		id := in.Uint("category_id")
		if id == 0 {
			return nil, apperr.Bad("类目编号无效")
		}
		// Descendant filtering is bounded by the current snapshot and handles cycles.
		var nodes []model.SelCategory
		if err := categoryRows(db, date).Select("category_id,parent_id").Find(&nodes).Error; err != nil {
			return nil, err
		}
		children := map[uint64][]uint64{}
		found := false
		for _, node := range nodes {
			children[node.ParentID] = append(children[node.ParentID], node.CategoryID)
			found = found || node.CategoryID == id
		}
		if !found {
			return nil, apperr.Bad("当前统计日期没有该类目")
		}
		ids, seen := []uint64{id}, map[uint64]bool{id: true}
		for i := 0; i < len(ids); i++ {
			for _, child := range children[ids[i]] {
				if !seen[child] {
					seen[child] = true
					ids = append(ids, child)
				}
			}
		}
		// Compare child categories when drilling down; a leaf displays itself.
		if len(ids) > 1 {
			ids = ids[1:]
		}
		q = q.Where("category_id IN ?", ids)
	}
	for _, field := range categoryMetrics {
		var bounds [2]*decimal.Decimal
		for i, suffix := range []string{"_min", "_max"} {
			raw := strings.TrimSpace(in.String(field + suffix))
			if raw == "" {
				continue
			}
			value, err := decimal.NewFromString(raw)
			if len(raw) > 30 || err != nil || value.Abs().GreaterThan(decimal.NewFromInt(1000000000000000)) || (field != "gmv_growth" && value.IsNegative()) {
				return nil, apperr.Bad("指标筛选数值无效")
			}
			bounds[i] = &value
			operator := ">="
			if i == 1 {
				operator = "<="
			}
			q = q.Where(field+" "+operator+" ?", value)
		}
		if bounds[0] != nil && bounds[1] != nil && bounds[0].GreaterThan(*bounds[1]) {
			return nil, apperr.Bad("最小值不能大于最大值")
		}
	}
	field, direction := in.String("sort_field"), strings.ToLower(in.String("sort_order"))
	if field == "" {
		field = "sales"
	}
	if direction == "" {
		direction = "desc"
	}
	allowed := append(append([]string{}, categoryMetrics...), "name", "category_id")
	sort.Strings(allowed)
	if i := sort.SearchStrings(allowed, field); i == len(allowed) || allowed[i] != field {
		return nil, apperr.Bad("排序指标无效")
	}
	if direction != "asc" && direction != "desc" {
		return nil, apperr.Bad("排序方向无效")
	}
	page, size := in.Int("page", 1), in.Int("page_size", 20)
	if page < 1 || page > 10000 || size < 1 || size > 200 {
		return nil, apperr.Bad("分页参数无效")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}
	rows := []model.SelCategory{}
	if err := q.Order(field + " " + direction + ", category_id ASC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, err
	}
	return map[string]any{"list": rows, "total": total, "page": page, "page_size": size, "stat_date": date, "currency": "RUB"}, nil
}
