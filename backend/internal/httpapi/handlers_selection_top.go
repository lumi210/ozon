package httpapi

import (
	"fmt"
	"math"
	"net/url"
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

// Browser analytics snapshots are private to the ERP account and company.
type selectionTopSnapshot struct {
	Company       string                            `json:"company"`
	SyncedAt      string                            `json:"synced_at"`
	Complete      bool                              `json:"complete"`
	NextOffset    int                               `json:"next_offset"`
	Rows          []map[string]any                  `json:"rows"`
	DataVersion   int                               `json:"data_version"`
	Scope         string                            `json:"scope"`
	ImportMode    string                            `json:"import_mode"`
	BatchEnded    bool                              `json:"batch_ended"`
	BatchSKUs     []string                          `json:"batch_skus,omitempty"`
	CappedScopes  []string                          `json:"capped_scopes,omitempty"`
	Scopes        []string                          `json:"scopes,omitempty"`
	ScopeProgress map[string]selectionScopeProgress `json:"scope_progress,omitempty"`
}

type selectionScopeProgress struct {
	NextOffset int  `json:"next_offset"`
	Finished   bool `json:"finished"`
	Limited    bool `json:"limited"`
}

func topScopeProgress(saved selectionTopSnapshot) map[string]selectionScopeProgress {
	progress := saved.ScopeProgress
	if progress == nil {
		progress = map[string]selectionScopeProgress{}
		// Older snapshots only prove the state of their last batch. Do not
		// assume earlier, possibly interrupted scopes were fully read.
		if saved.Company != "" && saved.NextOffset > 0 {
			limited := saved.NextOffset >= 1000
			for _, scope := range saved.CappedScopes {
				if scope == saved.Scope || scope == "all" && saved.Scope == "" {
					limited = true
				}
			}
			progress[saved.Scope] = selectionScopeProgress{saved.NextOffset, saved.BatchEnded || saved.NextOffset >= 2000, limited}
		}
	}
	return progress
}

func (s *Server) selectionTopProgress(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	saved, err := readTop(db, p.UserID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"company": saved.Company, "count": len(saved.Rows), "scope_progress": topScopeProgress(saved),
		"active_scope": saved.Scope, "next_offset": saved.NextOffset, "import_mode": saved.ImportMode, "batch_ended": saved.BatchEnded,
	}, nil
}

var topMetrics = []string{"sales", "revenue", "price", "growth", "card_views", "daily_sales", "daily_revenue", "click_rate", "card_cart_rate", "search_cart_rate", "conversion_rate", "delivery_days", "volume", "weight_g", "availability", "rating", "review_count", "return_cancel_rate"}

func topKey(user uint64) string { return fmt.Sprintf("selection_top_%d", user) }
func readTop(db *gorm.DB, user uint64) (selectionTopSnapshot, error) {
	var row model.ConfigItem
	var result selectionTopSnapshot
	err := db.Where("`key` = ?", topKey(user)).Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	err = service.Decode(row.Value, &result)
	return result, err
}
func (s *Server) selectionTopImport(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	var input struct {
		Company       string           `json:"company"`
		Offset        int              `json:"offset"`
		HasMore       bool             `json:"has_more"`
		Items         []map[string]any `json:"items"`
		Scope         string           `json:"scope"`
		Mode          string           `json:"mode"`
		SourceTotal   *int             `json:"source_total"`
		SourceLimited bool             `json:"source_limited"`
		DataVersion   int              `json:"data_version"`
	}
	if err := service.Decode(model.Encode(in), &input); err != nil {
		return nil, apperr.Bad("榜单格式无效")
	}
	if input.Company == "" || len(input.Company) > 30 || strings.Trim(input.Company, "0123456789") != "" || input.Offset < 0 || input.Offset > 1950 || input.Offset%50 != 0 || len(input.Items) > 50 || input.HasMore && len(input.Items) != 50 {
		return nil, apperr.Bad("榜单来源或分页参数无效")
	}
	if input.Offset == 0 && len(input.Items) == 0 {
		return nil, apperr.Bad("平台未返回榜单商品，保留已有快照；请检查卖家权限")
	}
	if input.Mode == "" {
		input.Mode = "replace"
	}
	if input.Mode != "replace" && input.Mode != "merge" || len(input.Scope) > 30 || strings.Trim(input.Scope, "0123456789") != "" || input.SourceTotal != nil && (*input.SourceTotal < 0 || *input.SourceTotal > 100000000) {
		return nil, apperr.Bad("同步范围或合并方式无效")
	}
	rows := []map[string]any{}
	seen := map[string]bool{}
	omittedRateCount := 0
	for _, item := range input.Items {
		sku := service.Str(item["sku"])
		if len(sku) < 5 || len(sku) > 20 || strings.Trim(sku, "0123456789") != "" || seen[sku] {
			return nil, apperr.Bad("榜单SKU无效或重复")
		}
		seen[sku] = true
		row := map[string]any{"sku": sku}
		row["data_version"] = input.DataVersion
		for _, key := range []string{"title", "image", "category", "category1", "category2", "category3", "category1_id", "category2_id", "category3_id", "price_kind", "variant_id", "brand", "fulfillment", "listing_date", "seller_country"} {
			value := service.Str(item[key])
			if len([]rune(value)) > 1000 {
				return nil, apperr.Bad("榜单文本过长")
			}
			row[key] = value
		}
		if row["title"] == "" {
			row["title"] = "SKU " + sku
		}
		if raw := service.Str(item["url"]); raw != "" && validOzonProductURL(raw, sku) {
			row["url"] = raw
		}
		if value, ok := item["copyable"].(bool); ok {
			row["copyable"] = value
		}
		if image := service.Str(row["image"]); image != "" {
			u, e := url.Parse(image)
			if e != nil || u.Host == "" || u.Scheme != "https" {
				return nil, apperr.Bad("榜单图片地址无效")
			}
		}
		if date := service.Str(row["listing_date"]); date != "" {
			if _, err := time.Parse("2006-01-02", date); err != nil {
				return nil, apperr.Bad("商品上架日期无效")
			}
		}
		for _, key := range topMetrics {
			row[key] = nil
			if item[key] == nil {
				continue
			}
			n, e := strconv.ParseFloat(service.Str(item[key]), 64)
			if e != nil || math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > 1e15 {
				return nil, apperr.Bad(fmt.Sprintf("商品 %s 的 %s 指标无效", sku, key))
			}
			// Optional percentages can be out of range in platform analytics. Keep
			// the product and its link, leave only this field unknown, and report it
			// to the client. Never clamp to a seemingly valid percentage or zero.
			if strings.HasSuffix(key, "_rate") && (n < 0 || n > 100) {
				omittedRateCount++
				continue
			}
			if key != "growth" && n < 0 {
				return nil, apperr.Bad(fmt.Sprintf("商品 %s 的 %s 指标无效", sku, key))
			}
			if key == "rating" && n > 5 || key == "review_count" && math.Trunc(n) != n {
				return nil, apperr.Bad("评分或评价数无效")
			}
			row[key] = n
		}
		rows = append(rows, row)
	}
	seed := model.ConfigItem{Key: topKey(p.UserID), Value: model.Encode(selectionTopSnapshot{})}
	if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoNothing: true}).Create(&seed).Error; err != nil {
		return nil, err
	}
	var locked model.ConfigItem
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("`key` = ?", seed.Key).Take(&locked).Error; err != nil {
		return nil, err
	}
	var saved selectionTopSnapshot
	err := service.Decode(locked.Value, &saved)
	if err != nil {
		return nil, err
	}
	if input.Offset > 0 {
		if saved.Company != input.Company || saved.NextOffset != input.Offset || saved.Complete || saved.BatchEnded || saved.Scope != input.Scope || saved.ImportMode != input.Mode {
			return nil, apperr.Bad("榜单分页已变化，请重新同步")
		}
	}
	if input.Offset == 0 && input.Mode == "merge" && saved.Company != "" && saved.Company != input.Company {
		return nil, apperr.Bad("不能合并不同公司的快照，请选择重新同步")
	}
	if input.Offset == 0 {
		if input.Mode == "replace" {
			saved = selectionTopSnapshot{}
		}
		saved.BatchSKUs = nil
	}
	seen = map[string]bool{}
	for _, sku := range saved.BatchSKUs {
		seen[sku] = true
	}
	for _, row := range rows {
		sku := service.Str(row["sku"])
		if seen[sku] {
			return nil, apperr.Bad("平台分页返回重复商品，请重新同步")
		}
		seen[sku] = true
		saved.BatchSKUs = append(saved.BatchSKUs, sku)
	}
	index := map[string]int{}
	for i, row := range saved.Rows {
		index[service.Str(row["sku"])] = i
	}
	addedCount := 0
	for _, row := range rows {
		if i, ok := index[service.Str(row["sku"])]; ok {
			if row["weight_g"] == nil && saved.Rows[i]["weight_g"] != nil {
				row["weight_g"] = saved.Rows[i]["weight_g"]
				row["weight_source"] = saved.Rows[i]["weight_source"]
				row["weight_basis"] = saved.Rows[i]["weight_basis"]
				row["details_checked_at"] = saved.Rows[i]["details_checked_at"]
			}
			saved.Rows[i] = row
		} else {
			addedCount++
			index[service.Str(row["sku"])] = len(saved.Rows)
			saved.Rows = append(saved.Rows, row)
		}
	}
	if len(saved.Rows) > 20000 {
		return nil, apperr.Bad("快照已达到20000件，请缩小类目范围或重新同步")
	}
	saved.ScopeProgress = topScopeProgress(saved)
	limited := input.SourceLimited || input.SourceTotal != nil && *input.SourceTotal >= 1000 || input.Offset+len(input.Items) >= 1000
	if input.Offset > 0 {
		limited = limited || saved.ScopeProgress[input.Scope].Limited
	}
	saved.ScopeProgress[input.Scope] = selectionScopeProgress{input.Offset + len(input.Items), !input.HasMore || input.Offset+len(input.Items) >= 2000, limited}
	scopeName := input.Scope
	if scopeName == "" {
		scopeName = "all"
	}
	updateScope := func(values []string, include bool) []string {
		result := []string{}
		for _, v := range values {
			if v != scopeName {
				result = append(result, v)
			}
		}
		if include {
			result = append(result, scopeName)
		}
		return result
	}
	saved.Scopes = updateScope(saved.Scopes, true)
	saved.CappedScopes = updateScope(saved.CappedScopes, limited)
	result := saved
	result.Company = input.Company
	result.SyncedAt = time.Now().UTC().Format(time.RFC3339Nano)
	result.Complete = !input.HasMore && len(saved.CappedScopes) == 0
	result.NextOffset = input.Offset + len(input.Items)
	result.Scope = input.Scope
	result.ImportMode = input.Mode
	result.BatchEnded = !input.HasMore
	result.DataVersion = input.DataVersion
	record := model.ConfigItem{Key: topKey(p.UserID), Value: model.Encode(result), UpdatedAt: service.Now()}
	err = db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"})}).Create(&record).Error
	return map[string]any{"count": len(result.Rows), "added_count": addedCount, "updated_count": len(rows) - addedCount, "complete": result.Complete, "source_limited": limited, "omitted_rate_count": omittedRateCount}, err
}
func (s *Server) selectionTopLists(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	saved, err := readTop(db, p.UserID)
	if err != nil {
		return nil, err
	}
	board := in.String("board")
	if board == "" {
		board = "hot"
	}
	if !strings.Contains("|hot|new|potential|blue|china|", "|"+board+"|") {
		return nil, apperr.Bad("榜单分类无效")
	}
	field := in.String("sort_field")
	if field == "" {
		field = "revenue"
	}
	valid := false
	for _, k := range topMetrics {
		valid = valid || k == field
	}
	if !valid {
		return nil, apperr.Bad("排序指标无效")
	}
	order := in.String("sort_order")
	if order == "" {
		order = "desc"
	}
	if order != "asc" && order != "desc" {
		return nil, apperr.Bad("排序方向无效")
	}
	bounds := map[string][2]*float64{}
	for _, k := range topMetrics {
		var pair [2]*float64
		for i, suffix := range []string{"_min", "_max"} {
			raw := in.String(k + suffix)
			if raw == "" {
				continue
			}
			n, e := strconv.ParseFloat(raw, 64)
			if len(raw) > 30 || e != nil || math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > 1e15 || k != "growth" && n < 0 {
				return nil, apperr.Bad("筛选数值无效")
			}
			pair[i] = &n
		}
		if pair[0] != nil && pair[1] != nil && *pair[0] > *pair[1] {
			return nil, apperr.Bad("最小值不能大于最大值")
		}
		bounds[k] = pair
	}
	for _, k := range []string{"date_from", "date_to"} {
		if v := in.String(k); v != "" {
			if _, e := time.Parse("2006-01-02", v); e != nil {
				return nil, apperr.Bad("上架日期无效")
			}
		}
	}
	if in.String("date_from") != "" && in.String("date_to") != "" && in.String("date_from") > in.String("date_to") {
		return nil, apperr.Bad("开始日期不能晚于结束日期")
	}
	rows := []map[string]any{}
	categories := map[string]bool{}
	brands := map[string]bool{}
	// No alternative-board definitions are inferred from unrelated metrics.
	unavailable := board != "hot"
	for _, r := range saved.Rows {
		categories[service.Str(r["category1"])] = true
		brands[service.Str(r["brand"])] = true
		if unavailable {
			continue
		}
		match := true
		for _, k := range []string{"title", "sku", "brand", "category1", "fulfillment"} {
			v := strings.ToLower(in.String(k))
			if v != "" && !strings.Contains(strings.ToLower(service.Str(r[k])), v) {
				match = false
			}
		}
		for k, pair := range bounds {
			if pair[0] == nil && pair[1] == nil {
				continue
			}
			if r[k] == nil {
				match = false
				continue
			}
			n, _ := strconv.ParseFloat(service.Str(r[k]), 64)
			if pair[0] != nil && n < *pair[0] || pair[1] != nil && n > *pair[1] {
				match = false
			}
		}
		date := service.Str(r["listing_date"])
		if in.String("date_from") != "" && (date == "" || date < in.String("date_from")) {
			match = false
		}
		if in.String("date_to") != "" && (date == "" || date > in.String("date_to")) {
			match = false
		}
		if match {
			rows = append(rows, r)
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
		an, _ := strconv.ParseFloat(service.Str(a), 64)
		bn, _ := strconv.ParseFloat(service.Str(b), 64)
		if an == bn {
			return service.Str(rows[i]["sku"]) < service.Str(rows[j]["sku"])
		}
		if order == "asc" {
			return an < bn
		}
		return an > bn
	})
	page, size := in.Int("page", 1), in.Int("page_size", 20)
	if page < 1 || page > 10000 || size < 1 || size > 100 {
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
	options := func(m map[string]bool) []string {
		out := []string{}
		for k := range m {
			if k != "" {
				out = append(out, k)
			}
		}
		sort.Strings(out)
		return out
	}
	return map[string]any{"list": rows[start:end], "total": total, "categories": options(categories), "brands": options(brands), "company": saved.Company, "synced_at": saved.SyncedAt, "complete": saved.Complete, "loaded": len(saved.Rows), "board_available": !unavailable, "currency": "RUB"}, nil
}
