package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"ozon-erp/backend/internal/config"
	"ozon-erp/backend/internal/database"
	"ozon-erp/backend/internal/model"
)

func TestRuntimeImageProvidersUseTheirOwnURLAndKey(t *testing.T) {
	c := config.Config{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "providers.db"), EncryptionKey: bytes.Repeat([]byte{7}, 32)}
	db, e := database.Open(c)
	if e != nil {
		t.Fatal(e)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	if e = db.AutoMigrate(&model.ConfigItem{}); e != nil {
		t.Fatal(e)
	}
	a, e := New(c, db)
	if e != nil {
		t.Fatal(e)
	}
	red, _ := a.Vault.Encrypt("redraw-fixture-secret", aiImageKeyAAD)
	trans, _ := a.Vault.Encrypt("translation-fixture-secret", aiTranslateKeyAAD)
	settings := aiImageSettings{Enabled: true, BaseURL: "https://redraw.example/v1", RedrawModel: "redraw-model", KeyCipher: red, TranslateIndependent: true, TranslateBaseURL: "https://translation.example/v1", TranslateModel: "translate-model", TranslateKeyCipher: trans}
	db.Create(&model.ConfigItem{Key: AIImageConfigKey, Value: model.Encode(settings)})
	for _, v := range []struct{ operation, base, key string }{{"image_redraw", settings.BaseURL, "redraw-fixture-secret"}, {"image_translate", settings.TranslateBaseURL, "translation-fixture-secret"}} {
		s, k, e := a.runtimeAIImageOperation(db, v.operation)
		if e != nil || s.BaseURL != v.base || k != v.key {
			t.Fatal("provider credentials crossed operations")
		}
	}
	db.Where(map[string]any{"key": AIImageConfigKey}).Delete(&model.ConfigItem{})
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/models" || r.Method != "GET" || r.Header.Get("Authorization") != "Bearer list-fixture-key" {
			t.Error("incorrect discovery request")
		}
		io.WriteString(w, `{"data":[{"id":"gpt-image-2.5-sunburst"},{"id":"gemini-3.1-flash-image"}]}`)
	}))
	defer server.Close()
	a.Config.AIImageURL, a.Config.AIImageKey = server.URL, "list-fixture-key"
	result, e := a.AdminAIImageModels(context.Background(), db, "image_translate")
	if e != nil || calls != 1 || len(result.(map[string]any)["models"].([]string)) != 2 {
		t.Fatal("model discovery failed", e)
	}
}

func TestImageProtocolsMatchSmartAGIJSONAndNativeContracts(t *testing.T) {
	source := []byte{1, 2, 3}
	for _, c := range []struct{ protocol, base, model, path string }{
		{"auto", "https://big-model.smart-agi.com", "gpt-image-2.5-sunburst", "/v1/images/edits"},
		{"openai_json", "https://other.example/v1", "image-custom", "/v1/images/edits"},
		{"gemini", "https://big-model.smart-agi.com/v1", "gemini-3.1-flash-image", "/v1beta/models/gemini-3.1-flash-image:generateContent"},
		{"auto", "https://big-model.smart-agi.com/v1", "grok-imagine-image-quality", "/v1/images/edits"},
	} {
		s := aiImageSettings{BaseURL: c.base, TranslateProtocol: c.protocol}
		req, p, e := imageEditRequest(context.Background(), s, "translation-fixture-key", "image_translate", c.model, "Translate into Russian", source)
		if e != nil {
			t.Fatal(e)
		}
		if req.URL.Path != c.path {
			t.Fatal(req.URL.Path, c.path)
		}
		var body map[string]any
		if json.NewDecoder(req.Body).Decode(&body) != nil {
			t.Fatal("not JSON")
		}
		if p == "gemini" {
			if req.Header.Get("x-goog-api-key") != "translation-fixture-key" || req.Header.Get("Authorization") != "" {
				t.Fatal("Gemini authentication")
			}
			parts := body["contents"].([]any)[0].(map[string]any)["parts"].([]any)
			if parts[0].(map[string]any)["inlineData"].(map[string]any)["data"] != "AQID" {
				t.Fatal("missing Gemini source")
			}
		} else {
			if req.Header.Get("Authorization") != "Bearer translation-fixture-key" || body["model"] != c.model {
				t.Fatal("wrong routing")
			}
			if p == "grok_json" {
				if body["size"] != nil || body["resolution"] != "1k" || body["image"] == nil {
					t.Fatal("Grok contract")
				}
			} else {
				images := body["images"].([]any)
				if images[0].(map[string]any)["image_url"] != "data:image/png;base64,AQID" || body["temperature"] != nil {
					t.Fatal("OpenAI JSON contract")
				}
			}
		}
	}
	req, p, e := imageEditRequest(context.Background(), aiImageSettings{BaseURL: "https://api.openai.com/v1"}, "redraw-key", "image_redraw", "gpt-image", "redraw", source)
	if e != nil || p != "openai_multipart" {
		t.Fatal(p, e)
	}
	form := &http.Request{Method: "POST", Header: req.Header, Body: req.Body}
	if e = form.ParseMultipartForm(1 << 20); e != nil {
		t.Fatal(e)
	}
	defer form.MultipartForm.RemoveAll()
	file, header, e := form.FormFile("image[]")
	if e != nil {
		t.Fatal(e)
	}
	file.Close()
	if header.Header.Get("Content-Type") != "image/png" {
		t.Fatal("MIME")
	}
}

func TestPortraitImageProtocolsRequestNativeThreeByFour(t *testing.T) {
	for _, protocol := range []string{"openai_json", "grok_json", "gemini", "openai_multipart"} {
		req, _, e := imageEditRequestAspect(context.Background(), aiImageSettings{BaseURL: "https://example.com/v1", RedrawProtocol: protocol}, "fixture", "image_redraw", "gemini-3-image", "keep all words", []byte{1, 2}, "3:4")
		if e != nil {
			t.Fatal(e)
		}
		if protocol == "openai_multipart" {
			if e = req.ParseMultipartForm(1 << 20); e != nil {
				t.Fatal(e)
			}
			if req.FormValue("size") != "768x1024" {
				t.Fatal("wrong portrait size")
			}
			req.MultipartForm.RemoveAll()
			continue
		}
		var body map[string]any
		if json.NewDecoder(req.Body).Decode(&body) != nil {
			t.Fatal("invalid JSON")
		}
		if protocol == "openai_json" && body["size"] != "768x1024" {
			t.Fatal(body)
		}
		if protocol == "grok_json" && body["aspect_ratio"] != "3:4" {
			t.Fatal(body)
		}
		if protocol == "gemini" && body["generationConfig"].(map[string]any)["imageConfig"].(map[string]any)["aspectRatio"] != "3:4" {
			t.Fatal(body)
		}
	}
}

func TestDecodeProviderImageFormatsAndGatewayError(t *testing.T) {
	for _, c := range []struct{ protocol, json, want string }{
		{"gemini", `{"candidates":[{"content":{"parts":[{"text":"done"},{"inlineData":{"mimeType":"image/png","data":"AQID"}}]}}]}`, "AQID"},
		{"openai_json", `{"data":[{"b64_json":"AQID"}]}`, "AQID"},
	} {
		b, _, e := decodeImageResponse(strings.NewReader(c.json), c.protocol)
		if e != nil || b != c.want {
			t.Fatal(b, e)
		}
	}
	_, u, e := decodeImageResponse(strings.NewReader(`{"data":[{"url":"https://big-model.smart-agi.com/api/v1/media/token"}]}`), "grok_json")
	if e != nil || !strings.HasPrefix(u, "https://") {
		t.Fatal(u, e)
	}
	e = aiProviderError(&http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"code":"MODEL_NOT_SUPPORTED","message":"No configured group supports model; secret-test-key"}`))}, "图像服务")
	if !strings.Contains(e.Error(), "模型不存在") || strings.Contains(e.Error(), "secret-test-key") {
		t.Fatal(e)
	}
}
