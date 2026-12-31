package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
	"ozon-erp/backend/pkg/httpx"
)

type Job struct {
	Resource string         `json:"resource"`
	Params   map[string]any `json:"params"`
}
type Action struct{ Biz, Resource string }

// A platform acknowledgement can precede catalogue/image readiness by hours.
// Keep the original task and remote IDs, and release the worker while waiting.
type taskPending struct{ message string }

func (e *taskPending) Error() string   { return e.message }
func pendingTask(message string) error { return &taskPending{message: message} }

var Actions = map[string]Action{
	"/api.product.online/update_prices":       {"product.price", "product"},
	"/api.product.online/update_stock":        {"product.stock", "product"},
	"/api.product.online/batch_update_stock":  {"product.stock", "product"},
	"/api.product.online/batch_update_weight": {"product.weight", "product"},
	"/api.product.online/archive":             {"product.archive", "product"},
	"/api.product.online/unarchive":           {"product.unarchive", "product"},
	"/api.product.online/delete_products":     {"product.delete", "product"},
	"/api.product.online/update_images":       {"product.images", "product"},
	"/api.product.online/sync_product_now":    {"product.sync", "product"},
	"/api.product.online/sync_shop":           {"product.sync_shop", "shop"},
	"/api.shop/sync_warehouse":                {"shop.warehouse", "shop"},
	"/api.shop/sync_single_product_limit":     {"shop.limit", "shop"},
	"/api.order.ozon/sync_order":              {"order.sync", "order"},
	"/api.order.ozon/sync_shop_order":         {"order.sync_shop", "shop"},
	"/api.order.ozon/pull_shop_new_order":     {"order.sync_shop", "shop"},
	"/api.order.ozon/ship_order":              {"order.ship", "order"},
	"/api.order.ozon/one_click_ship":          {"order.ship", "order"},
	"/api.order.ozon/cancel_order":            {"order.cancel", "order"},
	"/api.order.ozon/print_label_create":      {"order.label", "order"},
	"/api.order.ozon_fbp/sync_posting":        {"order.sync", "order"},
	"/api.order.ozon_fbp/sync_shop_posting":   {"order.sync_fbp", "shop"},
	"/api.order.refund/sync":                  {"refund.sync", "shop"},
	"/api.order.refund/action":                {"refund.action", "refund"},
	"/api.product.actions/sync_actions":       {"promotion.sync", "shop"},
	"/api.product.actions/refresh_actions":    {"promotion.sync", "shop"},
}

func (a *App) NewTask(db *gorm.DB, userID uint64, biz, resource string, ids []uint64, params map[string]any, trace string) (any, error) {
	ids = Unique(ids)
	if err := CheckIDs(db, resource, userID, ids); err != nil {
		return nil, err
	}
	if biz == "order.sync_shop" || biz == "order.sync_fbp" {
		until := time.Now().UTC()
		for _, key := range []string{"since", "to"} {
			if Str(params[key]) != "" && parseTime(Str(params[key])) == nil {
				return nil, apperr.Bad("订单同步日期无效")
			}
		}
		if t := parseTime(Str(params["to"])); t != nil {
			until = *t
		}
		since := until.Add(-90 * 24 * time.Hour)
		if t := parseTime(Str(params["since"])); t != nil {
			since = *t
		}
		if !since.Before(until) || until.Sub(since) > 90*24*time.Hour {
			return nil, apperr.Bad("订单同步时间范围须在 90 天以内")
		}
	}
	if biz == "product.price" {
		var products []model.Product
		if err := Owned(db, "product", userID).Where("id IN ?", ids).Find(&products).Error; err != nil {
			return nil, err
		}
		if Str(params["mode"]) == "" || Str(params["mode"]) == "fixed" {
			currencies := map[string]bool{}
			for _, product := range products {
				currencies[product.Currency] = true
			}
			if len(currencies) > 1 {
				return nil, apperr.Bad("统一售价须选择相同币种的商品")
			}
		}
		for _, product := range products {
			if _, _, _, err := CalculatePrices(product, params); err != nil {
				return nil, err
			}
		}
	}
	if biz == "product.stock" || biz == "product.auto_stock" {
		key := "stock"
		if Str(params["mode"]) == "delta" || Str(params["mode"]) == "diff" {
			key = "delta"
		}
		value, err := number(params[key])
		if err != nil || !value.Equal(value.Truncate(0)) || value.Abs().GreaterThan(amount(999999)) || (key == "stock" && value.IsNegative()) {
			return nil, apperr.Bad("库存须为整数且不超过 999999")
		}
	}
	if biz == "product.images" {
		var images []string
		raw, _ := json.Marshal(params["images"])
		if json.Unmarshal(raw, &images) != nil || len(images) == 0 || len(images) > 50 {
			return nil, apperr.Bad("需要 1～50 张图片")
		}
		for _, image := range images {
			if err := httpx.ValidateURL(image); err != nil {
				return nil, apperr.Bad(err.Error())
			}
		}
	}
	if biz == "product.weight" {
		return nil, apperr.New(422, "PRODUCT_IMPORT_REQUIRED", "重量更新需要完整商品导入载荷，请编辑草稿后重新刊登")
	}
	if biz == "refund.action" && params["action_id"] == nil {
		return nil, apperr.Bad("需要提供平台可用操作 action_id")
	}
	if resource == "product" && biz == "product.delete" {
		var count int64
		if err := Owned(db, "product", userID).Where("id IN ? AND archived = 0", ids).Count(&count).Error; err != nil {
			return nil, err
		}
		if count > 0 {
			return nil, apperr.Conflict("请先归档商品再删除")
		}
	}
	if biz == "order.ship" {
		var count int64
		if err := Owned(db, "order", userID).Where("id IN ? AND status <> ?", ids, "awaiting_packaging").Count(&count).Error; err != nil {
			return nil, err
		}
		if count > 0 {
			return nil, apperr.Conflict("仅等待备货的订单可以备货")
		}
	}
	if biz == "order.cancel" && Uint(params["cancel_reason_id"]) == 0 {
		return nil, apperr.Bad("请选择取消原因")
	}
	if biz == "product.stock" || biz == "product.auto_stock" {
		var shops []uint64
		if err := Owned(db, "product", userID).Where("id IN ?", ids).Distinct().Pluck("shop_id", &shops).Error; err != nil {
			return nil, err
		}
		if len(shops) > 1 {
			return nil, apperr.Bad("批量库存操作必须属于同一店铺")
		}
		if warehouse := Uint(params["warehouse_id"]); warehouse > 0 {
			var count int64
			if err := db.Model(&model.ShopWarehouse{}).Where("shop_id = ? AND warehouse_id = ?", shops[0], warehouse).Count(&count).Error; err != nil {
				return nil, err
			}
			if count != 1 {
				return nil, apperr.Bad("所选仓库不属于当前商品店铺，请同步仓库后重试")
			}
		}
	}
	taskID := "T" + time.Now().UTC().Format("20060102") + "-" + cryptox.Random(10)
	task := model.AsyncTask{UserID: userID, TaskID: taskID, Biz: biz, Status: "queued", Total: int64(len(ids)), Pending: int64(len(ids)), PayloadJSON: model.Encode(Job{Resource: resource, Params: params}), TraceID: trace}
	if err := db.Create(&task).Error; err != nil {
		return nil, err
	}
	items := make([]model.AsyncTaskItem, 0, len(ids))
	for _, id := range ids {
		items = append(items, model.AsyncTaskItem{TaskID: taskID, TargetID: id})
	}
	if err := db.CreateInBatches(items, 200).Error; err != nil {
		return nil, err
	}
	if err := db.Create(&model.Outbox{Topic: biz, TaskID: taskID, PayloadJSON: model.Encode(map[string]string{"task_id": taskID, "trace_id": trace}), AvailableAt: Now()}).Error; err != nil {
		return nil, err
	}
	return map[string]any{"task_id": taskID, "total": len(ids)}, nil
}
func (a *App) TaskStatus(db *gorm.DB, userID uint64, taskID string) (any, error) {
	var task model.AsyncTask
	if err := db.Where("user_id = ? AND task_id = ?", userID, taskID).Take(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.Missing()
		}
		return nil, err
	}
	var items []model.AsyncTaskItem
	if err := db.Where("task_id = ? AND status = 2", taskID).Find(&items).Error; err != nil {
		return nil, err
	}
	errorsList := make([]any, 0, len(items))
	for _, i := range items {
		errorsList = append(errorsList, map[string]any{"target_id": i.TargetID, "msg": i.Message, "raw_msg": i.Message})
	}
	m := Map(task)
	m["errors"] = errorsList
	var waitingItems []model.AsyncTaskItem
	if err := db.Where("task_id = ? AND status = 0 AND message <> ''", taskID).Find(&waitingItems).Error; err != nil {
		return nil, err
	}
	waitingList := make([]any, 0, len(waitingItems))
	for _, i := range waitingItems {
		waitingList = append(waitingList, map[string]any{"target_id": i.TargetID, "msg": i.Message})
	}
	m["waiting"] = waitingList
	var completedItems []model.AsyncTaskItem
	if err := db.Where("task_id = ? AND status = 1", taskID).Find(&completedItems).Error; err != nil {
		return nil, err
	}
	warnings := make([]any, 0)
	for _, item := range completedItems {
		var output map[string]any
		_ = Decode(item.RawJSON, &output)
		if message := Str(output["warning"]); message != "" {
			warnings = append(warnings, map[string]any{"target_id": item.TargetID, "msg": message})
		}
	}
	m["warnings"] = warnings
	if task.ResultURL != "" {
		m["result_url"] = a.SignedURL(userID, task.ResultURL)
	} else {
		m["result_url"] = nil
	}
	if task.Biz == "order.label" {
		var items []model.AsyncTaskItem
		if err := db.Where("task_id = ? AND status = 1", taskID).Find(&items).Error; err != nil {
			return nil, err
		}
		files := make([]any, 0, len(items))
		for _, item := range items {
			var raw map[string]any
			_ = json.Unmarshal(item.RawJSON, &raw)
			if path := Str(raw["path"]); path != "" {
				raw["url"] = a.SignedURL(userID, path)
				delete(raw, "path")
				files = append(files, raw)
			}
		}
		m["files"] = files
	}
	if task.Biz == "watermark.apply" {
		var items []model.AsyncTaskItem
		if err := db.Where("task_id = ? AND status = 1", taskID).Find(&items).Error; err != nil {
			return nil, err
		}
		images := []any{}
		for _, item := range items {
			var result struct {
				Images []struct {
					Path string `json:"path"`
				} `json:"images"`
			}
			if err := Decode(item.RawJSON, &result); err != nil {
				return nil, err
			}
			for _, image := range result.Images {
				images = append(images, map[string]any{"target_id": item.TargetID, "url": a.SignedURL(userID, image.Path)})
			}
		}
		m["images"] = images
	}

	return m, nil
}
func (a *App) CancelTask(db *gorm.DB, userID uint64, id string) error {
	var task model.AsyncTask
	if err := Locked(db).Where("user_id = ? AND task_id = ?", userID, id).Take(&task).Error; err != nil {
		return apperr.Missing()
	}
	if task.Biz == "ai.text" && (task.Status == "queued" || task.Status == "running") {
		var items []model.AsyncTaskItem
		if err := db.Where("task_id = ? AND status = 0", id).Find(&items).Error; err != nil {
			return err
		}
		for _, item := range items {
			var record model.AiTask
			if err := Locked(db).Where("id = ? AND user_id = ?", item.TargetID, userID).Take(&record).Error; err != nil {
				return err
			}
			if record.Status == "processing" {
				continue
			}
			if err := a.SettleBeans(db, userID, fmt.Sprintf("ai:%d", item.TargetID), false); err != nil {
				return err
			}
			if err := db.Model(&model.AiTask{}).Where("id = ? AND user_id = ?", item.TargetID, userID).Update("status", "canceled").Error; err != nil {
				return err
			}
		}
	}
	result := db.Model(&model.AsyncTask{}).Where("user_id = ? AND task_id = ? AND status IN ?", userID, id, []string{"queued", "running"}).Updates(map[string]any{"status": "canceled", "finished_at": Now()})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperr.Conflict("任务不存在或已经结束")
	}
	return nil
}
func (a *App) RetryTask(db *gorm.DB, userID uint64, id string, ids []uint64) (any, error) {
	var task model.AsyncTask
	if err := Locked(db).Where("user_id = ? AND task_id = ?", userID, id).Take(&task).Error; err != nil {
		return nil, apperr.Missing()
	}
	if task.Status != "partial" && task.Status != "failed" {
		return nil, apperr.Conflict("仅已结束的失败任务可以重试")
	}
	ids = Unique(ids)
	query := func() *gorm.DB {
		q := db.Model(&model.AsyncTaskItem{}).Where("task_id = ? AND status = 2", id)
		if len(ids) > 0 {
			q = q.Where("target_id IN ?", ids)
		}
		return q
	}
	var count int64
	if err := query().Count(&count).Error; err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, apperr.Bad("没有可重试的失败项")
	}
	if len(ids) > 0 && count != int64(len(ids)) {
		return nil, apperr.Bad("只能重试当前任务的失败项")
	}
	if task.Biz == "ai.text" {
		var retryItems []model.AsyncTaskItem
		if err := query().Find(&retryItems).Error; err != nil {
			return nil, err
		}
		for _, item := range retryItems {
			var record model.AiTask
			if err := db.Where("id = ? AND user_id = ?", item.TargetID, userID).Take(&record).Error; err != nil {
				return nil, err
			}
			if err := a.HoldBeans(db, userID, fmt.Sprintf("ai:%d", record.ID), record.Fee); err != nil {
				return nil, err
			}
			if err := db.Model(&record).Updates(map[string]any{"status": "pending", "progress": 0, "fail_reason": "", "output_json": nil}).Error; err != nil {
				return nil, err
			}
		}
	}
	if err := query().Updates(map[string]any{"status": 0, "message": "", "attempt": 0}).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&task).Updates(map[string]any{"status": "queued", "failed": task.Failed - count, "pending": count, "finished_at": nil, "lease_until": nil, "lease_owner": ""}).Error; err != nil {
		return nil, err
	}
	if err := db.Create(&model.Outbox{Topic: task.Biz, TaskID: id, PayloadJSON: model.Encode(map[string]string{"task_id": id}), AvailableAt: Now()}).Error; err != nil {
		return nil, err
	}
	return map[string]any{"task_id": id, "total": count}, nil
}

// RunTask claims a bounded lease, renews it while working, and records every item
// durably. A repeated MQ delivery cannot run an active task a second time.
func (a *App) RunTask(parent context.Context, id string) error {
	owner := cryptox.Random(16)
	now := time.Now().UTC()
	lease := now.Add(60 * time.Second)
	result := a.DB.WithContext(parent).Model(&model.AsyncTask{}).Where("task_id = ? AND (status = 'queued' OR (status = 'running' AND lease_until < ?))", id, now).Updates(map[string]any{"status": "running", "lease_until": lease, "lease_owner": owner, "attempt": gorm.Expr("attempt + 1")})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return nil
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				r := a.DB.Model(&model.AsyncTask{}).Where("task_id = ? AND lease_owner = ? AND status = 'running'", id, owner).Update("lease_until", time.Now().UTC().Add(time.Minute))
				if r.Error != nil || r.RowsAffected != 1 {
					cancel()
					return
				}
			}
		}
	}()
	var task model.AsyncTask
	if err := a.DB.WithContext(ctx).Where("task_id = ?", id).Take(&task).Error; err != nil {
		return err
	}
	var job Job
	if err := Decode(task.PayloadJSON, &job); err != nil {
		return err
	}
	var items []model.AsyncTaskItem
	if err := a.DB.WithContext(ctx).Where("task_id = ? AND status = 0", id).Order("id").Find(&items).Error; err != nil {
		return err
	}
	waiting := false
	for _, item := range items {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var current model.AsyncTask
		if err := a.DB.WithContext(ctx).Select("status", "lease_owner").Where("task_id = ?", id).Take(&current).Error; err != nil {
			return err
		}
		if current.Status != "running" || current.LeaseOwner != owner {
			return nil
		}
		output, err := a.Execute(ctx, task, job, &item)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		status := int64(1)
		message := ""
		if err != nil {
			status = 2
			message = truncate(err.Error(), 500)
			var pending *taskPending
			if errors.As(err, &pending) {
				if item.Attempt < 720 {
					status = 0
					waiting = true
				} else {
					message = "平台处理等待已超过自动查询次数，请检查平台状态后重试原任务：" + message
				}
			}
		}
		if err := a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			updates := map[string]any{"status": status, "message": message, "attempt": gorm.Expr("attempt + 1")}
			if output != nil {
				updates["raw_json"] = model.Encode(output)
			}
			if err := tx.Model(&model.AsyncTaskItem{}).Where("id = ? AND status = 0", item.ID).Updates(updates).Error; err != nil {
				return err
			}
			return a.recount(tx, id, false)
		}); err != nil {
			return err
		}
	}
	return a.DB.WithContext(parent).Transaction(func(tx *gorm.DB) error {
		if err := a.recount(tx, id, true); err != nil {
			return err
		}
		if waiting {
			// Recover requeues this task when due in both RabbitMQ and local mode.
			// Clearing the owner prevents an old heartbeat from shortening the wait.
			return tx.Model(&model.AsyncTask{}).Where("task_id = ? AND status = 'running' AND lease_owner = ?", id, owner).Updates(map[string]any{"lease_owner": "", "lease_until": time.Now().UTC().Add(30 * time.Second)}).Error
		}
		return nil
	})
}
func (a *App) recount(db *gorm.DB, id string, finish bool) error {
	var counts []struct {
		Status int64
		N      int64
	}
	if err := db.Model(&model.AsyncTaskItem{}).Select("status, COUNT(*) AS n").Where("task_id = ?", id).Group("status").Scan(&counts).Error; err != nil {
		return err
	}
	var success, failed, pending int64
	for _, c := range counts {
		switch c.Status {
		case 0:
			pending = c.N
		case 1:
			success = c.N
		case 2:
			failed = c.N
		}
	}
	total := success + failed + pending
	progress := int64(0)
	if total > 0 {
		progress = (success + failed) * 100 / total
	}
	updates := map[string]any{"success": success, "failed": failed, "pending": pending, "progress": progress}
	if finish && pending == 0 {
		status := "success"
		if failed > 0 {
			status = "partial"
			if success == 0 {
				status = "failed"
			}
		}
		updates["status"] = status
		updates["finished_at"] = Now()
		updates["lease_until"] = nil
		updates["lease_owner"] = ""
	}
	result := db.Model(&model.AsyncTask{}).Where("task_id = ? AND status = 'running'", id).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 && finish && pending == 0 && failed == 0 {
		var task model.AsyncTask
		if err := db.Where("task_id = ?", id).Take(&task).Error; err != nil {
			return err
		}
		var job Job
		if err := Decode(task.PayloadJSON, &job); err != nil {
			return err
		}
		if eventID := Uint(job.Params["event_id"]); eventID > 0 {
			return db.Model(&model.OzonEvent{}).Where("id = ?", eventID).Update("processed", 1).Error
		}
	}
	return nil
}
func taskError(message string) error { return fmt.Errorf("%s", message) }
