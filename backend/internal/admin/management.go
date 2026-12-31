package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/cryptox"
)

func (s *Server) registerManagement(g *gin.RouterGroup) {
	g.GET("/admin.api.dashboard/index", s.permit("admin:tenant:read"), s.dashboard)
	g.GET("/admin.api.feedback/lists", s.permit("admin:tenant:read"), s.feedbackList)
	g.GET("/admin.api.tenant/records", s.permit("admin:tenant:read"), s.records)
	g.POST("/admin.api.tenant/create", s.permit("admin:config:write"), s.createTenant)
	g.GET("/admin.api.vip/plans", s.permit("admin:config:read"), s.plans)
	g.POST("/admin.api.vip/save_plan", s.permit("admin:config:write"), s.savePlan)
	g.POST("/admin.api.vip/delete_plan", s.permit("admin:config:write"), s.deletePlan)
	g.GET("/admin.api.vip/codes", s.permit("admin:config:read"), s.codes)
	g.POST("/admin.api.vip/generate_codes", s.permit("admin:config:write"), s.generateCodes)
	g.POST("/admin.api.vip/disable_code", s.permit("admin:config:write"), s.disableCode)
	// Managing operators uses the existing platform configuration privilege.
	g.GET("/admin.api.operator/lists", s.permit("admin:config:write"), s.operators)
	g.POST("/admin.api.operator/create", s.permit("admin:config:write"), s.createOperator)
}

func (s *Server) dashboard(c *gin.Context) {
	result := gin.H{}
	queries := []struct {
		name string
		db   *gorm.DB
	}{
		{"users", s.App.DB.Model(&model.User{}).Where("deleted_at IS NULL")},
		{"active_users", s.App.DB.Model(&model.User{}).Where("deleted_at IS NULL AND status = 1")},
		{"vip_users", s.App.DB.Model(&model.User{}).Where("deleted_at IS NULL AND vip_level > 0 AND vip_expire_at > ?", time.Now().UTC())},
		{"shops", s.App.DB.Model(&model.Shop{}).Where("deleted_at IS NULL")},
		{"pending_approvals", s.DB.Model(&Approval{}).Where("status = ? AND expires_at > ?", "pending", time.Now().UTC())},
		{"running_tasks", s.App.DB.Model(&model.AsyncTask{}).Where("status IN ?", []string{"queued", "running"})},
	}
	for _, q := range queries {
		var count int64
		if err := q.db.WithContext(c.Request.Context()).Count(&count).Error; err != nil {
			fail(c, 500, "统计查询失败")
			return
		}
		result[q.name] = count
	}
	ok(c, result)
}

func (s *Server) feedbackList(c *gin.Context) {
	page, size := pagination(c)
	query := s.App.DB.WithContext(c.Request.Context()).Model(&model.PortalFeedback{})
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		query = query.Where("INSTR(content, ?) > 0 OR INSTR(contact, ?) > 0", keyword, keyword)
	}
	var total int64
	var rows []model.PortalFeedback
	if err := query.Count(&total).Error; err != nil {
		fail(c, 500, "留言统计失败")
		return
	}
	if err := query.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		fail(c, 500, "留言查询失败")
		return
	}
	ok(c, gin.H{"list": rows, "total": total})
}

func (s *Server) records(c *gin.Context) {
	page, size := pagination(c)
	kind := c.Query("kind")
	var rows any
	var query *gorm.DB
	switch kind {
	case "shops":
		rows = &[]model.Shop{}
		query = s.App.DB.Model(&model.Shop{}).Where("deleted_at IS NULL")
	case "ledger":
		rows = &[]model.ScoreLog{}
		query = s.App.DB.Model(&model.ScoreLog{})
	case "payments":
		rows = &[]model.PayOrder{}
		query = s.App.DB.Model(&model.PayOrder{})
	case "redemptions":
		rows = &[]model.VipRedeemRecord{}
		query = s.App.DB.Model(&model.VipRedeemRecord{})
	default:
		fail(c, 400, "不支持的记录类型")
		return
	}
	if raw := c.Query("user_id"); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			fail(c, 400, "用户ID无效")
			return
		}
		query = query.Where("user_id = ?", id)
	}
	var total int64
	query = query.WithContext(c.Request.Context())
	if err := query.Count(&total).Error; err != nil {
		fail(c, 500, "记录查询失败")
		return
	}
	if err := query.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(rows).Error; err != nil {
		fail(c, 500, "记录查询失败")
		return
	}
	if kind == "shops" {
		safe := []gin.H{}
		for _, row := range *rows.(*[]model.Shop) {
			safe = append(safe, gin.H{"id": row.ID, "user_id": row.UserID, "name": row.Name, "api_status": row.APIStatus, "currency": row.Currency, "created_at": row.CreatedAt})
		}
		ok(c, gin.H{"list": safe, "total": total})
		return
	}
	ok(c, gin.H{"list": rows, "total": total})
}

// Record the intent before changing business data. Business audit is committed in
// the same transaction as each mutation, even if the separate admin DB fails later.
func (s *Server) audited(c *gin.Context, action, target string, payload any, mutate func(*gorm.DB) error) error {
	// Leave time for the HTTP response before the client/server 30s deadline.
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	actor := c.MustGet("admin").(User)
	digest := cryptox.Hash(string(model.Encode(payload)))
	audit := Audit{UserID: actor.ID, Action: action, TargetID: target, IP: c.ClientIP(), RequestHash: digest, Result: "pending", TraceID: cryptox.Random(16)}
	if err := s.DB.WithContext(ctx).Create(&audit).Error; err != nil {
		return fmt.Errorf("审计存储不可用")
	}
	err := s.App.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := mutate(tx); err != nil {
			return err
		}
		return tx.Create(&model.AuditLog{Module: "admin", Action: action, TargetID: target, ReqDigest: digest, Result: "success", UA: fmt.Sprintf("admin:%d trace:%s", actor.ID, audit.TraceID)}).Error
	})
	result := "success"
	if err != nil {
		result = "failed"
	}
	auditCtx, auditCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer auditCancel()
	if e := s.DB.WithContext(auditCtx).Model(&audit).Update("result", result).Error; e != nil && err == nil {
		return fmt.Errorf("操作已提交，但管理审计确认失败，请刷新核对结果")
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || (err != nil && ctx.Err() != nil) {
		return fmt.Errorf("保存未能及时完成，请刷新列表核对结果后重试")
	}
	if action == "vip.plan.save" && errors.Is(err, gorm.ErrDuplicatedKey) {
		return fmt.Errorf("套餐编码已存在，请刷新列表检查已有套餐")
	}
	return err
}
func (s *Server) plans(c *gin.Context) {
	var rows []model.VipPlan
	if err := s.App.DB.Order("sort,id").Find(&rows).Error; err != nil {
		fail(c, 500, "套餐查询失败")
		return
	}
	ok(c, gin.H{"list": rows, "total": len(rows)})
}
func (s *Server) savePlan(c *gin.Context) {
	var in struct {
		model.VipPlan
		Reason string `json:"reason"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, 400, "套餐字段格式无效")
		return
	}
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	validPrice := func(price decimal.Decimal) bool {
		return !price.IsNegative() && !price.GreaterThan(decimal.NewFromInt(1000000)) && price.Equal(price.Round(2))
	}
	if strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 500 || in.Code == "" || len(in.Code) > 32 || in.Name == "" || len(in.Name) > 60 || in.Level < 1 || in.Level > 100 || in.Days < 1 || in.Days > 3650 || in.DeviceLimit < 1 || in.DeviceLimit > 100 || in.ListingQuota < 0 || in.ListingQuota > 1000000 || !validPrice(in.Price) || !validPrice(in.OriginPrice) || (in.JoinWb != 0 && in.JoinWb != 1) || in.Sort < -2147483648 || in.Sort > 2147483647 || (in.Status != 0 && in.Status != 1) {
		fail(c, 400, "套餐字段无效：请检查名称、编码、等级、天数、价格、设备、额度与排序")
		return
	}
	if len(in.Privileges) > 0 {
		var privileges []string
		if len(in.Privileges) > 30000 || json.Unmarshal(in.Privileges, &privileges) != nil || len(privileges) > 100 {
			fail(c, 400, "套餐权益须为最多100项的文本列表")
			return
		}
		for i, privilege := range privileges {
			privileges[i] = strings.TrimSpace(privilege)
			if privileges[i] == "" || len(privileges[i]) > 200 {
				fail(c, 400, "每项套餐权益须为1至200字节的文本")
				return
			}
		}
		if privileges == nil {
			privileges = []string{}
		}
		in.Privileges = model.Encode(privileges)
	}
	err := s.audited(c, "vip.plan.save", in.Code, in, func(tx *gorm.DB) error {
		var old model.VipPlan
		if in.ID > 0 {
			if err := service.Locked(tx).First(&old, in.ID).Error; err != nil {
				return fmt.Errorf("套餐不存在")
			}
		}
		plan := in.VipPlan
		if len(plan.Privileges) == 0 {
			plan.Privileges = old.Privileges
			if len(plan.Privileges) == 0 {
				plan.Privileges = model.Encode([]string{})
			}
		}
		var conflicts int64
		if err := tx.Model(&model.VipPlan{}).Where("id <> ? AND level = ? AND status = 1 AND device_limit <> ?", in.ID, in.Level, in.DeviceLimit).Count(&conflicts).Error; err != nil {
			return err
		}
		if in.Status == 1 && conflicts > 0 {
			return fmt.Errorf("同等级启用套餐的设备上限必须一致")
		}
		if in.ID == 0 {
			if err := tx.Create(&plan).Error; err != nil {
				return err
			}
			return tx.Model(&plan).Update("status", in.Status).Error
		}
		if err := tx.Model(&model.VipPlan{}).Where("id = ?", in.ID).Select("code", "name", "level", "days", "price", "origin_price", "join_wb", "device_limit", "listing_quota", "privileges", "sort", "status").Updates(&plan).Error; err != nil {
			return err
		}
		if old.Code != plan.Code {
			if err := tx.Model(&model.VipCode{}).Where("plan_code = ?", old.Code).Update("plan_code", plan.Code).Error; err != nil {
				return err
			}
			return tx.Model(&model.VipRedeemRecord{}).Where("plan_code = ?", old.Code).Update("plan_code", plan.Code).Error
		}
		return nil
	})
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	ok(c, nil)
}

func (s *Server) deletePlan(c *gin.Context) {
	var in struct {
		ID     uint64 `json:"id"`
		Reason string `json:"reason"`
	}
	if c.ShouldBindJSON(&in) != nil || in.ID == 0 || strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 500 {
		fail(c, 400, "套餐ID和删除原因必填")
		return
	}
	err := s.audited(c, "vip.plan.delete", fmt.Sprint(in.ID), in, func(tx *gorm.DB) error {
		var plan model.VipPlan
		if err := service.Locked(tx).First(&plan, in.ID).Error; err != nil {
			return fmt.Errorf("套餐不存在或已删除")
		}
		if err := tx.Model(&model.VipCode{}).Where("plan_code = ? AND status = 0", plan.Code).Update("status", 2).Error; err != nil {
			return err
		}
		return tx.Delete(&plan).Error
	})
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	ok(c, nil)
}

func (s *Server) codes(c *gin.Context) {
	page, size := pagination(c)
	q := s.App.DB.Model(&model.VipCode{})
	if value := c.Query("status"); value != "" {
		q = q.Where("status = ?", value)
	}
	if value := c.Query("plan_code"); value != "" {
		q = q.Where("plan_code = ?", value)
	}
	var count int64
	var rows []model.VipCode
	if err := q.Count(&count).Error; err != nil {
		fail(c, 500, "查询失败")
		return
	}
	if err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		fail(c, 500, "查询失败")
		return
	}
	ok(c, gin.H{"list": rows, "total": count})
}
func (s *Server) generateCodes(c *gin.Context) {
	var in struct {
		PlanCode  string `json:"plan_code"`
		Count     int    `json:"count"`
		ValidDays int    `json:"valid_days"`
		Reason    string `json:"reason"`
	}
	if c.ShouldBindJSON(&in) != nil || in.Count < 1 || in.Count > 100 || in.ValidDays < 1 || in.ValidDays > 3650 || in.Reason == "" || len(in.Reason) > 500 {
		fail(c, 400, "一次可生成1至100个激活码，有效天数1至3650，原因必填")
		return
	}
	batch := "VIP-" + cryptox.Random(8)
	rows := make([]model.VipCode, 0, in.Count)
	err := s.audited(c, "vip.codes.generate", batch, in, func(tx *gorm.DB) error {
		var plan model.VipPlan
		if err := tx.Where("code = ? AND status = 1", in.PlanCode).Take(&plan).Error; err != nil {
			return fmt.Errorf("请选择已启用的套餐")
		}
		expiry := time.Now().UTC().AddDate(0, 0, in.ValidDays)
		for i := 0; i < in.Count; i++ {
			rows = append(rows, model.VipCode{Code: strings.ToUpper(cryptox.Random(12)), PlanCode: plan.Code, BatchNo: batch, ExpireAt: &expiry})
		}
		return tx.Create(&rows).Error
	})
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	ok(c, gin.H{"list": rows, "batch_no": batch})
}
func (s *Server) disableCode(c *gin.Context) {
	var in struct {
		ID     uint64 `json:"id"`
		Reason string `json:"reason"`
	}
	if c.ShouldBindJSON(&in) != nil || in.ID == 0 || in.Reason == "" || len(in.Reason) > 500 {
		fail(c, 400, "激活码ID和原因必填")
		return
	}
	err := s.audited(c, "vip.code.disable", fmt.Sprint(in.ID), in, func(tx *gorm.DB) error {
		result := tx.Model(&model.VipCode{}).Where("id = ? AND status = 0", in.ID).Update("status", 2)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fmt.Errorf("激活码不存在或已使用/停用")
		}
		return nil
	})
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	ok(c, nil)
}
func (s *Server) operators(c *gin.Context) {
	var rows []User
	if err := s.DB.Where("distributor_id = 0").Order("id").Find(&rows).Error; err != nil {
		fail(c, 500, "管理员查询失败")
		return
	}
	ok(c, gin.H{"list": rows, "total": len(rows)})
}
func (s *Server) createOperator(c *gin.Context) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if c.ShouldBindJSON(&in) != nil || len(in.Username) > 64 {
		fail(c, 400, "管理员信息无效")
		return
	}
	var user *User
	actor := c.MustGet("admin").(User)
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		user, _, err = CreateUser(s.App, tx, strings.TrimSpace(in.Username), in.Password, "")
		if err != nil {
			return err
		}
		return tx.Create(&Audit{UserID: actor.ID, Action: "operator.create", TargetID: fmt.Sprint(user.ID), IP: c.ClientIP(), Result: "success"}).Error
	})
	if err != nil {
		fail(c, 400, "创建失败，请检查用户名是否重复及密码是否为12至72字节")
		return
	}
	ok(c, user)
}
