package httpapi

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"

	"time"
)

func (s *Server) registerOnlineEditor() {
	s.add("GET", "/api.product.online/editor", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var product model.Product
		if err := service.Owned(db, "product", p.UserID).Where("id = ?", in.Uint("id")).Take(&product).Error; err != nil {
			return nil, apperr.Missing()
		}
		shop, err := service.Shop(db, p.UserID, product.ShopID)
		if err != nil {
			return nil, err
		}
		cred, err := s.App.Credentials(shop)
		if err != nil {
			return nil, err
		}
		attrs, err := s.App.ProductAttributes(c.Request.Context(), cred, []uint64{product.OzonProductID})
		if err != nil {
			return nil, err
		}
		raw := attrs[0]
		if service.Str(raw["offer_id"]) != product.OfferID {
			return nil, apperr.Conflict("平台货号已变化，请先同步商品")
		}
		// Read prices fresh as well: a stale ERP price must not overwrite seller changes.
		var info struct {
			Items []map[string]any `json:"items"`
		}
		if err = s.App.Ozon.Call(c.Request.Context(), cred, "/v3/product/info/list", map[string]any{"product_id": []uint64{product.OzonProductID}}, &info); err != nil {
			return nil, err
		}
		if len(info.Items) != 1 || service.Uint(info.Items[0]["id"]) != product.OzonProductID {
			return nil, apperr.Conflict("平台商品信息不匹配")
		}
		for _, field := range []string{"price", "old_price", "min_price", "currency_code", "vat", "images360"} {
			if value, ok := info.Items[0][field]; ok {
				raw[field] = value
			}
		}
		if service.Str(raw["currency_code"]) == "" {
			raw["currency_code"] = shop.Currency
		}
		return map[string]any{"product": product, "item": raw, "shop_id": fmt.Sprint(product.ShopID)}, nil
	})
	s.add("POST", "/api.product.online/save_product", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if !service.Bool(in["confirmed"]) {
			return nil, apperr.Bad("请核对并确认商品修改")
		}
		var product model.Product
		if err := service.Owned(db, "product", p.UserID).Where("id = ?", in.Uint("id")).Take(&product).Error; err != nil {
			return nil, apperr.Missing()
		}
		shop, err := service.Shop(db, p.UserID, product.ShopID)
		if err != nil {
			return nil, err
		}
		item := service.Map(in["item"])
		if service.Str(item["offer_id"]) != product.OfferID {
			return nil, apperr.Bad("编辑现有商品不能改变货号")
		}
		// Preserve non-editor fields from the authenticated platform snapshot, never
		// forward arbitrary client fields to Ozon.
		cred, err := s.App.Credentials(shop)
		if err != nil {
			return nil, err
		}
		fresh, err := s.App.ProductAttributes(c.Request.Context(), cred, []uint64{product.OzonProductID})
		if err != nil {
			return nil, err
		}
		if service.Str(fresh[0]["offer_id"]) != product.OfferID {
			return nil, apperr.Conflict("平台货号已变化，请先同步商品")
		}
		payload := map[string]any{}
		for _, key := range []string{"barcode", "barcodes", "color_image", "pdf_list", "images360"} {
			if v, ok := fresh[0][key]; ok {
				payload[key] = v
			}
		}
		for _, key := range []string{"name", "offer_id", "description_category_id", "type_id", "price", "old_price", "images", "attributes", "complex_attributes", "weight", "weight_unit", "depth", "width", "height", "dimension_unit", "barcode"} {
			if v, ok := item[key]; ok {
				payload[key] = v
			}
		}
		if service.Str(payload["name"]) == "" || service.Uint(payload["description_category_id"]) == 0 || service.Uint(payload["type_id"]) == 0 {
			return nil, apperr.Bad("商品名称、类目和类型必填")
		}
		for _, key := range []string{"weight", "depth", "width", "height"} {
			v, e := decimal.NewFromString(service.Str(payload[key]))
			if e != nil || !v.IsPositive() || !v.Equal(v.Truncate(0)) || v.GreaterThan(decimal.NewFromInt(10000000)) {
				return nil, apperr.Bad("重量和尺寸须为有效正整数")
			}
		}
		if service.Str(payload["weight_unit"]) != "g" || service.Str(payload["dimension_unit"]) != "mm" {
			return nil, apperr.Bad("重量单位须为g，尺寸须为mm")
		}
		price, err := parsePrice(service.Str(payload["price"]))
		if err != nil {
			return nil, err
		}
		old := service.Str(payload["old_price"])
		if old != "" && old != "0" {
			o, e := parsePrice(old)
			if e != nil || !o.GreaterThan(price) {
				return nil, apperr.Bad("划线价须大于售价")
			}
		}
		if err = s.App.ValidateProductUpdateMedia(db, p.UserID, payload); err != nil {
			return nil, err
		}
		payload["currency_code"] = shop.Currency
		var current struct {
			Items []map[string]any `json:"items"`
		}
		if err = s.App.Ozon.Call(c.Request.Context(), cred, "/v3/product/info/list", map[string]any{"product_id": []uint64{product.OzonProductID}}, &current); err != nil {
			return nil, err
		}
		if len(current.Items) != 1 || service.Str(current.Items[0]["offer_id"]) != product.OfferID {
			return nil, apperr.Conflict("平台商品货号不匹配")
		}
		payload["vat"] = service.Str(current.Items[0]["vat"])
		if payload["vat"] == "" {
			payload["vat"] = "0"
		}
		if v, ok := current.Items[0]["min_price"]; ok && service.Str(v) != "" {
			payload["min_price"] = v
		}
		if v, ok := current.Items[0]["images360"]; ok {
			payload["images360"] = v
		}
		payload["old_price"] = service.Str(payload["old_price"])
		if payload["old_price"] == "" {
			payload["old_price"] = "0"
		}
		var pending int64
		if err = db.Model(&model.ImportLog{}).Where("user_id = ? AND shop_id = ? AND offer_id = ? AND import_status IN ?", p.UserID, shop.ID, product.OfferID, []string{"pending", "processing"}).Count(&pending).Error; err != nil {
			return nil, err
		}
		if pending > 0 {
			return nil, apperr.Conflict("该商品仍有处理中任务，请先查看原任务")
		}
		log := model.ImportLog{UserID: p.UserID, ShopID: shop.ID, BatchNo: fmt.Sprint("UPDATE-", time.Now().UnixNano()), Title: service.Str(payload["name"]), OfferID: product.OfferID, Price: price, ImportType: "api", ImportStatus: "pending"}
		if err = db.Create(&log).Error; err != nil {
			return nil, err
		}
		if err = db.Create(&model.ImportLogItem{ImportLogID: log.ID, OfferID: product.OfferID, Price: price, RawJSON: model.Encode(payload)}).Error; err != nil {
			return nil, err
		}
		result, err := s.App.NewTask(db, p.UserID, "product.import", "import_log", []uint64{log.ID}, map[string]any{"update_product_id": product.OzonProductID}, c.GetString("trace_id"))
		if err != nil {
			return nil, err
		}
		if err = db.Model(&log).Update("task_id", service.Map(result)["task_id"]).Error; err != nil {
			return nil, err
		}
		// Procurement metadata belongs to ERP only.
		values := map[string]any{}
		for _, key := range []string{"source_url", "source_remark", "source_price"} {
			if v, ok := in[key]; ok {
				values[key] = v
			}
		}
		if len(service.Str(values["source_url"])) > 500 || len(service.Str(values["source_remark"])) > 255 {
			return nil, apperr.Bad("货源链接或备注过长")
		}
		if raw := service.Str(values["source_price"]); raw != "" {
			v, e := decimal.NewFromString(raw)
			if e != nil || v.IsNegative() {
				return nil, apperr.Bad("采购价须为非负数")
			}
		}
		if len(values) > 0 {
			if err = db.Model(&product).Updates(values).Error; err != nil {
				return nil, err
			}
		}
		return result, nil
	})
}

func parsePrice(raw string) (decimal.Decimal, error) {
	v, e := decimal.NewFromString(raw)
	if e != nil || !v.IsPositive() {
		return decimal.Zero, apperr.Bad("价格须大于零")
	}
	return v, nil
}
