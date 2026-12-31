package httpapi

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/url"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
	"time"
)

func (s *Server) selectionConditionEnrich(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	if !p.CanWrite() {
		return nil, apperr.Forbidden()
	}
	var record model.ConfigItem
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("`key` = ?", topKey(p.UserID)).Take(&record).Error; err != nil {
		return nil, apperr.Bad("请先同步商品快照")
	}
	var saved selectionTopSnapshot
	if err := service.Decode(record.Value, &saved); err != nil {
		return nil, err
	}
	if in.String("synced_at") != saved.SyncedAt || in.String("source") != "ozon_product" {
		return nil, apperr.Bad("快照已变化，请刷新后重新补充")
	}
	var row map[string]any
	for _, r := range saved.Rows {
		if service.Str(r["sku"]) == in.String("sku") {
			row = r
			break
		}
	}
	if row == nil {
		return nil, apperr.Bad("商品不在当前账号快照中")
	}
	updates := map[string]any{}
	for _, key := range []string{"weight_g", "current_price"} {
		if in[key] == nil {
			continue
		}
		n, ok := conditionNumber(in[key])
		if !ok || n <= 0 || n > 1e9 {
			return nil, apperr.Bad("商品规格或价格无效")
		}
		updates[key] = n
	}
	if updates["weight_g"] != nil {
		basis := in.String("weight_basis")
		if basis != "" && basis != "package" && basis != "product" {
			return nil, apperr.Bad("重量口径无效")
		}
		updates["weight_basis"] = basis
		updates["weight_source"] = "ozon_product"
	}
	if image := in.String("image"); image != "" && service.Str(row["image"]) == "" {
		u, err := url.Parse(image)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(image) > 1000 {
			return nil, apperr.Bad("商品图片地址无效")
		}
		updates["image"] = image
	}
	updates["details_checked_at"] = time.Now().UTC().Format(time.RFC3339)
	for key, value := range updates {
		row[key] = value
	}
	if err := db.Model(&record).Updates(map[string]any{"value": model.Encode(saved), "updated_at": service.Now()}).Error; err != nil {
		return nil, err
	}
	return updates, nil
}
