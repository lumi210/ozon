package httpapi

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) registerListingAI() {
	s.add("GET", "/api.product.listing/ai_capabilities", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		cap := s.App.ProductAIStatusDB(db)
		var user model.User
		if e := db.First(&user, p.UserID).Error; e != nil {
			return nil, e
		}
		fees, e := s.App.AIFees(db)
		if e != nil {
			fees = map[string]int64{}
		}
		return map[string]any{"configured": cap["configured"], "model": cap["model"], "configuration_error": cap["configuration_error"], "fee": func() any {
			if fee, ok := fees["refine_goods"]; ok {
				return fee
			}
			return nil
		}(), "balance": user.Bean}, nil
	})
	s.add("POST", "/api.product.listing/ai_prepare", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if !p.CanWrite() {
			return nil, apperr.Forbidden()
		}
		switch in.String("mode") {
		case "title", "description", "category", "tags":
		default:
			return nil, apperr.Bad("请选择有效的商品字段")
		}
		if in["confirmed"] != true {
			return nil, apperr.Bad("请确认商品资料生成费用")
		}
		fees, e := s.App.AIFees(db)
		if e != nil {
			return nil, e
		}
		fee, ok := fees["refine_goods"]
		if !ok || fee < 0 || fee > 1000000 {
			return nil, apperr.Integration("商品资料生成费率")
		}
		if in.String("expected_fee") != fmt.Sprint(fee) {
			return nil, apperr.Conflict("商品资料费用已变化，请刷新后确认")
		}
		return s.App.NewAI(db, p, "refine_goods", []map[string]any{{"source": in["source"], "editor": in["editor"], "collect_id": in["collect_id"], "mode": in["mode"], "shop_id": in["shop_id"]}}, c.GetString("trace_id"))
	})
}
