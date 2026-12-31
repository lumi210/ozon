package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/httpx"
	"ozon-erp/backend/pkg/platform/ozon"
)

type SKURow struct {
	SKU        uint64          `json:"sku"`
	Price      decimal.Decimal `json:"price"`
	OfferID    string          `json:"offer_id,omitempty"`
	OldPrice   decimal.Decimal `json:"old_price"`
	Weight     int64           `json:"weight_g,omitempty"`
	Dimensions []int64         `json:"dimensions,omitempty"`
}

func ParseSKUs(text, format string, defaultPrice decimal.Decimal) ([]SKURow, []any) {
	valid := []SKURow{}
	invalid := []any{}
	seen := map[uint64]bool{}
	for index, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fail := func(reason string) { invalid = append(invalid, map[string]any{"row": index + 1, "reason": reason}) }
		parts := strings.Split(strings.ReplaceAll(line, "|", ","), ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		sku, err := strconv.ParseUint(parts[0], 10, 64)
		if err != nil || sku == 0 {
			fail("SKU 必须为正整数")
			continue
		}
		if seen[sku] {
			fail("SKU 重复")
			continue
		}
		row := SKURow{SKU: sku, Price: defaultPrice}
		if len(parts) > 1 && parts[1] != "" {
			row.Price, err = decimal.NewFromString(parts[1])
			if err != nil {
				fail("售价格式错误")
				continue
			}
		}
		if !row.Price.IsPositive() {
			fail("售价必须大于零")
			continue
		}
		if format == "stitch" {
			if len(parts) > 4 {
				fail("Stitch 格式最多 4 列")
				continue
			}
			if len(parts) == 3 {
				row.OfferID = parts[2]
			}
			if len(parts) == 4 {
				row.OldPrice, err = decimal.NewFromString(parts[2])
				if err != nil || !row.OldPrice.GreaterThan(row.Price) {
					fail("划线价必须大于售价")
					continue
				}
				row.OfferID = parts[3]
			}
		} else {
			if !contains([]string{"1", "2", "3", "4", "7"}, fmt.Sprint(len(parts))) {
				fail("文档格式应为 1、2、3、4 或 7 列")
				continue
			}
			if len(parts) > 2 && parts[2] != "#" {
				row.OfferID = parts[2]
			}
			if len(parts) > 3 && parts[3] != "#" && parts[3] != "" {
				row.Weight, err = strconv.ParseInt(parts[3], 10, 64)
				if err != nil || row.Weight <= 0 {
					fail("重量必须为正整数")
					continue
				}
			}
			if len(parts) == 7 {
				dimensions := []int64{}
				empty := 0
				for _, part := range parts[4:] {
					if part == "" || part == "#" {
						empty++
						continue
					}
					n, e := strconv.ParseInt(part, 10, 64)
					if e != nil || n <= 0 {
						empty = -100
						break
					}
					dimensions = append(dimensions, n)
				}
				if empty != 0 && empty != 3 {
					fail("长宽高要么都填要么都不填")
					continue
				}
				if len(dimensions) == 3 {
					row.Dimensions = dimensions
				}
			}
		}
		if len(row.OfferID) > 50 {
			fail("货号不能超过 50 字节")
			continue
		}
		seen[sku] = true
		valid = append(valid, row)
	}
	return valid, invalid
}

func (a *App) SubmitListing(db *gorm.DB, p Principal, shopIDs []uint64, items []map[string]any, bySKU bool, trace string) (any, error) {
	return a.submitListing(db, p, shopIDs, items, bySKU, trace, false)
}

// Browser listings use the same membership, quota, interval and draft checks,
// but await visible seller-page work rather than submitting an API job.
func (a *App) SubmitBrowserListing(db *gorm.DB, p Principal, shopID uint64, items []map[string]any, trace string) (any, error) {
	return a.submitListing(db, p, []uint64{shopID}, items, false, trace, true)
}
func (a *App) submitListing(db *gorm.DB, p Principal, shopIDs []uint64, items []map[string]any, bySKU bool, trace string, browser bool) (any, error) {
	if len(items) == 0 || len(items) > 300 {
		return nil, apperr.Bad("单次提交须为 1～300 个商品")
	}
	shopIDs = Unique(shopIDs)
	if len(shopIDs) == 0 {
		return nil, apperr.Bad("请选择目标店铺")
	}
	if len(items)*len(shopIDs) > 5000 {
		return nil, apperr.Bad("跨店铺总任务项不能超过 5000")
	}
	if err := CheckShops(db, p.UserID, shopIDs); err != nil {
		return nil, err
	}
	var user model.User
	if err := Locked(db).First(&user, p.UserID).Error; err != nil {
		return nil, err
	}
	if user.VipLevel == 0 || user.VipExpireAt == nil || user.VipExpireAt.Before(time.Now()) {
		return nil, apperr.New(403, "VIP_REQUIRED", "请先开通有效会员")
	}
	var recent int64
	if err := db.Model(&model.ImportLog{}).Where("user_id = ? AND created_at > ?", p.UserID, time.Now().UTC().Add(-3*time.Minute)).Count(&recent).Error; err != nil {
		return nil, err
	}
	if recent > 0 {
		return nil, apperr.New(429, "LISTING_INTERVAL", "上架提交间隔至少 3 分钟")
	}
	zone, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Now().In(zone)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone).UTC()
	var today int64
	if err := db.Model(&model.ImportLog{}).Where("user_id = ? AND created_at >= ?", p.UserID, day).Count(&today).Error; err != nil {
		return nil, err
	}
	quota := user.DailyListingQuota
	if quota == 0 || quota > 5000 {
		quota = 5000
	}
	if today+int64(len(items)*len(shopIDs)) > quota {
		return nil, apperr.New(403, "PRODUCT_LIMIT_REACHED", "今日上架配额不足")
	}
	ids := []uint64{}
	batch := "B-" + fmt.Sprint(time.Now().UnixNano())
	for _, shopID := range shopIDs {
		shop, _ := Shop(db, p.UserID, shopID)
		if !browser && shop.APIStatus != 1 {
			return nil, apperr.New(422, "SHOP_API_INVALID", "目标店铺 API 不可用")
		}
		for _, raw := range items {
			if bySKU && !browser {
				if err := checkPreviousSKUListing(db, p.UserID, shopID, Str(raw["sku"])); err != nil {
					return nil, err
				}
			}
			item := map[string]any{}
			for k, v := range raw {
				item[k] = v
			}
			if options, ok := item["_listing"]; ok {
				if !bySKU || browser {
					return nil, apperr.Bad("附加刊登设置仅支持收藏夹按 SKU 上架")
				}
				copy := Map(options)
				shopOptions := Map(Map(copy["shops"])[fmt.Sprint(shopID)])
				delete(copy, "shops")
				for k, v := range shopOptions {
					copy[k] = v
				}
				item["_listing"] = copy
			}
			offer := Str(item["offer_id"])
			if offer == "" || offer == "#" {
				offer = "OZ-" + Str(item["sku"]) + "-" + fmt.Sprint(time.Now().UnixNano()%1000000)
			}
			if len(offer) > 50 {
				return nil, apperr.Bad("货号不能超过 50 字节")
			}
			item["offer_id"] = offer
			price, err := number(item["price"])
			if err != nil || !price.IsPositive() {
				return nil, apperr.Bad("售价必须大于零")
			}
			item["price"] = price.StringFixed(4)
			old := amount(item["old_price"])
			if old.IsPositive() && !old.GreaterThan(price) {
				return nil, apperr.Bad("划线价须高于售价")
			}
			if old.IsPositive() {
				item["old_price"] = old.StringFixed(4)
			}
			item["currency_code"] = shop.Currency
			item["vat"] = "0"
			if bySKU {
				if Uint(item["sku"]) == 0 {
					return nil, apperr.Bad("SKU 必填")
				}
				item["sku"] = Uint(item["sku"])
			} else {
				if Str(item["name"]) == "" || Uint(item["description_category_id"]) == 0 || Uint(item["type_id"]) == 0 {
					return nil, apperr.Bad("商品名称、类目和 type_id 必填")
				}
				item["description_category_id"] = Uint(item["description_category_id"])
				item["type_id"] = Uint(item["type_id"])
				if err := a.renewListingMedia(db, p.UserID, item); err != nil {
					return nil, err
				}
				images, ok := item["images"].([]any)
				if !ok || len(images) == 0 {
					return nil, apperr.Bad("至少需要一张商品图片")
				}
				for _, image := range images {
					if err := httpx.ValidateURL(Str(image)); err != nil {
						return nil, apperr.Bad(err.Error())
					}
				}
			}
			log := model.ImportLog{UserID: p.UserID, BatchNo: batch, ShopID: shopID, Title: Str(item["name"]), OfferID: offer, Price: price, OldPrice: old, SourceSKU: Str(item["sku"]), ImportType: "api", ImportStatus: "pending"}
			if browser {
				log.ImportType = "cookie"
			}
			if err := db.Create(&log).Error; err != nil {
				return nil, err
			}
			if err := db.Create(&model.ImportLogItem{ImportLogID: log.ID, SKU: Str(item["sku"]), OfferID: offer, Price: price, RawJSON: model.Encode(item)}).Error; err != nil {
				return nil, err
			}
			ids = append(ids, log.ID)
		}
	}
	if browser {
		return map[string]any{"ids": ids, "executor": "plugin", "batch_no": batch}, nil
	}
	params := map[string]any{"by_sku": bySKU}
	result, err := a.NewTask(db, p.UserID, "product.import", "import_log", ids, params, trace)
	if err != nil {
		return nil, err
	}
	taskID := Str(Map(result)["task_id"])
	if err := db.Model(&model.ImportLog{}).Where("id IN ?", ids).Update("task_id", taskID).Error; err != nil {
		return nil, err
	}
	return result, nil
}

// A new offer_id does not make a second copy of an already imported SKU safe.
// Keep failed post-processing attached to the original creation task instead.
func checkPreviousSKUListing(db *gorm.DB, user, shop uint64, sku string) error {
	var previous []model.ImportLog
	if err := db.Where("user_id = ? AND shop_id = ? AND source_sku = ?", user, shop, sku).Order("id DESC").Find(&previous).Error; err != nil {
		return err
	}
	for _, log := range previous {
		created := log.ImportStatus == "success" || strings.HasPrefix(log.FailReason, "商品已创建，后续设置未完成")
		if !created {
			var detail model.ImportLogItem
			err := db.Where("import_log_id = ?", log.ID).Take(&detail).Error
			if err != nil && err != gorm.ErrRecordNotFound {
				return err
			}
			var payload map[string]any
			if err == nil && Decode(detail.RawJSON, &payload) == nil {
				created = Uint(Map(Map(payload["_listing"])["state"])["product_id"]) > 0
			}
		}
		if created {
			return apperr.New(409, "SKU_ALREADY_CREATED", fmt.Sprintf("SKU %s 已在目标店铺创建（货号 %s，原任务 %s）。后续设置失败请重试原任务；修改售价或库存请进入在线商品，勿更换货号重复复制。", sku, log.OfferID, log.TaskID))
		}
		if log.ImportStatus == "pending" || log.ImportStatus == "processing" {
			return apperr.New(409, "SKU_LISTING_PENDING", fmt.Sprintf("SKU %s 已有待处理任务 %s，请先查看原任务，勿重复提交。", sku, log.TaskID))
		}
	}
	return nil
}

func (a *App) executeImport(ctx context.Context, task model.AsyncTask, job Job, item *model.AsyncTaskItem) (any, error) {
	db := a.DB.WithContext(ctx)
	var log model.ImportLog
	if err := Owned(db, "import_log", task.UserID).Where("id = ?", item.TargetID).Take(&log).Error; err != nil {
		return nil, err
	}
	shop, err := Shop(db, task.UserID, log.ShopID)
	if err != nil {
		return nil, err
	}
	cred, err := a.Credentials(shop)
	if err != nil {
		return nil, err
	}
	ctx, release, err := a.shopLease(ctx, shop.ID)
	if err != nil {
		return nil, err
	}
	defer release()
	db = db.WithContext(ctx)
	var detail model.ImportLogItem
	if err := db.Where("import_log_id = ?", log.ID).Take(&detail).Error; err != nil {
		return nil, err
	}
	var payload map[string]any
	if err := Decode(detail.RawJSON, &payload); err != nil {
		return nil, err
	}
	options := Map(payload["_listing"])
	delete(payload, "_listing")
	var outcome any
	finish := func(err error) (any, error) {
		var deferred *taskPending
		if errors.As(err, &deferred) && item.Attempt >= 720 {
			err = taskError("平台等待已超过自动查询次数，请检查平台状态后重试原任务：" + err.Error())
		}
		status := int64(1)
		state := "success"
		message := ""
		if err != nil {
			status = 2
			state = "failed"
			message = err.Error()
			var pending *taskPending
			if errors.As(err, &pending) {
				status, state = 0, "processing"
			}
		}
		if e := db.Model(&detail).Updates(map[string]any{"status": status, "message": truncate(message, 500)}).Error; e != nil {
			return nil, e
		}
		progress := 100
		if state == "processing" {
			progress = 60
		}
		if e := db.Model(&log).Updates(map[string]any{"import_status": state, "progress": progress, "fail_reason": truncate(message, 500)}).Error; e != nil {
			return nil, e
		}
		return outcome, err
	}
	if item.RemoteID == "submitting" {
		return finish(apperr.Conflict("上次刊登提交结果不确定，请先在 Ozon 按货号确认结果，避免重复提交"))
	}
	if item.RemoteID == "" {
		path := "/v3/product/import"
		if Bool(job.Params["by_sku"]) {
			path = "/v1/product/import-by-sku"
		}
		var response struct {
			Result struct {
				TaskID uint64 `json:"task_id"`
			} `json:"result"`
		}
		if err := db.Model(item).Update("remote_id", "submitting").Error; err != nil {
			return nil, err
		}
		if err := a.Ozon.Call(ctx, cred, path, map[string]any{"items": []any{payload}}, &response); err != nil {
			if e, ok := err.(*ozon.Error); ok && e.Status >= 400 && e.Status < 500 {
				_ = db.Model(item).Update("remote_id", "").Error
			}
			return finish(err)
		}
		if response.Result.TaskID == 0 {
			return finish(taskError("平台未返回上架任务 ID"))
		}
		item.RemoteID = fmt.Sprint(response.Result.TaskID)
		if err := db.Model(item).Update("remote_id", item.RemoteID).Error; err != nil {
			return nil, err
		}
		if err := db.Model(&log).Updates(map[string]any{"ozon_task_id": item.RemoteID, "import_status": "processing"}).Error; err != nil {
			return nil, err
		}
	}
	for attempt := 0; attempt < 20; attempt++ {
		var response struct {
			Result struct {
				Items []struct {
					OfferID   string `json:"offer_id"`
					ProductID uint64 `json:"product_id"`
					Status    string `json:"status"`
					Errors    []struct {
						Message string `json:"message"`
					} `json:"errors"`
				} `json:"items"`
			} `json:"result"`
		}
		remote, _ := strconv.ParseUint(item.RemoteID, 10, 64)
		if err := a.Ozon.Call(ctx, cred, "/v1/product/import/info", map[string]any{"task_id": remote}, &response); err != nil {
			return finish(err)
		}
		for _, r := range response.Result.Items {
			if r.OfferID != log.OfferID {
				continue
			}
			if len(r.Errors) > 0 {
				return finish(taskError(r.Errors[0].Message))
			}
			if r.Status == "failed" {
				return finish(taskError("平台上架失败"))
			}
			if r.Status == "imported" || r.Status == "success" {
				if len(options) > 0 {
					if err := a.finishListingOptions(ctx, db, task.UserID, *shop, cred, &detail, options, log.OfferID, r.ProductID); err != nil {
						return finish(fmt.Errorf("商品已创建，后续设置未完成（重试继续处理原商品）：%w", err))
					}
				}
				if r.ProductID == 0 {
					r.ProductID = Uint(job.Params["update_product_id"])
				}
				if r.ProductID > 0 {
					sync := a.syncProducts
					if Uint(job.Params["update_product_id"]) > 0 {
						sync = a.syncCompleteProducts
					}
					if err := sync(ctx, db, *shop, cred, []uint64{r.ProductID}); err != nil {
						// The platform has confirmed import and every selected post
						// step. A local read-model sync cannot undo that success.
						outcome = map[string]any{"product_id": r.ProductID, "offer_id": log.OfferID, "warning": "平台上架及所选设置已完成，ERP商品资料同步未完成：" + err.Error()}
						return finish(nil)
					}
				}
				return finish(nil)
			}
		}
		delay := time.Duration(3+attempt) * time.Second
		if delay > 10*time.Second {
			delay = 10 * time.Second
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return finish(pendingTask("平台上架仍在处理中，系统将自动继续查询原任务"))
}
