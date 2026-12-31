package httpapi

import (
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

// Catalog nodes are identifiers, not market statistics. Keep this cache separate
// from dated SelCategory snapshots so absent metrics cannot become zero sales.
type selectionCatalogNode struct {
	CategoryID uint64 `json:"category_id"`
	ParentID   uint64 `json:"parent_id"`
	Name       string `json:"name"`
}
type selectionCatalog struct {
	Nodes    []selectionCatalogNode `json:"nodes"`
	SyncedAt string                 `json:"synced_at"`
	ShopID   uint64                 `json:"shop_id"`
}
type ozonCatalogNode struct {
	ID       uint64            `json:"description_category_id"`
	Name     string            `json:"category_name"`
	TypeID   uint64            `json:"type_id"`
	TypeName string            `json:"type_name"`
	Disabled bool              `json:"disabled"`
	Children []ozonCatalogNode `json:"children"`
}

func selectionCatalogKey(user uint64) string { return fmt.Sprintf("selection_catalog_%d", user) }
func readSelectionCatalog(db *gorm.DB, user uint64) (selectionCatalog, error) {
	var row model.ConfigItem
	var catalog selectionCatalog
	err := db.Where("`key` = ?", selectionCatalogKey(user)).Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		return catalog, nil
	}
	if err != nil {
		return catalog, err
	}
	err = service.Decode(row.Value, &catalog)
	return catalog, err
}
func (s *Server) selectionSyncCatalog(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	shop, err := service.Shop(db, p.UserID, in.Uint("shop_id"))
	if err != nil {
		return nil, err
	}
	if shop.Platform != "ozon" {
		return nil, apperr.Bad("请选择 Ozon 店铺")
	}
	cred, err := s.App.Credentials(shop)
	if err != nil {
		return nil, err
	}
	var result struct {
		Result []ozonCatalogNode `json:"result"`
	}
	if err = s.App.Ozon.Call(c.Request.Context(), cred, "/v1/description-category/tree", map[string]any{"language": "ZH_HANS"}, &result); err != nil {
		return nil, err
	}
	catalog := selectionCatalog{ShopID: shop.ID, SyncedAt: time.Now().UTC().Format(time.RFC3339), Nodes: []selectionCatalogNode{}}
	seen := map[uint64]bool{}
	var visit func([]ozonCatalogNode, uint64, int) error
	visit = func(nodes []ozonCatalogNode, parent uint64, depth int) error {
		if depth > 12 {
			return apperr.Bad("平台类目层级过多，未保存本次响应")
		}
		for _, node := range nodes {
			if node.Disabled {
				continue
			}
			// Terminal product types form the third selector level. Use a separate
			// numeric namespace in this UI-only catalog to avoid category ID collisions.
			if node.ID == 0 && node.TypeID > 0 && node.TypeID < 1000000000 && parent < 1000000000 {
				node.ID = 1000000000000 + uint64(len(catalog.Nodes))
				node.Name = node.TypeName
			}
			if node.ID == 0 {
				continue
			}
			name := strings.TrimSpace(node.Name)
			if seen[node.ID] || name == "" || len([]rune(name)) > 500 {
				return apperr.Bad("平台类目响应无效，保留上次目录")
			}
			if len(catalog.Nodes) >= 50000 {
				return apperr.Bad("平台类目响应超出上限")
			}
			seen[node.ID] = true
			catalog.Nodes = append(catalog.Nodes, selectionCatalogNode{node.ID, parent, name})
			if err := visit(node.Children, node.ID, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err = visit(result.Result, 0, 0); err != nil {
		return nil, err
	}
	if len(catalog.Nodes) == 0 {
		return nil, apperr.Bad("平台未返回可用类目，保留上次目录")
	}
	now := service.Now()
	row := model.ConfigItem{Key: selectionCatalogKey(p.UserID), Value: model.Encode(catalog), UpdatedAt: now, Remark: "Ozon 类目目录（不含市场指标）"}
	if err = db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at", "remark"})}).Create(&row).Error; err != nil {
		return nil, err
	}
	return map[string]any{"count": len(catalog.Nodes), "synced_at": catalog.SyncedAt, "shop_id": shop.ID, "metrics_synced": false}, nil
}
