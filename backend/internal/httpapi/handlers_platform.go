package httpapi

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) registerPlatform() {
	s.add("GET", "/api.order.ozon/cancel_reasons", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		shop, err := service.Shop(db, p.UserID, in.Uint("shop_id"))
		if err != nil {
			return nil, err
		}
		cred, err := s.App.Credentials(shop)
		if err != nil {
			return nil, err
		}
		path := "/v1/cancel-reason/list"
		payload := map[string]any{}
		if number := in.String("posting_number"); number != "" {
			var count int64
			if err := service.Owned(db, "order", p.UserID).Where("shop_id = ? AND posting_number = ?", shop.ID, number).Count(&count).Error; err != nil {
				return nil, err
			}
			if count != 1 {
				return nil, apperr.Missing()
			}
			path = "/v1/cancel-reason/list-by-posting"
			payload["posting_number"] = number
		}
		var result any
		err = s.App.Ozon.Call(c.Request.Context(), cred, path, payload, &result)
		return result, err
	})
	s.add("GET", "/api.ozon/category_tree", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		shop, err := service.Shop(db, p.UserID, in.Uint("shop_id"))
		if err != nil {
			return nil, err
		}
		cred, err := s.App.Credentials(shop)
		if err != nil {
			return nil, err
		}
		var result any
		err = s.App.Ozon.Call(c.Request.Context(), cred, "/v1/description-category/tree", map[string]any{"language": "ZH_HANS"}, &result)
		return result, err
	})
	for _, op := range []string{"attribute", "brand_search", "attribute_values"} {
		op := op
		s.add("GET", "/api.ozon/"+op, false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			shop, err := service.Shop(db, p.UserID, in.Uint("shop_id"))
			if err != nil {
				return nil, err
			}
			if in.Uint("description_category_id") == 0 || in.Uint("type_id") == 0 {
				return nil, apperr.Bad("类目和 type_id 必填")
			}
			cred, err := s.App.Credentials(shop)
			if err != nil {
				return nil, err
			}
			payload := map[string]any{"description_category_id": in.Uint("description_category_id"), "type_id": in.Uint("type_id"), "language": "ZH_HANS"}
			path := "/v1/description-category/attribute"
			if op == "attribute_values" {
				if in.Uint("attribute_id") == 0 {
					return nil, apperr.Bad("请选择属性")
				}
				path = "/v1/description-category/attribute/values"
				payload["attribute_id"] = in.Uint("attribute_id")
				payload["last_value_id"] = in.Uint("last_value_id")
				payload["limit"] = 100
			}
			if op == "brand_search" {
				if in.Uint("attribute_id") == 0 || strings.TrimSpace(in.String("keyword")) == "" {
					return nil, apperr.Bad("品牌 attribute_id 与 keyword 必填")
				}
				path = "/v1/description-category/attribute/values/search"
				payload["language"] = "DEFAULT"
				payload["attribute_id"] = in.Uint("attribute_id")
				payload["value"] = in.String("keyword")
				payload["limit"] = 100
			}
			var result any
			err = s.App.Ozon.Call(c.Request.Context(), cred, path, payload, &result)
			return result, err
		})
	}
	s.add("GET", "/api.ozon/match_category", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		keyword := strings.TrimSpace(in.String("keyword"))
		if keyword == "" {
			return nil, apperr.Bad("keyword 必填")
		}
		raw, err := service.ConfigValue(db, "ozon_category")
		if err != nil {
			return nil, err
		}
		var tree []map[string]any
		if err := service.Decode(raw, &tree); err != nil {
			return nil, err
		}
		matches := []any{}
		var visit func([]map[string]any)
		visit = func(nodes []map[string]any) {
			for _, node := range nodes {
				if len(matches) >= 100 {
					return
				}
				name := service.Str(node["category_name"])
				if name == "" {
					name = service.Str(node["label"])
				}
				if strings.Contains(strings.ToLower(name), strings.ToLower(keyword)) {
					matches = append(matches, node)
				}
				var children []map[string]any
				_ = service.Decode(model.Encode(node["children"]), &children)
				visit(children)
			}
		}
		visit(tree)
		return map[string]any{"list": matches, "total": len(matches)}, nil
	})
	s.add("GET", "/api.tool/get_category_by_sku", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		sku := in.Uint("sku")
		if sku == 0 {
			return nil, apperr.Bad("sku 必填")
		}
		var product model.Product
		if err := service.Owned(db, "product", p.UserID).Where("id IN (?)", db.Model(&model.ProductSKU{}).Select("product_id").Where("ozon_sku = ?", sku)).Take(&product).Error; err == nil {
			return map[string]any{"category_id": product.CategoryID, "category_name": product.CategoryName}, nil
		} else if err != gorm.ErrRecordNotFound {
			return nil, err
		}
		var selection model.SelProduct
		if err := db.Where("ozon_sku = ?", sku).Order("stat_date DESC").Take(&selection).Error; err != nil {
			return nil, apperr.Missing()
		}
		return map[string]any{"category_id": selection.CategoryID, "category_name": selection.CategoryName}, nil
	})
	s.add("GET", "/api.shop/sync_balance", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		shop, err := service.Shop(db, p.UserID, in.Uint("id"))
		if err != nil {
			return nil, err
		}
		cred, err := s.App.Credentials(shop)
		if err != nil {
			return nil, err
		}
		to := time.Now().UTC().Format("2006-01-02")
		from := time.Now().UTC().AddDate(0, 0, -29).Format("2006-01-02")
		var result any
		err = s.App.Ozon.Call(c.Request.Context(), cred, "/v1/finance/balance", map[string]any{"date_from": from, "date_to": to}, &result)
		return result, err
	})
	s.add("GET", "/api.datascreen/topcategoriesapi", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		type row struct {
			CategoryID   uint64          `json:"category_id"`
			CategoryName string          `json:"category_name"`
			Currency     string          `json:"currency"`
			Revenue      decimal.Decimal `json:"revenue"`
			Quantity     int64           `json:"quantity"`
		}
		var rows []row
		query := db.Table("order_item AS oi").Joins("JOIN product AS pr ON pr.shop_id = oi.shop_id AND pr.offer_id = oi.offer_id AND pr.deleted_at IS NULL").Where("oi.order_id IN (?) AND pr.user_id = ?", service.Owned(db, "order", p.UserID).Select("id"), p.UserID)
		err := query.Select("pr.category_id,MAX(pr.category_name) AS category_name,oi.currency,SUM(oi.price*oi.quantity) AS revenue,SUM(oi.quantity) AS quantity").Group("pr.category_id,oi.currency").Order("revenue DESC").Limit(10).Scan(&rows).Error
		return rows, err
	})
	// The shortened /disable spelling in the original inventory refers to carrots.
	s.add("POST", "/api.ozon_ad/disable", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		skus, err := in.IDs("skus")
		if err != nil || len(skus) == 0 || len(skus) > 500 {
			return nil, apperr.Bad("需要 1～500 个 SKU")
		}
		return s.App.NewTask(db, p.UserID, "ad.cpo", "shop", []uint64{in.Uint("shop_id")}, map[string]any{"skus": skus, "operation": "cpo_carrots_disable"}, c.GetString("trace_id"))
	})
}
