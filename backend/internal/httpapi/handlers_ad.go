package httpapi

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) registerAd() {
	s.add("POST", "/api.shop/save_ad_credentials", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return nil, s.App.SaveAdCredentials(c.Request.Context(), db, p, in.Uint("shop_id"), in.String("client_id"), in.String("client_secret"))
	})
	s.add("POST", "/api.ozon_ad/campaign_sync", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		ids, err := in.IDs("shop_ids")
		if err != nil {
			return nil, err
		}
		return s.App.NewTask(db, p.UserID, "ad.sync", "shop", ids, in, c.GetString("trace_id"))
	})
	s.add("POST", "/api.ozon_ad/campaign_create", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if in.String("title") == "" || !contains([]string{"PLACEMENT_TOP_PROMOTION", "PLACEMENT_SEARCH_AND_CATEGORY"}, in.String("placement")) {
			return nil, apperr.Bad("广告标题和投放位置必填")
		}
		if !contains([]string{"MAX_CLICKS", "TOP_MAX_CLICKS", "TARGET_BIDS", "TOP_PROMOTION", "TARGET_CIR"}, in.String("strategy")) {
			return nil, apperr.Bad("广告策略无效")
		}
		return s.App.NewTask(db, p.UserID, "ad.create", "shop", []uint64{in.Uint("shop_id")}, in, c.GetString("trace_id"))
	})
	for operation, biz := range map[string]string{"campaign_switch": "ad.switch", "campaign_budget": "ad.budget", "product_add": "ad.product_add", "product_remove": "ad.product_remove", "product_bid": "ad.product_bid"} {
		biz := biz
		s.add("POST", "/api.ozon_ad/"+operation, false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			var campaign model.AdCampaign
			q := service.Owned(db, "ad_campaign", p.UserID).Where("campaign_id = ?", in.String("campaign_id"))
			if in.Uint("shop_id") > 0 {
				q = q.Where("shop_id = ?", in.Uint("shop_id"))
			}
			var matches int64
			if err := q.Count(&matches).Error; err != nil {
				return nil, err
			}
			if matches != 1 {
				return nil, apperr.Bad("活动不存在或跨店铺重复，请指定 shop_id")
			}
			if err := q.Take(&campaign).Error; err != nil {
				return nil, err
			}
			skus, err := in.IDs("skus")
			if err != nil {
				return nil, err
			}
			if len(skus) > 0 {
				in["skus"] = skus
			}
			return s.App.NewTask(db, p.UserID, biz, "ad_campaign", []uint64{campaign.ID}, in, c.GetString("trace_id"))
		})
	}
	for _, operation := range []string{"cpo_enable", "cpo_disable", "cpo_carrots_enable", "cpo_carrots_disable", "cpo_remove"} {
		operation := operation
		s.add("POST", "/api.ozon_ad/"+operation, false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			skus, err := in.IDs("skus")
			if err != nil || len(skus) == 0 || len(skus) > 500 {
				return nil, apperr.Bad("单次需要 1～500 个 SKU")
			}
			input := map[string]any{"skus": skus, "operation": operation}
			return s.App.NewTask(db, p.UserID, "ad.cpo", "shop", []uint64{in.Uint("shop_id")}, input, c.GetString("trace_id"))
		})
	}
	s.add("GET", "/api.ozon_ad/options", false, false, constant(map[string]any{"placements": []string{"PLACEMENT_TOP_PROMOTION", "PLACEMENT_SEARCH_AND_CATEGORY"}, "strategies": []string{"MAX_CLICKS", "TOP_MAX_CLICKS", "TARGET_BIDS", "TOP_PROMOTION", "TARGET_CIR"}}))
	s.add("GET", "/api.ozon_ad/product_candidates", false, false, s.list(Resource{Table: "product", Search: "name"}))
	s.add("GET", "/api.ozon_ad/cpo_candidates", false, false, s.list(Resource{Table: "product", Search: "name"}))
	s.add("GET", "/api.ozon_ad/stat_summary", false, false, s.adStats(false))
	s.add("GET", "/api.ozon_ad/stat_trend", false, false, s.adStats(true))
	s.add("GET", "/api.shop/seller_analytics", false, false, s.platformAnalytics)
	s.add("GET", "/api.shop/seller_analytics_chart", false, false, s.platformAnalytics)
}
func (s *Server) adStats(trend bool) Handler {
	return func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		q := db.Model(&model.AdStatDaily{}).Where("shop_id IN (?)", service.Owned(db, "shop", p.UserID).Select("id"))
		shops, err := in.IDs("shop_ids")
		if err != nil {
			return nil, err
		}
		if len(shops) > 0 {
			if err := service.CheckShops(db, p.UserID, shops); err != nil {
				return nil, err
			}
			q = q.Where("shop_id IN ?", shops)
		}
		if in.String("campaign_id") != "" {
			q = q.Where("campaign_id = ?", in.String("campaign_id"))
		}
		type result struct {
			Date        string `json:"date"`
			Impressions int64  `json:"impressions"`
			Clicks      int64  `json:"clicks"`
			Spend       string `json:"spend"`
			Orders      int64  `json:"orders"`
		}
		selects := "COALESCE(SUM(impressions),0) AS impressions,COALESCE(SUM(clicks),0) AS clicks,COALESCE(SUM(spend),0) AS spend,COALESCE(SUM(orders),0) AS orders"
		if trend {
			var rows []result
			err = q.Select("stat_date AS date," + selects).Group("stat_date").Order("stat_date").Scan(&rows).Error
			return rows, err
		}
		var row result
		err = q.Select(selects).Scan(&row).Error
		return row, err
	}
}
func (s *Server) platformAnalytics(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	shops, err := in.IDs("shop_ids")
	if err != nil || len(shops) == 0 {
		return nil, apperr.Bad("请选择店铺")
	}
	if err := service.CheckShops(db, p.UserID, shops); err != nil {
		return nil, err
	}
	dates := in.Strings("date_range")
	if len(dates) != 2 {
		return nil, apperr.Bad("date_range 必填")
	}
	if _, err := parseInputTime(dates[0]); err != nil {
		return nil, err
	}
	if _, err := parseInputTime(dates[1]); err != nil {
		return nil, err
	}
	result := map[string]any{}
	for _, id := range shops {
		shop, _ := service.Shop(db, p.UserID, id)
		cred, err := s.App.Credentials(shop)
		if err != nil {
			return nil, err
		}
		var output any
		if err := s.App.Ozon.Call(c.Request.Context(), cred, "/v1/analytics/data", map[string]any{"date_from": dates[0], "date_to": dates[1], "metrics": []string{"revenue", "ordered_units"}, "dimension": []string{"day"}, "limit": 1000}, &output); err != nil {
			return nil, err
		}
		result[fmt.Sprint(id)] = output
	}
	return result, nil
}
