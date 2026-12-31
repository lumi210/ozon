package admin

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/cryptox"
)

func (s *Server) registerDistributors(g *gin.RouterGroup) {
	g.GET("/admin.api.distributor/levels", s.permit("admin:config:write"), s.distributorLevels)
	g.POST("/admin.api.distributor/save_level", s.permit("admin:config:write"), s.saveDistributorLevel)
	g.POST("/admin.api.distributor/delete_level", s.permit("admin:config:write"), s.deleteDistributorLevel)
	g.GET("/admin.api.distributor/lists", s.permit("admin:config:write"), s.distributors)
	g.POST("/admin.api.distributor/save", s.permit("admin:config:write"), s.saveDistributor)
	g.POST("/admin.api.distributor/account", s.permit("admin:config:write"), s.saveDistributorAccount)
	g.POST("/admin.api.tenant/distributor", s.permit("admin:config:write"), s.assignDistributor)
	g.POST("/admin.api.tenant/enter", s.permit("admin:config:write"), s.enterTenant)
	// These endpoints use the authenticated account's binding, never a request ID.
	g.GET("/admin.api.distributor/me", s.distributorInfo)
	g.GET("/admin.api.distributor/users", s.distributorUsers)
}
func validReason(reason string) bool { return strings.TrimSpace(reason) != "" && len(reason) <= 500 }
func validStatus(status int) bool    { return status == 0 || status == 1 }
func (s *Server) distributorLevels(c *gin.Context) {
	rows := []model.DistributorLevel{}
	if s.App.DB.Order("sort,id").Find(&rows).Error != nil {
		fail(c, 500, "等级查询失败")
		return
	}
	ok(c, gin.H{"list": rows, "total": len(rows)})
}
func (s *Server) saveDistributorLevel(c *gin.Context) {
	var in struct {
		model.DistributorLevel
		Reason string
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, 400, "等级格式错误")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 60 || in.DiscountPercent < 1 || in.DiscountPercent > 100 || !validStatus(in.Status) || !validReason(in.Reason) || in.Sort < 0 || in.Sort > 100000 {
		fail(c, 400, "名称、折扣（1～100%）、排序、状态和原因无效")
		return
	}
	err := s.audited(c, "distributor.level.save", fmt.Sprint(in.ID), in, func(tx *gorm.DB) error {
		if in.ID == 0 {
			return tx.Create(&in.DistributorLevel).Error
		}
		var old model.DistributorLevel
		if service.Locked(tx).First(&old, in.ID).Error != nil {
			return fmt.Errorf("等级不存在")
		}
		if in.Status == 0 {
			var count int64
			if err := tx.Model(&model.Distributor{}).Where("level_id = ? AND status = 1", in.ID).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return fmt.Errorf("请先停用或调整该等级下的分销商")
			}
		}
		return tx.Model(&old).Select("name", "discount_percent", "sort", "status").Updates(in.DistributorLevel).Error
	})
	if err != nil {
		fail(c, 409, "保存失败：名称可能重复或 "+err.Error())
		return
	}
	ok(c, in.DistributorLevel)
}
func (s *Server) deleteDistributorLevel(c *gin.Context) {
	var in struct {
		ID     uint64
		Reason string
	}
	if c.ShouldBindJSON(&in) != nil || in.ID == 0 || !validReason(in.Reason) {
		fail(c, 400, "等级和原因必填")
		return
	}
	err := s.audited(c, "distributor.level.delete", fmt.Sprint(in.ID), in, func(tx *gorm.DB) error {
		var old model.DistributorLevel
		if service.Locked(tx).First(&old, in.ID).Error != nil {
			return fmt.Errorf("等级不存在")
		}
		var count int64
		if err := tx.Model(&model.Distributor{}).Where("level_id = ?", in.ID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return fmt.Errorf("该等级仍有分销商使用，请先更换等级")
		}
		return tx.Delete(&old).Error
	})
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	ok(c, nil)
}

type distributorView struct {
	model.Distributor
	LevelName       string `json:"level_name"`
	DiscountPercent int    `json:"discount_percent"`
	UserCount       int64  `json:"user_count"`
	Accounts        []User `json:"accounts" gorm:"-"`
}

func (s *Server) distributorQuery() *gorm.DB {
	return s.App.DB.Table("distributor AS d").Select("d.*, l.name AS level_name, l.discount_percent, (SELECT COUNT(*) FROM distributor_member m JOIN user u ON u.id=m.user_id WHERE m.distributor_id=d.id AND u.deleted_at IS NULL) AS user_count").Joins("LEFT JOIN distributor_level l ON l.id=d.level_id")
}
func (s *Server) distributors(c *gin.Context) {
	page, size := pagination(c)
	q := s.distributorQuery()
	var total int64
	if keyword := c.Query("keyword"); keyword != "" {
		q = q.Where("d.name LIKE ? OR d.code LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if c.Query("status") != "" {
		q = q.Where("d.status = ?", c.Query("status"))
	}
	if q.Count(&total).Error != nil {
		fail(c, 500, "分销商查询失败")
		return
	}
	rows := []distributorView{}
	if q.Order("d.id DESC").Offset((page-1)*size).Limit(size).Scan(&rows).Error != nil {
		fail(c, 500, "分销商查询失败")
		return
	}
	ids := []uint64{}
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	accounts := []User{}
	if len(ids) > 0 && s.DB.Select("id", "username", "distributor_id", "status").Where("distributor_id IN ?", ids).Find(&accounts).Error != nil {
		fail(c, 500, "账号查询失败")
		return
	}
	for i := range rows {
		rows[i].Accounts = []User{}
		for _, account := range accounts {
			if account.DistributorID == rows[i].ID {
				rows[i].Accounts = append(rows[i].Accounts, account)
			}
		}
	}
	ok(c, gin.H{"list": rows, "total": total})
}
func (s *Server) saveDistributor(c *gin.Context) {
	var in struct {
		model.Distributor
		Reason string
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, 400, "分销商格式错误")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Code = strings.TrimSpace(in.Code)
	if in.Name == "" || len(in.Name) > 100 || !regexp.MustCompile(`^[A-Za-z0-9_-]{2,32}$`).MatchString(in.Code) || in.LevelID == 0 || len(in.Contact) > 120 || len(in.Remark) > 500 || !validStatus(in.Status) || !validReason(in.Reason) {
		fail(c, 400, "请检查名称、编码（2～32位字母数字）、等级、状态和原因")
		return
	}
	err := s.audited(c, "distributor.save", fmt.Sprint(in.ID), in, func(tx *gorm.DB) error {
		var level model.DistributorLevel
		if service.Locked(tx).First(&level, in.LevelID).Error != nil || (in.Status == 1 && level.Status != 1) {
			return fmt.Errorf("等级不存在或已停用")
		}
		if in.ID == 0 {
			return tx.Create(&in.Distributor).Error
		}
		var old model.Distributor
		if service.Locked(tx).First(&old, in.ID).Error != nil {
			return fmt.Errorf("分销商不存在")
		}
		return tx.Model(&old).Select("name", "code", "level_id", "contact", "remark", "status").Updates(in.Distributor).Error
	})
	if err != nil {
		fail(c, 409, "保存失败：编码可能重复或 "+err.Error())
		return
	}
	ok(c, in.Distributor)
}
func (s *Server) saveDistributorAccount(c *gin.Context) {
	var in struct {
		ID            uint64
		DistributorID uint64 `json:"distributor_id"`
		Username      string
		Password      string
		Status        int
		Reason        string
	}
	if c.ShouldBindJSON(&in) != nil || !validReason(in.Reason) || in.DistributorID == 0 || !validStatus(in.Status) {
		fail(c, 400, "账号、状态和原因无效")
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if !regexp.MustCompile(`^[A-Za-z0-9_.@-]{3,64}$`).MatchString(in.Username) || (in.ID == 0 && in.Password == "") || (in.Password != "" && (len(in.Password) < 12 || len(in.Password) > 72)) {
		fail(c, 400, "账号须为3～64位字母数字；密码须为12～72字节")
		return
	}
	var d model.Distributor
	if s.App.DB.First(&d, in.DistributorID).Error != nil {
		fail(c, 404, "分销商不存在")
		return
	}
	hash := ""
	if in.Password != "" {
		raw, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			fail(c, 500, "密码处理失败")
			return
		}
		hash = string(raw)
	}
	actor := c.MustGet("admin").(User)
	// Account writes and their audit share the admin DB transaction. Passwords
	// and password hashes never enter the audit payload or the response.
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if in.ID == 0 {
			account := User{Username: in.Username, PasswordHash: hash, DistributorID: in.DistributorID, Status: in.Status, Permissions: model.Encode([]string{})}
			if err := tx.Create(&account).Error; err != nil {
				return fmt.Errorf("账号可能已存在")
			}
			in.ID = account.ID
		} else {
			var account User
			if service.Locked(tx).Where("id = ? AND distributor_id = ?", in.ID, in.DistributorID).Take(&account).Error != nil {
				return fmt.Errorf("分销商账号不存在")
			}
			updates := map[string]any{"username": in.Username, "status": in.Status}
			if hash != "" {
				updates["password_hash"] = hash
				updates["failed_attempts"] = 0
				updates["locked_until"] = nil
			}
			if err := tx.Model(&account).Updates(updates).Error; err != nil {
				return fmt.Errorf("账号可能已存在")
			}
			if err := tx.Model(&Session{}).Where("user_id = ?", account.ID).Update("revoked", true).Error; err != nil {
				return err
			}
		}
		payload := gin.H{"id": in.ID, "distributor_id": in.DistributorID, "username": in.Username, "status": in.Status, "password_reset": hash != "", "reason": in.Reason}
		return tx.Create(&Audit{UserID: actor.ID, Action: "distributor.account.save", TargetID: fmt.Sprint(in.ID), IP: c.ClientIP(), Result: "success", RequestHash: cryptox.Hash(string(model.Encode(payload)))}).Error
	})
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	ok(c, gin.H{"id": in.ID})
}
func (s *Server) assignDistributor(c *gin.Context) {
	var in struct {
		UserID        uint64 `json:"user_id"`
		DistributorID uint64 `json:"distributor_id"`
		Reason        string
	}
	if c.ShouldBindJSON(&in) != nil || in.UserID == 0 || !validReason(in.Reason) {
		fail(c, 400, "用户和原因必填")
		return
	}
	err := s.audited(c, "tenant.distributor", fmt.Sprint(in.UserID), in, func(tx *gorm.DB) error {
		var user model.User
		if service.Locked(tx).Where("id = ? AND deleted_at IS NULL", in.UserID).Take(&user).Error != nil {
			return fmt.Errorf("用户不存在")
		}
		if in.DistributorID == 0 {
			return tx.Where("user_id = ?", in.UserID).Delete(&model.DistributorMember{}).Error
		}
		var d model.Distributor
		if service.Locked(tx).Where("id = ? AND status = 1", in.DistributorID).Take(&d).Error != nil {
			return fmt.Errorf("分销商不存在或已停用")
		}
		member := model.DistributorMember{UserID: in.UserID, DistributorID: in.DistributorID}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoUpdates: clause.AssignmentColumns([]string{"distributor_id", "updated_at"})}).Create(&member).Error
	})
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	ok(c, nil)
}
func (s *Server) distributorInfo(c *gin.Context) {
	actor := c.MustGet("admin").(User)
	if actor.DistributorID == 0 {
		fail(c, 403, "请使用分销商账号登录")
		return
	}
	var row distributorView
	if s.distributorQuery().Where("d.id = ? AND d.status = 1", actor.DistributorID).Take(&row).Error != nil {
		fail(c, 403, "分销商不可用")
		return
	}
	ok(c, row)
}
func (s *Server) distributorUsers(c *gin.Context) {
	actor := c.MustGet("admin").(User)
	if actor.DistributorID == 0 {
		fail(c, 403, "请使用分销商账号登录")
		return
	}
	// Only safe account summary fields are exposed to distributor accounts.
	page, size := pagination(c)
	q := s.App.DB.Model(&model.User{}).Where("deleted_at IS NULL AND id IN (?)", s.App.DB.Model(&model.DistributorMember{}).Select("user_id").Where("distributor_id = ?", actor.DistributorID))
	if keyword := c.Query("keyword"); keyword != "" {
		q = q.Where("mobile LIKE ? OR nickname LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	var count int64
	if q.Count(&count).Error != nil {
		fail(c, 500, "用户查询失败")
		return
	}
	rows := []model.User{}
	if q.Select("id", "mobile", "nickname", "vip_level", "vip_expire_at", "status", "created_at").Order("id DESC").Offset((page-1)*size).Limit(size).Find(&rows).Error != nil {
		fail(c, 500, "用户查询失败")
		return
	}
	list := []gin.H{}
	for _, u := range rows {
		list = append(list, gin.H{"id": u.ID, "mobile": service.Map(service.UserView(u))["mobile"], "nickname": u.Nickname, "vip_level": u.VipLevel, "vip_expire_at": u.VipExpireAt, "status": u.Status, "created_at": u.CreatedAt})
	}
	ok(c, gin.H{"list": list, "total": count})
}
func (s *Server) tenantDistributorInfo(users []model.User) ([]any, error) {
	ids := []uint64{}
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	type membership struct {
		UserID          uint64
		DistributorID   uint64
		DistributorName string
		LevelName       string
		DiscountPercent int
	}
	links := []membership{}
	if len(ids) > 0 {
		err := s.App.DB.Table("distributor_member m").Select("m.user_id,m.distributor_id,d.name AS distributor_name,l.name AS level_name,l.discount_percent").Joins("JOIN distributor d ON d.id=m.distributor_id").Joins("LEFT JOIN distributor_level l ON l.id=d.level_id").Where("m.user_id IN ?", ids).Scan(&links).Error
		if err != nil {
			return nil, err
		}
	}
	byID := map[uint64]membership{}
	for _, link := range links {
		byID[link.UserID] = link
	}
	result := []any{}
	for _, user := range users {
		row := service.Map(user)
		link := byID[user.ID]
		row["distributor_id"] = link.DistributorID
		row["distributor_name"] = link.DistributorName
		row["distributor_level_name"] = link.LevelName
		row["distributor_discount_percent"] = link.DiscountPercent
		result = append(result, row)
	}
	return result, nil
}
func (s *Server) enterTenant(c *gin.Context) {
	var in struct {
		UserID uint64 `json:"user_id"`
	}
	if c.ShouldBindJSON(&in) != nil || in.UserID == 0 {
		fail(c, 400, "用户ID必填")
		return
	}
	raw := cryptox.Random(32)
	ticket := model.AdminViewTicket{AdminID: c.MustGet("admin").(User).ID, UserID: in.UserID, TicketHash: cryptox.Hash(raw), ExpiresAt: time.Now().UTC().Add(time.Minute)}
	err := s.audited(c, "tenant.enter", strconv.FormatUint(in.UserID, 10), in, func(tx *gorm.DB) error {
		var user model.User
		if tx.Where("id = ? AND status = 1 AND deleted_at IS NULL", in.UserID).Take(&user).Error != nil {
			return fmt.Errorf("用户不存在或已冻结")
		}
		return tx.Create(&ticket).Error
	})
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	ok(c, gin.H{"url": strings.TrimRight(s.App.Config.PublicURL, "/") + "/login#admin_view=" + raw})
}
