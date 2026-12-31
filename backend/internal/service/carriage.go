package service

import (
	"context"
	"fmt"
	"strconv"

	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/platform/ozon"
)

func (a *App) ValidateCarriage(db *gorm.DB, userID uint64, p map[string]any) error {
	shop, err := Shop(db, userID, Uint(p["shop_id"]))
	if err != nil {
		return err
	}
	method := Uint(p["delivery_method_id"])
	if method == 0 || Uint(p["warehouse_id"]) == 0 {
		return apperr.Bad("仓库和配送方式必填")
	}
	if parseTime(Str(p["departure_date"])) == nil {
		return apperr.Bad("发运日期无效")
	}
	var numbers []string
	if err := Decode(model.Encode(p["posting_numbers"]), &numbers); err != nil || len(numbers) == 0 || len(numbers) > 500 {
		return apperr.Bad("需要 1～500 个货件")
	}
	seen := map[string]bool{}
	for _, number := range numbers {
		if seen[number] {
			return apperr.Bad("货件重复")
		}
		seen[number] = true
		var order model.Order
		if err := Owned(db, "order", userID).Where("shop_id = ? AND posting_number = ?", shop.ID, number).Take(&order).Error; err != nil {
			return apperr.Forbidden()
		}
		if order.WarehouseID != Uint(p["warehouse_id"]) || order.DeliveryMethodID != method || order.Status != "awaiting_deliver" {
			return apperr.Conflict("货件须属于指定仓库及配送方式，且为待发运状态")
		}
	}
	count := Uint(p["containers_count"])
	if count < 1 || count > 10000 {
		return apperr.Bad("货位数须为 1～10000")
	}
	return nil
}
func (a *App) executeCarriage(ctx context.Context, task model.AsyncTask, job Job, item *model.AsyncTaskItem) (any, error) {
	db := a.DB.WithContext(ctx)
	shop, err := Shop(db, task.UserID, item.TargetID)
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
	p := job.Params
	save := func(id uint64) (model.OglCarriage, error) {
		var info struct {
			ID          uint64 `json:"carriage_id"`
			Status      string `json:"status"`
			WarehouseID uint64 `json:"warehouse_id"`
			Method      uint64 `json:"delivery_method_id"`
			Departure   string `json:"departure_date"`
			Containers  int64  `json:"containers_count"`
		}
		if err := a.Ozon.Call(ctx, cred, "/v1/carriage/get", map[string]any{"carriage_id": id}, &info); err != nil {
			return model.OglCarriage{}, err
		}
		if info.ID == 0 {
			return model.OglCarriage{}, taskError("平台未返回发运单标识")
		}
		var row model.OglCarriage
		err := db.Where("shop_id = ? AND carriage_id = ?", shop.ID, id).Take(&row).Error
		if err != nil && err != gorm.ErrRecordNotFound {
			return row, err
		}
		row.UserID = task.UserID
		row.ShopID = shop.ID
		row.CarriageID = id
		row.Status = info.Status
		row.WarehouseID = info.WarehouseID
		row.DeliveryMethodID = info.Method
		row.DepartureDate = parseTime(info.Departure)
		row.ContainersCount = info.Containers
		return row, db.Save(&row).Error
	}
	if task.Biz == "carriage.sync" {
		var rows []model.OglCarriage
		if err := Owned(db, "ogl_carriage", task.UserID).Where("shop_id = ?", shop.ID).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			if _, err := save(row.CarriageID); err != nil {
				return nil, err
			}
		}
		return map[string]any{"synced": len(rows)}, nil
	}
	if err := a.ValidateCarriage(db, task.UserID, p); err != nil {
		return nil, err
	}
	id := Uint(p["carriage_id"])
	if id == 0 {
		if item.RemoteID == "creating" {
			return nil, apperr.Conflict("上次创建结果不确定，请在平台确认发运单后指定 carriage_id 恢复，避免重复创建")
		}
		id, _ = strconv.ParseUint(item.RemoteID, 10, 64)
	}
	if id == 0 {
		if err := db.Model(item).Update("remote_id", "creating").Error; err != nil {
			return nil, err
		}
		var response struct {
			ID uint64 `json:"carriage_id"`
		}
		err := a.Ozon.Call(ctx, cred, "/v1/carriage/create", map[string]any{"delivery_method_id": Uint(p["delivery_method_id"]), "departure_date": Str(p["departure_date"]), "all_blr_traceable": Bool(p["all_blr_traceable"])}, &response)
		if err != nil {
			if e, ok := err.(*ozon.Error); ok && e.Status >= 400 && e.Status < 500 {
				_ = db.Model(item).Update("remote_id", "").Error
			}
			return nil, err
		}
		id = response.ID
		if id == 0 {
			return nil, taskError("平台未返回发运单 ID")
		}
		if err := db.Model(item).Update("remote_id", fmt.Sprint(id)).Error; err != nil {
			return nil, err
		}
	}
	row, err := save(id)
	if err != nil {
		return nil, err
	}
	if row.Status == "sended" || row.Status == "received" || row.Status == "closed" {
		return row, nil
	}
	if row.Status == "cancelled" {
		return nil, apperr.Conflict("发运单已取消")
	}
	var assigned struct {
		Result []struct {
			Number string `json:"posting_number"`
			OK     bool   `json:"result"`
			Error  string `json:"error"`
		} `json:"result"`
	}
	if err := a.Ozon.Call(ctx, cred, "/v1/carriage/set-postings", map[string]any{"carriage_id": id, "posting_numbers": p["posting_numbers"]}, &assigned); err != nil {
		return nil, err
	}
	var numbers []string
	_ = Decode(model.Encode(p["posting_numbers"]), &numbers)
	if len(assigned.Result) != len(numbers) {
		return nil, taskError("平台未确认全部组包货件")
	}
	for _, r := range assigned.Result {
		if !r.OK || r.Error != "" {
			return nil, taskError("货件 " + r.Number + " 组包失败：" + r.Error)
		}
	}
	if passes, ok := p["arrival_passes"]; ok {
		var current struct {
			IDs []string `json:"arrival_pass_ids"`
		}
		if err := a.Ozon.Call(ctx, cred, "/v1/carriage/get", map[string]any{"carriage_id": id}, &current); err != nil {
			return nil, err
		}
		if len(current.IDs) == 0 {
			var result struct {
				IDs []string `json:"arrival_pass_ids"`
			}
			if err := a.Ozon.Call(ctx, cred, "/v1/carriage/pass/create", map[string]any{"carriage_id": id, "arrival_passes": passes}, &result); err != nil {
				return nil, err
			}
			if len(result.IDs) == 0 {
				return nil, taskError("平台未确认通行证")
			}
			if err := db.Model(&row).Update("pass_json", model.Encode(result.IDs)).Error; err != nil {
				return nil, err
			}
		}
	}
	if err := a.Ozon.Call(ctx, cred, "/v1/carriage/approve", map[string]any{"carriage_id": id, "containers_count": Uint(p["containers_count"])}, nil); err != nil {
		return nil, err
	}
	return save(id)
}
