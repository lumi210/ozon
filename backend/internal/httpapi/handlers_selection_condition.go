package httpapi

import (
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func validOzonProductURL(raw, sku string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host != "www.ozon.ru" && host != "ozon.ru" && host != "www.ozon.kz" && host != "ozon.kz" && host != "www.ozon.by" && host != "ozon.by" {
		return false
	}
	path := strings.TrimSuffix(u.Path, "/")
	if !strings.HasPrefix(path, "/product/") {
		return false
	}
	slug := strings.TrimPrefix(path, "/product/")
	return !strings.Contains(slug, "/") && (slug == sku || strings.HasSuffix(slug, "-"+sku))
}
func conditionNumber(value any) (float64, bool) {
	if value == nil || service.Str(value) == "" {
		return 0, false
	}
	n, e := strconv.ParseFloat(service.Str(value), 64)
	return n, e == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}
func conditionBrand(value any) string {
	v := strings.ToLower(strings.TrimSpace(service.Str(value)))
	if v == "" || v == "-" {
		return "unknown"
	}
	for _, s := range []string{"без бренда", "нет бренда", "无品牌", "无牌", "no brand", "unbranded"} {
		if v == s {
			return "unbranded"
		}
	}
	return "branded"
}
func conditionModes(raw string) ([]string, error) {
	if raw == "" {
		return nil, nil
	}
	result := []string{}
	for _, v := range strings.Split(raw, ",") {
		switch v {
		case "FBO", "FBS", "rFBS", "FBP", "OZON":
			result = append(result, v)
		default:
			return nil, apperr.Bad("配送方式无效")
		}
	}
	return result, nil
}
func (s *Server) selectionConditionLists(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	saved, err := readTop(db, p.UserID)
	if err != nil {
		return nil, err
	}
	var fx model.ExchangeRate
	db.Where("pair = ?", "RUBCNY").Take(&fx)
	return conditionLists(saved, in, fx, time.Now().UTC())
}
func conditionLists(saved selectionTopSnapshot, in Params, fx model.ExchangeRate, now time.Time) (any, error) {
	keys := append(append([]string{}, topMetrics...), "listing_days", "price_cny")
	field := in.String("sort_field")
	if field == "" {
		field = "growth"
	}
	valid := false
	for _, k := range keys {
		valid = valid || field == k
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
	brand := in.String("brand_mode")
	if brand != "" && brand != "all" && brand != "unbranded" && brand != "branded" && brand != "unknown" {
		return nil, apperr.Bad("品牌筛选无效")
	}
	copyable := in.String("copyable")
	if copyable != "" && copyable != "true" {
		return nil, apperr.Bad("可跟卖筛选无效")
	}
	modes, err := conditionModes(in.String("fulfillments"))
	if err != nil {
		return nil, err
	}
	bounds := map[string][2]*float64{}
	for _, k := range keys {
		var pair [2]*float64
		for i, suffix := range []string{"_min", "_max"} {
			raw := in.String(k + suffix)
			if raw == "" {
				continue
			}
			n, ok := conditionNumber(raw)
			if !ok || len(raw) > 30 || math.Abs(n) > 1e15 || (k != "growth" && n < 0) || (k == "rating" && n > 5) || (strings.HasSuffix(k, "_rate") && n > 100) {
				return nil, apperr.Bad("筛选数值无效")
			}
			pair[i] = &n
		}
		if pair[0] != nil && pair[1] != nil && *pair[0] > *pair[1] {
			return nil, apperr.Bad("最小值不能大于最大值")
		}
		bounds[k] = pair
	}
	if (bounds["price_cny"][0] != nil || bounds["price_cny"][1] != nil || field == "price_cny") && !fx.Value.IsPositive() {
		return nil, apperr.Bad("系统尚未配置有效RUBCNY汇率")
	}
	keyword := strings.ToLower(strings.TrimSpace(in.String("keyword")))
	category := in.String("category1")
	if len([]rune(keyword)) > 200 {
		return nil, apperr.Bad("关键词过长")
	}
	page, size := in.Int("page", 1), in.Int("page_size", 50)
	if page < 1 || page > 10000 || size < 1 || size > 100 {
		return nil, apperr.Bad("分页参数无效")
	}
	rows := []map[string]any{}
	categories := map[string]bool{}
	categoryPaths := []map[string]string{}
	seenPaths := map[string]bool{}
	outdated := 0
	available := map[string]int{}
	for _, original := range saved.Rows {
		if version, _ := conditionNumber(original["data_version"]); version < 2 {
			outdated++
		}
		r := map[string]any{}
		for k, v := range original {
			r[k] = v
		}
		r["brand_status"] = conditionBrand(r["brand"])
		sku := service.Str(r["sku"])
		if !validOzonProductURL(service.Str(r["url"]), sku) {
			r["url"] = "https://www.ozon.ru/product/" + sku + "/"
		}
		r["listing_days"] = nil
		if d, e := time.Parse("2006-01-02", service.Str(r["listing_date"])); e == nil {
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
			if !d.After(today) {
				r["listing_days"] = int(today.Sub(d).Hours() / 24)
			}
		}
		r["price_cny"] = nil
		if price, ok := conditionNumber(r["price"]); ok && fx.Value.IsPositive() {
			r["price_cny"] = decimal.NewFromFloat(price).Mul(fx.Value).Round(2).StringFixed(2)
		}
		for _, k := range keys {
			if _, ok := conditionNumber(r[k]); ok {
				available[k]++
			}
		}
		if _, ok := r["copyable"].(bool); ok {
			available["copyable"]++
		}
		if cat := service.Str(r["category1"]); cat != "" {
			categories[cat] = true
		}
		path := map[string]string{"category1": service.Str(r["category1"]), "category2": service.Str(r["category2"]), "category3": service.Str(r["category3"])}
		pathKey := path["category1"] + "\x00" + path["category2"] + "\x00" + path["category3"]
		if !seenPaths[pathKey] {
			categoryPaths = append(categoryPaths, path)
			seenPaths[pathKey] = true
		}
		if keyword != "" && !strings.Contains(strings.ToLower(service.Str(r["title"])+" "+sku+" "+service.Str(r["category"])), keyword) {
			continue
		}
		if category != "" && category != service.Str(r["category1"]) {
			continue
		}
		if cat := in.String("category2"); cat != "" && cat != service.Str(r["category2"]) {
			continue
		}
		if cat := in.String("category3"); cat != "" && cat != service.Str(r["category3"]) {
			continue
		}
		if brand != "" && brand != "all" && brand != service.Str(r["brand_status"]) {
			continue
		}
		if copyable == "true" && r["copyable"] != true {
			continue
		}
		if len(modes) > 0 {
			found := false
			parts := strings.FieldsFunc(strings.ToUpper(service.Str(r["fulfillment"])), func(ch rune) bool { return ch == '/' || ch == ',' || ch == ' ' || ch == '+' || ch == ';' })
			for _, a := range parts {
				for _, b := range modes {
					found = found || a == strings.ToUpper(b)
				}
			}
			if !found {
				continue
			}
		}
		match := true
		for k, pair := range bounds {
			if pair[0] == nil && pair[1] == nil {
				continue
			}
			n, ok := conditionNumber(r[k])
			if !ok || pair[0] != nil && n < *pair[0] || pair[1] != nil && n > *pair[1] {
				match = false
				break
			}
		}
		if match {
			rows = append(rows, r)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, ak := conditionNumber(rows[i][field])
		b, bk := conditionNumber(rows[j][field])
		if !ak {
			return false
		}
		if !bk {
			return true
		}
		if a == b {
			return service.Str(rows[i]["sku"]) < service.Str(rows[j]["sku"])
		}
		if order == "asc" {
			return a < b
		}
		return a > b
	})
	total := len(rows)
	start := (page - 1) * size
	if start > total {
		start = total
	}
	end := start + size
	if end > total {
		end = total
	}
	cats := []string{}
	for k := range categories {
		cats = append(cats, k)
	}
	sort.Strings(cats)
	meta := map[string]any{"list": rows[start:end], "total": total, "loaded": len(saved.Rows), "company": saved.Company, "synced_at": saved.SyncedAt, "complete": saved.Complete, "next_offset": saved.NextOffset, "categories": cats, "category_paths": categoryPaths, "data_version": saved.DataVersion, "capped_scopes": saved.CappedScopes, "scopes": saved.Scopes, "available": available, "currency": "RUB", "query_fee": 0, "fx_rate": nil, "fx_updated_at": nil}
	if fx.Value.IsPositive() {
		meta["fx_rate"] = fx.Value
		meta["fx_updated_at"] = fx.UpdatedAt
	}
	meta["outdated_count"] = outdated
	return meta, nil
}
func (s *Server) selectionConditionSave(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	if !p.CanWrite() {
		return nil, apperr.Forbidden()
	}
	var skus []string
	if e := service.Decode(model.Encode(in["skus"]), &skus); e != nil || len(skus) < 1 || len(skus) > 100 {
		return nil, apperr.Bad("每次请选择1至100件商品")
	}
	saved, err := readTop(db, p.UserID)
	if err != nil {
		return nil, err
	}
	bySKU := map[string]map[string]any{}
	for _, r := range saved.Rows {
		bySKU[service.Str(r["sku"])] = r
	}
	seen := map[string]bool{}
	for _, sku := range skus {
		r, ok := bySKU[sku]
		price, pok := conditionNumber(r["price"])
		if !ok || seen[sku] || !pok || price <= 0 {
			return nil, apperr.Bad("所选商品不在当前快照中或缺少有效售价，请刷新后重试")
		}
		seen[sku] = true
	}
	added, existing := 0, 0
	ids := []uint64{}
	for _, sku := range skus {
		r := bySKU[sku]
		var old model.FavoriteItem
		e := service.Owned(db, "favorite_item", p.UserID).Where("platform = ? AND item_id = ?", "ozon", sku).Take(&old).Error
		if e == nil {
			existing++
			ids = append(ids, old.ID)
			continue
		}
		if e != gorm.ErrRecordNotFound {
			return nil, e
		}
		price, _ := decimal.NewFromString(service.Str(r["price"]))
		metrics := map[string]any{}
		for raw, key := range map[string]string{"weight_g": "weight_g", "sales": "monthly_sales", "revenue": "monthly_revenue", "growth": "turnover_pct", "rating": "rating", "review_count": "review_count", "card_cart_rate": "card_cart_pct", "return_cancel_rate": "return_cancel_pct", "listing_date": "listing_date", "fulfillment": "fulfillment"} {
			if r[raw] != nil {
				metrics[key] = r[raw]
			}
		}
		detail := map[string]any{"currency": "RUB", "images": []string{}, "metrics": metrics, "source": "selection_condition", "source_company": saved.Company, "source_synced_at": saved.SyncedAt, "url": "https://www.ozon.ru/product/" + sku + "/"}
		if image := service.Str(r["image"]); image != "" {
			detail["images"] = []string{image}
		}
		item, e := saveFavorite(db, p.UserID, "ozon", sku, service.Str(r["title"]), service.Str(r["image"]), price, map[string]any{"detail": detail})
		if e != nil {
			return nil, e
		}
		added++
		ids = append(ids, item.ID)
	}
	return map[string]any{"added": added, "existing": existing, "ids": ids}, nil
}
