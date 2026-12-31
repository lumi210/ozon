package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/platform/ozon"
)

func number(v any) (decimal.Decimal, error) {
	d, err := decimal.NewFromString(Str(v))
	if err != nil {
		return decimal.Zero, apperr.Bad("金额或数值格式错误")
	}
	return d, nil
}
func amount(v any) decimal.Decimal { d, _ := number(v); return d }

func (a *App) Execute(ctx context.Context, task model.AsyncTask, job Job, item *model.AsyncTaskItem) (any, error) {
	var enabled int64
	if err := a.DB.WithContext(ctx).Model(&model.User{}).Where("id = ? AND status = 1 AND deleted_at IS NULL", task.UserID).Count(&enabled).Error; err != nil {
		return nil, err
	}
	if enabled != 1 {
		if task.Biz == "ai.text" {
			if err := a.DB.Transaction(func(tx *gorm.DB) error {
				if err := a.SettleBeans(tx, task.UserID, fmt.Sprintf("ai:%d", item.TargetID), false); err != nil {
					return err
				}
				return tx.Model(&model.AiTask{}).Where("id = ? AND user_id = ?", item.TargetID, task.UserID).Updates(map[string]any{"status": "failed", "fail_reason": "租户已停用"}).Error
			}); err != nil {
				return nil, err
			}
		}
		return nil, apperr.Forbidden()
	}
	if task.Biz == "watermark.apply" {
		return a.executeWatermark(ctx, task, job, item)
	}
	if strings.HasPrefix(task.Biz, "carriage.") {
		return a.executeCarriage(ctx, task, job, item)
	}

	if task.Biz == "product.import" {
		return a.executeImport(ctx, task, job, item)
	}
	if task.Biz == "data.export" {
		return a.executeExport(ctx, task, job, item)
	}
	if task.Biz == "ai.text" {
		return a.executeAI(ctx, task, job, item)
	}
	if strings.HasPrefix(task.Biz, "ad.") {
		return a.executeAd(ctx, task, job, item)
	}
	db := a.DB.WithContext(ctx)
	if err := CheckIDs(db, job.Resource, task.UserID, []uint64{item.TargetID}); err != nil {
		return nil, err
	}
	shopID := item.TargetID
	var product model.Product
	var order model.Order
	var refund model.Refund
	switch job.Resource {
	case "product":
		if err := Owned(db, "product", task.UserID).Where("id = ?", item.TargetID).Take(&product).Error; err != nil {
			return nil, err
		}
		shopID = product.ShopID
	case "order":
		if err := Owned(db, "order", task.UserID).Where("id = ?", item.TargetID).Take(&order).Error; err != nil {
			return nil, err
		}
		shopID = order.ShopID
	case "refund":
		if err := Owned(db, "refund", task.UserID).Where("id = ?", item.TargetID).Take(&refund).Error; err != nil {
			return nil, err
		}
		shopID = refund.ShopID
	}
	shop, err := Shop(db, task.UserID, shopID)
	if err != nil {
		return nil, err
	}
	cred, err := a.Credentials(shop)
	if err != nil {
		return nil, err
	}
	ctx, release, err := a.shopLease(ctx, shopID)
	if err != nil {
		return nil, err
	}
	defer release()
	db = db.WithContext(ctx)
	if shop.APIStatus == 0 {
		return nil, apperr.New(422, "SHOP_API_INVALID", "店铺 API 已失效，请更新密钥")
	}
	p := job.Params
	call := func(path string, payload any, result any) error {
		err := a.Ozon.Call(ctx, cred, path, payload, result)
		if e, ok := err.(*ozon.Error); ok && (e.Status == 401 || e.Status == 403) {
			_ = db.Model(shop).Update("api_status", 0).Error
		}
		return err
	}
	switch task.Biz {
	case "promotion.product":
		return a.executePromotion(ctx, db, cred, product, p)
	case "promotion.exit_all":
		return a.exitAllPromotions(ctx, cred)
	case "shop.notify":
		return a.executeNotify(ctx, db, shop, cred, p)
	case "product.price":
		price, oldPrice, minPrice, err := CalculatePrices(product, p)
		if err != nil {
			return nil, err
		}
		var res struct {
			Result []struct {
				OfferID string `json:"offer_id"`
				Updated bool   `json:"updated"`
				Errors  []struct {
					Message string `json:"message"`
				} `json:"errors"`
			} `json:"result"`
		}
		if err := call("/v1/product/import/prices", map[string]any{"prices": []any{map[string]any{"offer_id": product.OfferID, "price": price.StringFixed(4), "old_price": oldPrice.StringFixed(4), "min_price": minPrice.StringFixed(4), "currency_code": product.Currency}}}, &res); err != nil {
			return nil, err
		}
		if len(res.Result) != 1 || !res.Result[0].Updated || len(res.Result[0].Errors) > 0 {
			message := "平台未确认价格更新"
			if len(res.Result) > 0 && len(res.Result[0].Errors) > 0 {
				message = res.Result[0].Errors[0].Message
			}
			return nil, taskError(message)
		}
		return nil, db.Model(&product).Updates(map[string]any{"price": price, "old_price": oldPrice, "min_price": minPrice, "synced_at": Now()}).Error
	case "product.stock", "product.auto_stock":
		stock := int64(amount(p["stock"]).IntPart())
		if Str(p["mode"]) == "delta" || Str(p["mode"]) == "diff" {
			stock = product.Stock + amount(p["delta"]).IntPart()
		}
		if stock < 0 {
			stock = 0
		}
		if stock > 999999 {
			return nil, apperr.Bad("库存不能超过 999999")
		}
		warehouse := Uint(p["warehouse_id"])
		if warehouse > 0 {
			var count int64
			if err := db.Model(&model.ShopWarehouse{}).Where("shop_id = ? AND warehouse_id = ?", shopID, warehouse).Count(&count).Error; err != nil {
				return nil, err
			}
			if count != 1 {
				return nil, taskError("所选仓库已失效或不属于当前店铺")
			}
		}
		if warehouse == 0 {
			var wh model.ShopWarehouse
			if err := db.Where("shop_id = ?", shopID).Order("is_default DESC, id ASC").Take(&wh).Error; err != nil {
				return nil, taskError("请先同步店铺仓库并选择仓库")
			}
			warehouse = wh.WarehouseID
		}
		var res struct {
			Result []struct {
				Updated bool `json:"updated"`
				Errors  []struct {
					Message string `json:"message"`
				} `json:"errors"`
			} `json:"result"`
		}
		if err := call("/v2/products/stocks", map[string]any{"stocks": []any{map[string]any{"offer_id": product.OfferID, "product_id": product.OzonProductID, "stock": stock, "warehouse_id": warehouse}}}, &res); err != nil {
			return nil, err
		}
		if len(res.Result) != 1 || !res.Result[0].Updated || len(res.Result[0].Errors) > 0 {
			return nil, taskError("平台未确认库存更新，请同步检查仓库或库存错误")
		}
		return nil, db.Model(&product).Update("stock", stock).Error
	case "product.archive", "product.unarchive":
		path := "/v1/product/archive"
		archived := int64(1)
		status := "archived"
		if task.Biz == "product.unarchive" {
			path = "/v1/product/unarchive"
			archived = 0
			status = "created"
		}
		var res struct {
			Result bool `json:"result"`
		}
		if err := call(path, map[string]any{"product_id": []uint64{product.OzonProductID}}, &res); err != nil {
			return nil, err
		}
		if !res.Result {
			return nil, taskError("平台未确认归档状态")
		}
		return nil, db.Model(&product).Updates(map[string]any{"archived": archived, "status": status}).Error
	case "product.delete":
		if product.Archived == 0 {
			return nil, apperr.Conflict("请先归档商品再删除")
		}
		var res struct {
			Status []struct {
				OfferID string `json:"offer_id"`
				Deleted bool   `json:"is_deleted"`
				Error   string `json:"error"`
			} `json:"status"`
		}
		if err := call("/v2/products/delete", map[string]any{"products": []any{map[string]string{"offer_id": product.OfferID}}}, &res); err != nil {
			return nil, err
		}
		if len(res.Status) != 1 || res.Status[0].OfferID != product.OfferID || !res.Status[0].Deleted || res.Status[0].Error != "" {
			return nil, taskError("平台未确认删除商品，请同步检查商品状态")
		}
		return nil, db.Model(&product).Update("deleted_at", Now()).Error
	case "product.weight":
		weight := amount(p["weight_g"]).IntPart()
		if weight <= 0 || weight > 1000000 {
			return nil, apperr.Bad("重量必须为 1～1000000 克")
		}
		return nil, apperr.New(501, "PRODUCT_IMPORT_REQUIRED", "重量更新需要完整商品导入载荷，请通过编辑草稿后重新刊登")
	case "product.repair_images":
		return a.repairImages(ctx, db, task.UserID, product, cred)
	case "product.images":
		var images []string
		if err := Decode(model.Encode(p["images"]), &images); err != nil || len(images) == 0 || len(images) > 50 {
			return nil, apperr.Bad("需要1～50张图片")
		}
		return a.importProductImages(ctx, db, task.UserID, product, cred, images)
	case "product.sync":
		return nil, a.syncCompleteProducts(ctx, db, *shop, cred, []uint64{product.OzonProductID})
	case "product.sync_shop":
		return nil, a.syncShopProducts(ctx, db, *shop, cred)
	case "shop.warehouse":
		return nil, a.syncWarehouses(ctx, db, *shop, cred)
	case "shop.limit":
		var result struct {
			Result struct {
				DailyCreate struct {
					Limit int64 `json:"limit"`
				} `json:"daily_create"`
				Total struct {
					Limit int64 `json:"limit"`
				} `json:"total"`
			} `json:"result"`
		}
		if err := call("/v4/product/info/limit", map[string]any{}, &result); err != nil {
			return nil, err
		}
		return nil, db.Model(shop).Update("product_limit", result.Result.Total.Limit).Error
	case "order.sync":
		return nil, a.syncOrder(ctx, db, *shop, cred, order.PostingNumber, order.Mode)
	case "order.sync_shop", "order.sync_fbp":
		mode := "fbs"
		if task.Biz == "order.sync_fbp" {
			mode = "fbp"
		}
		return nil, a.syncOrders(ctx, db, *shop, cred, mode, p)
	case "order.ship":
		// Reconcile first so a crash after platform acknowledgement cannot cause a second shipment.
		if err := a.syncOrder(ctx, db, *shop, cred, order.PostingNumber, order.Mode); err != nil {
			return nil, err
		}
		if err := db.First(&order, order.ID).Error; err != nil {
			return nil, err
		}
		if order.Status == "awaiting_deliver" || order.Status == "delivering" || order.Status == "delivered" {
			return nil, nil
		}
		if order.Status != "awaiting_packaging" {
			return nil, apperr.Conflict("当前状态不允许备货")
		}
		var products []model.OrderItem
		if err := db.Where("order_id = ?", order.ID).Find(&products).Error; err != nil {
			return nil, err
		}
		if len(products) == 0 {
			return nil, taskError("订单没有商品明细，请重新同步")
		}
		items := make([]any, 0, len(products))
		for _, i := range products {
			items = append(items, map[string]any{"product_id": i.OzonSKU, "quantity": i.Quantity})
		}
		if err := call("/v4/posting/fbs/ship", map[string]any{"posting_number": order.PostingNumber, "packages": []any{map[string]any{"products": items}}, "with": map[string]bool{"additional_data": true}}, nil); err != nil {
			return nil, err
		}
		return nil, a.syncOrder(ctx, db, *shop, cred, order.PostingNumber, order.Mode)
	case "order.cancel":
		if err := a.syncOrder(ctx, db, *shop, cred, order.PostingNumber, order.Mode); err != nil {
			return nil, err
		}
		if err := db.First(&order, order.ID).Error; err != nil {
			return nil, err
		}
		if order.Status == "cancelled" {
			return nil, nil
		}
		if order.Status == "delivered" || order.Status == "delivering" {
			return nil, apperr.Conflict("当前状态不可取消")
		}
		if err := call("/v2/posting/fbs/cancel", map[string]any{"posting_number": order.PostingNumber, "cancel_reason_id": Uint(p["cancel_reason_id"]), "cancel_reason_message": Str(p["cancel_reason_message"])}, nil); err != nil {
			return nil, err
		}
		return nil, a.syncOrder(ctx, db, *shop, cred, order.PostingNumber, order.Mode)
	case "order.label":
		data, err := a.Ozon.Raw(ctx, cred, "/v2/posting/fbs/package-label", map[string]any{"posting_number": []string{order.PostingNumber}})
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(string(data), "%PDF-") {
			return nil, taskError("平台未返回 PDF 面单")
		}
		path, err := a.StoreFile(task.UserID, "label", data, ".pdf")
		if err != nil {
			return nil, err
		}
		return map[string]any{"path": path, "posting_number": order.PostingNumber, "page": 1}, nil
	case "promotion.sync":
		var result struct {
			Result []struct {
				ID            uint64 `json:"id"`
				Title         string `json:"title"`
				ActionType    string `json:"action_type"`
				DateStart     string `json:"date_start"`
				DateEnd       string `json:"date_end"`
				Participating int64  `json:"participating_products_count"`
				Potential     int64  `json:"potential_products_count"`
			} `json:"result"`
		}
		if err := call("/v1/actions", map[string]any{}, &result); err != nil {
			return nil, err
		}
		return nil, db.Transaction(func(tx *gorm.DB) error {
			for _, r := range result.Result {
				action := model.PromotionAction{UserID: shop.UserID, ShopID: shop.ID, ActionID: r.ID, Title: r.Title, ActionType: r.ActionType, DateStart: parseTime(r.DateStart), DateEnd: parseTime(r.DateEnd), ParticipatingCount: r.Participating, PotentialCount: r.Potential, RawJSON: model.Encode(r), SyncedAt: Now()}
				if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "shop_id"}, {Name: "action_id"}}, DoUpdates: clause.AssignmentColumns([]string{"title", "action_type", "date_start", "date_end", "participating_count", "potential_count", "raw_json", "synced_at"})}).Create(&action).Error; err != nil {
					return err
				}
			}
			return nil
		})
	case "refund.sync":
		return nil, a.syncRefunds(ctx, db, *shop, cred)
	case "refund.action":
		return a.executeRefundAction(ctx, db, cred, &refund, p)
	case "order.split":
		return a.executeSplit(ctx, db, *shop, cred, &order, p)
	case "order.message":
		return a.executeMessage(ctx, db, *shop, cred, &order, p, item)
	case "product.reshelf":
		if product.Stock > 0 {
			return nil, apperr.Conflict("有库存的商品不能下架重上")
		}
		var archived struct {
			Result bool `json:"result"`
		}
		if err := call("/v1/product/archive", map[string]any{"product_id": []uint64{product.OzonProductID}}, &archived); err != nil {
			return nil, err
		}
		if !archived.Result {
			return nil, taskError("平台未确认归档")
		}
		var restored struct {
			Result bool `json:"result"`
		}
		if err := call("/v1/product/unarchive", map[string]any{"product_id": []uint64{product.OzonProductID}}, &restored); err != nil {
			return nil, err
		}
		if !restored.Result {
			return nil, taskError("商品已归档，平台未确认重新上架；可使用取消归档重试")
		}
		return nil, db.Model(&product).Updates(map[string]any{"archived": 0, "status": "created"}).Error

	}
	return nil, fmt.Errorf("没有可执行的任务处理器: %s", task.Biz)
}

func CalculatePrices(product model.Product, p map[string]any) (decimal.Decimal, decimal.Decimal, decimal.Decimal, error) {
	price := product.Price
	var err error
	switch Str(p["mode"]) {
	case "", "fixed":
		price, err = number(p["price"])
	case "rate":
		var factor decimal.Decimal
		factor, err = number(p["rate"])
		price = price.Mul(factor)
	case "diff":
		var delta decimal.Decimal
		delta, err = number(p["price"])
		price = price.Add(delta)
	default:
		err = apperr.Bad("不支持的价格模式")
	}
	if err != nil {
		return decimal.Zero, decimal.Zero, decimal.Zero, err
	}
	price = price.Round(4)
	if !price.IsPositive() {
		return price, decimal.Zero, decimal.Zero, apperr.Bad("售价必须大于零")
	}
	old := product.OldPrice
	if v, ok := p["old_price_rate"]; ok {
		rate, e := number(v)
		if e != nil {
			return price, old, decimal.Zero, e
		}
		if rate.GreaterThan(decimal.NewFromInt(10)) {
			rate = rate.Div(decimal.NewFromInt(100))
		}
		old = price.Mul(rate).Round(4)
	}
	min := price.Mul(decimal.RequireFromString("0.9")).Round(4)
	if v, ok := p["min_price"]; ok {
		min, err = number(v)
	}
	if Str(p["min_price_mode"]) == "rate" {
		rate, e := number(p["min_price_rate"])
		if e != nil {
			return price, old, min, e
		}
		min = price.Mul(rate).Round(4)
	}
	if err != nil {
		return price, old, min, err
	}
	if old.IsPositive() && !old.GreaterThan(price) {
		return price, old, min, apperr.Bad("划线价必须高于售价")
	}
	if min.IsNegative() || !min.LessThan(price) {
		return price, old, min, apperr.Bad("最低价必须小于售价且不能为负")
	}
	return price, old, min, nil
}

type platformProduct struct {
	ID                uint64                `json:"id"`
	ProductID         uint64                `json:"product_id"`
	OfferID           string                `json:"offer_id"`
	Name              string                `json:"name"`
	Price             decimal.Decimal       `json:"price"`
	OldPrice          optionalPlatformPrice `json:"old_price"`
	MinPrice          optionalPlatformPrice `json:"min_price"`
	Currency          string                `json:"currency_code"`
	Weight            int64                 `json:"weight"`
	SKU               uint64                `json:"sku"`
	CategoryID        uint64                `json:"description_category_id"`
	TypeID            uint64                `json:"type_id"`
	CreatedAt         string                `json:"created_at"`
	AutoArchived      bool                  `json:"is_autoarchived"`
	VisibilityDetails struct {
		HasPrice bool `json:"has_price"`
		HasStock bool `json:"has_stock"`
	} `json:"visibility_details"`
	Errors []struct {
		Level string `json:"level"`
		Texts struct {
			Message string `json:"message"`
		} `json:"texts"`
	} `json:"errors"`
	Sources []struct {
		SKU uint64 `json:"sku"`
	} `json:"sources"`
	Images       []string `json:"images"`
	PrimaryImage []string `json:"primary_image"`
	IsArchived   bool     `json:"is_archived"`
	Statuses     struct {
		Status     string `json:"status"`
		StatusName string `json:"status_name"`
		Created    bool   `json:"is_created"`
		Moderation string `json:"moderate_status"`
		Validation string `json:"validation_status"`
		Failed     string `json:"status_failed"`
	} `json:"statuses"`
	Stocks struct {
		Stocks []struct {
			Present  int64 `json:"present"`
			Reserved int64 `json:"reserved"`
		} `json:"stocks"`
	} `json:"stocks"`
}

func (a *App) syncProducts(ctx context.Context, db *gorm.DB, shop model.Shop, cred ozon.Credentials, ids []uint64) error {
	var result struct {
		Items  []platformProduct `json:"items"`
		Result json.RawMessage   `json:"result"`
	}
	if err := a.Ozon.Call(ctx, cred, "/v3/product/info/list", map[string]any{"product_id": ids}, &result); err != nil {
		return err
	}
	if len(result.Items) == 0 && len(result.Result) > 0 {
		_ = json.Unmarshal(result.Result, &result.Items)
	}
	if len(result.Items) == 0 && len(ids) > 0 {
		return taskError("平台没有返回商品详情")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for _, r := range result.Items {
			if r.ID == 0 {
				r.ID = r.ProductID
			}
			if r.OfferID == "" || r.ID == 0 {
				return taskError("平台返回商品缺少标识")
			}
			if r.Currency == "" {
				r.Currency = shop.Currency
			}
			status := r.Statuses.Status
			if status == "" {
				status = "created"
			}
			archived := int64(0)
			if r.IsArchived || r.AutoArchived {
				archived = 1
				status = "archived"
			}
			var stock int64
			for _, s := range r.Stocks.Stocks {
				stock += s.Present - s.Reserved
			}
			status = catalogueStatus(r, status, stock)
			hasError := int64(0)
			messages := []string{}
			if r.Statuses.Failed != "" {
				messages = append(messages, r.Statuses.Failed)
				hasError = 1
			}
			for _, e := range r.Errors {
				if e.Level == "ERROR_LEVEL_ERROR" || e.Level == "error" {
					hasError = 1
				}
				if e.Texts.Message != "" {
					messages = append(messages, e.Texts.Message)
				}
			}
			image := ""
			if len(r.PrimaryImage) > 0 {
				image = r.PrimaryImage[0]
			} else if len(r.Images) > 0 {
				image = r.Images[0]
			}
			p := model.Product{UserID: shop.UserID, ShopID: shop.ID, OzonProductID: r.ID, OfferID: r.OfferID, Name: r.Name, PrimaryImage: image, Status: status, Archived: archived, Price: r.Price, OldPrice: r.OldPrice.Decimal, MinPrice: r.MinPrice.Decimal, Currency: r.Currency, Stock: stock, WeightG: r.Weight, ImagesJSON: model.Encode(r.Images), CategoryID: r.CategoryID, OzonCreatedAt: parseTime(r.CreatedAt), HasError: hasError, ErrorMsg: truncate(strings.Join(messages, "；"), 500), SyncedAt: Now()}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "shop_id"}, {Name: "offer_id"}}, DoUpdates: clause.AssignmentColumns([]string{"ozon_product_id", "name", "primary_image", "status", "archived", "price", "old_price", "min_price", "currency", "stock", "images_json", "category_id", "ozon_created_at", "has_error", "error_msg", "synced_at"})}).Create(&p).Error; err != nil {
				return err
			}
			var stored model.Product
			if err := tx.Where("shop_id = ? AND offer_id = ?", shop.ID, r.OfferID).Take(&stored).Error; err != nil {
				return err
			}
			skus := []uint64{r.SKU}
			for _, source := range r.Sources {
				skus = append(skus, source.SKU)
			}
			for _, sku := range Unique(skus) {
				if err := saveCatalogueSKU(tx, stored, sku, ""); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
func (a *App) syncShopProducts(ctx context.Context, db *gorm.DB, shop model.Shop, cred ozon.Credentials) error {
	last := "" // A manual/scheduled pass must refresh earlier products too.
	for page := 0; page < 10000; page++ {
		var response struct {
			Result struct {
				Items []struct {
					ID uint64 `json:"product_id"`
				} `json:"items"`
				LastID string `json:"last_id"`
			} `json:"result"`
		}
		if err := a.Ozon.Call(ctx, cred, "/v3/product/list", map[string]any{"filter": map[string]string{"visibility": "ALL"}, "last_id": last, "limit": 1000}, &response); err != nil {
			return err
		}
		ids := make([]uint64, 0, len(response.Result.Items))
		for _, r := range response.Result.Items {
			ids = append(ids, r.ID)
		}
		if len(ids) > 0 {
			if err := a.syncCompleteProducts(ctx, db, shop, cred, ids); err != nil {
				return err
			}
		}
		next := response.Result.LastID
		if next == last && len(ids) > 0 {
			return taskError("商品分页游标未前进")
		}
		finished := len(ids) < 1000 || next == ""
		if finished {
			next = ""
		}
		row := model.SyncCursor{ShopID: shop.ID, Resource: "product", Cursor: next}
		if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "shop_id"}, {Name: "resource"}}, DoUpdates: clause.AssignmentColumns([]string{"cursor", "updated_at"})}).Create(&row).Error; err != nil {
			return err
		}
		if finished {
			return nil
		}
		last = next
	}
	return taskError("同步页数超过限制")
}

type posting struct {
	Number         string `json:"posting_number"`
	OrderNumber    string `json:"order_number"`
	OrderID        uint64 `json:"order_id"`
	Status         string `json:"status"`
	Substatus      string `json:"substatus"`
	InProcessAt    string `json:"in_process_at"`
	CreatedAt      string `json:"created_at"`
	ShipmentDate   string `json:"shipment_date"`
	TrackingNumber string `json:"tracking_number"`
	DeliveryMethod struct {
		ID          uint64 `json:"id"`
		Name        string `json:"name"`
		WarehouseID uint64 `json:"warehouse_id"`
		Warehouse   string `json:"warehouse"`
	} `json:"delivery_method"`
	Products []postingProduct `json:"products"`
}

type postingProduct struct {
	SKU      uint64          `json:"sku"`
	OfferID  string          `json:"offer_id"`
	Name     string          `json:"name"`
	Quantity int64           `json:"quantity"`
	Price    decimal.Decimal `json:"price"`
	Currency string          `json:"currency_code"`
}

// FBS v4 returns price as {amount,currency}; get/FBP still use scalar prices.
func (p *postingProduct) UnmarshalJSON(data []byte) error {
	type plain postingProduct
	var raw struct {
		*plain
		Price json.RawMessage `json:"price"`
	}
	raw.plain = (*plain)(p)
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if len(raw.Price) == 0 || string(raw.Price) == "null" {
		return fmt.Errorf("货件商品缺少价格")
	}
	if raw.Price[0] == '{' {
		var price money
		if err := json.Unmarshal(raw.Price, &price); err != nil {
			return err
		}
		p.Price, p.Currency = price.Amount, price.Currency
		return nil
	}
	return json.Unmarshal(raw.Price, &p.Price)
}

func (a *App) savePosting(db *gorm.DB, shop model.Shop, r posting, mode string) error {
	if r.Number == "" {
		return taskError("平台返回货件缺少编号")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		total := decimal.Zero
		currency := shop.Currency
		for _, p := range r.Products {
			total = total.Add(p.Price.Mul(decimal.NewFromInt(p.Quantity)))
			if p.Currency != "" {
				currency = p.Currency
			}
		}
		orderedAt := parseTime(r.InProcessAt)
		if orderedAt == nil {
			orderedAt = parseTime(r.CreatedAt)
		}
		order := model.Order{UserID: shop.UserID, ShopID: shop.ID, PostingNumber: r.Number, OrderNumber: r.OrderNumber, OrderID: r.OrderID, Mode: mode, Status: r.Status, Substatus: r.Substatus, WarehouseID: r.DeliveryMethod.WarehouseID, WarehouseName: r.DeliveryMethod.Warehouse, DeliveryMethodID: r.DeliveryMethod.ID, DeliveryMethodName: r.DeliveryMethod.Name, TrackingNumber: r.TrackingNumber, Amount: total, Currency: currency, InProcessAt: orderedAt, ShipAt: parseTime(r.ShipmentDate), SyncedAt: Now()}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "shop_id"}, {Name: "posting_number"}}, DoUpdates: clause.AssignmentColumns([]string{"order_number", "status", "substatus", "warehouse_id", "warehouse_name", "delivery_method_id", "delivery_method_name", "tracking_number", "amount", "currency", "in_process_at", "ship_at", "synced_at"})}).Create(&order).Error; err != nil {
			return err
		}
		if err := tx.Where("shop_id = ? AND posting_number = ?", shop.ID, r.Number).Take(&order).Error; err != nil {
			return err
		}
		for _, p := range r.Products {
			var existing model.OrderItem
			err := tx.Where("order_id = ? AND offer_id = ?", order.ID, p.OfferID).Take(&existing).Error
			if err != nil && err != gorm.ErrRecordNotFound {
				return err
			}
			if existing.ID == 0 {
				existing = model.OrderItem{OrderID: order.ID, ShopID: shop.ID, OfferID: p.OfferID}
			}
			existing.OzonSKU = p.SKU
			existing.Name = p.Name
			existing.Quantity = p.Quantity
			existing.Price = p.Price
			existing.Currency = currency
			if err := tx.Save(&existing).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
func (a *App) syncOrder(ctx context.Context, db *gorm.DB, shop model.Shop, cred ozon.Credentials, number, mode string) error {
	if mode == "fbp" {
		return a.syncFBP(ctx, db, shop, cred, number)
	}
	path := "/v3/posting/fbs/get"
	if mode == "fbo" {
		path = "/v2/posting/fbo/get"
	}
	var response struct {
		Result posting `json:"result"`
	}
	if err := a.Ozon.Call(ctx, cred, path, map[string]any{"posting_number": number, "with": map[string]bool{"analytics_data": true, "financial_data": true}}, &response); err != nil {
		return err
	}
	return a.savePosting(db, shop, response.Result, mode)
}
func (a *App) syncOrders(ctx context.Context, db *gorm.DB, shop model.Shop, cred ozon.Credentials, mode string, params map[string]any) error {
	until := time.Now().UTC()
	if t := parseTime(Str(params["to"])); t != nil {
		until = *t
	}
	since := until.Add(-90 * 24 * time.Hour)
	if params["scheduled"] == true {
		var count int64
		if err := db.Model(&model.Order{}).Where("shop_id = ? AND mode = ?", shop.ID, mode).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			since = until.Add(-30 * 24 * time.Hour)
		}
	}
	if t := parseTime(Str(params["since"])); t != nil {
		since = *t
	}
	if !since.Before(until) || until.Sub(since) > 90*24*time.Hour {
		return apperr.Bad("订单同步时间范围须在 90 天以内")
	}
	if mode == "fbp" {
		return a.syncFBPList(ctx, db, shop, cred, since, until)
	}
	cursor := ""
	seen := map[string]bool{}
	for page := 0; page < 10000; page++ {
		var response struct {
			Postings *[]posting `json:"postings"`
			HasNext  bool       `json:"has_next"`
			Cursor   string     `json:"cursor"`
		}
		if err := a.Ozon.Call(ctx, cred, "/v4/posting/fbs/list", map[string]any{"sort_dir": "ASC", "filter": map[string]any{"since": since.Format(time.RFC3339), "to": until.Format(time.RFC3339)}, "limit": 100, "cursor": cursor, "with": map[string]bool{"analytics_data": true, "financial_data": true}}, &response); err != nil {
			return err
		}
		if response.Postings == nil {
			return taskError("平台未返回货件列表，订单同步未完成")
		}
		for _, r := range *response.Postings {
			if err := a.savePosting(db, shop, r, mode); err != nil {
				return err
			}
		}
		if !response.HasNext {
			return nil
		}
		if response.Cursor == "" || seen[response.Cursor] || len(*response.Postings) == 0 {
			return taskError("订单分页游标未前进")
		}
		seen[response.Cursor] = true
		cursor = response.Cursor
	}
	return taskError("订单同步页数超限")
}
func (a *App) syncRefunds(ctx context.Context, db *gorm.DB, shop model.Shop, cred ozon.Credentials) error {
	last := uint64(0)
	for page := 0; page < 10000; page++ {
		var response struct {
			Returns json.RawMessage `json:"returns"`
		}
		if err := a.Ozon.Call(ctx, cred, "/v2/returns/rfbs/list", map[string]any{"filter": map[string]any{}, "limit": 500, "last_id": last}, &response); err != nil {
			return err
		}
		type row struct {
			ID      uint64 `json:"return_id"`
			Number  string `json:"return_number"`
			Posting string `json:"posting_number"`
			State   struct {
				State string `json:"state"`
			} `json:"state"`
			Product struct {
				Price decimal.Decimal `json:"price"`
			} `json:"product"`
		}
		var rows []row
		if len(response.Returns) == 0 || string(response.Returns) == "null" {
			return nil
		}
		if err := json.Unmarshal(response.Returns, &rows); err != nil {
			var single row
			if e := json.Unmarshal(response.Returns, &single); e != nil {
				return e
			}
			if single.ID > 0 {
				rows = append(rows, single)
			}
		}
		for _, r := range rows {
			if r.ID == 0 {
				return taskError("退货缺少平台 return_id")
			}
			number := r.Number
			if number == "" {
				number = fmt.Sprint(r.ID)
			}
			value := model.Refund{UserID: shop.UserID, ShopID: shop.ID, OzonReturnID: r.ID, ReturnNumber: number, PostingNumber: r.Posting, State: r.State.State, Amount: r.Product.Price}
			if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "shop_id"}, {Name: "return_number"}}, DoUpdates: clause.AssignmentColumns([]string{"ozon_return_id", "posting_number", "state", "amount"})}).Create(&value).Error; err != nil {
				return err
			}
		}
		if len(rows) < 500 {
			return nil
		}
		next := rows[len(rows)-1].ID
		if next <= last {
			return taskError("退货分页游标未前进")
		}
		last = next
	}
	return taskError("退货同步页数超限")
}

func parseTime(raw string) *time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return &t
		}
	}
	return nil
}
