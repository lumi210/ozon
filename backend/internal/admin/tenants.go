package admin

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) createTenant(c *gin.Context) {
	var in struct {
		Mobile   string `json:"mobile"`
		Password string `json:"password"`
		Nickname string `json:"nickname"`
		Email    string `json:"email"`
		Reason   string `json:"reason"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, 400, "用户信息格式无效")
		return
	}
	in.Mobile, in.Nickname = strings.TrimSpace(in.Mobile), strings.TrimSpace(in.Nickname)
	in.Email, in.Reason = strings.TrimSpace(in.Email), strings.TrimSpace(in.Reason)
	if !regexp.MustCompile(`^\+?[0-9]{8,20}$`).MatchString(in.Mobile) || len(in.Mobile) > 20 || !service.PasswordValid(in.Password) {
		fail(c, 400, "手机号格式错误，或密码长度不在 8～72 字节之间")
		return
	}
	if len(in.Nickname) > 60 || len(in.Email) > 120 || in.Reason == "" || len(in.Reason) > 500 {
		fail(c, 400, "昵称最多60字节，邮箱最多120字节，操作原因必填且最多500字节")
		return
	}
	if in.Email != "" {
		address, err := mail.ParseAddress(in.Email)
		if err != nil || address.Address != in.Email {
			fail(c, 400, "邮箱格式无效")
			return
		}
	}
	// Exclude credentials from both the audit payload and its digest.
	payload := gin.H{"mobile": in.Mobile, "nickname": in.Nickname, "email": in.Email, "reason": in.Reason}
	var user *model.User
	err := s.audited(c, "tenant.create", in.Mobile, payload, func(tx *gorm.DB) error {
		var err error
		user, err = s.App.CreateUser(tx, in.Mobile, in.Password, in.Nickname)
		if err != nil {
			return err
		}
		if in.Email != "" {
			if err := tx.Model(user).Update("email", in.Email).Error; err != nil {
				return err
			}
			user.Email = in.Email
		}
		return nil
	})
	if err != nil {
		var appError *apperr.Error
		if errors.As(err, &appError) {
			fail(c, appError.Status, appError.Message)
		} else {
			fail(c, 500, "创建用户未能确认完成，请刷新列表核对后再重试")
		}
		return
	}
	ok(c, user)
}
