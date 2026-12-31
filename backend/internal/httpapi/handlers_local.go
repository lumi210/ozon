package httpapi

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
)

func (s *Server) registerLocal() {
	for _, def := range []struct{ Method, Path, Table, Fields string }{
		{"POST", "/api.shop_group/add", "shop_group", "name,default_stock,auto_stock_enabled,remark"},
		{"POST", "/api.shop_group/edit", "shop_group", "name,default_stock,auto_stock_enabled,remark"},
		{"POST", "/api.source.goods/save", "source_goods", "offer_id,title,platform,source_price,seller_name,url,package_weight_g,remark"},
		{"POST", "/api.watermark/create", "watermark_template", "name,type,content,image_url,position,opacity,scale,font_size,color"},
		{"PUT", "/api.watermark/update", "watermark_template", "name,type,content,image_url,position,opacity,scale,font_size,color"},
	} {
		s.add(def.Method, def.Path, false, true, s.saveResource(def.Table, strings.Split(def.Fields, ",")...))
	}
	for _, def := range []struct{ Method, Path, Table string }{
		{"POST", "/api.shop_group/batch_delete", "shop_group"}, {"DELETE", "/api.product.collect/del", "collect_item"}, {"DELETE", "/api.product.collect/delete_draft", "collect_draft"},
		{"DELETE", "/api.product.favorite/del", "favorite_item"}, {"DELETE", "/api.product.import_logs/delete", "import_log"}, {"DELETE", "/api.watermark/delete", "watermark_template"},
		{"DELETE", "/api.ailisting.draft/delete", "ai_task"}, {"POST", "/api.source.goods/delete", "source_goods"}, {"POST", "/api.source.ali1688/delete_account", "ali_account"},
		{"POST", "/api.order.refund/batch_delete", "refund"},
	} {
		s.add(def.Method, def.Path, false, true, s.deleteResource(def.Table))
	}
	for _, def := range []struct{ Path, Table string }{{"/api.product.collect/clear_collect_box", "collect_item"}, {"/api.product.favorite/clear", "favorite_item"}} {
		table := def.Table
		s.add("POST", def.Path, false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			return nil, service.Owned(db, table, p.UserID).Delete(model.NewRecord(table)).Error
		})
	}
	s.add("POST", "/api.product.collect/update_remark", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if err := service.CheckIDs(db, "collect_item", p.UserID, []uint64{in.Uint("id")}); err != nil {
			return nil, err
		}
		if len([]rune(in.String("remark"))) > 255 {
			return nil, apperr.Bad("备注最多 255 字符")
		}
		return nil, service.Owned(db, "collect_item", p.UserID).Where("id = ?", in.Uint("id")).Update("remark", in.String("remark")).Error
	})
	s.add("POST", "/api.product.collect/save_draft", false, true, s.saveDraft)
	for _, path := range []string{"/api.shop_group/add_members", "/api.shop_group/edit_members"} {
		s.add("POST", path, false, true, s.groupMembers)
	}
	s.add("POST", "/api.shop_group/set_default", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if err := service.CheckIDs(db, "shop_group", p.UserID, []uint64{in.Uint("id")}); err != nil {
			return nil, err
		}
		if err := service.Owned(db, "shop_group", p.UserID).Update("is_default", 0).Error; err != nil {
			return nil, err
		}
		return nil, service.Owned(db, "shop_group", p.UserID).Where("id = ?", in.Uint("id")).Update("is_default", 1).Error
	})
	s.add("GET", "/api.notification/unread_count", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var count int64
		err := service.Owned(db, "notification", p.UserID).Where("is_read = 0").Count(&count).Error
		return map[string]int64{"count": count, "unread_count": count}, err
	})
	s.add("GET", "/api.notification/latest_system_notice", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var n model.Notification
		err := service.Owned(db, "notification", p.UserID).Where("type = 'system'").Order("id DESC").Take(&n).Error
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return n, err
	})
	s.add("POST", "/api.notification/mark_read", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		ids, err := in.IDs("ids")
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			ids = []uint64{in.Uint("id")}
		}
		if err := service.CheckIDs(db, "notification", p.UserID, ids); err != nil {
			return nil, err
		}
		return nil, service.Owned(db, "notification", p.UserID).Where("id IN ?", ids).Update("is_read", 1).Error
	})
	s.add("POST", "/api.notification/mark_all_read", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return nil, service.Owned(db, "notification", p.UserID).Where("is_read = 0").Update("is_read", 1).Error
	})
	s.add("POST", "/api.order.ozon_customer_mark/save", false, true, s.customerMark)
	s.add("POST", "/api.order.ozon_customer_mark/batch_remove", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		ids, err := in.IDs("customer_ids")
		if err != nil || len(ids) == 0 {
			return nil, apperr.Bad("请选择买家")
		}
		return nil, service.Owned(db, "customer_mark", p.UserID).Where("customer_id IN ?", ids).Delete(&model.CustomerMark{}).Error
	})
	s.add("GET", "/api.order.ozon_customer_mark/reasons", false, false, constant([]any{map[string]any{"value": "fraud", "label": "疑似欺诈"}, map[string]any{"value": "abuse", "label": "恶意行为"}, map[string]any{"value": "other", "label": "其他"}}))
	s.add("POST", "/api.order.color/update", false, true, s.saveColors)
	s.add("POST", "/api.ozon_ad/schedule_strategy_save", false, true, s.strategySave)
	s.add("POST", "/api.ozon_ad/schedule_strategy_delete", false, true, s.deleteResource("ad_strategy"))
	s.add("POST", "/api.ozon_ad/schedule_strategy_bind", false, true, s.strategyBind)
	s.add("POST", "/api.ozon_ad/schedule_strategy_unbind", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if err := service.CheckIDs(db, "ad_strategy", p.UserID, []uint64{in.Uint("id")}); err != nil {
			return nil, err
		}
		return nil, db.Where("strategy_id = ? AND campaign_id = ?", in.Uint("id"), in.String("campaign_id")).Delete(&model.AdStrategyCampaign{}).Error
	})
	s.add("GET", "/api.kick_follow_sell/config", false, false, constant(map[string]any{"interval_seconds": 60, "concurrency": 2, "kick_modes": []string{"instant", "next_day"}, "daily_limit": 200}))
	s.add("POST", "/api.kick_follow_sell/watch_add", false, true, s.patrolAdd)
	s.add("POST", "/api.kick_follow_sell/watch_remove", false, true, s.deleteResource("patrol_item"))
	s.add("POST", "/api.kick_follow_sell/create", false, true, s.patrolCreate)
	s.add("POST", "/api.kick_follow_sell/refresh", false, true, s.patrolRefresh)
	s.add("POST", "/api.kick_follow_sell/cancel", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		result := service.Owned(db, "patrol_task", p.UserID).Where("task_id = ? AND status IN ?", in.String("task_id"), []string{"waiting", "running"}).Updates(map[string]any{"status": "stopped", "finished_at": service.Now()})
		if result.Error != nil {
			return nil, result.Error
		}
		if result.RowsAffected == 0 {
			return nil, apperr.Conflict("巡查任务不存在或已结束")
		}
		return nil, nil
	})
	s.add("POST", "/api.selection.follow/edit", false, true, s.followSave)
	s.add("POST", "/api.source.goods/batch_save", false, true, s.batchSource)
	s.add("POST", "/api.source.demand/cancel", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if err := service.CheckIDs(db, "purchase_demand", p.UserID, []uint64{in.Uint("id")}); err != nil {
			return nil, err
		}
		result := service.Owned(db, "purchase_demand", p.UserID).Where("id = ? AND status IN ?", in.Uint("id"), []string{"pending", "partial"}).Update("status", "canceled")
		if result.Error != nil {
			return nil, result.Error
		}
		if result.RowsAffected != 1 {
			return nil, apperr.Conflict("当前采购需求不能取消")
		}
		return nil, nil
	})
	s.add("POST", "/api.source.purchase/link_posting", false, true, s.purchaseLink)
	s.add("POST", "/api.source.purchase/unlink_posting", false, true, s.purchaseUnlink)
	s.add("GET", "/api.dashboard/index", false, false, s.dashboard)
	s.add("GET", "/api.datascreen/stats", false, false, s.dashboard)
	s.add("GET", "/api.datascreen/orders", false, false, s.list(Resource{Table: "order", Search: "posting_number"}))
	s.add("GET", "/api.datascreen/trends", false, false, s.trends)
	s.add("GET", "/api.datascreen/topshopsapi", false, false, s.topShops)
	s.add("GET", "/api.datascreen/topproductsapi", false, false, s.topProducts)
	s.add("GET", "/api.selection.index/overview", false, false, s.selectionOverview)
}
func constant(value any) Handler {
	return func(_ *gin.Context, _ *gorm.DB, _ service.Principal, _ Params) (any, error) { return value, nil }
}
func (s *Server) saveResource(table string, fields ...string) Handler {
	return func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		values := pick(in, fields...)
		if len(values) == 0 {
			return nil, apperr.Bad("没有可保存的字段")
		}
		for _, key := range []string{"name", "offer_id"} {
			for _, field := range fields {
				if field == key && in.Uint("id") == 0 && strings.TrimSpace(in.String(key)) == "" {
					return nil, apperr.Bad(key + " 必填")
				}
			}
		}
		if table == "watermark_template" {
			if !contains([]string{"text", "image"}, in.String("type")) {
				return nil, apperr.Bad("水印类型只能为 text 或 image")
			}
			if pos := in.Int("position", 5); pos < 1 || pos > 9 {
				return nil, apperr.Bad("水印位置应为 1～9")
			}
			for _, field := range []string{"opacity", "scale"} {
				if in[field] != nil {
					d, err := decimal.NewFromString(in.String(field))
					if err != nil || d.IsNegative() || d.GreaterThan(decimal.NewFromInt(1)) {
						return nil, apperr.Bad("水印透明度和缩放比例须在 0～1 之间")
					}
				}
			}
		}
		if in["source_price"] != nil {
			d, err := decimal.NewFromString(in.String("source_price"))
			if err != nil || d.IsNegative() {
				return nil, apperr.Bad("货源价格必须大于等于零")
			}
		}
		id := in.Uint("id")
		if strings.HasSuffix(c.FullPath(), "/edit") || strings.HasSuffix(c.FullPath(), "/update") {
			if id == 0 {
				return nil, apperr.Bad("编辑操作必须提供 id")
			}
		}
		if id > 0 {
			if err := service.CheckIDs(db, table, p.UserID, []uint64{id}); err != nil {
				return nil, err
			}
			if err := service.Owned(db, table, p.UserID).Where("id = ?", id).Updates(values).Error; err != nil {
				return nil, err
			}
			record := model.NewRecord(table)
			if err := db.First(record, id).Error; err != nil {
				return nil, err
			}
			return record, nil
		}
		values["user_id"] = p.UserID
		record := model.NewRecord(table)
		if err := decode(values, record); err != nil {
			return nil, err
		}
		if err := db.Create(record).Error; err != nil {
			return nil, err
		}
		return record, nil
	}
}
func (s *Server) deleteResource(table string) Handler {
	return func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		ids, err := in.IDs("ids")
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			ids = []uint64{in.Uint("id")}
		}
		if err := service.CheckIDs(db, table, p.UserID, ids); err != nil {
			return nil, err
		}
		if table == "ad_strategy" {
			if err := db.Where("strategy_id IN ?", ids).Delete(&model.AdStrategyCampaign{}).Error; err != nil {
				return nil, err
			}
		}
		if table == "shop_group" {
			if err := db.Where("group_id IN ?", ids).Delete(&model.ShopGroupMember{}).Error; err != nil {
				return nil, err
			}
			if err := service.Owned(db, "shop", p.UserID).Where("group_id IN ?", ids).Update("group_id", 0).Error; err != nil {
				return nil, err
			}
		}
		return nil, service.Owned(db, table, p.UserID).Where("id IN ?", ids).Delete(model.NewRecord(table)).Error
	}
}
func (s *Server) saveDraft(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	collect := in.Uint("collect_id")
	if collect == 0 {
		collect = in.Uint("id")
	}
	if err := service.CheckIDs(db, "collect_item", p.UserID, []uint64{collect}); err != nil {
		return nil, err
	}
	shops, err := in.IDs("shop_ids")
	if err != nil {
		return nil, err
	}
	if err := service.CheckShops(db, p.UserID, shops); err != nil {
		return nil, err
	}
	var draft model.CollectDraft
	find := service.Owned(db, "collect_draft", p.UserID).Where("collect_id = ? AND status = 0", collect).Take(&draft).Error
	if find != nil && find != gorm.ErrRecordNotFound {
		return nil, find
	}
	if draft.ID == 0 {
		draft.UserID = p.UserID
		draft.CollectID = collect
	}
	draft.ShopIds = model.Encode(shops)
	payload := in["payload"]
	if payload == nil {
		payload = in["payload_json"]
	}
	if payload == nil {
		return nil, apperr.Bad("payload 必填")
	}
	draft.PayloadJSON = model.Encode(payload)
	if err := db.Save(&draft).Error; err != nil {
		return nil, err
	}
	if err := service.Owned(db, "collect_item", p.UserID).Where("id = ?", collect).Update("draft_id", draft.ID).Error; err != nil {
		return nil, err
	}
	return draft, nil
}
func (s *Server) groupMembers(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	id := in.Uint("id")
	if err := service.CheckIDs(db, "shop_group", p.UserID, []uint64{id}); err != nil {
		return nil, err
	}
	shops, err := in.IDs("shop_ids")
	if err != nil {
		return nil, err
	}
	if err := service.CheckShops(db, p.UserID, shops); err != nil {
		return nil, err
	}
	if strings.HasSuffix(c.FullPath(), "/edit_members") {
		if err := db.Where("group_id = ?", id).Delete(&model.ShopGroupMember{}).Error; err != nil {
			return nil, err
		}
		if err := service.Owned(db, "shop", p.UserID).Where("group_id = ?", id).Update("group_id", 0).Error; err != nil {
			return nil, err
		}
	}
	for _, shop := range shops {
		if err := db.Where("shop_id = ? AND group_id <> ?", shop, id).Delete(&model.ShopGroupMember{}).Error; err != nil {
			return nil, err
		}
		member := model.ShopGroupMember{GroupID: id, ShopID: shop}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&member).Error; err != nil {
			return nil, err
		}
	}
	if len(shops) > 0 {
		if err := service.Owned(db, "shop", p.UserID).Where("id IN ?", shops).Update("group_id", id).Error; err != nil {
			return nil, err
		}
	}
	return nil, nil
}
func (s *Server) customerMark(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	if in.Uint("customer_id") == 0 {
		return nil, apperr.Bad("customer_id 必填")
	}
	mark := model.CustomerMark{UserID: p.UserID, CustomerID: in.Uint("customer_id"), CustomerName: in.String("customer_name"), Reasons: model.Encode(in.Strings("reasons")), Remark: in.String("remark")}
	if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}, {Name: "customer_id"}}, DoUpdates: clause.AssignmentColumns([]string{"customer_name", "reasons", "remark", "updated_at"})}).Create(&mark).Error; err != nil {
		return nil, err
	}
	return mark, nil
}
func (s *Server) saveColors(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	var tags []model.OrderColorTag
	if err := decode(in["tags"], &tags); err != nil {
		return nil, err
	}
	if len(tags) > 20 {
		return nil, apperr.Bad("最多设置 20 个标签")
	}
	if err := service.Owned(db, "order_color_tag", p.UserID).Delete(&model.OrderColorTag{}).Error; err != nil {
		return nil, err
	}
	for i := range tags {
		tags[i].ID = 0
		tags[i].UserID = p.UserID
		tags[i].Sort = int64(i)
		if len(tags[i].Color) != 7 || !strings.HasPrefix(tags[i].Color, "#") {
			return nil, apperr.Bad("颜色须为 #RRGGBB")
		}
		if err := db.Create(&tags[i]).Error; err != nil {
			return nil, err
		}
	}
	return tags, nil
}

func (s *Server) patrolAdd(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	ids, err := in.IDs("ids")
	if err != nil {
		return nil, err
	}
	if err := service.CheckIDs(db, "product", p.UserID, ids); err != nil {
		return nil, err
	}
	var products []model.Product
	if err := service.Owned(db, "product", p.UserID).Where("id IN ?", ids).Find(&products).Error; err != nil {
		return nil, err
	}
	for _, product := range products {
		if product.Status != "selling" {
			return nil, apperr.Conflict("仅销售中的商品可以加入巡查")
		}
		var sku model.ProductSKU
		if err := db.Where("product_id = ? AND ozon_sku > 0", product.ID).Take(&sku).Error; err != nil {
			return nil, apperr.Bad("商品尚未生成 SKU")
		}
		row := model.PatrolItem{UserID: p.UserID, ShopID: product.ShopID, ProductID: product.ID, SKU: fmt.Sprint(sku.OzonSKU), Name: product.Name, Image: product.PrimaryImage, Price: product.Price}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return nil, err
		}
	}
	return map[string]any{"added": len(products)}, nil
}
func (s *Server) patrolCreate(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	if _, err := service.Shop(db, p.UserID, in.Uint("shop_id")); err != nil {
		return nil, err
	}
	skus := in.Strings("skus")
	if len(skus) == 0 || len(skus) > 200 {
		return nil, apperr.Bad("单次巡查 1～200 个 SKU")
	}
	seen := map[string]bool{}
	for _, sku := range skus {
		if !regexp.MustCompile(`^[0-9]{1,20}$`).MatchString(sku) || seen[sku] {
			return nil, apperr.Bad("SKU 必须为不重复的数字")
		}
		seen[sku] = true
	}
	mode := in.String("kick_mode")
	if !contains([]string{"instant", "next_day"}, mode) {
		return nil, apperr.Bad("巡查模式无效")
	}
	row := model.PatrolTask{UserID: p.UserID, TaskID: "P-" + cryptox.Random(16), Mode: "batch", KickMode: mode, Total: int64(len(skus)), Status: "waiting", ResultJSON: model.Encode(map[string]any{"shop_id": in.Uint("shop_id"), "skus": skus})}
	if err := db.Create(&row).Error; err != nil {
		return nil, err
	}
	return map[string]any{"task_id": row.TaskID, "total": row.Total, "executor": "plugin"}, nil
}
func (s *Server) patrolRefresh(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	var task model.PatrolTask
	if err := service.Locked(service.Owned(db, "patrol_task", p.UserID)).Where("task_id = ?", in.String("task_id")).Take(&task).Error; err != nil {
		return nil, apperr.Missing()
	}
	if task.Status == "stopped" || task.Status == "success" || task.Status == "failed" {
		return nil, apperr.Conflict("巡查任务已结束")
	}
	done := int64(in.Int("done", 0))
	if done < task.Done || done > task.Total {
		return nil, apperr.Bad("巡查进度无效")
	}
	// Keep execution scope; accept only numeric summaries, never seller detail.
	var summary Params
	if err := decode(in["summary"], &summary); err != nil || summary == nil {
		return nil, apperr.Bad("巡查摘要格式无效")
	}
	clean := map[string]any{}
	for _, key := range []string{"checked", "failed", "seller_count"} {
		n := summary.Int(key, 0)
		if n < 0 || n > 200000 {
			return nil, apperr.Bad("巡查摘要数字无效")
		}
		clean[key] = n
	}
	for _, key := range []string{"min_price", "max_price"} {
		v, err := decimal.NewFromString(summary.String(key))
		if err != nil || v.IsNegative() {
			return nil, apperr.Bad("巡查摘要价格无效")
		}
		clean[key] = v.Round(4)
	}
	var saved map[string]any
	if err := json.Unmarshal(task.ResultJSON, &saved); err != nil {
		return nil, err
	}
	saved["summary"] = clean
	updates := map[string]any{"done": done, "status": "running", "result_json": model.Encode(saved)}
	if done == task.Total {
		updates["status"] = "success"
		updates["finished_at"] = service.Now()
	}
	if in.String("status") == "failed" || in.String("status") == "stopped" {
		updates["status"] = in.String("status")
		updates["finished_at"] = service.Now()
	}
	return nil, db.Model(&task).Updates(updates).Error
}
func (s *Server) followSave(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	sku := in.Uint("sku")
	if sku == 0 {
		return nil, apperr.Bad("SKU 必填")
	}
	var record model.SelectionFollow
	values := pick(in, "my_price", "my_old_price")
	values["user_id"] = p.UserID
	values["ozon_sku"] = sku
	if err := decode(values, &record); err != nil {
		return nil, err
	}
	if !record.MyPrice.IsPositive() {
		return nil, apperr.Bad("跟卖价格须大于零")
	}
	if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}, {Name: "ozon_sku"}}, DoUpdates: clause.AssignmentColumns([]string{"my_price", "my_old_price"})}).Create(&record).Error; err != nil {
		return nil, err
	}
	return record, nil
}
func (s *Server) batchSource(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	rows, ok := in["rows"].([]any)
	if !ok || len(rows) == 0 || len(rows) > 1000 {
		return nil, apperr.Bad("需要 1～1000 行货源数据")
	}
	result := []any{}
	for _, raw := range rows {
		values, ok := raw.(map[string]any)
		if !ok {
			return nil, apperr.Bad("货源行格式错误")
		}
		row, err := s.saveResource("source_goods", "offer_id", "title", "platform", "source_price", "seller_name", "url", "package_weight_g", "remark")(c, db, p, Params(values))
		if err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return map[string]any{"saved": len(result)}, nil
}

func (s *Server) purchaseLink(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	id := in.Uint("demand_id")
	purchaseID := in.Uint("purchase_order_id")
	if err := service.CheckIDs(db, "purchase_demand", p.UserID, []uint64{id}); err != nil {
		return nil, err
	}
	if err := service.CheckIDs(db, "purchase_order", p.UserID, []uint64{purchaseID}); err != nil {
		return nil, err
	}
	var demand model.PurchaseDemand
	if err := service.Locked(db).First(&demand, id).Error; err != nil {
		return nil, err
	}
	qty := int64(in.Int("qty", 0))
	if qty <= 0 || qty > demand.Quantity-demand.PurchasedQty {
		return nil, apperr.Bad("关联数量超过采购需求剩余数量")
	}
	if !contains([]string{"pending", "partial"}, demand.Status) {
		return nil, apperr.Conflict("当前需求不可关联采购")
	}
	link := model.PurchaseDemandLink{DemandID: id, PurchaseOrderID: purchaseID, Qty: qty, Amount: demand.SourcePrice.Mul(decimal.NewFromInt(qty))}
	if err := db.Create(&link).Error; err != nil {
		return nil, err
	}
	demand.PurchasedQty += qty
	status := "partial"
	if demand.PurchasedQty == demand.Quantity {
		status = "purchased"
	}
	if err := db.Model(&demand).Updates(map[string]any{"purchased_qty": demand.PurchasedQty, "linked_qty": demand.PurchasedQty, "status": status, "purchase_order_id": purchaseID}).Error; err != nil {
		return nil, err
	}
	return link, nil
}
func (s *Server) purchaseUnlink(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	var link model.PurchaseDemandLink
	if err := service.Locked(db).First(&link, in.Uint("id")).Error; err != nil {
		return nil, apperr.Missing()
	}
	if err := service.CheckIDs(db, "purchase_demand", p.UserID, []uint64{link.DemandID}); err != nil {
		return nil, err
	}
	var demand model.PurchaseDemand
	if err := service.Locked(db).First(&demand, link.DemandID).Error; err != nil {
		return nil, err
	}
	if demand.Status == "arrived" || demand.Status == "canceled" {
		return nil, apperr.Conflict("已到货或已取消的需求不能解除关联")
	}
	quantity := demand.PurchasedQty - link.Qty
	if quantity < 0 {
		return nil, apperr.Conflict("需求数量不一致")
	}
	status := "partial"
	if quantity == 0 {
		status = "pending"
	}
	if err := db.Model(&demand).Updates(map[string]any{"purchased_qty": quantity, "linked_qty": quantity, "status": status}).Error; err != nil {
		return nil, err
	}
	return nil, db.Delete(&link).Error
}
func contains(values []string, key string) bool {
	for _, v := range values {
		if v == key {
			return true
		}
	}
	return false
}
