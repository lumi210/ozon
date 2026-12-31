package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
)

func imageAPIBase(base string) string {
	base = strings.TrimRight(base, "/")
	u, e := url.Parse(base)
	if e == nil && (u.Path == "" || u.Path == "/") {
		return base + "/v1"
	}
	return base
}
func imageProtocol(s aiImageSettings, operation, modelName string) string {
	p := s.RedrawProtocol
	if operation == "image_translate" {
		p = s.TranslateProtocol
	}
	if p != "" && p != "auto" {
		return p
	}
	if strings.HasPrefix(modelName, "gemini-") {
		return "gemini"
	}
	if strings.HasPrefix(modelName, "grok-imagine-") {
		return "grok_json"
	}
	u, _ := url.Parse(s.BaseURL)
	if u != nil && strings.EqualFold(u.Hostname(), "big-model.smart-agi.com") {
		return "openai_json"
	}
	return "openai_multipart"
}
func imageEditRequest(ctx context.Context, s aiImageSettings, key, operation, modelName, prompt string, source []byte) (*http.Request, string, error) {
	return imageEditRequestAspect(ctx, s, key, operation, modelName, prompt, source, "")
}
func imageEditRequestAspect(ctx context.Context, s aiImageSettings, key, operation, modelName, prompt string, source []byte, aspect string) (*http.Request, string, error) {
	if aspect != "" && aspect != "3:4" {
		return nil, "", apperr.Bad("不支持的生成比例")
	}
	size, ratio := "1024x1024", "1:1"
	if aspect == "3:4" {
		size, ratio = "768x1024", "3:4"
	}
	protocol := imageProtocol(s, operation, modelName)
	endpoint := imageAPIBase(s.BaseURL) + "/images/edits"
	var body bytes.Buffer
	contentType := "application/json"
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(source)
	switch protocol {
	case "openai_json":
		body.Write(model.Encode(map[string]any{"model": modelName, "prompt": prompt, "n": 1, "size": size, "images": []any{map[string]string{"image_url": dataURL}}}))
	case "grok_json":
		payload := map[string]any{"model": modelName, "prompt": prompt, "n": 1, "resolution": "1k", "response_format": "b64_json", "image": map[string]string{"type": "image_url", "url": dataURL}}
		if aspect != "" {
			payload["aspect_ratio"] = aspect
		}
		body.Write(model.Encode(payload))
	case "gemini":
		root := strings.TrimSuffix(strings.TrimSuffix(strings.TrimRight(s.BaseURL, "/"), "/v1"), "/v1beta")
		endpoint = root + "/v1beta/models/" + url.PathEscape(modelName) + ":generateContent"
		config := map[string]any{"responseModalities": []string{"TEXT", "IMAGE"}}
		if strings.HasPrefix(modelName, "gemini-3") || aspect != "" {
			config["imageConfig"] = map[string]string{"imageSize": "1K", "aspectRatio": ratio}
		}
		body.Write(model.Encode(map[string]any{"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"inlineData": map[string]string{"mimeType": "image/png", "data": base64.StdEncoding.EncodeToString(source)}}, map[string]string{"text": prompt}}}}, "generationConfig": config}))
	case "openai_multipart":
		writer := multipart.NewWriter(&body)
		for k, v := range map[string]string{"model": modelName, "prompt": prompt, "n": "1", "size": size} {
			if e := writer.WriteField(k, v); e != nil {
				return nil, protocol, e
			}
		}
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", `form-data; name="image[]"; filename="product.png"`)
		header.Set("Content-Type", "image/png")
		part, e := writer.CreatePart(header)
		if e != nil {
			return nil, protocol, e
		}
		if _, e = part.Write(source); e != nil {
			return nil, protocol, e
		}
		if e = writer.Close(); e != nil {
			return nil, protocol, e
		}
		contentType = writer.FormDataContentType()
	default:
		return nil, protocol, apperr.Bad("不支持的图片接口协议")
	}
	req, e := http.NewRequestWithContext(ctx, "POST", endpoint, &body)
	if e != nil {
		return nil, protocol, apperr.Bad("图像服务URL无效")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", contentType)
	if protocol == "gemini" {
		req.Header.Del("Authorization")
		req.Header.Set("x-goog-api-key", key)
	}
	return req, protocol, nil
}

func decodeImageResponse(body io.Reader, protocol string) (string, string, error) {
	var result struct {
		Data []struct {
			Base64 string `json:"b64_json"`
			URL    string `json:"url"`
		}
		Candidates []struct {
			Content struct {
				Parts []struct {
					Inline struct {
						Data string
						Mime string `json:"mimeType"`
					} `json:"inlineData"`
				}
			}
		}
	}
	if json.NewDecoder(io.LimitReader(body, 16<<20)).Decode(&result) != nil {
		return "", "", apperr.New(502, "AI_IMAGE_INVALID", "图像服务未返回有效JSON结果")
	}
	if protocol == "gemini" {
		for _, c := range result.Candidates {
			for _, p := range c.Content.Parts {
				if p.Inline.Data != "" {
					return p.Inline.Data, "", nil
				}
			}
		}
		return "", "", apperr.New(502, "AI_IMAGE_EMPTY", "Gemini 未返回图片，可能被内容策略拦截或模型不支持图片输出")
	}
	if len(result.Data) != 1 || (result.Data[0].Base64 == "" && result.Data[0].URL == "") {
		return "", "", apperr.New(502, "AI_IMAGE_INVALID", "图像服务未返回有效图片")
	}
	return result.Data[0].Base64, result.Data[0].URL, nil
}

func (a *App) AdminAIImageModels(ctx context.Context, db *gorm.DB, operation string) (any, error) {
	if !imageTask(operation) && operation != "refine_goods" {
		return nil, apperr.Bad("请选择重绘、翻译或商品资料服务")
	}
	s, saved, e := a.loadAIImageSettings(db)
	if e != nil {
		return nil, e
	}
	s, key, e := a.resolveAIImageOperation(s, saved, operation)
	if e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, "GET", imageAPIBase(s.BaseURL)+"/models", nil)
	if e != nil {
		return nil, apperr.Bad("服务地址无效")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	client := a.imageProviderClient(s)
	client.Timeout = 20 * time.Second
	res, e := client.Do(req)
	if e != nil {
		return nil, apperr.New(502, "AI_MODELS_UNAVAILABLE", "模型列表连接失败，请检查已保存的URL和密钥")
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return nil, aiProviderError(res, "可用模型查询")
	}
	var result struct{ Data []struct{ ID string } }
	if json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&result) != nil {
		return nil, apperr.New(502, "AI_MODELS_INVALID", "服务商未返回有效模型列表")
	}
	ids := []string{}
	for _, r := range result.Data {
		if r.ID != "" && len(r.ID) <= 120 && len(ids) < 500 {
			ids = append(ids, r.ID)
		}
	}
	return map[string]any{"models": ids, "operation": operation}, nil
}
