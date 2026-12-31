package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"strings"

	"gorm.io/gorm"

	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/httpx"
)

func imageTask(kind string) bool { return kind == "image_redraw" || kind == "image_translate" }

func (a *App) ValidateAIImage(input map[string]any) error {
	return a.ValidateAIImageDB(a.DB, input)
}

func (a *App) ValidateAIImageDB(db *gorm.DB, input map[string]any) error {
	if err := validateAIImageInput(input); err != nil {
		return err
	}
	settings, _, err := a.runtimeAIImageOperation(db, Str(input["operation"]))
	if err != nil {
		return err
	}
	if settings.modelFor(Str(input["operation"])) == "" {
		return apperr.Integration("对应的图像模型")
	}
	return validateAIImageOutputModel(Str(input["purpose"]), settings.modelFor(Str(input["operation"])))
}

func validateAIImageOutputModel(purpose, modelName string) error {
	if (purpose == "main_3_4" || purpose == "gallery_complete") && strings.HasPrefix(modelName, "gpt-image-1") {
		return apperr.Bad("当前GPT Image 1模型不支持精确3:4输出，请选择支持自定义尺寸的GPT Image 2或支持3:4的图像模型")
	}
	return nil
}

func validateAIImageInput(input map[string]any) error {
	kind := Str(input["operation"])
	if Str(input["purpose"]) == "gallery_complete" {
		if err := validateImageCompletion(input); err != nil {
			return err
		}
	} else if purpose := Str(input["purpose"]); purpose != "" && (purpose != "main_3_4" || kind != "image_redraw" || (Str(input["to"]) != "" && Str(input["to"]) != "ru")) {
		return apperr.Bad("俄语3:4主图须使用重绘模型，目标语言仅支持俄语")
	}
	if !imageTask(kind) {
		return apperr.Bad("不支持的图片处理方式")
	}
	if len(Str(input["prompt"])) > 2000 {
		return apperr.Bad("图片处理说明最多 2000 字节")
	}
	if kind == "image_translate" && Str(input["to"]) != "ru" && Str(input["to"]) != "en" {
		return apperr.Bad("图片翻译仅支持俄语或英语")
	}
	if kind == "image_redraw" && Str(input["to"]) != "" && Str(input["to"]) != "ru" && Str(input["to"]) != "en" {
		return apperr.Bad("重绘文字仅支持俄语或英语")
	}
	source := Str(input["image"])
	if source == "" || len(source) > 2000 {
		return apperr.Bad("请提供有效商品图片")
	}
	if regexp.MustCompile(`^[0-9]+/(?:upload|watermark)/[a-zA-Z0-9/_-]+\.(?:png|jpg|jpeg|webp)$`).MatchString(source) {
		return nil
	}
	if err := httpx.ValidateURL(source); err != nil {
		return apperr.Bad("商品图片须为可访问的公网链接")
	}
	return nil
}

// GenerateImage preserves the original and stores a separate, tenant-owned result.
func (a *App) GenerateImage(ctx context.Context, user uint64, input map[string]any) (any, error) {
	settings, apiKey, err := a.runtimeAIImageOperation(a.DB.WithContext(ctx), Str(input["operation"]))
	if err != nil {
		return nil, err
	}
	if err := validateAIImageInput(input); err != nil {
		return nil, err
	}
	imageModel := settings.modelFor(Str(input["operation"]))
	if imageModel == "" {
		return nil, apperr.Integration("对应的图像模型")
	}
	if err = validateAIImageOutputModel(Str(input["purpose"]), imageModel); err != nil {
		return nil, err
	}
	sourcePath, err := a.ListingImageSource(user, Str(input["image"]))
	if err != nil {
		return nil, err
	}
	original, err := a.ReadImage(ctx, user, sourcePath)
	if err != nil {
		return nil, err
	}
	if Str(input["purpose"]) == "gallery_complete" {
		original, err = a.imageCompletionReferences(ctx, user, input, original)
		if err != nil {
			return nil, err
		}
	}
	var source bytes.Buffer
	if err = png.Encode(&source, original); err != nil {
		return nil, err
	}
	if source.Len() > 10<<20 {
		return nil, apperr.Bad("转换后的原图超过10MB")
	}
	prompt := "Create a clean ecommerce product photograph from the supplied image. Preserve the exact product, materials, dimensions, color, branding, quantity and shape. Improve background and lighting only. Do not invent features or add advertising text."
	if Str(input["operation"]) == "image_translate" {
		language := map[string]string{"ru": "Russian", "en": "English"}[Str(input["to"])]
		prompt = "Translate the existing descriptive product text in this image into " + language + ". Keep product appearance, all numerical measurements, model identifiers and brand logos unchanged. Preserve layout and readable typography. Do not invent facts or add new claims."
	}
	if Str(input["operation"]) == "image_redraw" && Str(input["to"]) != "" {
		language := map[string]string{"ru": "Russian", "en": "English"}[Str(input["to"])]
		prompt = "Create a polished ecommerce main image from the supplied product photograph. Preserve the exact product, materials, dimensions, color, branding, quantity and shape. Improve background and lighting. Translate any existing descriptive text into " + language + " with readable typography; preserve all numbers, model identifiers and brand logos. Do not invent claims or features."
	}
	if extra := strings.TrimSpace(Str(input["prompt"])); extra != "" {
		prompt += "\nAdditional user direction: " + extra
	}
	aspect := ""
	if Str(input["purpose"]) == "gallery_complete" {
		prompt = imageCompletionPrompt(input)
		aspect = "3:4"
	}
	if Str(input["purpose"]) == "main_3_4" {
		aspect = "3:4"
		if Str(input["to"]) == "ru" {
			prompt = "Translate all existing non-Russian descriptive product text, including Chinese and English, into clear, legible Russian and recompose this complete ecommerce main image into a seamless edge-to-edge portrait 3:4 design in one pass. Keep existing Russian text in Russian. Reflow the product and every existing text and graphic block naturally to fill the canvas. Preserve all original meaning, measurements, numbers, model identifiers, brand names, logos and factual claims; add no new claims or features. Preserve exact product identity, geometry, proportions, colors, materials, quantity and parts. Keep all words legible and fully inside the image. Do not crop or cut off the product or text, stretch or distort the product, put the original into a framed inset, add padding/borders/letterboxing/blank bands or leave existing descriptive text untranslated. Output a true 3:4 full-bleed Russian main image."
		} else {
			prompt = "Recompose this complete ecommerce main image into a seamless edge-to-edge portrait 3:4 design. Reflow the existing product, text and graphical blocks naturally to fill the entire canvas. Preserve EVERY existing word, character, number, language, logo and claim verbatim, legibly and fully inside the image. Preserve the exact product identity, geometry, proportions, color, materials, quantity and parts. You may reposition elements and extend the existing scene/background naturally. Do not crop or cut off any product or text, stretch or distort the product, shrink the entire original into a framed inset, add padding/borders/letterboxing/solid blank bands, translate text, invent features or add claims. Output a true 3:4 full-bleed image."
		}
	}
	req, protocol, err := imageEditRequestAspect(ctx, settings, apiKey, Str(input["operation"]), imageModel, prompt, source.Bytes(), aspect)
	if err != nil {
		return nil, err
	}
	response, err := a.imageProviderClient(settings).Do(req)
	if err != nil {
		return nil, apperr.New(502, "AI_IMAGE_UNAVAILABLE", "GPT 图像服务连接失败，请稍后重试")
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return nil, aiProviderError(response, "GPT 图像服务")
	}
	b64, outputURL, err := decodeImageResponse(response.Body, protocol)
	if err != nil {
		return nil, err
	}
	content, err := base64.StdEncoding.DecodeString(b64)
	if b64 == "" && outputURL != "" {
		if httpx.ValidateURL(outputURL) != nil {
			return nil, apperr.Bad("服务商返回了无效图片地址")
		}
		downloadReq, e := http.NewRequestWithContext(ctx, "GET", outputURL, nil)
		if e != nil {
			return nil, apperr.Bad("服务商返回了无效图片地址")
		}
		download, e := httpx.SafeClient().Do(downloadReq)
		if e != nil {
			return nil, apperr.New(502, "AI_IMAGE_DOWNLOAD", "生成图片下载失败")
		}
		defer download.Body.Close()
		if download.StatusCode != 200 {
			return nil, apperr.New(502, "AI_IMAGE_DOWNLOAD", "生成图片暂不可下载")
		}
		content, err = io.ReadAll(io.LimitReader(download.Body, (10<<20)+1))
	}
	if err != nil || len(content) > 10<<20 {
		return nil, apperr.New(502, "AI_IMAGE_INVALID", "返回图片无效或超过10MB")
	}
	conf, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil || conf.Width < 1 || conf.Height < 1 || int64(conf.Width)*int64(conf.Height) > 40000000 {
		return nil, apperr.New(502, "AI_IMAGE_INVALID", "返回图片内容无效")
	}
	decoded, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, apperr.New(502, "AI_IMAGE_INVALID", "无法解码返回图片")
	}
	if aspect == "3:4" {
		if conf.Width*4 != conf.Height*3 {
			return nil, apperr.New(502, "AI_IMAGE_RATIO", "模型未返回3:4图片，本次处理失败并退费；请管理员选择支持3:4输出的重绘模型")
		}
		// Exact aspect ratio: uniform resampling only; no crop or padding.
		decoded, err = RenderListingImage(decoded, ListingImageEdit{Ratio: "3:4"})
		if err != nil {
			return nil, err
		}
		conf.Width, conf.Height = 900, 1200
	}
	var normalized bytes.Buffer
	if err = png.Encode(&normalized, decoded); err != nil {
		return nil, err
	}
	if normalized.Len() > 10<<20 {
		return nil, apperr.Bad("处理后图片超过10MB")
	}
	key, err := a.StoreFile(user, "upload", normalized.Bytes(), ".png")
	if err != nil {
		return nil, err
	}
	media := model.MediaRecord{UserID: user, Type: "image", Source: "upload", URL: key, MetaJSON: model.Encode(map[string]any{"provider": protocol, "model": imageModel, "operation": input["operation"], "purpose": input["purpose"], "width": conf.Width, "height": conf.Height})}
	if err = a.DB.WithContext(ctx).Create(&media).Error; err != nil {
		return nil, err
	}
	return map[string]any{"path": key, "media_id": media.ID, "model": imageModel, "width": conf.Width, "height": conf.Height}, nil
}

func (a *App) AIImageCapabilities() map[string]any {
	return a.AIImageCapabilitiesDB(a.DB)
}
func (a *App) AIImageCapabilitiesDB(db *gorm.DB) map[string]any {
	s, _, err := a.runtimeAIImageOperation(db, "image_redraw")
	_, _, translateErr := a.runtimeAIImageOperation(db, "image_translate")
	_, _, productModel, productErr := a.refineProvider(db)
	return map[string]any{"configured": (err == nil && s.RedrawModel != "") || (translateErr == nil && s.TranslateModel != ""), "operations": map[string]bool{"image_redraw": err == nil && s.RedrawModel != "", "image_translate": translateErr == nil && s.TranslateModel != ""}, "product_configured": productErr == nil, "product_model": productModel, "model": s.RedrawModel, "models": map[string]string{"image_redraw": s.RedrawModel, "image_translate": s.TranslateModel}, "label": "GPT 图像服务", "max_batch": 20}
}

func (a *App) AIRefineResults(user uint64, taskID string) (any, error) {
	return a.AIRefineResultsDB(a.DB, user, taskID)
}
func (a *App) AIRefineResultsDB(db *gorm.DB, user uint64, taskID string) (any, error) {
	status, err := a.TaskStatus(db, user, taskID)
	if err != nil {
		return nil, err
	}
	var records []model.AiTask
	if err = db.Where("user_id = ? AND task_id = ?", user, taskID).Order("id ASC").Find(&records).Error; err != nil {
		return nil, err
	}
	rows := []any{}
	for _, record := range records {
		var input, output map[string]any
		_ = Decode(record.InputJSON, &input)
		_ = Decode(record.OutputJSON, &output)
		if output == nil {
			output = map[string]any{}
		}
		if path := Str(output["path"]); path != "" {
			output["url"] = a.ListingMediaURL(user, path)
			delete(output, "path")
		}
		rows = append(rows, map[string]any{"id": record.ID, "key": input["key"], "operation": record.Type, "status": record.Status, "fee": record.Fee, "error": record.FailReason, "output": output})
	}
	return map[string]any{"task": status, "results": rows}, nil
}
