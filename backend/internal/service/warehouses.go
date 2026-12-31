package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/platform/ozon"
)

// Replace the local snapshot only after every page has been read successfully.
func (a *App) syncWarehouses(ctx context.Context, db *gorm.DB, shop model.Shop, cred ozon.Credentials) error {
	type warehouse struct {
		ID     uint64 `json:"warehouse_id"`
		Name   string `json:"name"`
		IsRFBS bool   `json:"is_rfbs"`
	}
	var rows []warehouse
	cursor := ""
	seenCursors := map[string]bool{"": true}
	seenIDs := map[uint64]bool{}
	for {
		var page struct {
			Warehouses *[]warehouse    `json:"warehouses"`
			Cursor     string          `json:"cursor"`
			HasNext    json.RawMessage `json:"has_next"`
		}
		if err := a.Ozon.Call(ctx, cred, "/v2/warehouse/list", map[string]any{"limit": 200, "cursor": cursor}, &page); err != nil {
			return err
		}
		if page.Warehouses == nil {
			return fmt.Errorf("Ozon 仓库响应缺少 warehouses 列表，已保留原仓库")
		}
		for _, w := range *page.Warehouses {
			if w.ID == 0 || w.Name == "" {
				return fmt.Errorf("Ozon 返回无效仓库，已保留原仓库")
			}
			if !seenIDs[w.ID] {
				rows = append(rows, w)
				seenIDs[w.ID] = true
			}
		}
		next := false
		if len(page.HasNext) > 0 {
			if err := json.Unmarshal(page.HasNext, &next); err != nil {
				var flag string
				if err := json.Unmarshal(page.HasNext, &flag); err != nil {
					return fmt.Errorf("Ozon 仓库分页标记无效")
				}
				var err error
				next, err = strconv.ParseBool(flag)
				if err != nil {
					return fmt.Errorf("Ozon 仓库分页标记无效")
				}
			}
		}
		if !next {
			break
		}
		if page.Cursor == "" || seenCursors[page.Cursor] || len(seenCursors) >= 1000 {
			return fmt.Errorf("Ozon 仓库分页游标无效，已保留原仓库")
		}
		cursor = page.Cursor
		seenCursors[cursor] = true
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var current []model.ShopWarehouse
		if err := tx.Where("shop_id = ?", shop.ID).Find(&current).Error; err != nil {
			return err
		}
		var defaultID uint64
		for _, w := range current {
			if w.IsDefault == 1 && seenIDs[w.WarehouseID] {
				defaultID = w.WarehouseID
				break
			}
		}
		if defaultID == 0 && len(rows) > 0 {
			defaultID = rows[0].ID
		}
		ids := make([]uint64, 0, len(rows))
		for _, w := range rows {
			mode := "fbs"
			if w.IsRFBS {
				mode = "rfbs"
			}
			row := model.ShopWarehouse{ShopID: shop.ID, WarehouseID: w.ID, Name: w.Name, WarehouseType: mode, SyncedAt: Now()}
			if w.ID == defaultID {
				row.IsDefault = 1
			}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "shop_id"}, {Name: "warehouse_id"}}, DoUpdates: clause.AssignmentColumns([]string{"name", "warehouse_type", "is_default", "synced_at"})}).Create(&row).Error; err != nil {
				return err
			}
			ids = append(ids, w.ID)
		}
		stale := tx.Where("shop_id = ?", shop.ID)
		if len(ids) > 0 {
			stale = stale.Where("warehouse_id NOT IN ?", ids)
		}
		return stale.Delete(&model.ShopWarehouse{}).Error
	})
}
