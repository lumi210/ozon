package admin

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) aiImageSettings(c *gin.Context) {
	var result map[string]any
	err := s.App.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) (err error) {
		result, err = s.App.AdminAIImageSettings(tx)
		return
	})
	if err != nil {
		fail(c, 500, "图像服务配置读取失败")
		return
	}
	ok(c, result)
}
func (s *Server) aiImageModels(c *gin.Context) {
	result, err := s.App.AdminAIImageModels(c.Request.Context(), s.App.DB.WithContext(c.Request.Context()), c.Query("operation"))
	if err != nil {
		var e *apperr.Error
		if errors.As(err, &e) {
			fail(c, e.Status, e.Message)
		} else {
			fail(c, 502, "可用模型读取失败")
		}
		return
	}
	ok(c, result)
}

func (s *Server) saveAIImageSettings(c *gin.Context) {
	var in service.AIImageSettingsInput
	if c.ShouldBindJSON(&in) != nil || strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 500 {
		fail(c, 400, "请检查配置格式并填写修改原因（最多500字节）")
		return
	}
	var version int64
	// Audit metadata contains no secret, ciphertext or copy of the input body.
	metadata := gin.H{"enabled": in.Enabled, "base_url": in.BaseURL, "model": in.Model, "redraw_model": in.RedrawModel, "translate_model": in.TranslateModel, "key_changed": strings.TrimSpace(in.APIKey) != "" || in.ClearKey, "clear_key": in.ClearKey, "image_redraw_fee": in.RedrawFee, "image_translate_fee": in.TranslateFee, "expected_version": in.ExpectedVersion}
	metadata["product_model"], metadata["product_fee"] = in.ProductModel, in.ProductFee
	metadata["translate_base_url"], metadata["translate_key_changed"], metadata["redraw_protocol"], metadata["translate_protocol"] = in.TranslateBaseURL, in.TranslateAPIKey != "" || in.ClearTranslateKey, in.RedrawProtocol, in.TranslateProtocol
	err := s.audited(c, "ai.image.config.save", service.AIImageConfigKey, metadata, func(tx *gorm.DB) (err error) {
		version, err = s.App.SaveAIImageSettings(tx, in)
		return
	})
	if err != nil {
		var appErr *apperr.Error
		if errors.As(err, &appErr) {
			fail(c, appErr.Status, appErr.Message)
		} else {
			fail(c, 500, "图像服务配置保存失败，请刷新核对后重试")
		}
		return
	}
	ok(c, gin.H{"version": version})
}
