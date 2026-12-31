package service

import (
	"context"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"math/rand/v2"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/platform/ozon"
	"strings"
	"time"
)

// Internal options are stored alongside the immutable import payload, never sent to import-by-sku.
func (a *App) finishListingOptions(ctx context.Context, db *gorm.DB, user uint64, shop model.Shop, cred ozon.Credentials, detail *model.ImportLogItem, options map[string]any, offer string, productID uint64) error {
	var stored map[string]any
	if err := Decode(detail.RawJSON, &stored); err != nil {
		return err
	}
	state := Map(options["state"])
	if state == nil {
		state = map[string]any{}
	}
	save := func() error {
		options["state"] = state
		stored["_listing"] = options
		return db.Model(detail).Update("raw_json", model.Encode(stored)).Error
	}
	call := func(path string, body, out any) error {
		if err := a.Ozon.Call(ctx, cred, path, body, out); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		return nil
	}
	brand := Str(options["brand_mode"])
	imagesNeeded := Str(options["image_order"]) != "" && Str(options["image_order"]) != "keep" || Uint(options["watermark_id"]) > 0
	if productID == 0 {
		productID = Uint(state["product_id"])
	}
	var info struct {
		Items []struct {
			Offer     string   `json:"offer_id"`
			ID        uint64   `json:"id"`
			ProductID uint64   `json:"product_id"`
			Category  uint64   `json:"description_category_id"`
			Type      uint64   `json:"type_id"`
			Images    []string `json:"images"`
			Primary   []string `json:"primary_image"`
			Statuses  struct {
				Validation string `json:"validation_status"`
				Failed     string `json:"status_failed"`
				Created    bool   `json:"is_created"`
				Moderation string `json:"moderate_status"`
				Status     string `json:"status"`
			} `json:"statuses"`
		} `json:"items"`
	}
	_, stockNeeded := options["stock"]
	if (imagesNeeded && !Bool(state["images_done"])) || ((brand == "none" || brand == "custom") && !Bool(state["brand_done"])) || (stockNeeded && !Bool(state["stock_done"])) || productID == 0 {
		// Import completion precedes catalogue validation. Images and stock can
		// reject an otherwise existing offer until validation has completed.
		{
			info.Items = nil
			if err := call("/v3/product/info/list", map[string]any{"offer_id": []string{offer}}, &info); err != nil {
				return err
			}
			if len(info.Items) != 1 {
				return pendingTask("等待平台生成新商品详情，系统将自动继续处理水印和库存")
			}
			row := info.Items[0]
			if row.Offer != "" && row.Offer != offer {
				return taskError("平台返回的商品货号不匹配，已停止后续设置")
			}
			if row.Statuses.Failed != "" {
				return taskError("平台商品校验失败：" + row.Statuses.Failed)
			}
			validation := strings.ToLower(row.Statuses.Validation)
			// Ozon can retain validation_status=pending even after approving a
			// created product as ready for sale (price_sent, no warehouse stock).
			readyForSale := row.Statuses.Created && row.Statuses.Moderation == "approved" && row.Statuses.Status == "price_sent" && (row.ID > 0 || row.ProductID > 0)
			if validation != "" && validation != "success" && !(validation == "pending" && readyForSale) {
				if validation != "pending" && validation != "processing" {
					return taskError("平台商品校验未通过：" + validation)
				}
				return pendingTask("商品已导入，等待平台校验完成后自动设置水印和库存")
			}
			if row.ID > 0 {
				productID = row.ID
			} else if row.ProductID > 0 {
				productID = row.ProductID
			}
		}
	}
	if productID == 0 {
		return pendingTask("等待平台生成商品 ID，系统将自动继续处理")
	}
	state["product_id"] = productID
	var failures, waits []string
	run := func(key, label string, work func() error) error {
		err := work()
		delete(state, key+"_error")
		delete(state, key+"_waiting")
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			var pending *taskPending
			if errors.As(err, &pending) {
				state[key+"_waiting"] = err.Error()
				waits = append(waits, label+"："+err.Error())
			} else {
				state[key+"_error"] = err.Error()
				failures = append(failures, label+"："+err.Error())
			}
		}
		return save()
	}
	if (brand == "none" || brand == "custom") && !Bool(state["brand_done"]) {
		if err := run("brand", "品牌", func() error {
			taskID := Uint(state["brand_task_id"])
			if taskID == 0 {
				if len(info.Items) != 1 || info.Items[0].Category == 0 || info.Items[0].Type == 0 {
					return taskError("缺少平台类目，无法校验品牌字典")
				}
				attribute, selected, name, err := a.listingBrandValue(ctx, cred, info.Items[0].Category, info.Items[0].Type, brand, Str(options["brand_name"]))
				if err != nil {
					return err
				}

				var result struct {
					TaskID uint64 `json:"task_id"`
				}
				if err := call("/v1/product/attributes/update", map[string]any{"items": []any{map[string]any{"offer_id": offer, "attributes": []any{map[string]any{"id": attribute, "complex_id": 0, "values": []any{map[string]any{"dictionary_value_id": selected, "value": name}}}}}}}, &result); err != nil {
					return err
				}
				if result.TaskID == 0 {
					return taskError("平台未返回品牌修改任务")
				}
				taskID = result.TaskID
				state["brand_task_id"] = taskID
				if err := save(); err != nil {
					return err
				}
			}
			var result struct {
				Result struct {
					Items []struct {
						Offer  string `json:"offer_id"`
						Status string `json:"status"`
						Errors []struct {
							Message string `json:"message"`
						} `json:"errors"`
					} `json:"items"`
				} `json:"result"`
			}
			if err := call("/v1/product/import/info", map[string]any{"task_id": taskID}, &result); err != nil {
				return err
			}
			done := false
			for _, row := range result.Result.Items {
				if row.Offer != offer {
					continue
				}
				if len(row.Errors) > 0 {
					delete(state, "brand_task_id")
					_ = save()
					return taskError(row.Errors[0].Message)
				}
				if row.Status == "failed" {
					delete(state, "brand_task_id")
					_ = save()
					return taskError("平台拒绝品牌修改")
				}
				done = row.Status == "imported" || row.Status == "success"
			}
			if !done {
				return pendingTask("品牌修改仍在处理中，系统将自动继续查询")
			}
			state["brand_done"] = true
			if err := save(); err != nil {
				return err
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if imagesNeeded && !Bool(state["images_done"]) {
		if err := run("images", "图片/水印", func() error {
			var images []string
			_ = Decode(model.Encode(state["images"]), &images)
			if len(images) == 0 {
				if len(info.Items) != 1 {
					return taskError("缺少商品图片")
				}
				seen := map[string]bool{}
				for _, url := range append(append([]string{}, info.Items[0].Primary...), info.Items[0].Images...) {
					if url != "" && !seen[url] {
						images = append(images, url)
						seen[url] = true
					}
				}
				if len(images) == 0 || len(images) > 30 {
					return apperr.Bad("商品需有 1～30 张图片")
				}
				switch Str(options["image_order"]) {
				case "reverse":
					for i, j := 0, len(images)-1; i < j; i, j = i+1, j-1 {
						images[i], images[j] = images[j], images[i]
					}
				case "shuffle":
					rand.Shuffle(len(images), func(i, j int) { images[i], images[j] = images[j], images[i] })
				}
				state["images"] = images
				if err := save(); err != nil {
					return err
				}
			}
			if templateID := Uint(options["watermark_id"]); templateID > 0 && state["watermark_keys"] == nil {
				var template model.WatermarkTemplate
				if err := Owned(db, "watermark_template", user).Where("id = ?", templateID).Take(&template).Error; err != nil {
					return err
				}
				keys, err := a.ApplyWatermarkImages(ctx, user, template, images)
				if err != nil {
					return err
				}
				state["watermark_keys"] = keys
			}
			if err := save(); err != nil {
				return err
			}
			var keys []string
			_ = Decode(model.Encode(state["watermark_keys"]), &keys)
			if len(keys) > 0 {
				images = nil
				for _, key := range keys {
					images = append(images, a.listingImageURL(user, key))
				}
			}
			var expected []string
			_ = Decode(model.Encode(state["image_urls"]), &expected)
			// V2 replaces the complete image set by offer_id and returns an import
			// task. Persist that task before polling so retries cannot resubmit it.
			if !Bool(state["images_submitted"]) || Uint(state["image_task_id"]) > 0 {
				taskID := Uint(state["image_task_id"])
				if taskID == 0 {
					var accepted struct {
						TaskID uint64 `json:"task_id"`
					}
					if err := call("/v2/product/pictures/import", map[string]any{"items": []any{map[string]any{"offer_id": offer, "images": images}}}, &accepted); err != nil {
						return err
					}
					if accepted.TaskID == 0 {
						return taskError("平台未返回图片处理任务")
					}
					taskID = accepted.TaskID
					state["image_task_id"], state["images_submitted"] = taskID, true
					if err := save(); err != nil {
						return err
					}
				}
				var status struct {
					Result struct {
						Items []struct {
							Offer  string `json:"offer_id"`
							Status string `json:"status"`
							Errors []struct {
								Message string `json:"message"`
							} `json:"errors"`
						} `json:"items"`
					} `json:"result"`
				}
				if err := call("/v1/product/import/info", map[string]any{"task_id": taskID}, &status); err != nil {
					return err
				}
				for _, row := range status.Result.Items {
					if row.Offer != offer {
						continue
					}
					if len(row.Errors) > 0 || row.Status == "failed" {
						delete(state, "image_task_id")
						delete(state, "images_submitted")
						if err := save(); err != nil {
							return err
						}
						if len(row.Errors) > 0 {
							return taskError("平台图片处理失败：" + row.Errors[0].Message)
						}
						return taskError("平台拒绝图片处理")
					}
					if row.Status == "imported" || row.Status == "success" {
						state["images_done"] = true
					}
				}
				if !Bool(state["images_done"]) {
					return pendingTask("水印图片任务仍在处理中，系统将自动继续查询")
				}
				if err := save(); err != nil {
					return err
				}
			}
			// Query the same product rather than resubmit if its image processing is asynchronous.
			var checked struct {
				Items []struct {
					ID     uint64 `json:"product_id"`
					Errors []struct {
						Message string `json:"message"`
					} `json:"errors"`
					Primary []string `json:"primary_photo"`
					Photos  []string `json:"photo"`
				} `json:"items"`
			}
			for attempt := 0; attempt < 3 && !Bool(state["images_done"]); attempt++ {
				if err := call("/v2/product/pictures/info", map[string]any{"product_id": []string{fmt.Sprint(productID)}}, &checked); err != nil {
					return err
				}
				for _, row := range checked.Items {
					if row.ID != productID {
						continue
					}
					if len(row.Errors) > 0 {
						delete(state, "images_submitted")
						_ = save()
						return taskError(row.Errors[0].Message)
					}
					actual := append(append([]string{}, row.Primary...), row.Photos...)
					matched := len(actual) == len(expected)
					for i, url := range expected {
						if i >= len(actual) || actual[i] != url {
							matched = false
							break
						}
					}
					if matched {
						state["images_done"] = true
					}
				}
				if Bool(state["images_done"]) {
					break
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Second):
				}
			}
			if !Bool(state["images_done"]) {
				return pendingTask("图片已提交，等待平台处理完成，系统将自动继续查询")
			}
			if err := save(); err != nil {
				return err
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if stock, ok := options["stock"]; ok && !Bool(state["stock_done"]) {
		if err := run("stock", "库存", func() error {
			warehouse := Uint(options["warehouse_id"])
			var count int64
			if err := db.Model(&model.ShopWarehouse{}).Where("shop_id = ? AND warehouse_id = ?", shop.ID, warehouse).Count(&count).Error; err != nil {
				return err
			}
			if count != 1 {
				return taskError("仓库已失效，请重新同步选择")
			}
			var result struct {
				Result []struct {
					Updated bool `json:"updated"`
					Errors  []struct {
						Code    string `json:"code"`
						Message string `json:"message"`
					} `json:"errors"`
				} `json:"result"`
			}
			if err := call("/v2/products/stocks", map[string]any{"stocks": []any{map[string]any{"product_id": productID, "warehouse_id": warehouse, "stock": stock}}}, &result); err != nil {
				return err
			}
			if len(result.Result) == 1 && len(result.Result[0].Errors) > 0 {
				messages := []string{}
				for _, e := range result.Result[0].Errors {
					messages = append(messages, strings.TrimSpace(e.Code+": "+e.Message))
				}
				return taskError("平台库存设置失败（仓库 " + fmt.Sprint(warehouse) + "）：" + strings.Join(messages, "; "))
			}
			if len(result.Result) != 1 || !result.Result[0].Updated || len(result.Result[0].Errors) > 0 {
				return taskError("平台未确认库存设置")
			}
			state["stock_done"] = true
			if err := save(); err != nil {
				return err
			}
			return nil
		}); err != nil {
			return err
		}
	}
	completed := []string{}
	for _, step := range []struct{ key, name string }{{"brand", "品牌"}, {"images", "图片/水印"}, {"stock", "库存"}} {
		if Bool(state[step.key+"_done"]) {
			completed = append(completed, step.name)
		}
	}
	progress := ""
	if len(completed) > 0 {
		progress = "；已完成：" + strings.Join(completed, "、")
	}
	if len(waits) > 0 {
		// Finish asynchronous steps before exposing terminal errors, otherwise
		// a failed brand lookup would leave submitted image tasks unmonitored.
		return pendingTask(strings.Join(append(waits, failures...), "；") + progress)
	}
	if len(failures) > 0 {
		return taskError(strings.Join(failures, "；") + progress)
	}
	return nil
}
