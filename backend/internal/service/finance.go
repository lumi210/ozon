package service

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
)

func (a *App) HoldBeans(db *gorm.DB, userID uint64, bizID string, amount int64) error {
	if amount < 0 {
		return apperr.Bad("扣费金额不能为负")
	}
	var previous model.BeanHold
	if err := Locked(db).Where("biz_id = ?", bizID).Take(&previous).Error; err == nil {
		if previous.UserID != userID || previous.Amount != amount {
			return apperr.Conflict("计费流水冲突")
		}
		if previous.State != "refunded" {
			return nil
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	var user model.User
	if err := Locked(db).Where("id = ? AND status = 1", userID).Take(&user).Error; err != nil {
		return err
	}
	if user.Bean < amount {
		return apperr.New(403, "BEAN_NOT_ENOUGH", "毛豆余额不足，请充值")
	}
	user.Bean -= amount
	if err := db.Model(&user).Update("bean", user.Bean).Error; err != nil {
		return err
	}
	if previous.ID > 0 {
		if err := db.Model(&previous).Update("state", "held").Error; err != nil {
			return err
		}
	} else {
		if err := db.Create(&model.BeanHold{UserID: userID, BizID: bizID, Amount: amount, State: "held"}).Error; err != nil {
			return err
		}
	}
	return db.Create(&model.ScoreLog{UserID: userID, ChangeAmount: -amount, Balance: user.Bean, BizType: "freeze", BizID: bizID, Remark: "预冻结"}).Error
}
func (a *App) SettleBeans(db *gorm.DB, userID uint64, bizID string, success bool) error {
	var hold model.BeanHold
	if err := Locked(db).Where("user_id = ? AND biz_id = ?", userID, bizID).Take(&hold).Error; err != nil {
		return err
	}
	if hold.State != "held" {
		return nil
	}
	state := "settled"
	if !success {
		state = "refunded"
		var user model.User
		if err := Locked(db).First(&user, userID).Error; err != nil {
			return err
		}
		user.Bean += hold.Amount
		if err := db.Model(&user).Update("bean", user.Bean).Error; err != nil {
			return err
		}
		if err := db.Create(&model.ScoreLog{UserID: userID, ChangeAmount: hold.Amount, Balance: user.Bean, BizType: "refund", BizID: bizID, Remark: "任务失败退回冻结毛豆"}).Error; err != nil {
			return err
		}
	}
	return db.Model(&hold).Update("state", state).Error
}
func (a *App) RedeemVIP(db *gorm.DB, p Principal, raw string) (any, error) {
	if p.Delegated() {
		return nil, apperr.Forbidden()
	}
	var code model.VipCode
	if err := Locked(db).Where("code = ? AND status = 0", raw).Take(&code).Error; err != nil {
		return nil, apperr.Bad("激活码无效或已使用")
	}
	if code.ExpireAt != nil && code.ExpireAt.Before(time.Now()) {
		return nil, apperr.Bad("激活码已过期")
	}
	var plan model.VipPlan
	if err := db.Where("code = ? AND status = 1", code.PlanCode).Take(&plan).Error; err != nil {
		return nil, apperr.Bad("对应套餐已下架")
	}
	var user model.User
	if err := Locked(db).First(&user, p.UserID).Error; err != nil {
		return nil, err
	}
	if user.VipExpireAt != nil && user.VipExpireAt.After(time.Now()) && user.VipLevel > int64(plan.Level) {
		return nil, apperr.Conflict("有效期内不能降级兑换")
	}
	start := time.Now().UTC()
	if user.VipExpireAt != nil && user.VipExpireAt.After(start) {
		start = *user.VipExpireAt
	}
	expires := start.AddDate(0, 0, int(plan.Days))
	if err := db.Model(&user).Updates(map[string]any{"vip_level": plan.Level, "vip_expire_at": expires, "daily_listing_quota": plan.ListingQuota}).Error; err != nil {
		return nil, err
	}
	result := db.Model(&code).Where("status = 0").Updates(map[string]any{"status": 1, "used_by": p.UserID, "used_at": Now()})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, apperr.Conflict("激活码已使用")
	}
	if err := db.Create(&model.VipRedeemRecord{UserID: p.UserID, Code: raw, Type: "vip", PlanCode: plan.Code, Days: plan.Days}).Error; err != nil {
		return nil, err
	}
	return map[string]any{"vip_level": plan.Level, "vip_expire_at": expires}, nil
}
