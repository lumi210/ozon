package httpapi

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
	"strings"
)

func saveFavorite(db *gorm.DB, user uint64, platform, sku, title, image string, price decimal.Decimal, snapshot map[string]any) (*model.FavoriteItem, error) {
	var row model.FavoriteItem
	err := service.Owned(db, "favorite_item", user).Where("platform = ? AND item_id = ?", platform, sku).Take(&row).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return nil, err
	}
	if err == gorm.ErrRecordNotFound {
		row = model.FavoriteItem{UserID: user, Platform: platform, ItemID: sku, Title: title, Image: image, Price: price, PayloadJSON: model.Encode(snapshot), CreatedAt: service.Now()}
		return &row, db.Create(&row).Error
	}
	// Keep the original collection time and update the factual snapshot without toggling.
	return &row, db.Model(&row).Updates(map[string]any{"title": title, "image": image, "price": price, "payload_json": model.Encode(snapshot)}).Error
}

func favoriteDetails(row model.FavoriteItem) map[string]any {
	var snapshot map[string]any
	_ = json.Unmarshal(row.PayloadJSON, &snapshot)
	detail, _ := snapshot["detail"].(map[string]any)
	if detail == nil {
		detail = map[string]any{}
	}
	return detail
}

func favoriteQuery(db *gorm.DB, p service.Principal, in Params) *gorm.DB {
	q := service.Owned(db, "favorite_item", p.UserID)
	if keyword := strings.TrimSpace(in.String("keyword")); keyword != "" {
		q = q.Where("(title LIKE ? OR item_id LIKE ?)", "%"+escapeLike(keyword)+"%", "%"+escapeLike(keyword)+"%")
	}
	if status := in.String("is_imported"); status == "0" || status == "1" {
		expr := "(is_imported = 1 OR (platform = 'ozon' AND EXISTS (SELECT 1 FROM import_log WHERE import_log.user_id = favorite_item.user_id AND import_log.source_sku = favorite_item.item_id AND import_log.created_at >= favorite_item.created_at)))"
		if status == "0" {
			expr = "NOT " + expr
		}
		q = q.Where(expr)
	}
	if tag := in.String("rule_tag"); tag != "" {
		expr := "json_extract(payload_json, '$.detail.collection_rule.tag')"
		if db.Dialector.Name() == "mysql" {
			expr = "JSON_UNQUOTE(" + expr + ")"
		}
		q = q.Where(expr+" = ?", tag)
	}
	return q
}

func (s *Server) registerFavorites() {
	s.add("GET", "/api.product.favorite/listing_options", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var shops []model.Shop
		if err := service.Owned(db, "shop", p.UserID).Where("platform = ? AND api_status = 1 AND deleted_at IS NULL", "ozon").Find(&shops).Error; err != nil {
			return nil, err
		}
		ids := []uint64{}
		for _, shop := range shops {
			ids = append(ids, shop.ID)
		}
		var warehouses []model.ShopWarehouse
		if len(ids) > 0 {
			if err := db.Where("shop_id IN ?", ids).Find(&warehouses).Error; err != nil {
				return nil, err
			}
		}
		var groups []model.ShopGroup
		if err := service.Owned(db, "shop_group", p.UserID).Find(&groups).Error; err != nil {
			return nil, err
		}
		var members []model.ShopGroupMember
		if len(ids) > 0 {
			if err := db.Where("shop_id IN ?", ids).Find(&members).Error; err != nil {
				return nil, err
			}
		}
		var marks []model.WatermarkTemplate
		if err := service.Owned(db, "watermark_template", p.UserID).Find(&marks).Error; err != nil {
			return nil, err
		}
		return map[string]any{"warehouses": warehouses, "groups": groups, "members": members, "watermarks": marks}, nil
	})
	s.add("GET", "/api.product.favorite/lists", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		q := favoriteQuery(db, p, in)
		var total int64
		if err := q.Count(&total).Error; err != nil {
			return nil, err
		}
		page, size := in.Int("page", 1), in.Int("page_size", 20)
		if page < 1 {
			page = 1
		}
		if size < 1 {
			size = 20
		}
		if size > 200 {
			size = 200
		}
		if page > 10000 {
			return nil, apperr.Bad("分页过深")
		}
		var rows []model.FavoriteItem
		if err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(rows))
		skus := make([]string, 0, len(rows))
		for _, row := range rows {
			skus = append(skus, row.ItemID)
		}
		var logs []model.ImportLog
		if len(skus) > 0 {
			latest := service.Owned(db, "import_log", p.UserID).Select("MAX(id)").Where("source_sku IN ?", skus).Group("source_sku")
			if err := service.Owned(db, "import_log", p.UserID).Where("id IN (?)", latest).Find(&logs).Error; err != nil {
				return nil, err
			}
		}
		bySKU := map[string]model.ImportLog{}
		for _, log := range logs {
			bySKU[log.SourceSKU] = log
		}
		// Earlier releases saved favorites without their collected detail snapshot.
		var collected []model.CollectItem
		if len(skus) > 0 {
			latest := service.Owned(db, "collect_item", p.UserID).Select("MAX(id)").Where("item_id IN ?", skus).Group("platform, item_id")
			if err := service.Owned(db, "collect_item", p.UserID).Where("id IN (?)", latest).Find(&collected).Error; err != nil {
				return nil, err
			}
		}
		legacy := map[string]map[string]any{}
		for _, collect := range collected {
			var detail map[string]any
			_ = json.Unmarshal(collect.DetailJSON, &detail)
			legacy[collect.Platform+":"+collect.ItemID] = detail
		}
		for _, row := range rows {
			detail := favoriteDetails(row)
			if len(detail) == 0 {
				detail = legacy[row.Platform+":"+row.ItemID]
			}
			status := "unlisted"
			if row.IsImported == 1 {
				status = "submitted"
			}
			if log, ok := bySKU[row.ItemID]; ok && row.Platform == "ozon" && log.CreatedAt != nil && row.CreatedAt != nil && !log.CreatedAt.Before(*row.CreatedAt) {
				status = log.ImportStatus
			}
			out = append(out, map[string]any{"id": row.ID, "platform": row.Platform, "item_id": row.ItemID, "title": row.Title, "image": row.Image, "price": row.Price, "detail": detail, "is_imported": row.IsImported, "created_at": row.CreatedAt, "listing_status": status})
		}
		return map[string]any{"list": out, "total": total, "page": page, "page_size": size}, nil
	})
	s.add("POST", "/api.product.favorite/prepare_edit", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var favorite model.FavoriteItem
		if err := service.Owned(db, "favorite_item", p.UserID).Where("id = ?", in.Uint("id")).Take(&favorite).Error; err != nil {
			return nil, apperr.Missing()
		}
		detail := favoriteDetails(favorite)
		var existing model.CollectItem
		if err := service.Owned(db, "collect_item", p.UserID).Where("platform = ? AND item_id = ?", favorite.Platform, favorite.ItemID).Order("id DESC").Take(&existing).Error; err == nil {
			return map[string]any{"collect_id": existing.ID}, nil
		} else if err != gorm.ErrRecordNotFound {
			return nil, err
		}
		row := model.CollectItem{UserID: p.UserID, Platform: favorite.Platform, ItemID: favorite.ItemID, Title: favorite.Title, CoverImage: favorite.Image, Price: favorite.Price, SKUCount: 1, DetailJSON: model.Encode(detail), CreatedAt: service.Now(), UpdatedAt: service.Now()}
		if err := db.Create(&row).Error; err != nil {
			return nil, err
		}
		return map[string]any{"collect_id": row.ID}, nil
	})
}

func favoriteListingOptions(db *gorm.DB, p service.Principal, in Params, shops []uint64) (map[string]any, error) {
	options := map[string]any{}
	if in["listing_options"] == nil {
		return options, nil
	}
	var raw map[string]any
	if err := decode(in["listing_options"], &raw); err != nil {
		return nil, err
	}
	brand := service.Str(raw["brand_mode"])
	if brand == "" {
		brand = "keep"
	}
	if brand != "keep" && brand != "none" && brand != "custom" {
		return nil, apperr.Bad("品牌选项无效")
	}
	name := strings.TrimSpace(service.Str(raw["brand_name"]))
	if brand == "custom" && (name == "" || len([]rune(name)) > 120) {
		return nil, apperr.Bad("请填写有效品牌名称")
	}
	order := service.Str(raw["image_order"])
	if order == "" {
		order = "keep"
	}
	if order != "keep" && order != "reverse" && order != "shuffle" {
		return nil, apperr.Bad("图片顺序无效")
	}
	mark := service.Uint(raw["watermark_id"])
	if mark > 0 {
		if err := service.CheckIDs(db, "watermark_template", p.UserID, []uint64{mark}); err != nil {
			return nil, err
		}
	}
	options["brand_mode"], options["brand_name"], options["image_order"], options["watermark_id"] = brand, name, order, mark
	var entries []struct {
		ShopID      json.Number `json:"shop_id"`
		WarehouseID json.Number `json:"warehouse_id"`
		Stock       *int64      `json:"stock"`
	}
	if raw["shops"] != nil {
		if err := decode(raw["shops"], &entries); err != nil {
			return nil, err
		}
	}
	perShop := map[string]any{}
	seen := map[uint64]bool{}
	allowed := map[uint64]bool{}
	for _, id := range shops {
		allowed[id] = true
	}
	for _, entry := range entries {
		id := service.Uint(entry.ShopID)
		if !allowed[id] || seen[id] {
			return nil, apperr.Bad("库存配置店铺无效或重复")
		}
		seen[id] = true
		if entry.Stock == nil {
			continue
		}
		if *entry.Stock < 0 || *entry.Stock > 999999 {
			return nil, apperr.Bad("库存须为 0～999999 的整数")
		}
		warehouse := service.Uint(entry.WarehouseID)
		var count int64
		if err := db.Model(&model.ShopWarehouse{}).Where("shop_id = ? AND warehouse_id = ?", id, warehouse).Count(&count).Error; err != nil {
			return nil, err
		}
		if warehouse == 0 || count != 1 {
			return nil, apperr.Bad("请为设置库存的店铺选择已同步仓库")
		}
		perShop[service.Str(entry.ShopID)] = map[string]any{"warehouse_id": warehouse, "stock": *entry.Stock}
	}
	options["shops"] = perShop
	if brand == "keep" && order == "keep" && mark == 0 && len(perShop) == 0 {
		return map[string]any{}, nil
	}
	return options, nil
}
