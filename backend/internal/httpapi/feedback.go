package httpapi

import (
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func submitFeedback(_ *gin.Context, db *gorm.DB, _ service.Principal, in Params) (any, error) {
	content, ok := in["content"].(string)
	content = strings.TrimSpace(content)
	if !ok || content == "" || utf8.RuneCountInString(content) > 1000 {
		return nil, apperr.Bad("请填写 1 至 1000 字的意见或建议")
	}
	contact, ok := in["contact"].(string)
	contact = strings.TrimSpace(contact)
	if (!ok && in["contact"] != nil) || utf8.RuneCountInString(contact) > 120 || strings.ContainsAny(contact, "\r\n") {
		return nil, apperr.Bad("联系方式请填写在一行内，最多 120 字")
	}
	feedback := model.PortalFeedback{Content: content, Contact: contact}
	if err := db.Create(&feedback).Error; err != nil {
		return nil, err
	}
	return gin.H{"submitted": true}, nil
}
