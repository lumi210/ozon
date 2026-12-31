package service

import (
	"context"
	"fmt"
	"gorm.io/gorm"
	"math"

	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/httpx"
	"ozon-erp/backend/pkg/platform/ozon"
	"strings"
)

func catalogueStatus(r platformProduct, raw string, stock int64) string {
	if r.IsArchived || r.AutoArchived {
		return "archived"
	}
	name := strings.ToLower(strings.TrimSpace(r.Statuses.StatusName))
	if r.Statuses.Failed != "" {
		return "error"
	}
	for _, value := range []string{"продаётся", "продается", "selling", "on sale", "销售中", "在售"} {
		if name == value {
			return "selling"
		}
	}
	for _, value := range []string{"готов к продаже", "ready for sale", "准备出售", "准备销售"} {
		if name == value {
			return "ready"
		}
	}
	if raw == "price_sent" && r.Statuses.Created && r.Statuses.Moderation == "approved" && (r.Statuses.Validation == "success" || r.Statuses.Validation == "pending") && r.VisibilityDetails.HasPrice && r.VisibilityDetails.HasStock && stock > 0 {
		return "selling"
	}
	return raw
}
func saveCatalogueSKU(db *gorm.DB, p model.Product, sku uint64, barcode string) error {
	var row model.ProductSKU
	err := db.Where("product_id = ? AND ozon_sku = ?", p.ID, sku).Take(&row).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return err
	}
	row.ProductID = p.ID
	row.ShopID = p.ShopID
	row.OzonSKU = sku
	row.OfferID = p.OfferID
	row.Price = p.Price
	row.OldPrice = p.OldPrice
	row.Stock = p.Stock
	row.WeightG = p.WeightG
	row.ImagesJSON = p.ImagesJSON
	row.AttributesJSON = p.AttributesJSON
	if barcode != "" {
		row.Barcode = barcode
	}
	return db.Save(&row).Error
}
func metric(value any, unit string, weight bool) (int64, error) {
	n, e := number(value)
	if e != nil || n.IsNegative() {
		return 0, fmt.Errorf("平台返回重量或尺寸无效")
	}
	factor := 1.0
	switch strings.ToLower(unit) {
	case "kg":
		if !weight {
			return 0, fmt.Errorf("尺寸单位无效")
		}
		factor = 1000
	case "lb":
		if !weight {
			return 0, fmt.Errorf("尺寸单位无效")
		}
		factor = 453.59237
	case "oz":
		if !weight {
			return 0, fmt.Errorf("尺寸单位无效")
		}
		factor = 28.349523125
	case "cm":
		if weight {
			return 0, fmt.Errorf("重量单位无效")
		}
		factor = 10
	case "in":
		if weight {
			return 0, fmt.Errorf("重量单位无效")
		}
		factor = 25.4
	case "g", "mm", "":
	default:
		return 0, fmt.Errorf("平台返回未知单位 %s", unit)
	}
	f, _ := n.Float64()
	return int64(math.Round(f * factor)), nil
}
func (a *App) syncCompleteProducts(ctx context.Context, db *gorm.DB, shop model.Shop, cred ozon.Credentials, ids []uint64) error {
	if err := a.syncProducts(ctx, db, shop, cred, ids); err != nil {
		return err
	}
	for start := 0; start < len(ids); start += 100 {
		end := start + 100
		if end > len(ids) {
			end = len(ids)
		}
		attrs, err := a.ProductAttributes(ctx, cred, ids[start:end])
		if err != nil {
			return fmt.Errorf("基础状态已同步，重量与完整属性同步失败：%w", err)
		}
		if err = db.Transaction(func(tx *gorm.DB) error {
			for _, raw := range attrs {
				var p model.Product
				if err := tx.Where("shop_id = ? AND ozon_product_id = ?", shop.ID, Uint(raw["id"])).Take(&p).Error; err != nil {
					return err
				}
				values := map[string]any{"attributes_json": model.Encode(raw), "category_id": Uint(raw["description_category_id"]), "synced_at": Now()}
				for _, field := range []string{"weight", "depth", "width", "height"} {
					if raw[field] == nil {
						continue
					}
					unit := Str(raw["dimension_unit"])
					if field == "weight" {
						unit = Str(raw["weight_unit"])
					}
					n, e := metric(raw[field], unit, field == "weight")
					if e != nil {
						return e
					}
					column := field + "_mm"
					if field == "weight" {
						column = "weight_g"
					}
					values[column] = n
				}
				if err := tx.Model(&p).Updates(values).Error; err != nil {
					return err
				}
				if err := tx.First(&p, p.ID).Error; err != nil {
					return err
				}
				if sku := Uint(raw["sku"]); sku > 0 {
					if err := saveCatalogueSKU(tx, p, sku, Str(raw["barcode"])); err != nil {
						return err
					}
				}
				if err := tx.Model(&model.ProductSKU{}).Where("product_id = ?", p.ID).Updates(map[string]any{"weight_g": p.WeightG, "attributes_json": p.AttributesJSON}).Error; err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
func (a *App) ProductAttributes(ctx context.Context, cred ozon.Credentials, ids []uint64) ([]map[string]any, error) {
	var result struct {
		Result []map[string]any `json:"result"`
	}
	if err := a.Ozon.Call(ctx, cred, "/v4/product/info/attributes", map[string]any{"filter": map[string]any{"product_id": ids, "visibility": "ALL"}, "limit": 1000}, &result); err != nil {
		return nil, err
	}
	wanted := map[uint64]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	seen := map[uint64]bool{}
	for _, row := range result.Result {
		id := Uint(row["id"])
		if !wanted[id] || seen[id] {
			return nil, fmt.Errorf("平台完整商品资料标识不匹配")
		}
		seen[id] = true
	}
	if len(seen) != len(wanted) {
		return nil, fmt.Errorf("平台未返回全部商品完整资料")
	}
	return result.Result, nil
}

func (a *App) ValidateProductUpdateMedia(db *gorm.DB, user uint64, payload map[string]any) error {
	if err := a.renewListingMedia(db, user, payload); err != nil {
		return err
	}
	var images []string
	if err := Decode(model.Encode(payload["images"]), &images); err != nil || len(images) == 0 || len(images) > 15 {
		return fmt.Errorf("需要1～15张商品图片")
	}
	for _, image := range images {
		if err := httpx.ValidateURL(image); err != nil {
			return err
		}
	}
	return nil
}
