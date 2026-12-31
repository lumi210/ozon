package httpapi

import (
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) registerWorkflows() {
	s.add("GET", "/api.shop_group/auto_stock_logs", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		in["biz"] = "product.auto_stock"
		return s.list(Resource{Table: "async_task"})(c, db, p, in)
	})
	s.add("POST", "/api.shop_group/retry_auto_stock", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var task model.AsyncTask
		if err := service.Owned(db, "async_task", p.UserID).Where("task_id = ? AND biz = 'product.auto_stock'", in.String("task_id")).Take(&task).Error; err != nil {
			return nil, apperr.Missing()
		}
		return s.App.RetryTask(db, p.UserID, task.TaskID, nil)
	})

	for _, operation := range []string{"set_notify", "check_notify"} {
		operation := operation
		s.add("POST", "/api.shop/"+operation, false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			ids, err := in.IDs("ids")
			if err != nil {
				return nil, err
			}
			if len(ids) == 0 {
				ids = []uint64{in.Uint("id")}
			}
			if operation == "check_notify" {
				in["check_only"] = true
			}
			return s.App.NewTask(db, p.UserID, "shop.notify", "shop", ids, in, c.GetString("trace_id"))
		})
	}
	s.add("POST", "/api.device/send_sms_code", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if p.Delegated() {
			return nil, apperr.Forbidden()
		}
		var user model.User
		if err := db.First(&user, p.UserID).Error; err != nil {
			return nil, err
		}
		return s.App.SendSMS(c.Request.Context(), user.Mobile, "device", c.ClientIP())
	})
	for _, path := range []string{"/api.product.online/sync_product", "/api.product.online/reshelf"} {
		path := path
		s.add("POST", path, false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			ids, err := in.IDs("ids")
			if err != nil {
				return nil, err
			}
			if len(ids) == 0 {
				ids = []uint64{in.Uint("id")}
			}
			biz := "product.sync"
			if strings.HasSuffix(path, "/reshelf") {
				biz = "product.reshelf"
			}
			return s.App.NewTask(db, p.UserID, biz, "product", ids, in, c.GetString("trace_id"))
		})
	}
	s.add("GET", "/api.product.online/get_product_images", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var product model.Product
		if err := service.Owned(db, "product", p.UserID).Where("id = ?", in.Uint("id")).Take(&product).Error; err != nil {
			return nil, apperr.Missing()
		}
		return map[string]any{"images": product.ImagesJSON, "primary_image": product.PrimaryImage}, nil
	})
	s.add("GET", "/api.product.online/get_stock", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var product model.Product
		if err := service.Owned(db, "product", p.UserID).Where("id = ?", in.Uint("id")).Take(&product).Error; err != nil {
			return nil, apperr.Missing()
		}
		shop, err := service.Shop(db, p.UserID, product.ShopID)
		if err != nil {
			return nil, err
		}
		cred, err := s.App.Credentials(shop)
		if err != nil {
			return nil, err
		}
		var result any
		err = s.App.Ozon.Call(c.Request.Context(), cred, "/v1/product/info/stocks-by-warehouse/fbs", map[string]any{"offer_id": []string{product.OfferID}}, &result)
		return result, err
	})
	s.add("POST", "/api.product.online/one_click_update_stock", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		shops, err := in.IDs("shop_ids")
		if err != nil {
			return nil, err
		}
		if in.Uint("shop_id") > 0 {
			shops = append(shops, in.Uint("shop_id"))
		}
		shops = service.Unique(shops)
		if len(shops) != 1 {
			return nil, apperr.Bad("请选择一个店铺")
		}
		if err := service.CheckShops(db, p.UserID, shops); err != nil {
			return nil, err
		}
		var ids []uint64
		if err := service.Owned(db, "product", p.UserID).Where("shop_id = ? AND archived = 0", shops[0]).Limit(5001).Pluck("id", &ids).Error; err != nil {
			return nil, err
		}
		return s.App.NewTask(db, p.UserID, "product.stock", "product", ids, in, c.GetString("trace_id"))
	})
	s.add("POST", "/api.order.ozon/split_order", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if err := service.CheckIDs(db, "order", p.UserID, []uint64{in.Uint("id")}); err != nil {
			return nil, err
		}
		var items []model.OrderItem
		if err := db.Where("order_id = ?", in.Uint("id")).Find(&items).Error; err != nil {
			return nil, err
		}
		if _, err := service.SplitPackages(items, in["postings"]); err != nil {
			return nil, err
		}
		return s.App.NewTask(db, p.UserID, "order.split", "order", []uint64{in.Uint("id")}, in, c.GetString("trace_id"))
	})
	for _, field := range []string{"content", "auto_send", "shops"} {
		field := field
		s.add("POST", "/api.order.message/update_"+field, false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			code := strings.TrimSpace(in.String("code"))
			if code == "" || len(code) > 40 {
				return nil, apperr.Bad("模板代码必填且不超过 40 字节")
			}
			row := model.OrderMessageTemplate{UserID: p.UserID, Code: code}
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
				return nil, err
			}
			updates := map[string]any{}
			switch field {
			case "content":
				content := strings.TrimSpace(in.String("content_ru"))
				if content == "" || len([]rune(content)) > 4000 {
					return nil, apperr.Bad("俄文消息须为 1～4000 字符")
				}
				updates["content_ru"] = content
				updates["content_zh"] = in.String("content_zh")
			case "auto_send":
				updates["auto_send"] = service.Bool(in["enabled"])
			case "shops":
				shops, err := in.IDs("shop_ids")
				if err != nil {
					return nil, err
				}
				if err := service.CheckShops(db, p.UserID, shops); err != nil {
					return nil, err
				}
				updates["shop_ids"] = model.Encode(shops)
			}
			return nil, service.Owned(db, "order_message_template", p.UserID).Where("code = ?", code).Updates(updates).Error
		})
	}
	s.add("POST", "/api.order.message/send", false, true, s.sendMessage)
	s.add("GET", "/api.order.refund/detail", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var refund model.Refund
		if err := service.Owned(db, "refund", p.UserID).Where("id = ?", in.Uint("id")).Take(&refund).Error; err != nil {
			return nil, apperr.Missing()
		}
		shop, err := service.Shop(db, p.UserID, refund.ShopID)
		if err != nil {
			return nil, err
		}
		cred, err := s.App.Credentials(shop)
		if err != nil {
			return nil, err
		}
		id := refund.OzonReturnID
		if id == 0 {
			id = service.Uint(refund.ReturnNumber)
		}
		var result any
		err = s.App.Ozon.Call(c.Request.Context(), cred, "/v2/returns/rfbs/get", map[string]any{"return_id": id}, &result)
		return map[string]any{"refund": refund, "platform": result}, err
	})
	s.add("POST", "/api.shop/bind_watermark", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		shops, err := in.IDs("ids")
		if err != nil {
			return nil, err
		}
		if len(shops) == 0 {
			shops = []uint64{in.Uint("id")}
		}
		if err := service.CheckIDs(db, "shop", p.UserID, shops); err != nil {
			return nil, err
		}
		watermark := in.Uint("watermark_id")
		if watermark > 0 {
			if err := service.CheckIDs(db, "watermark_template", p.UserID, []uint64{watermark}); err != nil {
				return nil, err
			}
		}
		return nil, service.Owned(db, "shop", p.UserID).Where("id IN ?", shops).Update("watermark_id", watermark).Error
	})
	for _, method := range []string{"GET", "POST"} {
		method := method
		s.add(method, "/api.shop/cloud_profile", false, method == "POST", func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			shop, err := service.Shop(db, p.UserID, in.Uint("id"))
			if err != nil {
				return nil, err
			}
			if method == "GET" {
				return shop.CloudProfileJSON, nil
			}
			warehouses, err := in.IDs("warehouse_ids")
			if err != nil {
				return nil, err
			}
			if len(warehouses) > 100 {
				return nil, apperr.Bad("仓库数量过多")
			}
			profile := map[string]any{"warehouse_ids": warehouses, "provider": in.String("provider"), "remark": in.String("remark")}
			return profile, db.Model(shop).Update("cloud_profile_json", model.Encode(profile)).Error
		})
	}
	s.add("POST", "/api.shop/cloud_bind_warehouse", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		shop, err := service.Shop(db, p.UserID, in.Uint("id"))
		if err != nil {
			return nil, err
		}
		warehouses, err := in.IDs("warehouse_ids")
		if err != nil || len(warehouses) == 0 || len(warehouses) > 100 {
			return nil, apperr.Bad("请选择仓库")
		}
		profile := map[string]any{}
		if err := service.Decode(shop.CloudProfileJSON, &profile); err != nil {
			return nil, err
		}
		profile["warehouse_ids"] = warehouses
		return nil, db.Model(shop).Update("cloud_profile_json", model.Encode(profile)).Error
	})
	s.add("POST", "/api.shop/set_cloud_wh", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		shop, err := service.Shop(db, p.UserID, in.Uint("id"))
		if err != nil {
			return nil, err
		}
		enabled := service.Bool(in["enabled"])
		if enabled && len(shop.CloudProfileJSON) == 0 {
			return nil, apperr.Bad("请先保存云仓档案")
		}
		return nil, db.Model(shop).Update("cloud_wh_enabled", enabled).Error
	})
	s.add("POST", "/api.selection.keyword/reverse", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		text := strings.TrimSpace(in.String("keyword"))
		if text == "" || len([]rune(text)) > 500 {
			return nil, apperr.Bad("关键词须为 1～500 字符")
		}
		in["text"] = text
		in["to"] = "ru"
		result, err := s.Endpoints["POST /api.ai/translate"].Handler(c, db, p, in)
		if err != nil {
			return nil, err
		}
		return map[string]any{"keyword": text, "translation": result}, nil
	})
}

func (s *Server) sendMessage(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	numbers := in.Strings("posting_numbers")
	if len(numbers) == 0 || len(numbers) > 200 {
		return nil, apperr.Bad("每批需要 1～200 个货件")
	}
	var orders []model.Order
	if err := service.Owned(db, "order", p.UserID).Where("posting_number IN ?", numbers).Find(&orders).Error; err != nil {
		return nil, err
	}
	if len(orders) != len(numbers) {
		return nil, apperr.Bad("货件不存在、重复或编号跨店铺重复，请按店铺发送")
	}
	content := strings.TrimSpace(in.String("content"))
	if content == "" {
		var template model.OrderMessageTemplate
		if err := service.Owned(db, "order_message_template", p.UserID).Where("code = ?", in.String("template_code")).Take(&template).Error; err != nil {
			return nil, apperr.Bad("模板不存在")
		}
		content = template.ContentRu
		var shops []uint64
		if err := service.Decode(template.ShopIds, &shops); err != nil {
			return nil, err
		}
		if len(shops) > 0 {
			allowed := map[uint64]bool{}
			for _, id := range shops {
				allowed[id] = true
			}
			for _, o := range orders {
				if !allowed[o.ShopID] {
					return nil, apperr.Bad("模板不适用于所选店铺")
				}
			}
		}
	}
	if content == "" || len([]rune(content)) > 4000 {
		return nil, apperr.Bad("消息须为 1～4000 字符")
	}
	in["content"] = content
	ids := []uint64{}
	for _, o := range orders {
		ids = append(ids, o.ID)
	}
	return s.App.NewTask(db, p.UserID, "order.message", "order", ids, in, c.GetString("trace_id"))
}
