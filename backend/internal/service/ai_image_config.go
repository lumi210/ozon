package service

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"unicode"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/httpx"
)

const AIImageConfigKey = "ai_image_service"
const aiImageKeyAAD = "config:ai_image_service:api_key"
const aiTranslateKeyAAD = "config:ai_image_service:translate_api_key"

// Credentials stay encrypted in the shared business DB so API and workers see
// the same settings. This type must never be serialized into an HTTP response.
type aiImageSettings struct {
	adminConfigured      bool
	Enabled              bool   `json:"enabled"`
	BaseURL              string `json:"base_url"`
	Model                string `json:"model"`
	RedrawModel          string `json:"redraw_model"`
	TranslateModel       string `json:"translate_model"`
	RedrawProtocol       string `json:"redraw_protocol"`
	TranslateProtocol    string `json:"translate_protocol"`
	TranslateIndependent bool   `json:"translate_independent"`
	TranslateBaseURL     string `json:"translate_base_url"`
	TranslateKeyCipher   []byte `json:"translate_key_cipher"`
	ProductModel         string `json:"product_model"`
	ProductFee           *int64 `json:"product_fee"`
	KeyCipher            []byte `json:"key_cipher"`
	RedrawFee            *int64 `json:"image_redraw_fee"`
	TranslateFee         *int64 `json:"image_translate_fee"`
}

type AIImageSettingsInput struct {
	Enabled           bool    `json:"enabled"`
	BaseURL           string  `json:"base_url"`
	Model             string  `json:"model"`
	RedrawModel       string  `json:"redraw_model"`
	TranslateModel    string  `json:"translate_model"`
	RedrawProtocol    *string `json:"redraw_protocol"`
	TranslateProtocol *string `json:"translate_protocol"`
	TranslateBaseURL  *string `json:"translate_base_url"`
	TranslateAPIKey   string  `json:"translate_api_key"`
	ClearTranslateKey bool    `json:"clear_translate_key"`
	ProductModel      string  `json:"product_model"`
	ProductFee        *int64  `json:"product_fee"`
	APIKey            string  `json:"api_key"`
	ClearKey          bool    `json:"clear_key"`
	RedrawFee         *int64  `json:"image_redraw_fee"`
	TranslateFee      *int64  `json:"image_translate_fee"`
	ExpectedVersion   int64   `json:"expected_version"`
	Reason            string  `json:"reason"`
}

func (a *App) loadAIImageSettings(db *gorm.DB) (aiImageSettings, bool, error) {
	s := aiImageSettings{Enabled: a.Config.AIImageKey != "", BaseURL: a.Config.AIImageURL, Model: a.Config.AIImageModel}
	if s.BaseURL == "" {
		s.BaseURL = "https://api.openai.com/v1"
	}
	if s.Model == "" {
		s.Model = "gpt-image-2.5-sunburst"
	}
	s.RedrawModel, s.TranslateModel = a.Config.AIImageRedrawModel, a.Config.AIImageTranslateModel
	s.inheritLegacyModel()
	var row model.ConfigItem
	err := db.Where(map[string]any{"key": AIImageConfigKey}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s, false, nil
	}
	if err != nil {
		return s, false, err
	}
	s = aiImageSettings{}
	if json.Unmarshal(row.Value, &s) != nil {
		return s, true, apperr.Integration("GPT 图像配置")
	}
	s.inheritLegacyModel()
	s.adminConfigured = true
	return s, true, nil
}

// Old single-model settings remain usable until the administrator chooses the
// two models. New settings always persist both fields explicitly.
func (s *aiImageSettings) inheritLegacyModel() {
	if s.RedrawModel == "" {
		s.RedrawModel = s.Model
	}
	if s.TranslateModel == "" {
		s.TranslateModel = s.Model
	}
}

func (s aiImageSettings) modelFor(operation string) string {
	switch operation {
	case "image_redraw":
		return s.RedrawModel
	case "image_translate":
		return s.TranslateModel
	default:
		return ""
	}
}

func (a *App) aiImageCredential(s aiImageSettings, saved bool) (string, error) {
	if !saved {
		return a.Config.AIImageKey, nil
	}
	if len(s.KeyCipher) == 0 {
		return "", nil
	}
	key, err := a.Vault.Decrypt(s.KeyCipher, aiImageKeyAAD)
	if err != nil {
		return "", apperr.Integration("GPT 图像密钥，请在后台重新设置")
	}
	return key, nil
}

func (a *App) runtimeAIImageSettings(db *gorm.DB) (aiImageSettings, string, error) {
	return a.runtimeAIImageOperation(db, "image_redraw")
}

func (a *App) runtimeAIImageOperation(db *gorm.DB, operation string) (aiImageSettings, string, error) {
	s, saved, err := a.loadAIImageSettings(db)
	if err != nil {
		return s, "", err
	}
	if !s.Enabled {
		return s, "", apperr.Integration("GPT 图像服务（已停用）")
	}
	return a.resolveAIImageOperation(s, saved, operation)
}
func (a *App) resolveAIImageOperation(s aiImageSettings, saved bool, operation string) (aiImageSettings, string, error) {
	var err error
	key := ""
	if operation == "image_translate" && s.TranslateIndependent {
		s.BaseURL = s.TranslateBaseURL
		if len(s.TranslateKeyCipher) > 0 {
			key, err = a.Vault.Decrypt(s.TranslateKeyCipher, aiTranslateKeyAAD)
			if err != nil {
				return s, "", apperr.Integration("图片翻译密钥，请在后台重新设置")
			}
		}
	} else {
		key, err = a.aiImageCredential(s, saved)
	}
	if err != nil {
		return s, "", err
	}
	if key == "" || s.BaseURL == "" {
		return s, "", apperr.Integration("GPT 图像服务")
	}
	return s, key, nil
}

// AdminAIImageSettings returns no plaintext key or ciphertext.
func (a *App) AdminAIImageSettings(db *gorm.DB) (map[string]any, error) {
	s, saved, err := a.loadAIImageSettings(db)
	if err != nil {
		return nil, err
	}
	var marker model.ConfigItem
	version := int64(0)
	if err = db.Where(map[string]any{"key": "_version." + AIImageConfigKey}).Take(&marker).Error; err == nil {
		if json.Unmarshal(marker.Value, &version) != nil {
			return nil, apperr.Integration("GPT 图像配置版本")
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	keySet := len(s.KeyCipher) > 0 || (!saved && a.Config.AIImageKey != "")
	translateURL, translateKeySet := s.TranslateBaseURL, len(s.TranslateKeyCipher) > 0
	if !s.TranslateIndependent {
		translateURL, translateKeySet = s.BaseURL, keySet
	}
	fees, _ := a.AIFees(db)
	var redraw, translate any
	if n, ok := fees["image_redraw"]; ok {
		redraw = n
	}
	if n, ok := fees["image_translate"]; ok {
		translate = n
	}
	source := "default"
	if saved {
		source = "admin"
	} else if keySet {
		source = "environment"
	}
	return map[string]any{"enabled": s.Enabled, "base_url": s.BaseURL, "model": s.RedrawModel, "redraw_model": s.RedrawModel, "translate_model": s.TranslateModel, "translate_base_url": translateURL, "translate_key_set": translateKeySet, "translate_inherited": !s.TranslateIndependent, "redraw_protocol": protocolDefault(s.RedrawProtocol), "translate_protocol": protocolDefault(s.TranslateProtocol), "product_model": s.ProductModel, "product_fee": s.ProductFee, "key_set": keySet, "configured": s.Enabled && keySet && s.RedrawModel != "" && translateKeySet && s.TranslateModel != "", "image_redraw_fee": redraw, "image_translate_fee": translate, "version": version, "source": source}, nil
}

func protocolDefault(p string) string {
	if p == "" {
		return "auto"
	}
	return p
}
func imageServiceURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && len(raw) <= 500 && u.Scheme == "https" && u.RawQuery == "" && u.Fragment == "" && httpx.ValidateURL(raw) == nil
}

// SaveAIImageSettings must run inside the caller's audited transaction.
func (a *App) SaveAIImageSettings(tx *gorm.DB, in AIImageSettingsInput) (int64, error) {
	in.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	in.Model, in.APIKey = strings.TrimSpace(in.Model), strings.TrimSpace(in.APIKey)
	in.RedrawModel, in.TranslateModel = strings.TrimSpace(in.RedrawModel), strings.TrimSpace(in.TranslateModel)
	legacyInput := in.RedrawModel == "" && in.TranslateModel == "" && in.Model != ""
	if legacyInput {
		in.RedrawModel, in.TranslateModel = in.Model, in.Model
	}
	if !imageServiceURL(in.BaseURL) {
		return 0, apperr.Bad("服务地址须为不含账号、查询参数的 HTTPS 公网 API 根地址")
	}
	for _, entry := range []struct{ label, value string }{{"主图重绘", in.RedrawModel}, {"图片翻译", in.TranslateModel}} {
		if entry.value == "" || len(entry.value) > 120 || strings.IndexFunc(entry.value, unicode.IsSpace) >= 0 {
			return 0, apperr.Bad("请填写有效的" + entry.label + "模型名称（最多120字节，不含空白）")
		}
	}
	if len(in.APIKey) > 4096 || strings.IndexFunc(in.APIKey, unicode.IsSpace) >= 0 || (in.ClearKey && in.APIKey != "") {
		return 0, apperr.Bad("密钥格式无效，清除和替换密钥不能同时进行")
	}
	in.TranslateAPIKey = strings.TrimSpace(in.TranslateAPIKey)
	if len(in.TranslateAPIKey) > 4096 || strings.IndexFunc(in.TranslateAPIKey, unicode.IsSpace) >= 0 || (in.ClearTranslateKey && in.TranslateAPIKey != "") {
		return 0, apperr.Bad("图片翻译密钥格式无效")
	}
	if in.TranslateBaseURL != nil {
		v := strings.TrimRight(strings.TrimSpace(*in.TranslateBaseURL), "/")
		in.TranslateBaseURL = &v
		if !imageServiceURL(v) {
			return 0, apperr.Bad("图片翻译 URL 须为有效 HTTPS 公网 API 根地址")
		}
	}
	for _, p := range []*string{in.RedrawProtocol, in.TranslateProtocol} {
		if p != nil && !contains([]string{"auto", "openai_json", "openai_multipart", "gemini", "grok_json"}, *p) {
			return 0, apperr.Bad("不支持的图片接口协议")
		}
	}
	for _, fee := range []*int64{in.RedrawFee, in.TranslateFee} {
		if fee == nil || *fee < 0 || *fee > 1000000 {
			return 0, apperr.Bad("请填写0～1000000的整数图片费率")
		}
	}
	marker := model.ConfigItem{Key: "_version." + AIImageConfigKey, Value: model.Encode(0)}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&marker).Error; err != nil {
		return 0, err
	}
	if err := Locked(tx).Where(map[string]any{"key": marker.Key}).Take(&marker).Error; err != nil {
		return 0, err
	}
	var version int64
	if json.Unmarshal(marker.Value, &version) != nil {
		return 0, apperr.Integration("GPT 图像配置版本")
	}
	if version != in.ExpectedVersion {
		return 0, apperr.Conflict("配置已被修改，请刷新后重试")
	}
	previous, saved, err := a.loadAIImageSettings(tx)
	if err != nil {
		return 0, err
	}
	if legacyInput && previous.RedrawModel != previous.TranslateModel {
		return 0, apperr.Conflict("当前已配置独立模型，请刷新后台页面后分别修改")
	}
	if in.ProductModel == "" {
		in.ProductModel = previous.ProductModel
	}
	if in.ProductFee == nil {
		in.ProductFee = previous.ProductFee
	}
	if in.ProductFee != nil && (*in.ProductFee < 0 || *in.ProductFee > 1000000) {
		return 0, apperr.Bad("商品资料费率须为0～1000000的整数")
	}
	in.ProductModel = strings.TrimSpace(in.ProductModel)
	if in.ProductFee != nil && in.ProductModel == "" && a.Config.AIKey == "" {
		return 0, apperr.Bad("已设置商品资料费率，请同时填写支持Chat Completions的商品资料文本模型")
	}
	if in.ProductModel != "" && in.ProductFee == nil {
		return 0, apperr.Bad("请设置商品资料补全费率")
	}
	if len(in.ProductModel) > 120 || strings.IndexFunc(in.ProductModel, unicode.IsSpace) >= 0 {
		return 0, apperr.Bad("商品资料模型名称无效")
	}
	next := aiImageSettings{Enabled: in.Enabled, BaseURL: in.BaseURL, Model: in.RedrawModel, RedrawModel: in.RedrawModel, TranslateModel: in.TranslateModel, RedrawFee: in.RedrawFee, TranslateFee: in.TranslateFee}
	next.ProductModel, next.ProductFee = in.ProductModel, in.ProductFee
	next.RedrawProtocol, next.TranslateProtocol = previous.RedrawProtocol, previous.TranslateProtocol
	if in.RedrawProtocol != nil {
		next.RedrawProtocol = *in.RedrawProtocol
	}
	if in.TranslateProtocol != nil {
		next.TranslateProtocol = *in.TranslateProtocol
	}
	next.TranslateIndependent, next.TranslateBaseURL, next.TranslateKeyCipher = previous.TranslateIndependent, previous.TranslateBaseURL, previous.TranslateKeyCipher
	if in.TranslateBaseURL != nil {
		next.TranslateIndependent = true
		next.TranslateBaseURL = *in.TranslateBaseURL
	}
	if in.TranslateAPIKey != "" || in.ClearTranslateKey {
		next.TranslateIndependent = true
		if next.TranslateBaseURL == "" {
			next.TranslateBaseURL = in.BaseURL
		}
	}
	if in.ClearTranslateKey {
		next.TranslateKeyCipher = nil
	} else if in.TranslateAPIKey != "" {
		next.TranslateKeyCipher, err = a.Vault.Encrypt(in.TranslateAPIKey, aiTranslateKeyAAD)
		if err != nil {
			return 0, apperr.Integration("图片翻译密钥加密")
		}
	} else if next.TranslateIndependent && !previous.TranslateIndependent && next.TranslateBaseURL == previous.BaseURL {
		legacyKey, e := a.aiImageCredential(previous, saved)
		if e != nil {
			return 0, e
		}
		if legacyKey != "" {
			next.TranslateKeyCipher, err = a.Vault.Encrypt(legacyKey, aiTranslateKeyAAD)
			if err != nil {
				return 0, err
			}
		}
	}
	if !in.ClearKey {
		next.KeyCipher = previous.KeyCipher
		key := in.APIKey
		if key == "" && !saved {
			key = a.Config.AIImageKey
		}
		if key != "" {
			next.KeyCipher, err = a.Vault.Encrypt(key, aiImageKeyAAD)
			if err != nil {
				return 0, apperr.Integration("图像密钥加密")
			}
		}
	}
	if next.Enabled && len(next.KeyCipher) == 0 {
		return 0, apperr.Bad("启用图像服务前请设置 API 密钥")
	}
	if next.Enabled && next.TranslateIndependent && len(next.TranslateKeyCipher) == 0 {
		return 0, apperr.Bad("请填写图片翻译 API Key，清除密钥时须先停用服务")
	}
	row := model.ConfigItem{Key: AIImageConfigKey, Value: model.Encode(next)}
	if err = tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"})}).Create(&row).Error; err != nil {
		return 0, err
	}
	version++
	err = tx.Model(&marker).Update("value", model.Encode(version)).Error
	return version, err
}
