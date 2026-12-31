package service

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/platform/ozon"
)

func (a *App) repairImages(ctx context.Context, db *gorm.DB, userID uint64, product model.Product, cred ozon.Credentials) (any, error) {
	var images []string
	if err := Decode(product.ImagesJSON, &images); err != nil {
		return nil, err
	}
	if len(images) == 0 && product.PrimaryImage != "" {
		images = append(images, product.PrimaryImage)
	}
	if len(images) == 0 || len(images) > 50 {
		return nil, apperr.Bad("没有可修复的原图，请先同步或重新上传")
	}
	return a.importProductImages(ctx, db, userID, product, cred, images)
}
func (a *App) importProductImages(ctx context.Context, db *gorm.DB, userID uint64, product model.Product, cred ozon.Credentials, images []string) (any, error) {
	// Verify actual image content through a DNS-rebinding-safe HTTP transport.
	for _, source := range images {
		if _, err := a.ReadImage(ctx, userID, source); err != nil {
			return nil, err
		}
	}
	var response any
	if err := a.Ozon.Call(ctx, cred, "/v1/product/pictures/import", map[string]any{"product_id": product.OzonProductID, "images": images}, &response); err != nil {
		return nil, err
	}

	for attempt := 0; attempt < 10; attempt++ {
		timer := time.NewTimer(3 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
		var info struct {
			Items []struct {
				ID      uint64   `json:"product_id"`
				Primary []string `json:"primary_photo"`
				Photos  []string `json:"photo"`
				Errors  []struct {
					Message string `json:"message"`
				} `json:"errors"`
			} `json:"items"`
		}
		if err := a.Ozon.Call(ctx, cred, "/v2/product/pictures/info", map[string]any{"product_id": []string{fmt.Sprint(product.OzonProductID)}}, &info); err != nil {
			return nil, err
		}
		for _, row := range info.Items {
			if row.ID != product.OzonProductID {
				continue
			}
			if len(row.Errors) > 0 {
				return nil, taskError(row.Errors[0].Message)
			}
			if len(row.Primary)+len(row.Photos) >= len(images) {
				if err := db.Model(&product).Updates(map[string]any{"images_json": model.Encode(images), "primary_image": images[0]}).Error; err != nil {
					return nil, err
				}
				return map[string]any{"reimported": len(images), "platform": row}, nil
			}
		}
	}
	return nil, fmt.Errorf("图片已重新提交，平台仍在处理，请同步后检查")
}
