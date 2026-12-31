package httpapi

import (
	"encoding/json"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) registerListing() {
	s.add("POST", "/api.product.listing/save_draft", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		shops, err := in.IDs("shop_ids")
		if err != nil {
			return nil, err
		}
		if err = service.CheckShops(db, p.UserID, shops); err != nil {
			return nil, err
		}
		editor := service.Map(in["editor"])
		if len(editor) == 0 || len(model.Encode(editor)) > 2<<20 {
			return nil, apperr.Bad("商品草稿为空或超过 2MB")
		}
		collect := model.CollectItem{}
		if id := in.Uint("collect_id"); id != 0 {
			if err = service.Owned(db, "collect_item", p.UserID).Where("id = ?", id).Take(&collect).Error; err != nil {
				return nil, apperr.Missing()
			}
		} else {
			collect = model.CollectItem{UserID: p.UserID, Platform: "manual", Title: "手动商品草稿", DetailJSON: model.Encode(map[string]any{})}
			if err = db.Create(&collect).Error; err != nil {
				return nil, err
			}
		}
		if title := strings.TrimSpace(service.Str(service.Map(editor["form"])["name"])); title != "" {
			if len([]rune(title)) > 500 {
				return nil, apperr.Bad("商品标题最多 500 字")
			}
			if err = db.Model(&collect).Update("title", title).Error; err != nil {
				return nil, err
			}
		}
		var draft model.CollectDraft
		err = service.Owned(db, "collect_draft", p.UserID).Where("collect_id = ? AND status = 0", collect.ID).Take(&draft).Error
		if err != nil && err != gorm.ErrRecordNotFound {
			return nil, err
		}
		draft.UserID, draft.CollectID = p.UserID, collect.ID
		draft.ShopIds = model.Encode(shops)
		draft.PayloadJSON = model.Encode(map[string]any{"editor": editor, "items": in["items"]})
		if err = db.Save(&draft).Error; err != nil {
			return nil, err
		}
		if err = db.Model(&collect).Update("draft_id", draft.ID).Error; err != nil {
			return nil, err
		}
		return map[string]any{"id": draft.ID, "collect_id": collect.ID}, nil
	})
	s.add("GET", "/api.product.collect/draft", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		id := in.Uint("collect_id")
		if err := service.CheckIDs(db, "collect_item", p.UserID, []uint64{id}); err != nil {
			return nil, err
		}
		var draft model.CollectDraft
		err := service.Owned(db, "collect_draft", p.UserID).Where("collect_id = ? AND status = 0", id).Order("id DESC").Take(&draft).Error
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": draft.ID, "collect_id": draft.CollectID, "shop_ids": draft.ShopIds, "payload_json": json.RawMessage(draft.PayloadJSON), "status": draft.Status}, nil
	})
	s.add("POST", "/api.product.ai/parse_skus", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		text := in.String("text")
		if len(strings.Split(text, "\n")) > 1000 {
			return nil, apperr.Bad("最多解析 1000 行")
		}
		price, _ := decimal.NewFromString(in.String("default_price"))
		valid, invalid := service.ParseSKUs(text, in.String("format"), price)
		return map[string]any{"valid": valid, "invalid": invalid, "total": len(valid) + len(invalid)}, nil
	})
	s.add("POST", "/api.product.ai/submit_skus", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		shops, err := in.IDs("shop_ids")
		if err != nil {
			return nil, err
		}
		var rows []service.SKURow
		if in["rows"] != nil {
			if err := decode(in["rows"], &rows); err != nil {
				return nil, err
			}
		} else {
			price, _ := decimal.NewFromString(in.String("default_price"))
			var invalid []any
			rows, invalid = service.ParseSKUs(in.String("text"), in.String("format"), price)
			if len(invalid) > 0 {
				return nil, &apperr.Error{Status: 400, Code: "INVALID_SKU_ROWS", Message: "输入包含无效 SKU 行", Data: map[string]any{"invalid": invalid}}
			}
		}
		items := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			if row.Weight > 0 || len(row.Dimensions) > 0 {
				return nil, apperr.New(422, "SKU_DIMENSIONS_REQUIRE_DRAFT", "按 SKU 跟卖接口不支持修改重量和尺寸，请使用完整商品草稿刊登")
			}
			item := service.Map(row)
			if row.OfferID == "" {
				delete(item, "offer_id")
			}
			items = append(items, item)
		}
		return s.App.SubmitListing(db, p, shops, items, true, c.GetString("trace_id"))
	})
	s.add("POST", "/api.product.ai/submit", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		shops, err := in.IDs("shop_ids")
		if err != nil {
			return nil, err
		}
		var items []map[string]any
		if err := decode(in["items"], &items); err != nil {
			return nil, err
		}
		var favorite model.FavoriteItem
		if id := in.Uint("favorite_id"); id != 0 {
			if len(items) == 0 || len(items) > 100 {
				return nil, apperr.Bad("收藏编辑上架支持 1～100 个变体")
			}
			if err := service.Owned(db, "favorite_item", p.UserID).Where("id = ?", id).Take(&favorite).Error; err != nil {
				return nil, apperr.Missing()
			}
		}
		result, err := s.App.SubmitListing(db, p, shops, items, false, c.GetString("trace_id"))
		if err != nil {
			return nil, err
		}
		if favorite.ID != 0 {
			if err := db.Model(&favorite).Update("is_imported", 1).Error; err != nil {
				return nil, err
			}
			if favorite.Platform == "ozon" {
				taskID := service.Str(service.Map(result)["task_id"])
				if err := service.Owned(db, "import_log", p.UserID).Where("task_id = ?", taskID).Update("source_sku", favorite.ItemID).Error; err != nil {
					return nil, err
				}
			}
		}
		return result, nil
	})
	s.add("POST", "/api.product.collect/import_ozon", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		ids, err := in.IDs("ids")
		if err != nil {
			return nil, err
		}
		if err := service.CheckIDs(db, "collect_item", p.UserID, ids); err != nil {
			return nil, err
		}
		shops, err := in.IDs("shop_ids")
		if err != nil {
			return nil, err
		}
		items := []map[string]any{}
		for _, id := range ids {
			var draft model.CollectDraft
			if err := service.Owned(db, "collect_draft", p.UserID).Where("collect_id = ? AND status = 0", id).Order("id DESC").Take(&draft).Error; err != nil {
				return nil, apperr.Bad("请先保存完整商品草稿")
			}
			var payload map[string]any
			if err := json.Unmarshal(draft.PayloadJSON, &payload); err != nil {
				return nil, err
			}
			if payload["editor"] != nil {
				var variants []map[string]any
				if err := decode(payload["items"], &variants); err != nil || len(variants) == 0 {
					return nil, apperr.Bad("草稿尚未填完整，请进入编辑页核对后保存")
				}
				items = append(items, variants...)
			} else {
				items = append(items, payload)
			}
		}
		return s.App.SubmitListing(db, p, shops, items, false, c.GetString("trace_id"))
	})
	s.add("GET", "/api.product.import_logs/cookie_payload", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var log model.ImportLog
		if err := service.Owned(db, "import_log", p.UserID).Where("id = ? AND import_type = ?", in.Uint("id"), "cookie").Take(&log).Error; err != nil {
			return nil, apperr.Missing()
		}
		var items []model.ImportLogItem
		if err := db.Where("import_log_id = ?", log.ID).Find(&items).Error; err != nil {
			return nil, err
		}
		payloads := []any{}
		for _, item := range items {
			payloads = append(payloads, json.RawMessage(item.RawJSON))
		}
		return map[string]any{"shop_id": log.ShopID, "items": payloads}, nil
	})
	s.add("POST", "/api.product.import_logs/cookie_result", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var log model.ImportLog
		if err := service.Owned(db, "import_log", p.UserID).Where("id = ? AND import_type = ?", in.Uint("id"), "cookie").Take(&log).Error; err != nil {
			return nil, apperr.Missing()
		}
		if log.ImportStatus == "success" || log.ImportStatus == "failed" {
			return nil, apperr.Conflict("上架结果已回传")
		}
		if !service.Bool(in["confirmed"]) || strings.TrimSpace(in.String("message")) == "" || len(in.String("message")) > 2000 {
			return nil, apperr.Bad("请确认全部商品的站点结果并填写说明（最多 2000 字节）")
		}
		status := "failed"
		if service.Bool(in["success"]) {
			status = "success"
		}
		return nil, db.Model(&log).Updates(map[string]any{"import_status": status, "progress": 100, "fail_reason": in.String("message")}).Error
	})
}
