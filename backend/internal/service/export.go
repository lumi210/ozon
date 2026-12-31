package service

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
)

type ExportField struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Default bool   `json:"default"`
	Sort    int    `json:"sort"`
}

var ExportFields = map[string][]ExportField{
	"order":         {{"posting_number", "货件号", true, 0}, {"order_number", "订单号", true, 1}, {"shop_id", "店铺 ID", true, 2}, {"status", "状态", true, 3}, {"mode", "履约方式", true, 4}, {"currency", "币种", true, 5}, {"amount", "金额", true, 6}, {"profit", "利润", true, 7}, {"tracking_number", "物流单号", true, 8}, {"created_at", "创建时间", true, 9}},
	"product":       {{"offer_id", "货号", true, 0}, {"name", "名称", true, 1}, {"shop_id", "店铺 ID", true, 2}, {"status", "状态", true, 3}, {"currency", "币种", true, 4}, {"price", "售价", true, 5}, {"old_price", "划线价", true, 6}, {"stock", "库存", true, 7}, {"weight_g", "重量(g)", true, 8}, {"created_at", "创建时间", true, 9}},
	"favorite_item": {{"item_id", "商品标识", true, 0}, {"title", "标题", true, 1}, {"platform", "平台", true, 2}, {"price", "来源价格", true, 3}, {"currency", "来源币种", true, 4}, {"weight_g", "重量(g)", true, 5}, {"rule_name", "选品规则", true, 6}, {"rule_tag", "规则标签", true, 7}, {"submitted", "上架已提交", true, 8}, {"created_at", "收藏时间", true, 9}, {"image", "图片地址", true, 10}},
}

func (a *App) ExportXLSX(db *gorm.DB, userID uint64, table string, ids []uint64, keys []string) ([]byte, error) {
	available, ok := ExportFields[table]
	if !ok {
		return nil, apperr.Bad("不支持的导出类型")
	}
	byKey := map[string]ExportField{}
	for _, field := range available {
		byKey[field.Key] = field
	}
	if len(keys) == 0 {
		for _, field := range available {
			keys = append(keys, field.Key)
		}
	}
	for _, key := range keys {
		if _, ok := byKey[key]; !ok {
			return nil, apperr.Bad("不支持的导出字段: " + key)
		}
	}
	file := excelize.NewFile()
	defer file.Close()
	stream, err := file.NewStreamWriter("Sheet1")
	if err != nil {
		return nil, err
	}
	headers := make([]any, 0, len(keys))
	for _, key := range keys {
		headers = append(headers, excelize.Cell{Value: byKey[key].Title})
	}
	if err := stream.SetRow("A1", headers); err != nil {
		return nil, err
	}
	rowNumber := 2
	for offset := 0; offset < len(ids); offset += 1000 {
		end := offset + 1000
		if end > len(ids) {
			end = len(ids)
		}
		list := model.NewList(table)
		if err := Owned(db, table, userID).Where("id IN ?", ids[offset:end]).Order("id ASC").Find(list).Error; err != nil {
			return nil, err
		}
		value := reflect.ValueOf(list).Elem()
		for i := 0; i < value.Len(); i++ {
			record := value.Index(i)
			typ := record.Type()
			values := map[string]any{}
			for f := 0; f < record.NumField(); f++ {
				key := strings.Split(typ.Field(f).Tag.Get("json"), ",")[0]
				values[key] = record.Field(f).Interface()
			}
			if table == "favorite_item" {
				favorite := record.Interface().(model.FavoriteItem)
				var snapshot map[string]any
				_ = json.Unmarshal(favorite.PayloadJSON, &snapshot)
				detail, _ := snapshot["detail"].(map[string]any)
				metrics, _ := detail["metrics"].(map[string]any)
				rule, _ := detail["collection_rule"].(map[string]any)
				values["currency"], values["weight_g"] = detail["currency"], metrics["weight_g"]
				values["rule_name"], values["rule_tag"] = rule["name"], rule["tag"]
				values["submitted"] = "否"
				if favorite.IsImported == 1 {
					values["submitted"] = "是"
				}
			}
			cells := make([]any, 0, len(keys))
			for _, key := range keys {
				v := values[key]
				switch x := v.(type) {
				case decimal.Decimal:
					v = x.StringFixed(2)
				case *time.Time:
					if x == nil {
						v = ""
					} else {
						zone, _ := time.LoadLocation("Asia/Shanghai")
						v = x.In(zone).Format("2006-01-02 15:04:05")
					}
				case uint64:
					v = fmt.Sprint(x)
				}
				cells = append(cells, excelize.Cell{Value: v})
			}
			axis, _ := excelize.CoordinatesToCellName(1, rowNumber)
			if err := stream.SetRow(axis, cells); err != nil {
				return nil, err
			}
			rowNumber++
		}
	}
	if err := stream.Flush(); err != nil {
		return nil, err
	}
	buffer, err := file.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
func (a *App) NewExport(db *gorm.DB, userID uint64, table string, ids []uint64, fields []string, trace string) (any, error) {
	if len(ids) > 100000 {
		return nil, apperr.Bad("单次导出最多 100000 行，请缩小范围")
	}
	if err := CheckIDsForExport(db, table, userID, ids); err != nil {
		return nil, err
	}
	id := "E-" + cryptox.Random(16)
	task := model.AsyncTask{UserID: userID, TaskID: id, Biz: "data.export", Status: "queued", Total: 1, Pending: 1, TraceID: trace, PayloadJSON: model.Encode(Job{Resource: "export", Params: map[string]any{"table": table, "ids": ids, "fields": fields}})}
	if err := db.Create(&task).Error; err != nil {
		return nil, err
	}
	if err := db.Create(&model.AsyncTaskItem{TaskID: id, TargetID: userID}).Error; err != nil {
		return nil, err
	}
	if err := db.Create(&model.Outbox{TaskID: id, Topic: "data.export", PayloadJSON: model.Encode(map[string]string{"task_id": id}), AvailableAt: Now()}).Error; err != nil {
		return nil, err
	}
	return map[string]any{"task_id": id, "total": len(ids)}, nil
}
func CheckIDsForExport(db *gorm.DB, table string, userID uint64, ids []uint64) error {
	if _, ok := ExportFields[table]; !ok {
		return apperr.Bad("不支持的导出类型")
	}
	for offset := 0; offset < len(ids); offset += 1000 {
		end := offset + 1000
		if end > len(ids) {
			end = len(ids)
		}
		if err := CheckIDs(db, table, userID, ids[offset:end]); err != nil {
			return err
		}
	}
	return nil
}
func (a *App) executeExport(ctx context.Context, task model.AsyncTask, job Job, item *model.AsyncTaskItem) (any, error) {
	if item.TargetID != task.UserID {
		return nil, apperr.Forbidden()
	}
	var ids []uint64
	var fields []string
	if err := decodeSlice(job.Params["ids"], &ids); err != nil {
		return nil, err
	}
	if err := decodeSlice(job.Params["fields"], &fields); err != nil {
		return nil, err
	}
	data, err := a.ExportXLSX(a.DB.WithContext(ctx), task.UserID, Str(job.Params["table"]), ids, fields)
	if err != nil {
		return nil, err
	}
	path, err := a.StoreFile(task.UserID, "export", data, ".xlsx")
	if err != nil {
		return nil, err
	}
	if err := a.DB.WithContext(ctx).Model(&model.AsyncTask{}).Where("task_id = ?", task.TaskID).Update("result_url", path).Error; err != nil {
		return nil, err
	}
	return map[string]any{"rows": len(ids)}, nil
}
func decodeSlice(value any, target any) error { return Decode(model.Encode(value), target) }
