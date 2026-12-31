package service

import (
	"context"
	"strings"

	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
)

// ReconcileListingSyncFailure only repairs the local projection of a completed
// listing. It never submits an import, attributes, pictures, or stock update.
func (a *App) ReconcileListingSyncFailure(ctx context.Context, taskID string) error {
	var task model.AsyncTask
	if err := a.DB.Where("task_id = ? AND status IN ?", taskID, []string{"failed", "partial"}).Take(&task).Error; err != nil {
		return err
	}
	var logs []model.ImportLog
	if err := a.DB.Where("task_id = ? AND import_status = ?", taskID, "failed").Find(&logs).Error; err != nil {
		return err
	}
	for _, log := range logs {
		if !strings.HasPrefix(log.FailReason, "invalid Ozon JSON response:") {
			return taskError("仅可校正平台成功后商品同步解析失败的记录")
		}
		var detail model.ImportLogItem
		if err := a.DB.Where("import_log_id = ?", log.ID).Take(&detail).Error; err != nil {
			return err
		}
		var raw map[string]any
		if err := Decode(detail.RawJSON, &raw); err != nil {
			return err
		}
		options := Map(raw["_listing"])
		state := Map(options["state"])
		brand := Str(options["brand_mode"])
		if (brand == "none" || brand == "custom") && !Bool(state["brand_done"]) {
			return taskError("品牌尚未完成，不能校正为成功")
		}
		if (Uint(options["watermark_id"]) > 0 || (Str(options["image_order"]) != "" && Str(options["image_order"]) != "keep")) && !Bool(state["images_done"]) {
			return taskError("图片尚未完成，不能校正为成功")
		}
		if _, ok := options["stock"]; ok && !Bool(state["stock_done"]) {
			return taskError("库存尚未完成，不能校正为成功")
		}
		productID := Uint(state["product_id"])
		if productID == 0 {
			return taskError("缺少已完成商品 ID")
		}
		shop, err := Shop(a.DB, log.UserID, log.ShopID)
		if err != nil {
			return err
		}
		cred, err := a.Credentials(shop)
		if err != nil {
			return err
		}
		if err := a.syncProducts(ctx, a.DB, *shop, cred, []uint64{productID}); err != nil {
			return err
		}
		if err := a.DB.Transaction(func(tx *gorm.DB) error {
			// Exclude concurrent manual retries; changes below affect ERP only.
			changed := tx.Model(&model.AsyncTask{}).Where("task_id = ? AND status IN ?", taskID, []string{"failed", "partial"}).Update("status", "running")
			if changed.Error != nil {
				return changed.Error
			}
			if changed.RowsAffected != 1 {
				return taskError("任务状态已变化，请重新核对")
			}
			if err := tx.Model(&detail).Updates(map[string]any{"status": 1, "message": ""}).Error; err != nil {
				return err
			}
			if err := tx.Model(&log).Updates(map[string]any{"import_status": "success", "progress": 100, "fail_reason": ""}).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.AsyncTaskItem{}).Where("task_id = ? AND target_id = ? AND status = 2", taskID, log.ID).Updates(map[string]any{"status": 1, "message": "", "raw_json": model.Encode(map[string]any{"reconciled": "platform completed; local sync repaired", "product_id": productID})}).Error; err != nil {
				return err
			}
			return a.recount(tx, taskID, true)
		}); err != nil {
			return err
		}
	}
	return nil
}
