package httpapi

import (
	"fmt"
	"reflect"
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

type Resource struct {
	Table, Search string
	Global        bool
	Mode          string
	Parent        string
	Order         string
}

var resources = map[string]Resource{
	"/api.shop/lists":                              {Table: "shop", Search: "name"},
	"/api.shop_group/lists":                        {Table: "shop_group", Search: "name"},
	"/api.shop_group/simple_lists":                 {Table: "shop_group", Search: "name"},
	"/api.product.online/lists":                    {Table: "product", Search: "name"},
	"/api.product.collect/lists":                   {Table: "collect_item", Search: "title"},
	"/api.product.collect/detail":                  {Table: "collect_item"},
	"/api.product.favorite/lists":                  {Table: "favorite_item", Search: "title"},
	"/api.product.import_logs/index":               {Table: "import_log", Search: "offer_id"},
	"/api.ailisting.draft/lists":                   {Table: "ai_task", Mode: "listing"},
	"/api.watermark/templates":                     {Table: "watermark_template", Search: "name"},
	"/api.watermark/logs":                          {Table: "watermark_log"},
	"/api.kick_follow_sell/watch_list":             {Table: "patrol_item", Search: "name"},
	"/api.kick_follow_sell/tasks":                  {Table: "patrol_task"},
	"/api.order.ozon/lists":                        {Table: "order", Search: "posting_number", Mode: "fbs"},
	"/api.order.ozon_fbp/lists":                    {Table: "order", Search: "posting_number", Mode: "fbp"},
	"/api.order.refund/list":                       {Table: "refund", Search: "return_number"},
	"/api.order.refund/detail":                     {Table: "refund"},
	"/api.order.message/template_list":             {Table: "order_message_template"},
	"/api.order.message/send_record_list":          {Table: "order_message_record"},
	"/api.order.ozon_customer_mark/lists":          {Table: "customer_mark", Search: "customer_name"},
	"/api.order.color/lists":                       {Table: "order_color_tag", Order: "sort ASC, id ASC"},
	"/api.order.ozonCarriage/lists":                {Table: "ogl_carriage"},
	"/api.order.ozonCarriage/get":                  {Table: "ogl_carriage"},
	"/api.order.ozonCloudForecast/lists":           {Table: "forecast", Search: "posting_number"},
	"/api.ozon_ad/campaigns":                       {Table: "ad_campaign", Search: "title"},
	"/api.ozon_ad/campaign_detail":                 {Table: "ad_campaign"},
	"/api.ozon_ad/campaign_products":               {Table: "ad_campaign_product"},
	"/api.ozon_ad/cpo_list":                        {Table: "ad_cpo_product"},
	"/api.ozon_ad/schedule_strategy_list":          {Table: "ad_strategy", Search: "title"},
	"/api.ozon_ad/schedule_strategy_campaigns":     {Table: "ad_strategy_campaign", Parent: "ad_strategy"},
	"/api.ozon_ad/schedule_strategy_logs":          {Table: "ad_strategy_log", Parent: "ad_strategy"},
	"/api.product.actions/action_list":             {Table: "promotion_action", Search: "title"},
	"/api.product.actions/product_list":            {Table: "promotion_action_product", Search: "offer_id"},
	"/api.product.ozon_action/autoAddProductsList": {Table: "promotion_auto_add"},
	"/api.selection.category/lists":                {Table: "sel_category", Search: "name", Global: true},
	"/api.source.ali1688/accounts":                 {Table: "ali_account"},
	"/api.source.purchase/order_list":              {Table: "purchase_order", Search: "order_no"},
	"/api.source.demand/lists":                     {Table: "purchase_demand", Search: "title"},
	"/api.source.demand/goods":                     {Table: "purchase_demand"},
	"/api.source.goods/lists":                      {Table: "source_goods", Search: "offer_id"},
	"/api.async_task/lists":                        {Table: "async_task"},
	"/api.notification/lists":                      {Table: "notification", Search: "title"},
	"/api.user/score_logs":                         {Table: "score_log"},
	"/api.user/vip_redeem_records":                 {Table: "vip_redeem_record"},
	"/api.device/get_device_list":                  {Table: "user_device"},
	"/api.ai/images_history":                       {Table: "media_record", Mode: "image"},
	"/api.ai/images_by_batch":                      {Table: "ai_task", Mode: "image"},
}

func columns(table string) map[string]bool {
	result := map[string]bool{}
	record := model.NewRecord(table)
	if record == nil {
		return result
	}
	typ := reflect.TypeOf(record).Elem()
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name != "" && name != "-" {
			result[name] = true
		}
	}
	return result
}
func (s *Server) query(db *gorm.DB, p service.Principal, r Resource, input Params, ignoreStatus bool) (*gorm.DB, error) {
	q := service.Owned(db, r.Table, p.UserID)
	if r.Table == "favorite_item" {
		q = favoriteQuery(db, p, input)
	}
	if r.Global {
		q = db.Table(r.Table)
	}
	if r.Parent != "" {
		q = db.Table(r.Table).Where("strategy_id IN (?)", service.Owned(db, r.Parent, p.UserID).Select("id"))
		if input.Uint("id") > 0 {
			q = q.Where("strategy_id = ?", input.Uint("id"))
		}
	}
	if r.Mode != "" {
		if r.Table == "order" {
			if r.Mode == "fbs" {
				q = q.Where("mode IN ?", []string{"fbs", "rfbs"})
			} else {
				q = q.Where("mode IN ?", []string{"fbp", "fbo"})
			}
		} else if r.Table == "ai_task" || r.Table == "media_record" {
			q = q.Where("type = ?", r.Mode)
		}
	}
	cols := columns(r.Table)
	shops, err := input.IDs("shop_ids")
	if err != nil {
		return nil, err
	}
	if input.Uint("shop_id") > 0 {
		shops = append(shops, input.Uint("shop_id"))
	}
	shops = service.Unique(shops)
	if len(shops) > 0 {
		if err := service.CheckShops(db, p.UserID, shops); err != nil {
			return nil, err
		}
		if cols["shop_id"] {
			q = q.Where("shop_id IN ?", shops)
		}
	}
	if keyword := input.String("keyword"); keyword != "" && r.Search != "" && r.Table != "favorite_item" {
		if r.Table == "product" && input.String("search_mode") == "exact" {
			q = q.Where("name = ?", keyword)
		} else {
			q = q.Where(r.Search+" LIKE ?", "%"+escapeLike(keyword)+"%")
		}
	}
	if r.Table == "product" {
		if !ignoreStatus {
			q = onlineStatusQuery(q, input.String("status_group"))
		}
		if code := input.String("code"); code != "" {
			if sku, e := strconv.ParseUint(code, 10, 64); e == nil && sku > 0 {
				q = q.Where("offer_id = ? OR id IN (?)", code, db.Model(&model.ProductSKU{}).Select("product_id").Where("ozon_sku = ?", sku))
			} else {
				q = q.Where("offer_id = ?", code)
			}
		}
		for _, field := range []string{"price", "weight"} {
			column := field
			if field == "weight" {
				column = "weight_g"
			}
			for _, bound := range []string{"min", "max"} {
				if raw := input.String(field + "_" + bound); raw != "" {
					v, e := decimal.NewFromString(raw)
					if e != nil || v.IsNegative() {
						return nil, apperr.Bad("价格和重量范围须为非负数")
					}
					op := ">="
					if bound == "max" {
						op = "<="
					}
					q = q.Where(column+" "+op+" ?", v)
				}
			}
			if input.String(field+"_min") != "" && input.String(field+"_max") != "" {
				lo, _ := decimal.NewFromString(input.String(field + "_min"))
				hi, _ := decimal.NewFromString(input.String(field + "_max"))
				if lo.GreaterThan(hi) {
					return nil, apperr.Bad("最小值不能大于最大值")
				}
			}
		}
	}
	for _, key := range []string{"status", "state", "platform", "api_client_id", "offer_id", "import_status", "type", "biz", "group_id", "category_id", "parent_id", "campaign_id", "action_id", "customer_id", "is_read"} {
		if ignoreStatus && (key == "status" || key == "state") {
			continue
		}
		value := input.String(key)
		if value != "" && value != "all" && cols[key] {
			q = q.Where(map[string]any{key: value})
		}
	}
	if input.String("name") != "" && cols["name"] {
		q = q.Where("name LIKE ?", "%"+escapeLike(input.String("name"))+"%")
	}
	for _, key := range []string{"price", "weight", "created_at", "date"} {
		values := input.Strings(key + "_range")
		if len(values) == 0 {
			continue
		}
		if len(values) != 2 {
			return nil, apperr.Bad("区间需要起始值和结束值")
		}
		column := key
		if key == "weight" {
			column = "weight_g"
		}
		if key == "date" {
			column = "created_at"
		}
		if !cols[column] {
			continue
		}
		if column == "created_at" {
			start, err := parseInputTime(values[0])
			if err != nil {
				return nil, err
			}
			end, err := parseInputTime(values[1])
			if err != nil {
				return nil, err
			}
			if len(values[1]) == 10 {
				end = end.Add(24*time.Hour - time.Millisecond)
			}
			if start.After(end) {
				return nil, apperr.Bad("开始时间不能大于结束时间")
			}
			q = q.Where(column+" BETWEEN ? AND ?", start, end)
		} else {
			start, e1 := decimal.NewFromString(values[0])
			end, e2 := decimal.NewFromString(values[1])
			if e1 != nil || e2 != nil {
				return nil, apperr.Bad("数值区间无效")
			}
			if start.GreaterThan(end) {
				return nil, apperr.Bad("最小值不能大于最大值")
			}
			q = q.Where(column+" BETWEEN ? AND ?", start, end)
		}
	}
	return q, nil
}
func escapeLike(value string) string {
	return strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(value)
}
func parseInputTime(value string) (time.Time, error) {
	zone, _ := time.LoadLocation("Asia/Shanghai")
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02", time.RFC3339} {
		if t, err := time.ParseInLocation(layout, value, zone); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, apperr.Bad("日期格式无效")
}

func (s *Server) list(r Resource) Handler {
	return func(c *gin.Context, db *gorm.DB, p service.Principal, input Params) (any, error) {
		q, err := s.query(db, p, r, input, false)
		if err != nil {
			return nil, err
		}
		if strings.HasSuffix(c.FullPath(), "/detail") || strings.HasSuffix(c.FullPath(), "/get") || strings.HasSuffix(c.FullPath(), "/campaign_detail") {
			record := model.NewRecord(r.Table)
			if input.Uint("id") > 0 {
				q = q.Where("id = ?", input.Uint("id"))
			} else if input.String("campaign_id") != "" {
				q = q.Where("campaign_id = ?", input.String("campaign_id"))
			} else {
				return nil, apperr.Bad("id 必填")
			}
			if err := q.Take(record).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return nil, apperr.Missing()
				}
				return nil, err
			}
			return record, nil
		}
		page, size := input.Int("page", 1), input.Int("page_size", 10)
		if page < 1 {
			page = 1
		}
		if size < 1 {
			size = 10
		}
		if size > 200 {
			size = 200
		}
		if page > 10000 {
			return nil, apperr.Bad("分页过深，请缩小筛选范围或导出")
		}
		var total int64
		if err := q.Count(&total).Error; err != nil {
			return nil, err
		}
		order := r.Order
		if order == "" {
			order = "id DESC"
		}
		field := input.String("sort_field")
		allowed := map[string]bool{"id": true, "created_at": true, "price": true, "stock": true, "weight_g": true, "sold_count": true, "gmv": true, "sales": true, "revenue": true, "amount": true}
		if allowed[field] && columns(r.Table)[field] {
			direction := "ASC"
			if input.String("sort_order") == "desc" {
				direction = "DESC"
			}
			order = field + " " + direction + ", id DESC"
		}
		list := model.NewList(r.Table)
		if list == nil {
			return nil, fmt.Errorf("unknown resource")
		}
		if err := q.Order(order).Offset((page - 1) * size).Limit(size).Find(list).Error; err != nil {
			return nil, err
		}
		var output any = list
		if r.Table == "product" {
			rows, _ := normalize(list).([]any)
			ids := []uint64{}
			for _, row := range rows {
				ids = append(ids, service.Uint(row.(map[string]any)["id"]))
			}
			var skus []model.ProductSKU
			if len(ids) > 0 {
				if err := db.Where("product_id IN ?", ids).Order("id").Find(&skus).Error; err != nil {
					return nil, err
				}
			}
			byProduct := map[uint64][]string{}
			for _, sku := range skus {
				if sku.OzonSKU > 0 {
					byProduct[sku.ProductID] = append(byProduct[sku.ProductID], fmt.Sprint(sku.OzonSKU))
				}
			}
			for _, row := range rows {
				m := row.(map[string]any)
				m["skus"] = byProduct[service.Uint(m["id"])]
				m["status_group"] = onlineProductStatus(m)
			}
			output = rows
		}
		if columns(r.Table)["shop_id"] && !r.Global {
			rows, ok := normalize(output).([]any)
			if ok {
				ids := []uint64{}
				for _, row := range rows {
					m, _ := row.(map[string]any)
					if id := service.Uint(m["shop_id"]); id > 0 {
						ids = append(ids, id)
					}
				}
				var shops []model.Shop
				if len(ids) > 0 {
					if err := service.Owned(db, "shop", p.UserID).Where("id IN ?", service.Unique(ids)).Find(&shops).Error; err != nil {
						return nil, err
					}
				}
				names := map[uint64]string{}
				for _, shop := range shops {
					names[shop.ID] = shop.Name
				}
				for _, row := range rows {
					if m, ok := row.(map[string]any); ok {
						m["shop_name"] = names[service.Uint(m["shop_id"])]
					}
				}
				output = rows
			}
		}
		return map[string]any{"list": output, "total": total, "page": page, "page_size": size}, nil
	}
}
func (s *Server) counts(r Resource) Handler {
	if r.Table == "product" {
		r.Search = "name"
	}
	return func(c *gin.Context, db *gorm.DB, p service.Principal, input Params) (any, error) {
		q, err := s.query(db, p, r, input, true)
		if err != nil {
			return nil, err
		}
		var rows []struct {
			Status string
			N      int64
		}
		if err := q.Select("status,COUNT(*) AS n").Group("status").Scan(&rows).Error; err != nil {
			return nil, err
		}
		result := map[string]int64{"all": 0}
		if r.Table == "product" {
			for _, group := range []string{"selling", "ready", "error", "offline", "archived", "other"} {
				var n int64
				base, e := s.query(db, p, r, input, true)
				if e != nil {
					return nil, e
				}
				if e = onlineStatusQuery(base, group).Count(&n).Error; e != nil {
					return nil, e
				}
				result[group] = n
				result["all"] += n
			}
			return result, nil
		}
		for _, r := range rows {
			result[r.Status] = r.N
			result["all"] += r.N
		}
		return result, nil
	}
}
