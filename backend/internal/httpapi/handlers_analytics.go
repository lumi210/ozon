package httpapi

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) strategySave(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	var slots []service.Slot
	if err := decode(in["slots"], &slots); err != nil {
		return nil, err
	}
	if err := service.ValidateSlots(slots); err != nil {
		return nil, apperr.Bad(err.Error())
	}
	if in.String("title") == "" || len([]rune(in.String("title"))) > 120 {
		return nil, apperr.Bad("策略名称必填且最多 120 字符")
	}
	var strategy model.AdStrategy
	if id := in.Uint("id"); id > 0 {
		if err := service.CheckIDs(db, "ad_strategy", p.UserID, []uint64{id}); err != nil {
			return nil, err
		}
		if err := db.First(&strategy, id).Error; err != nil {
			return nil, err
		}
	} else {
		strategy.UserID = p.UserID
	}
	strategy.Title = in.String("title")
	strategy.Enabled = 0
	if service.Bool(in["enabled"]) {
		strategy.Enabled = 1
	}
	strategy.Slots = model.Encode(slots)
	if strategy.ID == 0 {
		if err := db.Create(&strategy).Error; err != nil {
			return nil, err
		}
		if strategy.Enabled == 0 {
			if err := db.Model(&strategy).Update("enabled", 0).Error; err != nil {
				return nil, err
			}
		}
	} else {
		if err := db.Model(&strategy).Select("title", "enabled", "slots").Updates(&strategy).Error; err != nil {
			return nil, err
		}
	}
	return strategy, nil
}
func (s *Server) strategyBind(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	id := in.Uint("id")
	if err := service.CheckIDs(db, "ad_strategy", p.UserID, []uint64{id}); err != nil {
		return nil, err
	}
	var campaigns []struct {
		ShopID     uint64 `json:"shop_id"`
		CampaignID string `json:"campaign_id"`
	}
	if err := decode(in["campaigns"], &campaigns); err != nil {
		return nil, err
	}
	if len(campaigns) == 0 || len(campaigns) > 200 {
		return nil, apperr.Bad("单次绑定 1～200 个活动")
	}
	for _, input := range campaigns {
		if _, err := service.Shop(db, p.UserID, input.ShopID); err != nil {
			return nil, err
		}
		var campaign model.AdCampaign
		if err := service.Owned(db, "ad_campaign", p.UserID).Where("shop_id = ? AND campaign_id = ?", input.ShopID, input.CampaignID).Take(&campaign).Error; err != nil {
			return nil, apperr.Forbidden()
		}
		if campaign.Strategy != "TARGET_BIDS" {
			return nil, apperr.Conflict("托管活动不支持手动分时出价")
		}
		var products []model.AdCampaignProduct
		if err := db.Where("shop_id = ? AND campaign_id = ?", input.ShopID, input.CampaignID).Find(&products).Error; err != nil {
			return nil, err
		}

		if len(products) == 0 || len(products) > 200 {
			return nil, apperr.Bad("请先同步 1～200 个广告商品及基础出价")
		}
		var conflicts int64
		if err := db.Model(&model.AdStrategyCampaign{}).Where("shop_id = ? AND campaign_id = ? AND strategy_id <> ?", input.ShopID, input.CampaignID, id).Count(&conflicts).Error; err != nil {
			return nil, err
		}
		if conflicts > 0 {
			return nil, apperr.Conflict("该活动已绑定其他分时策略，请先解绑")
		}
		row := model.AdStrategyCampaign{StrategyID: id, ShopID: input.ShopID, CampaignID: input.CampaignID, BaseBidJSON: model.Encode(products)}
		if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "strategy_id"}, {Name: "shop_id"}, {Name: "campaign_id"}}, DoUpdates: clause.AssignmentColumns([]string{"base_bid_json"})}).Create(&row).Error; err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func (s *Server) dashboard(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	q, err := s.query(db, p, Resource{Table: "order"}, in, false)
	if err != nil {
		return nil, err
	}
	type summary struct {
		Currency string          `json:"currency"`
		Orders   int64           `json:"orders"`
		Revenue  decimal.Decimal `json:"revenue"`
		Profit   decimal.Decimal `json:"profit"`
	}
	var summaries []summary
	if err := q.Select("currency,COUNT(*) AS orders,COALESCE(SUM(amount),0) AS revenue,COALESCE(SUM(profit),0) AS profit").Group("currency").Scan(&summaries).Error; err != nil {
		return nil, err
	}
	var shops, products, pending int64
	if err := service.Owned(db, "shop", p.UserID).Count(&shops).Error; err != nil {
		return nil, err
	}
	if err := service.Owned(db, "product", p.UserID).Count(&products).Error; err != nil {
		return nil, err
	}
	if err := service.Owned(db, "async_task", p.UserID).Where("status IN ?", []string{"queued", "running"}).Count(&pending).Error; err != nil {
		return nil, err
	}
	return map[string]any{"currencies": summaries, "shop_count": shops, "product_count": products, "running_tasks": pending, "updated_at": time.Now().UTC()}, nil
}
func (s *Server) trends(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	q, err := s.query(db, p, Resource{Table: "order"}, in, false)
	if err != nil {
		return nil, err
	}
	days := in.Int("days", 30)
	if days < 1 || days > 90 {
		return nil, apperr.Bad("趋势范围须为 1～90 天")
	}
	type row struct {
		Date     string          `json:"date"`
		Currency string          `json:"currency"`
		Orders   int64           `json:"orders"`
		Revenue  decimal.Decimal `json:"revenue"`
		Profit   decimal.Decimal `json:"profit"`
	}
	var list []row
	if err := q.Where("COALESCE(in_process_at,created_at) >= ?", time.Now().UTC().AddDate(0, 0, -days)).Select("DATE(COALESCE(in_process_at,created_at)) AS date,currency,COUNT(*) AS orders,COALESCE(SUM(amount),0) AS revenue,COALESCE(SUM(profit),0) AS profit").Group("DATE(COALESCE(in_process_at,created_at)),currency").Order("date").Scan(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}
func (s *Server) topShops(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	q, err := s.query(db, p, Resource{Table: "order"}, in, false)
	if err != nil {
		return nil, err
	}
	type row struct {
		ShopID   uint64          `json:"shop_id"`
		Currency string          `json:"currency"`
		Revenue  decimal.Decimal `json:"revenue"`
		Orders   int64           `json:"orders"`
	}
	var rows []row
	err = q.Select("shop_id,currency,SUM(amount) AS revenue,COUNT(*) AS orders").Group("shop_id,currency").Order("revenue DESC").Limit(10).Scan(&rows).Error
	return rows, err
}
func (s *Server) topProducts(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	type row struct {
		OfferID  string          `json:"offer_id"`
		Currency string          `json:"currency"`
		Quantity int64           `json:"quantity"`
		Revenue  decimal.Decimal `json:"revenue"`
	}
	var rows []row
	q := db.Table("order_item").Where("order_id IN (?)", service.Owned(db, "order", p.UserID).Select("id"))
	err := q.Select("offer_id,currency,SUM(quantity) AS quantity,SUM(price*quantity) AS revenue").Group("offer_id,currency").Order("revenue DESC").Limit(10).Scan(&rows).Error
	return rows, err
}
func (s *Server) selectionOverview(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	var products, categories int64
	if err := db.Model(&model.SelProduct{}).Count(&products).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&model.SelCategory{}).Distinct("category_id").Count(&categories).Error; err != nil {
		return nil, err
	}
	return map[string]any{"products": products, "categories": categories}, nil
}
