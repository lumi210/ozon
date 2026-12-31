package httpapi

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

// Browser-authenticated market data belongs to the importing ERP user. It must
// never enter the legacy, globally shared SelCategory table.
type marketScope struct {
	ID       uint64           `json:"id"`
	Name     string           `json:"name"`
	SyncedAt string           `json:"synced_at"`
	Rows     []map[string]any `json:"rows"`
}
type selectionMarket struct {
	Scopes    []marketScope          `json:"scopes,omitempty"`
	Company   string                 `json:"company"`
	DateFrom  string                 `json:"date_from"`
	DateTo    string                 `json:"date_to"`
	ScopeID   uint64                 `json:"scope_id"`
	ScopeName string                 `json:"scope_name"`
	SyncedAt  string                 `json:"synced_at"`
	Nodes     []selectionCatalogNode `json:"nodes"`
	Rows      []map[string]any       `json:"rows"`
}

func marketKey(user uint64) string { return fmt.Sprintf("selection_market_%d", user) }
func readSelectionMarket(db *gorm.DB, user uint64) (selectionMarket, error) {
	var row model.ConfigItem
	var result selectionMarket
	err := db.Where("`key` = ?", marketKey(user)).Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	err = service.Decode(row.Value, &result)
	return result, err
}
func (s *Server) selectionImportMarket(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	var input struct {
		Company   string                 `json:"company"`
		Period    string                 `json:"period"`
		DateFrom  string                 `json:"date_from"`
		DateTo    string                 `json:"date_to"`
		ScopeID   uint64                 `json:"scope_id"`
		ScopeName string                 `json:"scope_name"`
		HasMore   bool                   `json:"has_more"`
		Nodes     []selectionCatalogNode `json:"nodes"`
		Items     []map[string]any       `json:"items"`
	}
	if err := service.Decode(model.Encode(in), &input); err != nil {
		return nil, apperr.Bad("市场统计格式无效")
	}
	if len(input.Company) > 30 || input.Company == "" || strings.Trim(input.Company, "0123456789") != "" || input.Period != "28_days" || input.HasMore {
		return nil, apperr.Bad("市场统计来源或周期无效")
	}
	from, e1 := time.Parse("2006-01-02", input.DateFrom)
	to, e2 := time.Parse("2006-01-02", input.DateTo)
	if e1 != nil || e2 != nil || to.Sub(from) != 27*24*time.Hour || to.After(time.Now().Add(24*time.Hour)) || to.Before(time.Now().AddDate(-1, 0, 0)) {
		return nil, apperr.Bad("市场统计日期无效")
	}
	if len(input.Nodes) == 0 || len(input.Nodes) > 20000 || len(input.Items) == 0 || len(input.Items) > 20000 || len([]rune(input.ScopeName)) > 500 {
		return nil, apperr.Bad("市场统计数量无效")
	}
	nodes := map[uint64]selectionCatalogNode{}
	for _, n := range input.Nodes {
		if n.CategoryID == 0 || n.CategoryID > 1000000000000 || nodes[n.CategoryID].CategoryID != 0 || strings.TrimSpace(n.Name) == "" || len([]rune(n.Name)) > 500 {
			return nil, apperr.Bad("市场类目目录无效")
		}
		nodes[n.CategoryID] = n
	}
	for _, n := range input.Nodes {
		seen := map[uint64]bool{}
		id := n.CategoryID
		for id != 0 {
			if seen[id] || len(seen) > 3 {
				return nil, apperr.Bad("市场类目层级无效")
			}
			seen[id] = true
			parent, ok := nodes[id]
			if !ok {
				return nil, apperr.Bad("市场类目父级无效")
			}
			id = parent.ParentID
		}
	}
	if input.ScopeID != 0 && nodes[input.ScopeID].CategoryID == 0 {
		return nil, apperr.Bad("市场统计范围无效")
	}
	result := selectionMarket{Company: input.Company, DateFrom: input.DateFrom, DateTo: input.DateTo, ScopeID: input.ScopeID, ScopeName: input.ScopeName, SyncedAt: time.Now().UTC().Format(time.RFC3339), Nodes: input.Nodes, Rows: []map[string]any{}}
	fields := map[string]string{"metric_items": "sales", "metric_gmv": "sales_amount", "metric_gmv_growth": "gmv_growth", "metric_aiv": "avg_price", "metric_sellers": "total_sellers", "metric_brands": "total_brands", "metric_buyout": "buyout_rate", "metric_leader_share": "leader_rate"}
	seen := map[uint64]bool{}
	for _, item := range input.Items {
		id := service.Uint(item["key"])
		node, ok := nodes[id]
		if !ok || seen[id] {
			return nil, apperr.Bad("市场统计类目编号无效")
		}
		seen[id] = true
		if input.ScopeID != 0 {
			cursor := id
			for cursor != 0 && cursor != input.ScopeID {
				cursor = nodes[cursor].ParentID
			}
			if cursor == 0 {
				return nil, apperr.Bad("返回类目超出所选范围")
			}
		}
		row := map[string]any{"category_id": id, "parent_id": node.ParentID, "name": node.Name, "return_rate": nil, "brand_rate": nil, "fbs_rate": nil}
		for raw, key := range fields {
			row[key] = nil
			if item[raw] == nil {
				continue
			}
			num, err := strconv.ParseFloat(service.Str(item[raw]), 64)
			if err != nil || math.IsNaN(num) || math.IsInf(num, 0) || math.Abs(num) > 1e15 || key != "gmv_growth" && num < 0 || strings.HasSuffix(key, "rate") && num > 100 {
				return nil, apperr.Bad("市场统计指标无效")
			}
			if (key == "sales" || key == "total_sellers" || key == "total_brands") && math.Trunc(num) != num {
				return nil, apperr.Bad("市场统计计数无效")
			}
			row[key] = num
		}
		result.Rows = append(result.Rows, row)
	}
	incomingCount := len(result.Rows)
	err := db.Transaction(func(tx *gorm.DB) error {
		seed := model.ConfigItem{Key: marketKey(p.UserID), Value: model.Encode(map[string]any{}), UpdatedAt: service.Now()}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoNothing: true}).Create(&seed).Error; err != nil {
			return err
		}
		var saved model.ConfigItem
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("`key` = ?", seed.Key).Take(&saved).Error; err != nil {
			return err
		}
		var old selectionMarket
		if err := service.Decode(saved.Value, &old); err != nil {
			return err
		}
		if old.Company == result.Company && old.DateFrom == result.DateFrom && old.DateTo == result.DateTo {
			result.Scopes = marketScopes(old)
			mergedNodes := map[uint64]selectionCatalogNode{}
			for _, n := range old.Nodes {
				mergedNodes[n.CategoryID] = n
			}
			for _, n := range result.Nodes {
				mergedNodes[n.CategoryID] = n
			}
			result.Nodes = nil
			for _, n := range mergedNodes {
				result.Nodes = append(result.Nodes, n)
			}
			sort.Slice(result.Nodes, func(i, j int) bool { return result.Nodes[i].CategoryID < result.Nodes[j].CategoryID })
		}
		scope := marketScope{ID: result.ScopeID, Name: result.ScopeName, SyncedAt: result.SyncedAt, Rows: result.Rows}
		replaced := false
		for i := range result.Scopes {
			if result.Scopes[i].ID == scope.ID {
				result.Scopes[i] = scope
				replaced = true
			}
		}
		if !replaced {
			result.Scopes = append(result.Scopes, scope)
		}
		unique := map[uint64]map[string]any{}
		for _, sc := range result.Scopes {
			for _, r := range sc.Rows {
				unique[service.Uint(r["category_id"])] = r
			}
		}
		if len(unique) > 20000 || len(result.Nodes) > 20000 {
			return apperr.Bad("市场统计缓存数量超过上限")
		}
		result.Rows = nil
		for _, r := range unique {
			result.Rows = append(result.Rows, r)
		}
		return tx.Model(&model.ConfigItem{}).Where("`key` = ?", seed.Key).Updates(map[string]any{"value": model.Encode(result), "updated_at": service.Now(), "remark": "Ozon 近28天市场类目统计（用户隔离、按分类保存）"}).Error
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"count": incomingCount, "cached_count": len(result.Rows), "company": result.Company, "date_from": result.DateFrom, "date_to": result.DateTo, "scope_name": result.ScopeName}, nil
}
func marketScopes(m selectionMarket) []marketScope {
	if len(m.Scopes) > 0 {
		return m.Scopes
	}
	if len(m.Rows) == 0 {
		return nil
	}
	return []marketScope{{ID: m.ScopeID, Name: m.ScopeName, SyncedAt: m.SyncedAt, Rows: m.Rows}}
}

func marketMetadata(m selectionMarket) map[string]any {
	return map[string]any{"stat_date": m.DateTo, "dates": []string{m.DateTo}, "currency": "RUB", "source": "Ozon 卖家分析 · 公司 " + m.Company + " · 近28天 · " + m.DateFrom + " 至 " + m.DateTo + " · " + m.ScopeName + "（接口返回范围）", "catalog_synced_at": m.SyncedAt, "metrics_available": true, "market": true, "company": m.Company, "scope_count": len(marketScopes(m)), "date_from": m.DateFrom, "date_to": m.DateTo}
}
func marketLists(m selectionMarket, in Params) (any, error) {
	meta := marketMetadata(m)
	rows := []map[string]any{}
	nodes := map[uint64]selectionCatalogNode{}
	for _, n := range m.Nodes {
		nodes[n.CategoryID] = n
	}
	category := in.Uint("category_id")
	if category != 0 && nodes[category].CategoryID == 0 {
		return nil, apperr.Bad("市场类目编号无效")
	}
	fields := append(append([]string{}, categoryMetrics...), "buyout_rate", "name", "category_id")
	field := in.String("sort_field")
	if field == "" {
		field = "sales"
	}
	valid := false
	for _, f := range fields {
		valid = valid || f == field
	}
	direction := in.String("sort_order")
	if direction == "" {
		direction = "desc"
	}
	if !valid || (direction != "asc" && direction != "desc") {
		return nil, apperr.Bad("排序参数无效")
	}
	bounds := map[string][2]*float64{}
	for _, f := range fields {
		if f == "name" || f == "category_id" {
			continue
		}
		var b [2]*float64
		for j, suffix := range []string{"_min", "_max"} {
			raw := in.String(f + suffix)
			if raw != "" {
				n, err := strconv.ParseFloat(raw, 64)
				if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > 1e15 || f != "gmv_growth" && n < 0 {
					return nil, apperr.Bad("指标筛选数值无效")
				}
				b[j] = &n
			}
		}
		if b[0] != nil && b[1] != nil && *b[0] > *b[1] {
			return nil, apperr.Bad("最小值不能大于最大值")
		}
		bounds[f] = b
	}
	// Select a single saved view, so parent totals and child figures are never mixed.
	view := []map[string]any{}
	covered := false
	bestDepth := -1
	for _, sc := range marketScopes(m) {
		depth := 0
		cursor := category
		for cursor != sc.ID && cursor != 0 {
			cursor = nodes[cursor].ParentID
			depth++
		}
		if cursor != sc.ID {
			continue
		}
		if bestDepth >= 0 && depth >= bestDepth {
			continue
		}
		bestDepth = depth
		view = sc.Rows
		meta["source"] = "Ozon 卖家分析 · 公司 " + m.Company + " · 近28天 · " + m.DateFrom + " 至 " + m.DateTo + " · " + sc.Name + "（接口返回范围）"
		covered = sc.ID == category
	}
	// A leaf's own metric can be read from its parent's saved view.
	if !covered && category != 0 {
		leaf := true
		for _, n := range m.Nodes {
			if n.ParentID == category {
				leaf = false
				break
			}
		}
		if leaf {
			for _, row := range view {
				if service.Uint(row["category_id"]) == category {
					covered = true
				}
			}
		}
	}
	meta["scope_available"] = covered
	meta["category_id"] = category
	for _, row := range view {
		if keyword := in.String("keyword"); keyword != "" && !strings.Contains(strings.ToLower(service.Str(row["name"])), strings.ToLower(keyword)) {
			continue
		}
		if category != 0 {
			id := service.Uint(row["category_id"])
			for id != 0 && id != category {
				id = nodes[id].ParentID
			}
			if id == 0 {
				continue
			}
		}
		match := true
		for f, b := range bounds {
			if b[0] == nil && b[1] == nil {
				continue
			}
			n, err := strconv.ParseFloat(service.Str(row[f]), 64)
			if row[f] == nil || err != nil || b[0] != nil && n < *b[0] || b[1] != nil && n > *b[1] {
				match = false
				break
			}
		}
		if match {
			rows = append(rows, row)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i][field], rows[j][field]
		if a == nil {
			return false
		}
		if b == nil {
			return true
		}
		if field == "name" {
			if direction == "asc" {
				return service.Str(a) < service.Str(b)
			}
			return service.Str(a) > service.Str(b)
		}
		x, _ := strconv.ParseFloat(service.Str(a), 64)
		y, _ := strconv.ParseFloat(service.Str(b), 64)
		if direction == "asc" {
			return x < y
		}
		return x > y
	})
	page, size := in.Int("page", 1), in.Int("page_size", 20)
	if page < 1 || page > 10000 || size < 1 || size > 200 {
		return nil, apperr.Bad("分页参数无效")
	}
	total := len(rows)
	start := (page - 1) * size
	if start > total {
		start = total
	}
	end := start + size
	if end > total {
		end = total
	}
	meta["list"] = rows[start:end]
	meta["total"] = total
	meta["page"] = page
	meta["page_size"] = size
	return meta, nil
}

// Supplemental shares use the same company, reporting window and taxonomy as
// the base snapshot. No cross-period or self-shop figures enter market rows.
func (s *Server) selectionImportShares(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	var input struct {
		Company  string `json:"company"`
		DateFrom string `json:"date_from"`
		DateTo   string `json:"date_to"`
		Items    []struct {
			CategoryID uint64         `json:"category_id"`
			Source     map[string]any `json:"source"`
			Brand      map[string]any `json:"brand"`
		} `json:"items"`
	}
	if err := service.Decode(model.Encode(in), &input); err != nil || len(input.Items) != 1 {
		return nil, apperr.Bad("补充指标格式无效")
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		var saved model.ConfigItem
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("`key` = ?", marketKey(p.UserID)).Take(&saved).Error; err != nil {
			return err
		}
		var m selectionMarket
		if err := service.Decode(saved.Value, &m); err != nil {
			return err
		}
		if m.Company != input.Company || m.DateFrom != input.DateFrom || m.DateTo != input.DateTo {
			return apperr.Bad("市场统计公司或周期已变化，请重新同步")
		}
		item := input.Items[0]
		var base map[string]any
		for _, r := range m.Rows {
			if service.Uint(r["category_id"]) == item.CategoryID {
				base = r
				break
			}
		}
		if base == nil {
			return apperr.Bad("请先同步该类目的基础统计")
		}
		bucket := func(raw map[string]any, key string) (map[string]any, string) {
			if text := service.Str(raw["error"]); text != "" {
				return nil, "平台补充指标暂不可用"
			}
			var rows []map[string]any
			if err := service.Decode(model.Encode(raw["items"]), &rows); err != nil || len(rows) > 1 {
				return nil, "平台未返回该指标"
			}
			if len(rows) == 1 && service.Str(rows[0]["key"]) == key {
				return rows[0], ""
			}
			return nil, "平台未返回该指标；未按零值计算"
		}
		number := func(v any) (float64, bool) {
			n, e := strconv.ParseFloat(service.Str(v), 64)
			return n, e == nil && !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && n <= 1e15
		}
		updates := map[string]any{"shares_checked_at": time.Now().UTC().Format(time.RFC3339)}
		source, reason := bucket(item.Source, "fbs")
		if source != nil {
			n, ok := number(source["metric_category_share"])
			if !ok || n > 100 {
				return apperr.Bad("FBS 占比无效")
			}
			updates["fbs_rate"] = n
			updates["fbs_rate_source"] = "Ozon 销售模式 · 订购金额份额"
		} else {
			updates["fbs_rate_reason"] = reason
		}
		brand, reason := bucket(item.Brand, "0")
		if brand != nil {
			unbranded, ok := number(brand["metric_items"])
			total, valid := number(base["sales"])
			if !ok || math.Trunc(unbranded) != unbranded {
				return apperr.Bad("无品牌订购数量无效")
			}
			if valid && total > 0 && unbranded <= total {
				updates["brand_rate"] = math.Round((1-unbranded/total)*1000000) / 10000
				updates["brand_rate_source"] = "计算值：100% − 无品牌订购件数 / 类目总订购件数 × 100%"
			} else {
				updates["brand_rate_reason"] = "分组数据与基础统计尚未对齐，请重新同步后补充"
			}
		} else {
			updates["brand_rate_reason"] = reason
		}
		apply := func(row map[string]any) {
			if service.Uint(row["category_id"]) != item.CategoryID {
				return
			}
			for _, k := range []string{"fbs_rate_reason", "brand_rate_reason"} {
				delete(row, k)
			}
			for k, v := range updates {
				row[k] = v
			}
		}
		m.Scopes = marketScopes(m)
		for _, r := range m.Rows {
			apply(r)
		}
		for _, sc := range m.Scopes {
			for _, r := range sc.Rows {
				apply(r)
			}
		}
		return tx.Model(&model.ConfigItem{}).Where("`key` = ?", saved.Key).Update("value", model.Encode(m)).Error
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"count": 1}, nil
}
