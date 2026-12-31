package service

import (
	"context"
	"fmt"
	"net/url"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
)

func (a *App) syncAdProducts(ctx context.Context, db *gorm.DB, userID, shopID uint64, campaign string) error {
	products := []model.AdCampaignProduct{}
	for page := 1; page <= 10000; page++ {
		var result struct {
			Products []struct {
				SKU   string          `json:"sku"`
				Bid   decimal.Decimal `json:"bid"`
				Title string          `json:"title"`
			} `json:"products"`
		}
		path := fmt.Sprintf("/api/client/campaign/%s/v2/products?page=%d&pageSize=100", url.PathEscape(campaign), page)
		if err := a.AdCall(ctx, db, userID, shopID, "GET", path, nil, &result); err != nil {
			return err
		}
		for _, p := range result.Products {
			products = append(products, model.AdCampaignProduct{UserID: userID, ShopID: shopID, CampaignID: campaign, OzonSKU: Uint(p.SKU), Bid: p.Bid.Div(decimal.NewFromInt(1000000))})
		}
		if len(result.Products) < 100 {
			break
		}
		if page == 10000 {
			return taskError("广告商品分页超限")
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("shop_id = ? AND campaign_id = ?", shopID, campaign).Delete(&model.AdCampaignProduct{}).Error; err != nil {
			return err
		}
		if len(products) > 0 {
			return tx.CreateInBatches(products, 200).Error
		}
		return nil
	})
}
