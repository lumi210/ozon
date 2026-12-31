package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/platform/ozon"
)

// Split quantities must exactly conserve the source posting, including each SKU.
func SplitPackages(items []model.OrderItem, input any) ([]map[string]any, error) {
	var packages []struct {
		Products []struct {
			ProductID json.Number `json:"product_id"`
			Quantity  int64       `json:"quantity"`
		} `json:"products"`
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, apperr.Bad("拆单格式错误")
	}
	if json.Unmarshal(encoded, &packages) != nil || len(packages) < 2 || len(packages) > 100 {
		return nil, apperr.Bad("拆单需要 2～100 个包裹")
	}
	remaining := map[uint64]int64{}
	for _, i := range items {
		remaining[i.OzonSKU] += i.Quantity
	}
	result := []map[string]any{}
	for _, pack := range packages {
		if len(pack.Products) == 0 {
			return nil, apperr.Bad("包裹不能为空")
		}
		products := []any{}
		for _, p := range pack.Products {
			productID := Uint(p.ProductID)
			if productID == 0 || p.Quantity <= 0 || remaining[productID] < p.Quantity {
				return nil, apperr.Bad("拆单商品或数量与原订单不符")
			}
			remaining[productID] -= p.Quantity
			products = append(products, map[string]any{"product_id": productID, "quantity": p.Quantity})
		}
		result = append(result, map[string]any{"products": products})
	}
	for _, quantity := range remaining {
		if quantity != 0 {
			return nil, apperr.Bad("拆单数量必须等于原订单数量")
		}
	}
	return result, nil
}

func (a *App) executeSplit(ctx context.Context, db *gorm.DB, shop model.Shop, cred ozon.Credentials, order *model.Order, p map[string]any) (any, error) {
	if order.Mode != "fbs" && order.Mode != "rfbs" {
		return nil, apperr.Bad("仅 FBS/rFBS 订单支持拆单")
	}
	if err := a.syncOrder(ctx, db, shop, cred, order.PostingNumber, order.Mode); err != nil {
		return nil, err
	}
	if err := db.First(order, order.ID).Error; err != nil {
		return nil, err
	}
	if order.Status != "awaiting_packaging" {
		return nil, apperr.Conflict("只有等待备货的订单可以拆单")
	}
	var items []model.OrderItem
	if err := db.Where("order_id = ?", order.ID).Find(&items).Error; err != nil {
		return nil, err
	}
	packages, err := SplitPackages(items, p["postings"])
	if err != nil {
		return nil, err
	}
	var response struct {
		Postings []struct {
			Number string `json:"posting_number"`
		} `json:"postings"`
	}
	if err := a.Ozon.Call(ctx, cred, "/v1/posting/fbs/split", map[string]any{"posting_number": order.PostingNumber, "postings": packages}, &response); err != nil {
		return nil, err
	}
	if len(response.Postings) == 0 {
		return nil, taskError("平台未返回拆单货件，请同步订单后检查")
	}
	for _, child := range response.Postings {
		if child.Number == "" {
			return nil, taskError("平台返回空货件编号")
		}
		if err := a.syncOrder(ctx, db, shop, cred, child.Number, order.Mode); err != nil {
			return nil, err
		}
		if err := db.Model(&model.Order{}).Where("shop_id = ? AND posting_number = ?", shop.ID, child.Number).Update("parent_posting", order.PostingNumber).Error; err != nil {
			return nil, err
		}
	}
	return response, nil
}

func (a *App) executeMessage(ctx context.Context, db *gorm.DB, shop model.Shop, cred ozon.Credentials, order *model.Order, p map[string]any, item *model.AsyncTaskItem) (any, error) {
	if item.RemoteID == "sent" {
		return map[string]any{"reconciled": true}, nil
	}
	if item.RemoteID == "sending" {
		return nil, apperr.Conflict("上次消息发送结果不确定，请先在平台核对，避免重复发送")
	}
	content := strings.TrimSpace(Str(p["content"]))
	if content == "" || len([]rune(content)) > 4000 {
		return nil, apperr.Bad("消息长度须为 1～4000 字符")
	}
	var chat struct {
		Result struct {
			ID string `json:"chat_id"`
		} `json:"result"`
	}
	if err := a.Ozon.Call(ctx, cred, "/v1/chat/start", map[string]any{"posting_number": order.PostingNumber}, &chat); err != nil {
		return nil, err
	}
	if chat.Result.ID == "" {
		return nil, taskError("平台未返回买家会话")
	}
	if err := db.Model(item).Update("remote_id", "sending").Error; err != nil {
		return nil, err
	}
	err := a.Ozon.Call(ctx, cred, "/v1/chat/send/message", map[string]any{"chat_id": chat.Result.ID, "text": content}, nil)
	if err == nil {
		if e := db.Model(item).Update("remote_id", "sent").Error; e != nil {
			return nil, e
		}
	} else if e, ok := err.(*ozon.Error); ok && e.Status >= 400 && e.Status < 500 {
		if saveErr := db.Model(item).Update("remote_id", "").Error; saveErr != nil {
			return nil, saveErr
		}
	}
	status := int64(1)
	reason := ""
	var sentAt *time.Time
	if err != nil {
		status = 2
		reason = truncate(err.Error(), 500)
	} else {
		sentAt = Now()
	}
	record := model.OrderMessageRecord{UserID: shop.UserID, ShopID: shop.ID, PostingNumber: order.PostingNumber, TemplateCode: Str(p["template_code"]), ContentRu: content, Status: status, SendType: "manual", FailReason: reason, SentAt: sentAt}
	if saveErr := db.Create(&record).Error; saveErr != nil {
		return nil, saveErr
	}
	return map[string]any{"record_id": record.ID}, err
}

func (a *App) executeRefundAction(ctx context.Context, db *gorm.DB, cred ozon.Credentials, refund *model.Refund, p map[string]any) (any, error) {
	id := refund.OzonReturnID
	if id == 0 {
		id = Uint(refund.ReturnNumber)
	}
	if id == 0 {
		return nil, apperr.Bad("缺少平台 return_id，请重新同步退货")
	}
	var detail struct {
		Returns struct {
			Actions []struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"available_actions"`
			Reasons []struct {
				ID int64 `json:"id"`
			} `json:"rejection_reason"`
		} `json:"returns"`
	}
	if err := a.Ozon.Call(ctx, cred, "/v2/returns/rfbs/get", map[string]any{"return_id": id}, &detail); err != nil {
		return nil, err
	}
	action, err := decimal.NewFromString(Str(p["action_id"]))
	if err != nil || !action.Equal(action.Truncate(0)) {
		return nil, apperr.Bad("请选择平台返回的 action_id")
	}
	actionID := action.IntPart()
	available := false
	for _, v := range detail.Returns.Actions {
		if v.ID == actionID {
			available = true
			break
		}
	}
	if !available {
		return nil, apperr.Conflict("平台当前不允许该退货操作，请刷新可用操作")
	}
	payload := map[string]any{"return_id": id, "id": actionID}
	comment := Str(p["remark"])
	if comment != "" {
		payload["comment"] = comment
	}
	if actionID == -1 || actionID == -10 {
		reason := int64(Uint(p["rejection_reason_id"]))
		valid := false
		for _, v := range detail.Returns.Reasons {
			if v.ID == reason {
				valid = true
				break
			}
		}
		if !valid || comment == "" {
			return nil, apperr.Bad("拒绝退货必须填写平台允许的拒绝原因及说明")
		}
		payload["rejection_reason_id"] = reason
	}
	if actionID == 1020 {
		value, err := number(p["compensation_amount"])
		if err != nil || !value.IsPositive() || value.GreaterThan(refund.Amount) {
			return nil, apperr.Bad("补偿金额须大于零且不超过退款金额")
		}
		payload["compensation_amount"] = value.Round(2)
	}
	if err := a.Ozon.Call(ctx, cred, "/v1/returns/rfbs/action/set", payload, nil); err != nil {
		return nil, err
	}
	return nil, db.Model(refund).Updates(map[string]any{"action_remark": comment, "acted_at": Now()}).Error
}

type fbpPosting struct {
	Number      string `json:"posting_number"`
	OrderID     uint64 `json:"order_id"`
	OrderNumber string `json:"order_number"`
	Status      any    `json:"status"`
	Substatus   string `json:"substatus"`
	InProcessAt string `json:"in_process_at"`
	Products    []struct {
		SKU              uint64 `json:"sku"`
		OfferID          string `json:"offer_id"`
		Name             string `json:"name"`
		Quantity         int64  `json:"quantity"`
		MarketplacePrice money  `json:"marketplace_seller_price"`
		Price            money  `json:"price"`
	} `json:"products"`
}
type money struct {
	Amount   decimal.Decimal `json:"amount"`
	Currency string          `json:"currency"`
}

func (a *App) saveFBP(db *gorm.DB, shop model.Shop, r fbpPosting) error {
	value := posting{Number: r.Number, OrderID: r.OrderID, OrderNumber: r.OrderNumber, Status: Str(r.Status), Substatus: r.Substatus, InProcessAt: r.InProcessAt}
	for _, p := range r.Products {
		m := p.MarketplacePrice
		if !m.Amount.IsPositive() {
			m = p.Price
		}
		value.Products = append(value.Products, postingProduct{p.SKU, p.OfferID, p.Name, p.Quantity, m.Amount, m.Currency})
	}
	return a.savePosting(db, shop, value, "fbp")
}
func (a *App) syncFBP(ctx context.Context, db *gorm.DB, shop model.Shop, cred ozon.Credentials, number string) error {
	var result struct {
		Posting fbpPosting `json:"posting"`
	}
	if err := a.Ozon.Call(ctx, cred, "/v1/posting/fbp/get", map[string]any{"posting_number": number}, &result); err != nil {
		return err
	}
	return a.saveFBP(db, shop, result.Posting)
}
func (a *App) syncFBPList(ctx context.Context, db *gorm.DB, shop model.Shop, cred ozon.Credentials, since, until time.Time) error {
	cursor := ""
	for page := 0; page < 10000; page++ {
		var result struct {
			Cursor   string       `json:"cursor"`
			Postings []fbpPosting `json:"postings"`
		}
		if err := a.Ozon.Call(ctx, cred, "/v1/posting/fbp/list", map[string]any{"filter": map[string]any{"since": since.Format(time.RFC3339), "to": until.Format(time.RFC3339)}, "cursor": cursor, "limit": 100, "sort_dir": "ASC"}, &result); err != nil {
			return err
		}
		for _, r := range result.Postings {
			if err := a.saveFBP(db, shop, r); err != nil {
				return err
			}
		}
		if result.Cursor == "" || len(result.Postings) == 0 {
			return nil
		}
		if cursor == result.Cursor {
			return fmt.Errorf("FBP 分页游标未前进")
		}
		cursor = result.Cursor
	}
	return taskError("FBP 同步页数超限")
}
