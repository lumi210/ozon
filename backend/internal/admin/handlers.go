package admin

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/cryptox"
)

func httpBodyLimit(c *gin.Context) io.ReadCloser {
	return http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
}
func (s *Server) login(c *gin.Context) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if c.ShouldBindJSON(&in) != nil || len(in.Username) > 64 {
		fail(c, 400, "参数格式错误")
		return
	}
	denied := false
	var user User
	var session Session
	err := s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := service.Locked(tx).Where("username = ?", in.Username).Take(&user).Error; err != nil {
			denied = true
			_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$7EqJtq98hPqEX7fNZaFWoO5ycKVxLLYMneDvUPcujMtySaU6NpVyK"), []byte(in.Password))
			return nil
		}
		if user.Status != 1 || (user.LockedUntil != nil && user.LockedUntil.After(time.Now())) {
			denied = true
			return nil
		}
		if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)) != nil {
			denied = true
			attempts := user.FailedAttempts + 1
			updates := map[string]any{"failed_attempts": attempts}
			if attempts >= 5 {
				updates["locked_until"] = time.Now().UTC().Add(30 * time.Minute)
				updates["failed_attempts"] = 0
			}
			return tx.Model(&user).Updates(updates).Error
		}
		if user.DistributorID > 0 {
			var d model.Distributor
			if s.App.DB.Where("id = ? AND status = 1", user.DistributorID).Take(&d).Error != nil {
				denied = true
				return nil
			}
		}
		if err := tx.Model(&user).Updates(map[string]any{"failed_attempts": 0, "locked_until": nil}).Error; err != nil {
			return err
		}
		session = Session{UserID: user.ID, SessionID: cryptox.Random(16), IdleExpiresAt: time.Now().UTC().Add(30 * time.Minute), ExpiresAt: time.Now().UTC().Add(8 * time.Hour), IP: c.ClientIP()}
		if err := tx.Create(&session).Error; err != nil {
			return err
		}
		return tx.Create(&Audit{UserID: user.ID, Action: "auth.login", IP: c.ClientIP(), Result: "success"}).Error
	})
	if err != nil {
		fail(c, 500, "后台登录失败")
		return
	}
	if denied {
		fail(c, 401, "账号或密码错误，或账号已锁定")
		return
	}
	claim := claims{RegisteredClaims: jwt.RegisteredClaims{Subject: strconv.FormatUint(user.ID, 10), Issuer: "ozon-erp-admin", Audience: jwt.ClaimStrings{"admin"}, IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(session.ExpiresAt), ID: cryptox.Random(16)}, SessionID: session.SessionID}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claim).SignedString(s.Key)
	if err != nil {
		fail(c, 500, "令牌签发失败")
		return
	}
	ok(c, gin.H{"access_token": token, "expires_in": 28800, "idle_timeout": 1800, "user": user})
}
func pagination(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("page_size"))
	if page < 1 {
		page = 1
	}
	if page > 10000 {
		page = 10000
	}
	if size < 1 {
		size = 20
	}
	if size > 200 {
		size = 200
	}
	return page, size
}
func (s *Server) tenants(c *gin.Context) {
	page, size := pagination(c)
	q := s.App.DB.WithContext(c.Request.Context()).Model(&model.User{}).Where("deleted_at IS NULL")
	order := "id DESC"
	if c.Query("membership") == "expiring_soon" {
		q = expiringVIPUsers(q, time.Now().UTC())
		order = "vip_expire_at ASC, id ASC"
	}
	if mobile := c.Query("mobile"); mobile != "" {
		q = q.Where("mobile = ?", mobile)
	}
	if keyword := c.Query("keyword"); keyword != "" {
		q = q.Where("mobile LIKE ? OR nickname LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	if raw := c.Query("distributor_id"); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			fail(c, 400, "分销商ID无效")
			return
		}
		linked := s.App.DB.Model(&model.DistributorMember{}).Select("user_id")
		if id == 0 {
			q = q.Where("id NOT IN (?)", linked)
		} else {
			q = q.Where("id IN (?)", linked.Where("distributor_id = ?", id))
		}
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, 500, "查询失败")
		return
	}
	var users []model.User
	if err := q.Order(order).Offset((page - 1) * size).Limit(size).Find(&users).Error; err != nil {
		fail(c, 500, "查询失败")
		return
	}
	list, err := s.tenantDistributorInfo(users)
	if err != nil {
		fail(c, 500, "用户归属查询失败")
		return
	}
	ok(c, gin.H{"list": list, "total": total})
}

func expiringVIPUsers(db *gorm.DB, now time.Time) *gorm.DB {
	return db.Where("vip_level > 0 AND vip_expire_at > ? AND vip_expire_at <= ?", now, now.AddDate(0, 0, 7))
}

func (s *Server) tenantDetail(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Query("id"), 10, 64)
	var user model.User
	if err := s.App.DB.Where("id = ? AND deleted_at IS NULL", id).Take(&user).Error; err != nil {
		fail(c, 404, "租户不存在")
		return
	}
	var shops int64
	if err := s.App.DB.Model(&model.Shop{}).Where("user_id = ? AND deleted_at IS NULL", id).Count(&shops).Error; err != nil {
		fail(c, 500, "查询失败")
		return
	}
	var devices []model.UserDevice
	if err := s.App.DB.Where("user_id = ?", id).Order("id DESC").Find(&devices).Error; err != nil {
		fail(c, 500, "设备查询失败")
		return
	}
	enriched, err := s.tenantDistributorInfo([]model.User{user})
	if err != nil {
		fail(c, 500, "用户归属查询失败")
		return
	}
	ok(c, gin.H{"user": enriched[0], "shop_count": shops, "devices": devices})
}
func (s *Server) configs(c *gin.Context) {
	var rows []model.ConfigItem
	if err := s.App.DB.Where("`key` NOT IN ?", []string{service.AIImageConfigKey, "_version." + service.AIImageConfigKey}).Order("id").Find(&rows).Error; err != nil {
		fail(c, 500, "查询失败")
		return
	}
	ok(c, gin.H{"list": rows, "total": len(rows)})
}
func (s *Server) saveConfig(c *gin.Context) {
	var in struct {
		Key             string     `json:"key"`
		Value           model.JSON `json:"value"`
		ExpectedVersion int64      `json:"expected_version"`
		Reason          string     `json:"reason"`
	}
	if c.ShouldBindJSON(&in) != nil || in.Key == "" || len(in.Value) > 100000 || len(in.Reason) == 0 {
		fail(c, 400, "配置键、配置值与修改原因必填")
		return
	}
	admin := c.MustGet("admin").(User)
	audit := Audit{UserID: admin.ID, Action: "config.save", TargetID: in.Key, IP: c.ClientIP(), TraceID: cryptox.Random(16), RequestHash: cryptox.Hash(string(in.Value)), Result: "pending"}
	if err := s.DB.Create(&audit).Error; err != nil {
		fail(c, 500, "审计存储不可用")
		return
	}
	version, err := s.App.AdminUpdateConfig(c.Request.Context(), admin.ID, in.Key, in.Value, in.ExpectedVersion, audit.TraceID)
	if err != nil {
		_ = s.DB.Model(&audit).Update("result", "failed").Error
		fail(c, 409, err.Error())
		return
	}
	if err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&ConfigRevision{Key: in.Key, Version: version, Value: in.Value, AdminID: admin.ID}).Error; err != nil {
			return err
		}
		return tx.Model(&audit).Update("result", "success").Error
	}); err != nil {
		fail(c, 500, "配置已保存，后台审计确认失败，请查业务审计记录")
		return
	}
	ok(c, gin.H{"version": version})
}
func (s *Server) audits(c *gin.Context) {
	page, size := pagination(c)
	q := s.DB.Model(&Audit{})
	if action := c.Query("action"); action != "" {
		q = q.Where("action = ?", action)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, 500, "查询失败")
		return
	}
	var rows []Audit
	if err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		fail(c, 500, "查询失败")
		return
	}
	ok(c, gin.H{"list": rows, "total": total})
}
func (s *Server) approvals(c *gin.Context) {
	page, size := pagination(c)
	var rows []Approval
	var count int64
	q := s.DB.Model(&Approval{})
	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}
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
func (s *Server) requestApproval(c *gin.Context) {
	var in struct {
		Action  string     `json:"action"`
		Payload model.JSON `json:"payload"`
		Reason  string     `json:"reason"`
	}
	if c.ShouldBindJSON(&in) != nil || len(in.Reason) == 0 || len(in.Reason) > 500 || !service.AdminActionAllowed(in.Action) {
		fail(c, 400, "审批操作、载荷或原因无效")
		return
	}
	var payload map[string]any
	if service.Decode(in.Payload, &payload) != nil || service.Uint(payload["user_id"]) == 0 {
		fail(c, 400, "目标租户必填")
		return
	}
	if err := s.App.ValidateAdminAction(c.Request.Context(), in.Action, in.Payload); err != nil {
		fail(c, 400, err.Error())
		return
	}
	if in.Action == "tenant.membership" {
		var plan model.VipPlan
		if err := s.App.DB.Where("code = ? AND status = 1", service.Str(payload["plan_code"])).Take(&plan).Error; err != nil {
			fail(c, 400, "会员套餐不可用")
			return
		}
		payload["plan_snapshot"] = gin.H{"name": plan.Name, "level": plan.Level, "days": plan.Days, "listing_quota": plan.ListingQuota, "device_limit": plan.DeviceLimit}
		in.Payload = model.Encode(payload)
	}
	admin := c.MustGet("admin").(User)
	digest, err := approvalPayloadHash(in.Payload)
	if err != nil {
		fail(c, 400, "审批载荷无效")
		return
	}
	row := Approval{RequesterID: admin.ID, Action: in.Action, Payload: in.Payload, PayloadHash: digest, Reason: in.Reason, Status: "pending", ExpiresAt: time.Now().UTC().Add(24 * time.Hour)}
	if err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return tx.Create(&Audit{UserID: admin.ID, Action: "approval.request", TargetID: fmt.Sprint(row.ID), IP: c.ClientIP(), RequestHash: row.PayloadHash, Result: "pending"}).Error
	}); err != nil {
		fail(c, 500, "创建审批失败")
		return
	}
	ok(c, row)
}
func (s *Server) approve(c *gin.Context) {
	var in struct {
		ID      uint64 `json:"id"`
		Approve bool   `json:"approve"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, 400, "参数错误")
		return
	}
	actor := c.MustGet("admin").(User)
	var row Approval
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := service.Locked(tx).First(&row, in.ID).Error; err != nil {
			return fmt.Errorf("审批不存在")
		}
		if row.RequesterID == actor.ID {
			return fmt.Errorf("申请人不能审批自己的操作")
		}
		if row.Status != "pending" || row.ExpiresAt.Before(time.Now()) {
			return fmt.Errorf("审批已处理或已过期")
		}
		if !validApprovalPayload(row.Payload, row.PayloadHash) {
			return fmt.Errorf("审批载荷校验失败")
		}
		status := "rejected"
		if in.Approve {
			if err := s.App.AdminExecute(c.Request.Context(), fmt.Sprintf("approval:%d", row.ID), row.Action, row.Payload, actor.ID); err != nil {
				return err
			}
			status = "executed"
		}
		if err := tx.Model(&row).Updates(map[string]any{"status": status, "approver_id": actor.ID}).Error; err != nil {
			return err
		}
		return tx.Create(&Audit{UserID: actor.ID, Action: row.Action, TargetID: fmt.Sprint(row.ID), IP: c.ClientIP(), RequestHash: row.PayloadHash, Result: status}).Error
	})
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	ok(c, gin.H{"id": row.ID, "processed": true})
}
