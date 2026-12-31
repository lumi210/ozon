package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

var sourceHeaders = []string{"货号", "商品标题", "平台", "采购价", "供应商", "货源链接", "重量(g)", "备注"}

func (s *Server) registerImports() {
	s.add("POST", "/api.source.goods/import_template", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		file := excelize.NewFile()
		defer file.Close()
		for i, v := range sourceHeaders {
			cell, _ := excelize.CoordinatesToCellName(i+1, 1)
			if err := file.SetCellStr("Sheet1", cell, v); err != nil {
				return nil, err
			}
		}
		if err := file.SetColWidth("Sheet1", "A", "H", 22); err != nil {
			return nil, err
		}
		data, err := file.WriteToBuffer()
		if err != nil {
			return nil, err
		}
		key, err := s.App.StoreFile(p.UserID, "template", data.Bytes(), ".xlsx")
		if err != nil {
			return nil, err
		}
		return map[string]any{"url": s.App.SignedURL(p.UserID, key), "headers": sourceHeaders}, nil
	})
	for _, path := range []string{"/api.source.goods/import", "/api.source.goods/import_legacy"} {
		s.add("POST", path, false, false, s.importSources)
	}
	s.add("POST", "/api.selection.follow/import", false, false, s.importFollow)
	s.add("POST", "/api.product.favorite/edit_import", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		ids, err := in.IDs("ids")
		if err != nil {
			return nil, err
		}
		if err := service.CheckIDs(db, "favorite_item", p.UserID, ids); err != nil {
			return nil, err
		}
		var favorites []model.FavoriteItem
		if err := service.Owned(db, "favorite_item", p.UserID).Where("id IN ?", ids).Find(&favorites).Error; err != nil {
			return nil, err
		}
		shops, err := in.IDs("shop_ids")
		if err != nil {
			return nil, err
		}
		if len(favorites) == 0 || len(favorites) > 300 {
			return nil, apperr.Bad("请选择 1～300 个收藏商品")
		}
		if in["confirmed"] != true {
			return nil, apperr.Bad("请确认目标店铺和刊登售价")
		}
		var prices []struct {
			ID       json.Number `json:"id"`
			Price    string      `json:"price"`
			OldPrice string      `json:"old_price"`
			OfferID  string      `json:"offer_id"`
		}
		if err := decode(in["prices"], &prices); err != nil {
			return nil, apperr.Bad("请为每个商品填写刊登售价")
		}
		byID := map[uint64]decimal.Decimal{}
		extras := map[uint64]map[string]any{}
		offers := map[string]bool{}
		for _, entry := range prices {
			id := service.Uint(entry.ID)
			if id == 0 {
				return nil, apperr.Bad("商品编号无效")
			}
			amount, e := decimal.NewFromString(entry.Price)
			if e != nil || !amount.IsPositive() {
				return nil, apperr.Bad("刊登售价必须大于零")
			}
			if _, ok := byID[id]; ok {
				return nil, apperr.Bad("商品售价重复")
			}
			byID[id] = amount
			extra := map[string]any{}
			if entry.OldPrice != "" {
				old, e := decimal.NewFromString(entry.OldPrice)
				if e != nil || !old.GreaterThan(amount) {
					return nil, apperr.Bad("划线价必须大于售价")
				}
				extra["old_price"] = old
			}
			if entry.OfferID != "" {
				offer := strings.TrimSpace(entry.OfferID)
				if len(offer) == 0 || len(offer) > 50 || offers[offer] {
					return nil, apperr.Bad("货号须为 1～50 字节且不能重复")
				}
				offers[offer] = true
				extra["offer_id"] = offer
			}
			extras[id] = extra
		}
		if len(byID) != len(favorites) {
			return nil, apperr.Bad("每个收藏商品均需单独确认刊登售价")
		}
		options, err := favoriteListingOptions(db, p, in, shops)
		if err != nil {
			return nil, err
		}
		for _, id := range shops {
			shop, e := service.Shop(db, p.UserID, id)
			if e != nil {
				return nil, e
			}
			if shop.Platform != "ozon" {
				return nil, apperr.Bad("仅支持 Ozon 店铺")
			}
			if shop.Currency != in.String("currency") {
				return nil, apperr.Bad("目标店铺币种与确认售价币种不一致，请分别提交")
			}
		}
		items := []map[string]any{}
		for _, f := range favorites {
			if f.Platform != "ozon" {
				return nil, apperr.Bad("仅支持 Ozon 收藏按 SKU 刊登；其他平台请使用编辑上架")
			}
			sku := service.Uint(f.ItemID)
			price, ok := byID[f.ID]
			if sku == 0 || !ok {
				return nil, apperr.Bad("收藏 SKU 或刊登售价无效")
			}
			item := map[string]any{"sku": sku, "price": price}
			for key, value := range extras[f.ID] {
				item[key] = value
			}
			if len(options) > 0 {
				item["_listing"] = options
			}
			items = append(items, item)
		}
		result, err := s.App.SubmitListing(db, p, shops, items, true, c.GetString("trace_id"))
		if err != nil {
			return nil, err
		}
		if err := service.Owned(db, "favorite_item", p.UserID).Where("id IN ?", ids).Update("is_imported", 1).Error; err != nil {
			return nil, err
		}
		return result, nil
	})
}

// Bound both the compressed input and expanded XML. Formulas are rejected rather
// than evaluating a workbook supplied by another party.
func readWorkbook(c *gin.Context, limit int) ([][]string, error) {
	if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
		return nil, apperr.Bad("Excel 上传表单无效")
	}
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}
	reader, _, err := c.Request.FormFile("file")
	if err != nil {
		return nil, apperr.Bad("file 必填")
	}
	defer reader.Close()
	file, err := excelize.OpenReader(io.LimitReader(reader, (8<<20)+1), excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 16 << 20})
	if err != nil {
		return nil, apperr.Bad("需要有效的 XLSX 文件（最多 8MB，解压最多 64MB）")
	}
	defer file.Close()
	sheets := file.GetSheetList()
	if len(sheets) == 0 {
		return nil, apperr.Bad("工作表为空")
	}
	iter, err := file.Rows(sheets[0])
	if err != nil {
		return nil, apperr.Bad("无法读取工作表")
	}
	defer iter.Close()
	result := [][]string{}
	row := 0
	for iter.Next() {
		row++
		if row > limit+1 {
			return nil, apperr.Bad(fmt.Sprintf("最多导入 %d 行", limit))
		}
		columns, err := iter.Columns()
		if err != nil || len(columns) > 20 {
			return nil, apperr.Bad("Excel 列数或内容无效")
		}
		for i := range columns {
			cell, _ := excelize.CoordinatesToCellName(i+1, row)
			formula, err := file.GetCellFormula(sheets[0], cell)
			if err != nil {
				return nil, err
			}
			if formula != "" {
				return nil, apperr.Bad(fmt.Sprintf("第 %d 行含公式，请粘贴为值后导入", row))
			}
			columns[i] = strings.TrimSpace(columns[i])
		}
		result = append(result, columns)
	}
	if err := iter.Error(); err != nil {
		return nil, apperr.Bad("Excel 内容损坏")
	}
	if len(result) < 2 {
		return nil, apperr.Bad("没有可导入的数据")
	}
	return result, nil
}
func importRows(c *gin.Context, in Params, headers []string) ([]map[string]any, error) {
	if strings.HasPrefix(c.ContentType(), "multipart/") {
		rows, err := readWorkbook(c, 1000)
		if err != nil {
			return nil, err
		}
		if len(rows[0]) < len(headers) {
			return nil, apperr.Bad("模板表头不完整")
		}
		for i, h := range headers {
			if rows[0][i] != h {
				return nil, apperr.Bad("请使用本系统的导入模板，表头应为：" + strings.Join(headers, "、"))
			}
		}
		result := []map[string]any{}
		for _, row := range rows[1:] {
			entry := map[string]any{}
			for i, h := range headers {
				value := ""
				if i < len(row) {
					value = row[i]
				}
				entry[h] = value
			}
			result = append(result, entry)
		}
		return result, nil
	}
	var rows []map[string]any
	if err := decode(in["rows"], &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 || len(rows) > 1000 {
		return nil, apperr.Bad("需要 1～1000 行数据")
	}
	return rows, nil
}
func (s *Server) importSources(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	if !p.CanWrite() {
		return nil, apperr.Forbidden()
	}
	rows, err := importRows(c, in, sourceHeaders)
	if err != nil {
		return nil, err
	}
	records := []model.SourceGoods{}
	seen := map[string]bool{}
	for i, row := range rows {
		get := func(key, cn string) string {
			if v, ok := row[key]; ok {
				return service.Str(v)
			}
			return service.Str(row[cn])
		}
		offer := get("offer_id", "货号")
		price, e := decimal.NewFromString(get("source_price", "采购价"))
		weightText := get("package_weight_g", "重量(g)")
		if weightText == "" {
			weightText = "0"
		}
		weight, we := strconv.ParseInt(weightText, 10, 64)
		platform := get("platform", "平台")
		if platform == "" {
			platform = "1688"
		}
		if offer == "" || len(offer) > 120 || seen[offer] || e != nil || price.IsNegative() || we != nil || weight < 0 || weight > 1000000 || !contains([]string{"1688", "pdd", "taobao", "other"}, platform) {
			return nil, apperr.Bad(fmt.Sprintf("第 %d 行货号、采购价、重量或平台无效/重复", i+2))
		}
		seen[offer] = true
		title, url, remark := get("title", "商品标题"), get("url", "货源链接"), get("remark", "备注")
		if len([]rune(title)) > 500 || len(url) > 500 || len([]rune(remark)) > 255 {
			return nil, apperr.Bad(fmt.Sprintf("第 %d 行字段过长", i+2))
		}
		records = append(records, model.SourceGoods{UserID: p.UserID, OfferID: offer, Title: title, Platform: platform, SourcePrice: price, SellerName: get("seller_name", "供应商"), URL: url, PackageWeightG: weight, Remark: remark})
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}, {Name: "offer_id"}}, DoUpdates: clause.AssignmentColumns([]string{"title", "platform", "source_price", "seller_name", "url", "package_weight_g", "remark", "updated_at"})}).CreateInBatches(records, 200).Error; err != nil {
			return err
		}
		return tx.Create(&model.AuditLog{UserID: p.ActorID, ActAsUserID: p.UserID, Module: "source.goods", Action: "import", IP: c.ClientIP(), Result: "success"}).Error
	})
	return map[string]any{"imported": len(records)}, err
}
func (s *Server) importFollow(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	if !p.CanWrite() {
		return nil, apperr.Forbidden()
	}
	rows, err := importRows(c, in, []string{"SKU", "售价", "划线价"})
	if err != nil {
		return nil, err
	}
	records := []model.SelectionFollow{}
	seen := map[uint64]bool{}
	for i, row := range rows {
		get := func(key, cn string) string {
			if v, ok := row[key]; ok {
				return service.Str(v)
			}
			return service.Str(row[cn])
		}
		sku := service.Uint(get("sku", "SKU"))
		price, e := decimal.NewFromString(get("my_price", "售价"))
		oldText := get("my_old_price", "划线价")
		if oldText == "" {
			oldText = "0"
		}
		old, oe := decimal.NewFromString(oldText)
		if sku == 0 || seen[sku] || e != nil || oe != nil || !price.IsPositive() || old.IsNegative() || (old.IsPositive() && !old.GreaterThan(price)) {
			return nil, apperr.Bad(fmt.Sprintf("第 %d 行 SKU、售价、划线价无效或重复", i+2))
		}
		seen[sku] = true
		records = append(records, model.SelectionFollow{UserID: p.UserID, OzonSKU: sku, MyPrice: price, MyOldPrice: old})
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}, {Name: "ozon_sku"}}, DoUpdates: clause.AssignmentColumns([]string{"my_price", "my_old_price"})}).CreateInBatches(records, 200).Error
	})
	return map[string]any{"imported": len(records)}, err
}
