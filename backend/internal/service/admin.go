package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
)

func AdminActionAllowed(action string) bool {
	return contains([]string{"tenant.freeze", "tenant.unfreeze", "tenant.profile", "tenant.membership", "tenant.membership_revoke", "tenant.revoke_sessions", "tenant.remove_device", "finance.bean_adjust"}, action)
}

func (a *App) ValidateAdminAction(ctx context.Context, action string, payload model.JSON) error {
	var p map[string]any
	if !AdminActionAllowed(action) || Decode(payload, &p) != nil || Uint(p["user_id"]) == 0 {
		return apperr.Bad("审批操作或目标用户无效")
	}
	var user model.User
	if err := a.DB.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", Uint(p["user_id"])).Take(&user).Error; err != nil {
		return apperr.Bad("目标用户不存在")
	}
	switch action {
	case "finance.bean_adjust":
		change, err := number(p["amount"])
		if err != nil || change.IsZero() || !change.Equal(change.Truncate(0)) || change.Abs().GreaterThan(amount("100000000")) {
			return apperr.Bad("调整额须为非零整数，绝对值不超过一亿")
		}
	case "tenant.profile":
		if strings.TrimSpace(Str(p["nickname"])) == "" || len(Str(p["nickname"])) > 60 || len(Str(p["email"])) > 120 {
			return apperr.Bad("昵称必填且不超过60字节，邮箱不超过120字节")
		}
	case "tenant.membership":
		var plan model.VipPlan
		if err := a.DB.WithContext(ctx).Where("code = ? AND status = 1", Str(p["plan_code"])).Take(&plan).Error; err != nil {
			return apperr.Bad("会员套餐不存在或已停用")
		}
		if plan.Days < 1 || plan.Days > 3650 || plan.Level < 1 || plan.DeviceLimit < 1 {
			return apperr.Bad("会员套餐权益无效")
		}
	case "tenant.remove_device":
		if Str(p["device_id"]) == "" || len(Str(p["device_id"])) > 64 {
			return apperr.Bad("设备ID无效")
		}
	}
	return nil
}

func (a *App) AdminUpdateConfig(ctx context.Context, adminID uint64, key string, value model.JSON, expected int64, trace string) (int64, error) {
	allowed := []string{"category_commission", "commission_bands", "logistics", "logistics_tariff", "plugin_url", "plugin_version", "plugin_rules", "ozon_category", "ozon_category_version", "bean_per_cny", "ai_fees"}
	if !contains(allowed, key) || !json.Valid(value) {
		return 0, apperr.Bad("不允许的配置键或无效 JSON")
	}
	if key == "plugin_rules" {
		var rules []struct {
			ID       string                     `json:"id"`
			Platform string                     `json:"platform"`
			Host     string                     `json:"host"`
			Fields   map[string]json.RawMessage `json:"fields"`
		}
		if json.Unmarshal(value, &rules) != nil || len(rules) > 200 {
			return 0, apperr.Bad("插件规则必须是最多 200 项的数组")
		}
		for _, rule := range rules {
			if !contains([]string{"ozon", "1688", "taobao", "tmall", "pdd", "jd", "amazon", "aliexpress", "wb", "seller"}, rule.Platform) || len(rule.Host) > 255 || len(rule.Fields) > 30 {
				return 0, apperr.Bad("插件规则平台或字段无效")
			}
			for _, field := range rule.Fields {
				var selector string
				if json.Unmarshal(field, &selector) != nil {
					var spec struct {
						Selector string `json:"selector"`
					}
					if json.Unmarshal(field, &spec) != nil {
						return 0, apperr.Bad("插件规则仅允许 CSS 选择器")
					}
					selector = spec.Selector
				}
				if strings.TrimSpace(selector) == "" || len(selector) > 500 {
					return 0, apperr.Bad("CSS 选择器须为 1～500 字节")
				}
			}
		}
	}
	if key == "logistics" {
		var rules []LogisticsRule
		if json.Unmarshal(value, &rules) != nil {
			return 0, apperr.Bad("物流配置格式错误")
		}
		for _, r := range rules {
			if r.Code == "" || r.PerKG.IsNegative() || r.Base.IsNegative() || r.Minimum.IsNegative() {
				return 0, apperr.Bad("物流渠道与价格无效")
			}
		}
	}
	if key == "logistics_tariff" {
		var rows []Tariff
		if Decode(value, &rows) != nil {
			return 0, apperr.Bad("物流档位格式错误")
		}
		if err := ValidateTariffs(rows); err != nil {
			return 0, apperr.Bad(err.Error())
		}
	}

	var version int64
	err := a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		versionKey := "_version." + key
		marker := model.ConfigItem{Key: versionKey, Value: model.Encode(0)}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&marker).Error; err != nil {
			return err
		}
		if err := Locked(tx).Where(map[string]any{"key": versionKey}).Take(&marker).Error; err != nil {
			return err
		}
		if err := json.Unmarshal(marker.Value, &version); err != nil {
			return err
		}
		if version != expected {
			return apperr.Conflict("配置版本已变化，请刷新后重试")
		}
		version++
		row := model.ConfigItem{Key: key, Value: value}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"})}).Create(&row).Error; err != nil {
			return err
		}
		if err := tx.Model(&marker).Update("value", model.Encode(version)).Error; err != nil {
			return err
		}
		return tx.Create(&model.AuditLog{Module: "admin.config", Action: "save", TargetID: key, ReqDigest: cryptox.Hash(string(value)), Result: "success", UA: fmt.Sprintf("admin:%d trace:%s", adminID, trace)}).Error
	})
	return version, err
}
func (a *App) AdminExecute(ctx context.Context, commandID, action string, payload model.JSON, actorID uint64) error {
	var params map[string]any
	if err := Decode(payload, &params); err != nil {
		return apperr.Bad("审批载荷无效")
	}
	userID := Uint(params["user_id"])
	if userID == 0 {
		return apperr.Bad("目标租户必填")
	}
	hash := cryptox.Hash(action + string(payload))
	return a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var previous model.AdminCommand
		err := tx.Where("id = ?", commandID).Take(&previous).Error
		if err == nil {
			if previous.PayloadHash != hash {
				return apperr.Conflict("审批执行载荷冲突")
			}
			return nil
		}
		if err != gorm.ErrRecordNotFound {
			return err
		}
		if err := tx.Create(&model.AdminCommand{ID: commandID, PayloadHash: hash}).Error; err != nil {
			return err
		}
		var user model.User
		if err := Locked(tx).Where("id = ? AND deleted_at IS NULL", userID).Take(&user).Error; err != nil {
			return apperr.Missing()
		}
		switch action {
		case "tenant.freeze":
			if err := tx.Model(&user).Update("status", 0).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.UserSession{}).Where("user_id = ? AND revoked_at IS NULL", userID).Update("revoked_at", Now()).Error; err != nil {
				return err
			}
		case "tenant.unfreeze":
			if err := tx.Model(&user).Update("status", 1).Error; err != nil {
				return err
			}
		case "tenant.profile":
			nickname, email := strings.TrimSpace(Str(params["nickname"])), Str(params["email"])
			if nickname == "" || len(nickname) > 60 || len(email) > 120 {
				return apperr.Bad("用户资料无效")
			}
			if err := tx.Model(&user).Updates(map[string]any{"nickname": nickname, "email": email}).Error; err != nil {
				return err
			}
		case "tenant.membership":
			var plan model.VipPlan
			if err := tx.Where("code = ? AND status = 1", Str(params["plan_code"])).Take(&plan).Error; err != nil {
				return apperr.Bad("套餐不存在或已停用")
			}
			if plan.Days < 1 || plan.Days > 3650 || plan.Level < 1 || plan.DeviceLimit < 1 {
				return apperr.Bad("套餐权益无效")
			}
			if snapshot, exists := params["plan_snapshot"]; exists {
				var saved map[string]any
				if Decode(model.Encode(snapshot), &saved) != nil || Str(saved["days"]) != fmt.Sprint(plan.Days) || Str(saved["level"]) != fmt.Sprint(plan.Level) || Str(saved["listing_quota"]) != fmt.Sprint(plan.ListingQuota) || Str(saved["device_limit"]) != fmt.Sprint(plan.DeviceLimit) {
					return apperr.Conflict("套餐权益已变化，请拒绝此申请并重新发起")
				}
			}
			start := time.Now().UTC()
			if user.VipExpireAt != nil && user.VipExpireAt.After(start) {
				if user.VipLevel > int64(plan.Level) {
					return apperr.Conflict("有效会员不能直接降级，请先取消会员")
				}
				start = *user.VipExpireAt
			}
			expiry := start.AddDate(0, 0, int(plan.Days))
			if err := tx.Model(&user).Updates(map[string]any{"vip_level": plan.Level, "vip_expire_at": expiry, "daily_listing_quota": plan.ListingQuota}).Error; err != nil {
				return err
			}
			if err := tx.Create(&model.VipRedeemRecord{UserID: userID, Code: commandID, Type: "admin", PlanCode: plan.Code, Days: plan.Days}).Error; err != nil {
				return err
			}
		case "tenant.membership_revoke":
			if err := tx.Model(&user).Updates(map[string]any{"vip_level": 0, "vip_expire_at": nil, "daily_listing_quota": 0}).Error; err != nil {
				return err
			}
		case "tenant.revoke_sessions":
			if err := tx.Model(&model.UserSession{}).Where("user_id = ? AND revoked_at IS NULL", userID).Update("revoked_at", Now()).Error; err != nil {
				return err
			}
		case "tenant.remove_device":
			device := Str(params["device_id"])
			if device == "" || len(device) > 64 {
				return apperr.Bad("设备ID无效")
			}
			if err := tx.Where("user_id = ? AND device_id = ?", userID, device).Delete(&model.UserDevice{}).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.UserSession{}).Where("user_id = ? AND device_id = ? AND revoked_at IS NULL", userID, device).Update("revoked_at", Now()).Error; err != nil {
				return err
			}
		case "finance.bean_adjust":
			change, err := number(params["amount"])
			if err != nil || !change.Equal(change.Truncate(0)) || change.Abs().GreaterThan(amount("100000000")) {
				return apperr.Bad("毛豆调整必须为绝对值不超过一亿的整数")
			}
			delta := change.IntPart()
			if delta < 0 && user.Bean < -delta {
				return apperr.Conflict("毛豆余额不能为负数")
			}
			if delta > 0 && user.Bean > 9223372036854775807-delta {
				return apperr.Conflict("毛豆余额超过上限")
			}
			user.Bean += delta
			if err := tx.Model(&user).Update("bean", user.Bean).Error; err != nil {
				return err
			}
			if err := tx.Create(&model.ScoreLog{UserID: user.ID, ChangeAmount: delta, Balance: user.Bean, BizType: "admin_adjust", BizID: commandID, Remark: truncate(Str(params["reason"]), 255)}).Error; err != nil {
				return err
			}
		default:
			return apperr.Bad("不支持的审批操作")
		}
		return tx.Create(&model.AuditLog{Module: "admin", Action: action, TargetID: fmt.Sprint(userID), ReqDigest: hash, Result: "success", UA: strings.TrimSpace(fmt.Sprintf("admin:%d command:%s", actorID, commandID))}).Error
	})
}
