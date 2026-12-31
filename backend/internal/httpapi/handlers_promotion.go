package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) registerPromotions() {
	for operation, remote := range map[string]string{"actions": "/v1/actions", "candidates": "/v2/actions/candidates", "products": "/v2/actions/products", "autoAddProductsList": "/v2/actions/auto-add/products/list", "autoAddProductCandidates": "/v2/actions/auto-add/products/candidates"} {
		operation, remote := operation, remote
		s.add("POST", "/api.product.ozon_action/"+operation, false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			shop, err := service.Shop(db, p.UserID, in.Uint("shop_id"))
			if err != nil {
				return nil, err
			}
			cred, err := s.App.Credentials(shop)
			if err != nil {
				return nil, err
			}
			payload := map[string]any{}
			if operation != "actions" {
				if in.Uint("action_id") == 0 {
					return nil, apperr.Bad("action_id 必填")
				}
				limit := in.Int("limit", 100)
				if limit < 1 || limit > 100 {
					return nil, apperr.Bad("limit 须为 1～100")
				}
				payload = map[string]any{"action_id": in.Uint("action_id"), "last_id": in.String("last_id"), "limit": limit}
				if strings.HasPrefix(operation, "autoAdd") {
					if _, err := parseInputTime(in.String("auto_add_date")); err != nil {
						return nil, apperr.Bad("auto_add_date 必填且须为日期")
					}
					payload["auto_add_date"] = in.String("auto_add_date")
					offset := in.Int("offset", 0)
					if offset < 0 || offset > 100000 {
						return nil, apperr.Bad("offset 无效")
					}
					payload["offset"] = offset
				}
			}
			var result any
			err = s.App.Ozon.Call(c.Request.Context(), cred, remote, payload, &result)
			return result, err
		})
	}
	for path, operation := range map[string]string{"/api.product.ozon_action/activate": "activate", "/api.product.ozon_action/deactivate": "deactivate", "/api.product.ozon_action/updateAutoAddProducts": "auto_update", "/api.product.ozon_action/deleteAutoAddProducts": "auto_delete", "/api.product.actions/activate": "activate", "/api.product.actions/product_add": "activate", "/api.product.actions/product_delete/:id": "deactivate"} {
		operation := operation
		s.add("POST", path, false, true, s.promotionMutation(operation))
	}
	s.add("POST", "/api.product.actions/change_auto_delete", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		shop, err := service.Shop(db, p.UserID, in.Uint("shop_id"))
		if err != nil {
			return nil, err
		}
		enabled := int64(0)
		if service.Bool(in["enabled"]) {
			enabled = 1
		}
		row := model.AutoDeleteConfig{UserID: p.UserID, ShopID: shop.ID, Enabled: enabled}
		return nil, db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "shop_id"}}, DoUpdates: clause.AssignmentColumns([]string{"enabled"})}).Create(&row).Error
	})
	s.add("POST", "/api.product.actions/delete_all", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		ids, err := in.IDs("shop_ids")
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			ids = []uint64{in.Uint("shop_id")}
		}
		return s.App.NewTask(db, p.UserID, "promotion.exit_all", "shop", ids, in, c.GetString("trace_id"))
	})
	s.add("GET", "/api.product.ozon_action/promotionLogs", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		in["biz"] = "promotion.product"
		return s.list(Resource{Table: "async_task"})(c, db, p, in)
	})
}
func (s *Server) promotionMutation(operation string) Handler {
	return func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		shop, err := service.Shop(db, p.UserID, in.Uint("shop_id"))
		if err != nil {
			return nil, err
		}
		if in.Uint("action_id") == 0 {
			return nil, apperr.Bad("action_id 必填")
		}
		ids, err := in.IDs("ids")
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 && in.Uint("id") > 0 {
			ids = []uint64{in.Uint("id")}
		}
		if len(ids) == 0 {
			external, err := in.IDs("product_ids")
			if err != nil || len(external) == 0 {
				return nil, apperr.Bad("请选择本地 ids 或平台 product_ids")
			}
			if err := service.Owned(db, "product", p.UserID).Where("shop_id = ? AND ozon_product_id IN ?", shop.ID, external).Pluck("id", &ids).Error; err != nil {
				return nil, err
			}
			if len(ids) != len(external) {
				return nil, apperr.Forbidden()
			}
		}
		if len(ids) > 1000 {
			return nil, apperr.Bad("单次最多 1000 个商品")
		}
		if err := service.CheckIDs(db, "product", p.UserID, ids); err != nil {
			return nil, err
		}
		var products []model.Product
		if err := service.Owned(db, "product", p.UserID).Where("id IN ?", ids).Find(&products).Error; err != nil {
			return nil, err
		}
		for _, product := range products {
			if product.ShopID != shop.ID {
				return nil, apperr.Bad("活动商品必须属于指定店铺")
			}
		}
		if operation == "activate" || operation == "auto_update" {
			// Only normalized, owned per-product settings are persisted into the job.
			delete(in, "product_settings")
			if raw, supplied := in["items"]; supplied {
				encoded, _ := json.Marshal(raw)
				var entries []map[string]any
				decoder := json.NewDecoder(strings.NewReader(string(encoded)))
				decoder.UseNumber()
				if decoder.Decode(&entries) != nil || len(entries) != len(products) {
					return nil, apperr.Bad("请为每个选中商品填写活动价和库存")
				}
				settings := map[string]any{}
				for _, entry := range entries {
					id := service.Uint(entry["id"])
					key := fmt.Sprint(id)
					if id == 0 || settings[key] != nil {
						return nil, apperr.Bad("活动商品编号无效或重复")
					}
					settings[key] = entry
				}
				for _, product := range products {
					key := fmt.Sprint(product.ID)
					entry, ok := settings[key].(map[string]any)
					if !ok {
						return nil, apperr.Bad("活动参数包含未选择的商品")
					}
					price, e := decimal.NewFromString(service.Str(entry["action_price"]))
					stock, se := decimal.NewFromString(service.Str(entry["stock"]))
					if e != nil || !price.IsPositive() || !price.Equal(price.Truncate(2)) || price.GreaterThan(product.Price) || (product.MinPrice.IsPositive() && price.LessThan(product.MinPrice)) {
						return nil, apperr.Bad("货号 " + product.OfferID + " 的活动价无效，须不低于最低价且不高于当前售价，最多两位小数")
					}
					if se != nil || stock.IsNegative() || !stock.Equal(stock.Truncate(0)) || stock.GreaterThan(decimal.NewFromInt(999999)) {
						return nil, apperr.Bad("活动库存须为 0～999999 的整数")
					}
					settings[key] = map[string]any{"action_price": price.StringFixed(2), "stock": stock.IntPart()}
				}
				in["product_settings"] = settings
				delete(in, "items")
			} else {
				price, e := decimal.NewFromString(in.String("action_price"))
				stock, se := decimal.NewFromString(service.Str(in["stock"]))
				if in["stock"] == nil {
					stock, se = decimal.Zero, nil
				}
				if e != nil || !price.IsPositive() {
					return nil, apperr.Bad("促销价格必须大于零")
				}
				if se != nil || stock.IsNegative() || !stock.Equal(stock.Truncate(0)) || stock.GreaterThan(decimal.NewFromInt(999999)) {
					return nil, apperr.Bad("活动库存须为 0～999999 的整数")
				}
				in["action_price"] = price.StringFixed(4)
				in["stock"] = stock.IntPart()
			}
		}
		if strings.HasPrefix(operation, "auto_") {
			if _, err := parseInputTime(in.String("auto_add_date")); err != nil {
				return nil, apperr.Bad("自动添加日期必填")
			}
		}
		in["operation"] = operation
		in["shop_id"] = fmt.Sprint(shop.ID)
		return s.App.NewTask(db, p.UserID, "promotion.product", "product", ids, in, c.GetString("trace_id"))
	}
}
