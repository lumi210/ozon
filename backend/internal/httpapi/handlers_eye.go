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
	"ozon-erp/backend/pkg/cryptox"
)

// 商品透视（天眼）快照：来自卖家后台「我的分析 → 我的商品销售」，
// 与榜单快照一样按 ERP 账号私有保存，不写店铺 Cookie，也不做跨账号共享。
type eyeSnapshot struct {
	Scope    string           `json:"scope"`
	Company  string           `json:"company"`
	Period   string           `json:"period"`
	DateFrom string           `json:"date_from"`
	DateTo   string           `json:"date_to"`
	Source   string           `json:"source"`
	Currency string           `json:"currency"`
	SyncedAt string           `json:"synced_at"`
	Complete bool             `json:"complete"`
	Sample   []string         `json:"sample_keys"`
	Rows     []map[string]any `json:"rows"`
}
type eyeHistory struct {
	Snapshots []eyeSnapshot `json:"snapshots"`
}

func eyeHistoryKey(user uint64) string { return fmt.Sprintf("analytics_eye_history_%d", user) }
func readEyeHistory(db *gorm.DB, user uint64) ([]eyeSnapshot, error) {
	var row model.ConfigItem
	var history eyeHistory
	err := db.Where("`key` = ?", eyeHistoryKey(user)).Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		old, e := readEye(db, user)
		if e != nil {
			return nil, e
		}
		if len(old.Rows) > 0 {
			return []eyeSnapshot{old}, nil
		}
		return []eyeSnapshot{}, nil
	}
	if err != nil {
		return nil, err
	}
	err = service.Decode(row.Value, &history)
	return history.Snapshots, err
}
func eyeSnapshotID(s eyeSnapshot) string {
	if s.Company == "" {
		return ""
	}
	id := s.Company + "|" + s.DateFrom + "|" + s.DateTo + "|" + s.Period
	if s.Scope != "" {
		id += "|" + s.Scope
	}
	if s.Period == "platform" {
		id += "|" + s.SyncedAt
	}
	return id
}

// eyeMetrics 决定指标名称与合法取值范围；金额与计数不允许为负，比率为 0～100。
var eyeMetrics = map[string]string{
	"ordered_amount":     "money",
	"ordered_amount_min": "money",
	"gmv_share":          "pct",
	"total_views":        "count",
	"view_ctr":           "pct",
	"search_position":    "count",
	"canceled_qty":       "count",
	"returned_qty":       "count",
	"search_views":       "count",
	"search_cart_rate":   "pct",
	"search_cart_count":  "count",
	"search_card_rate":   "pct",
	"card_views":         "count",
	"card_cart_rate":     "pct",
	"cart_count":         "count",
	"ordered_qty":        "count",
	"conversion_rate":    "pct",
	"rating":             "number",
}

var eyeSortFields = []string{"ordered_amount", "ordered_amount_min", "gmv_share", "total_views", "view_ctr",
	"search_position", "canceled_qty", "returned_qty", "search_views", "search_cart_rate", "search_cart_count", "search_card_rate", "card_views",
	"card_cart_rate", "cart_count", "ordered_qty", "conversion_rate", "rating"}

var eyePeriods = []string{"daily", "weekly", "monthly", "quarterly", "yearly", "custom", "platform"}

func eyeKey(user uint64) string { return fmt.Sprintf("analytics_eye_%d", user) }

func readEye(db *gorm.DB, user uint64) (eyeSnapshot, error) {
	var row model.ConfigItem
	var result eyeSnapshot
	err := db.Where("`key` = ?", eyeKey(user)).Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	err = service.Decode(row.Value, &result)
	return result, err
}

func eyeNumber(value any) (float64, bool) {
	if value == nil {
		return 0, false
	}
	raw := strings.TrimSpace(service.Str(value))
	raw = strings.NewReplacer(" ", "", "\u00a0", "", ",", ".", "%", "", "\u20bd", "").Replace(raw)
	if raw == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

func eyeRound(n float64) float64 {
	return math.Round(n*100) / 100
}

func (s *Server) analyticsEyeImport(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	var input struct {
		Scope    string           `json:"scope"`
		Company  string           `json:"company"`
		Period   string           `json:"period"`
		DateFrom string           `json:"date_from"`
		DateTo   string           `json:"date_to"`
		Source   string           `json:"source"`
		Currency string           `json:"currency"`
		Complete bool             `json:"complete"`
		Sample   []string         `json:"sample_keys"`
		Items    []map[string]any `json:"items"`
	}
	if err := service.Decode(model.Encode(in), &input); err != nil {
		return nil, apperr.Bad("商品透视数据格式无效")
	}
	if input.Company == "" || len(input.Company) > 30 || strings.Trim(input.Company, "0123456789") != "" {
		return nil, apperr.Bad("卖家公司编号无效")
	}
	if len(input.Scope) > 20000 {
		return nil, apperr.Bad("分析筛选范围过长")
	}
	if input.Period == "" {
		input.Period = "monthly"
	}
	if !contains(eyePeriods, input.Period) {
		return nil, apperr.Bad("统计周期无效")
	}
	for _, key := range []string{"date_from", "date_to"} {
		value := input.DateFrom
		if key == "date_to" {
			value = input.DateTo
		}
		if value == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", value); err != nil {
			return nil, apperr.Bad("统计日期无效")
		}
	}
	if input.DateFrom != "" && input.DateTo != "" && input.DateFrom > input.DateTo {
		return nil, apperr.Bad("开始日期不能晚于结束日期")
	}
	if input.Period == "platform" {
		if input.DateFrom != "" || input.DateTo != "" {
			return nil, apperr.Bad("平台当前周期不应包含推算日期")
		}
		input.Complete = false
	} else if input.DateFrom == "" || input.DateTo == "" {
		return nil, apperr.Bad("请记录明确的统计开始和结束日期")
	}
	if len(input.Items) == 0 {
		return nil, apperr.Bad("平台未返回商品分析数据，保留已有快照")
	}
	if len(input.Items) > 2000 {
		return nil, apperr.Bad("单次最多同步 2000 件商品")
	}
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if currency == "" {
		currency = "RUB"
	}
	if len(currency) != 3 || strings.Trim(currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return nil, apperr.Bad("币种无效")
	}
	rows := make([]map[string]any, 0, len(input.Items))
	seen := map[string]bool{}
	for _, item := range input.Items {
		sku := service.Str(item["sku"])
		if len(sku) < 5 || len(sku) > 20 || strings.Trim(sku, "0123456789") != "" || seen[sku] {
			return nil, apperr.Bad("商品SKU无效或重复")
		}
		seen[sku] = true
		row := map[string]any{"sku": sku}
		for _, key := range []string{"title", "image", "brand", "category", "category1", "fulfillment", "offer_id", "abc", "suggestion"} {
			value := strings.TrimSpace(service.Str(item[key]))
			if len([]rune(value)) > 1000 {
				return nil, apperr.Bad("商品文本过长")
			}
			row[key] = value
		}
		if row["title"] == "" {
			row["title"] = "SKU " + sku
		}
		if image := service.Str(row["image"]); image != "" && (!strings.HasPrefix(image, "https://") || strings.ContainsAny(image, " \r\n")) {
			return nil, apperr.Bad("商品图片地址无效")
		}
		if abc := service.Str(row["abc"]); abc != "" && abc != "A" && abc != "B" && abc != "C" {
			row["abc"] = ""
		}
		for key, kind := range eyeMetrics {
			row[key] = nil
			n, ok := eyeNumber(item[key])
			if !ok {
				continue
			}
			n = eyeRound(n)
			if math.Abs(n) > 1e15 {
				return nil, apperr.Bad("指标数值超出范围")
			}
			if kind != "number" && n < 0 {
				return nil, apperr.Bad("指标数值不能为负")
			}
			if kind == "pct" && n > 100 {
				return nil, apperr.Bad("转化率或份额不能超过 100%")
			}
			row[key] = n
		}
		rows = append(rows, row)
	}
	deriveEye(rows)
	result := eyeSnapshot{
		Company:  input.Company,
		Period:   input.Period,
		DateFrom: input.DateFrom,
		DateTo:   input.DateTo,
		Source:   limitString(input.Source, 80),
		Currency: currency,
		SyncedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Complete: input.Complete,
		Sample:   input.Sample,
		Rows:     rows,
	}
	if input.Scope != "" {
		result.Scope = cryptox.Hash(input.Scope)[:16]
	}
	if len(result.Sample) > 200 {
		result.Sample = result.Sample[:200]
	}
	for i, key := range result.Sample {
		result.Sample[i] = limitString(key, 64)
	}
	lock := model.ConfigItem{Key: eyeHistoryKey(p.UserID), Value: model.Encode(eyeHistory{})}
	if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoNothing: true}).Create(&lock).Error; err != nil {
		return nil, err
	}
	var locked model.ConfigItem
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("`key` = ?", lock.Key).Take(&locked).Error; err != nil {
		return nil, err
	}
	var history eyeHistory
	if err := service.Decode(locked.Value, &history); err != nil {
		return nil, err
	}
	if len(history.Snapshots) == 0 {
		old, e := readEye(db, p.UserID)
		if e != nil {
			return nil, e
		}
		if len(old.Rows) > 0 {
			history.Snapshots = append(history.Snapshots, old)
		}
	}
	next := []eyeSnapshot{result}
	for _, old := range history.Snapshots {
		if eyeSnapshotID(old) == eyeSnapshotID(result) && old.Complete && !result.Complete {
			return nil, apperr.Bad("该日期已有完整快照，本次部分记录不覆盖；请加载全部分页后重试")
		}
		if eyeSnapshotID(old) != eyeSnapshotID(result) {
			next = append(next, old)
		}
	}
	if len(next) > 60 {
		next = next[:60]
	}
	history.Snapshots = next
	if err := db.Model(&model.ConfigItem{}).Where("`key` = ?", lock.Key).Updates(map[string]any{"value": model.Encode(history), "updated_at": service.Now()}).Error; err != nil {
		return nil, err
	}
	seed := model.ConfigItem{Key: eyeKey(p.UserID), Value: model.Encode(eyeSnapshot{})}
	if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoNothing: true}).Create(&seed).Error; err != nil {
		return nil, err
	}
	record := model.ConfigItem{Key: eyeKey(p.UserID), Value: model.Encode(result), UpdatedAt: service.Now()}
	if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"})}).Create(&record).Error; err != nil {
		return nil, err
	}
	return map[string]any{"count": len(rows), "complete": result.Complete, "synced_at": result.SyncedAt}, nil
}

// Preserve platform values and label only defensible local calculations.
func deriveEye(rows []map[string]any) {
	total := 0.0
	known := true
	for _, r := range rows {
		if n, ok := eyeNumber(r["ordered_amount"]); ok {
			total += n
		} else {
			known = false
		}
	}
	ranked := []int{}
	for i, r := range rows {
		r["derived_fields"] = []string{}
		if _, ok := eyeNumber(r["ordered_amount"]); ok {
			ranked = append(ranked, i)
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, _ := eyeNumber(rows[ranked[i]]["ordered_amount"])
		b, _ := eyeNumber(rows[ranked[j]]["ordered_amount"])
		return a > b
	})
	cumulative := 0.0
	for _, i := range ranked {
		r := rows[i]
		n, _ := eyeNumber(r["ordered_amount"])
		before := cumulative
		cumulative += n
		fields := r["derived_fields"].([]string)
		if known && total > 0 {
			if r["gmv_share"] == nil {
				r["gmv_share"] = eyeRound(n / total * 100)
				fields = append(fields, "gmv_share")
			}
			if service.Str(r["abc"]) == "" {
				abc := "C"
				if before < total*0.8 {
					abc = "A"
				} else if before < total*0.95 {
					abc = "B"
				}
				r["abc"] = abc
				fields = append(fields, "abc")
			}
		}
		r["derived_fields"] = fields
	}
	for _, r := range rows {
		if service.Str(r["suggestion"]) == "" {
			r["suggestion"] = eyeSuggestion(r)
			if r["suggestion"] != "" {
				r["derived_fields"] = append(r["derived_fields"].([]string), "suggestion")
			}
		}
	}
}
func eyeSuggestion(row map[string]any) string {
	views, vok := eyeNumber(row["total_views"])
	cards, cok := eyeNumber(row["card_views"])
	amount, aok := eyeNumber(row["ordered_amount"])
	rate, rok := eyeNumber(row["card_cart_rate"])
	conversion, ok := eyeNumber(row["conversion_rate"])
	switch {
	case vok && aok && views == 0 && amount == 0:
		return "本系统建议：检查上架、库存及审核状态"
	case vok && cok && views > 0 && cards == 0:
		return "本系统建议：检查主图、标题和价格"
	case rok && ok && rate >= 8 && conversion < 1:
		return "本系统建议：核对价格、配送时效与促销条件"
	default:
		return ""
	}
}

func (s *Server) analyticsEyeLists(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	history, err := readEyeHistory(db, p.UserID)
	if err != nil {
		return nil, err
	}
	saved := eyeSnapshot{}
	options := []map[string]any{}
	chosen := in.String("snapshot_id")
	for _, snap := range history {
		options = append(options, map[string]any{"id": eyeSnapshotID(snap), "company": snap.Company, "date_from": snap.DateFrom, "date_to": snap.DateTo, "complete": snap.Complete, "currency": snap.Currency, "scope": snap.Scope, "synced_at": snap.SyncedAt, "period": snap.Period})
		if chosen == eyeSnapshotID(snap) || chosen == "" && saved.Company == "" {
			saved = snap
		}
	}
	if chosen != "" && saved.Company == "" {
		return nil, apperr.Bad("快照不存在或已超出保留范围")
	}
	field := in.String("sort_field")
	if field == "" {
		field = "ordered_amount"
	}
	if !contains(eyeSortFields, field) {
		return nil, apperr.Bad("排序指标无效")
	}
	order := in.String("sort_order")
	if order == "" {
		order = "desc"
	}
	if order != "asc" && order != "desc" {
		return nil, apperr.Bad("排序方向无效")
	}
	abc := strings.ToUpper(in.String("abc"))
	if abc != "" && abc != "A" && abc != "B" && abc != "C" {
		return nil, apperr.Bad("ABC 分类无效")
	}
	bounds := map[string][2]*float64{}
	for key := range eyeMetrics {
		var pair [2]*float64
		for i, suffix := range []string{"_min", "_max"} {
			raw := strings.TrimSpace(in.String(key + suffix))
			if raw == "" {
				continue
			}
			n, e := strconv.ParseFloat(raw, 64)
			if len(raw) > 30 || e != nil || math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > 1e15 || n < 0 {
				return nil, apperr.Bad("筛选数值无效")
			}
			pair[i] = &n
		}
		if pair[0] != nil && pair[1] != nil && *pair[0] > *pair[1] {
			return nil, apperr.Bad("最小值不能大于最大值")
		}
		bounds[key] = pair
	}
	keyword := strings.ToLower(strings.TrimSpace(in.String("keyword")))
	sku := strings.TrimSpace(in.String("sku"))
	rows := make([]map[string]any, 0, len(saved.Rows))
	summary := map[string]any{}
	counts := map[string]int{"A": 0, "B": 0, "C": 0}
	var amount, qty, carts, views, rateSum, ctrSum float64
	var rateCount, ctrCount int
	coverage := map[string]int{}
	for _, row := range saved.Rows {
		if abc != "" && service.Str(row["abc"]) != abc {
			continue
		}
		if sku != "" && !strings.Contains(service.Str(row["sku"]), sku) {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(service.Str(row["title"])), keyword) && !strings.Contains(strings.ToLower(service.Str(row["offer_id"])), keyword) {
			continue
		}
		match := true
		for key, pair := range bounds {
			if pair[0] == nil && pair[1] == nil {
				continue
			}
			n, ok := eyeNumber(row[key])
			if !ok {
				match = false
				continue
			}
			if pair[0] != nil && n < *pair[0] || pair[1] != nil && n > *pair[1] {
				match = false
			}
		}
		if !match {
			continue
		}
		rows = append(rows, row)
	}
	// 汇总按当前筛选结果统计，与表格所见一致。
	for _, row := range rows {
		for key := range eyeMetrics {
			if _, ok := eyeNumber(row[key]); ok {
				coverage[key]++
			}
		}
		if n, ok := eyeNumber(row["ordered_amount"]); ok {
			amount += n
		}
		if n, ok := eyeNumber(row["ordered_qty"]); ok {
			qty += n
		}
		if n, ok := eyeNumber(row["cart_count"]); ok {
			carts += n
		}
		if n, ok := eyeNumber(row["total_views"]); ok {
			views += n
		}
		if n, ok := eyeNumber(row["card_cart_rate"]); ok {
			rateSum += n
			rateCount++
		}
		if n, ok := eyeNumber(row["view_ctr"]); ok {
			ctrSum += n
			ctrCount++
		}
		switch service.Str(row["abc"]) {
		case "A":
			counts["A"]++
		case "B":
			counts["B"]++
		case "C":
			counts["C"]++
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		an, aok := eyeNumber(rows[i][field])
		bn, bok := eyeNumber(rows[j][field])
		if !aok {
			return false
		}
		if !bok {
			return true
		}
		if an == bn {
			return service.Str(rows[i]["sku"]) < service.Str(rows[j]["sku"])
		}
		if order == "asc" {
			return an < bn
		}
		return an > bn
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
	summary["ordered_amount"] = eyeRound(amount)
	summary["ordered_qty"] = eyeRound(qty)
	summary["cart_count"] = eyeRound(carts)
	summary["total_views"] = eyeRound(views)
	for _, key := range []string{"ordered_amount", "ordered_qty", "cart_count", "total_views"} {
		if coverage[key] == 0 {
			summary[key] = nil
		}
	}
	if rateCount > 0 {
		summary["card_cart_rate"] = eyeRound(rateSum / float64(rateCount))
	}
	if ctrCount > 0 {
		summary["view_ctr"] = eyeRound(ctrSum / float64(ctrCount))
	}
	// These are explicitly per-product means, not platform-wide conversion rates.
	summary["rate_method"] = "商品算术平均（仅含提供该指标的商品）"
	trend := []map[string]any{}
	trendDates := map[string]bool{}
	for _, snap := range history {
		if snap.Company != saved.Company || snap.Currency != saved.Currency || snap.DateFrom == "" || snap.DateFrom != snap.DateTo || snap.Scope != saved.Scope {
			continue
		}
		if trendDates[snap.DateFrom] {
			continue
		}
		trendDates[snap.DateFrom] = true
		point := map[string]any{"date": snap.DateFrom, "complete": snap.Complete}
		for _, key := range []string{"ordered_amount", "ordered_qty"} {
			sum := 0.0
			count := 0
			for _, r := range snap.Rows {
				if n, ok := eyeNumber(r[key]); ok {
					sum += n
					count++
				}
			}
			point[key] = nil
			if count > 0 {
				point[key] = eyeRound(sum)
			}
		}
		trend = append(trend, point)
	}
	sort.Slice(trend, func(i, j int) bool { return service.Str(trend[i]["date"]) < service.Str(trend[j]["date"]) })
	if in.String("export") == "1" {
		start = 0
		end = total
	}
	return map[string]any{
		"list": rows[start:end], "total": total, "page": page, "page_size": size,
		"summary": summary, "abc_counts": counts,
		"company": saved.Company, "period": saved.Period, "date_from": saved.DateFrom, "date_to": saved.DateTo,
		"source": saved.Source, "synced_at": saved.SyncedAt, "complete": saved.Complete,
		"scope": saved.Scope, "loaded": len(saved.Rows), "currency": saved.Currency, "sample_keys": saved.Sample,
		"snapshots": options, "snapshot_id": eyeSnapshotID(saved), "coverage": coverage, "trend": trend,
	}, nil
}
