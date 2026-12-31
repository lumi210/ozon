package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ozon-erp/backend/internal/model"
)

func TestAIPortraitCombinedRussianRedrawChargesOnceAndRejectsWrongAspect(t *testing.T) {
	f := setup(t)
	f.app.DB.Model(f.user).Update("bean", 100)
	f.app.DB.Create(&model.ConfigItem{Key: "ai_fees", Value: model.Encode(map[string]int64{"image_redraw": 10})})
	var original bytes.Buffer
	png.Encode(&original, image.NewNRGBA(image.Rect(0, 0, 80, 80)))
	source, e := f.app.StoreFile(f.user.ID, "upload", original.Bytes(), ".png")
	if e != nil {
		t.Fatal(e)
	}
	wrongRatio := false
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if e := r.ParseMultipartForm(1 << 20); e != nil {
			t.Error(e)
			return
		}
		defer r.MultipartForm.RemoveAll()
		prompt := r.FormValue("prompt")
		if r.FormValue("size") != "768x1024" || !strings.Contains(prompt, "Russian") || !strings.Contains(prompt, "including Chinese and English") || !strings.Contains(prompt, "3:4 full-bleed") || !strings.Contains(prompt, "Do not crop") {
			t.Error("combined Russian portrait redraw contract missing")
		}
		height := 80
		if wrongRatio {
			height = 60
		}
		var output bytes.Buffer
		png.Encode(&output, image.NewNRGBA(image.Rect(0, 0, 60, height)))
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(output.Bytes())}}})
	}))
	defer provider.Close()
	f.app.Config.AIImageURL = provider.URL
	f.app.Config.AIImageKey = "fixture"
	f.app.Config.AIImageRedrawModel = "portrait-fixture"
	in := map[string]any{"type": "image_redraw", "confirmed": true, "expected_fee": "10", "items": []any{map[string]any{"key": "portrait", "image": source, "purpose": "main_3_4", "to": "ru"}}}
	run := func() map[string]any {
		id := dataMap(t, f.request(t, "POST", "/api.ai/image_batch", in, ""))["task_id"].(string)
		if e := f.app.RunTask(context.Background(), id); e != nil {
			t.Fatal(e)
		}
		return dataMap(t, f.request(t, "GET", "/api.ai/image_results?task_id="+id, nil, ""))["results"].([]any)[0].(map[string]any)
	}
	row := run()
	if row["status"] != "success" {
		t.Fatal(row)
	}
	out := row["output"].(map[string]any)
	if out["width"] != float64(900) || out["height"] != float64(1200) {
		t.Fatal(out)
	}
	wrongRatio = true
	row = run()
	if row["status"] != "failed" {
		t.Fatal("wrong aspect silently cropped or padded", row)
	}
	var user model.User
	f.app.DB.First(&user, f.user.ID)
	if user.Bean != 90 {
		t.Fatal("wrong aspect did not refund", user.Bean)
	}
	in["items"] = []any{map[string]any{"key": "portrait", "image": source, "purpose": "main_3_4", "to": "en"}}
	if w := f.request(t, "POST", "/api.ai/image_batch", in, ""); w.Code == 200 {
		t.Fatal("portrait accepted a non-Russian target language")
	}
	in["items"] = []any{map[string]any{"key": "portrait", "image": source, "purpose": "main_3_4", "to": "ru"}}
	in["type"] = "image_translate"
	if w := f.request(t, "POST", "/api.ai/image_batch", in, ""); w.Code == 200 {
		t.Fatal("portrait accepted as translation")
	}
}

func TestAIListingCapabilitiesExplainMissingModelAndRefreshAfterConfiguration(t *testing.T) {
	f := setup(t)
	f.app.Config.AIKey = ""
	f.app.Config.AIImageKey = "fixture"
	f.app.Config.AIImageRedrawModel = "image-fixture"
	missing := dataMap(t, f.request(t, "GET", "/api.product.listing/ai_capabilities", nil, ""))
	if missing["configured"] != false || missing["configuration_error"] == "" {
		t.Fatal(missing)
	}
	f.app.Config.AIKey = "text-secret-fixture"
	f.app.Config.AIModel = "text-fixture"
	ready := dataMap(t, f.request(t, "GET", "/api.product.listing/ai_capabilities", nil, ""))
	if ready["configured"] != true || ready["model"] != "text-fixture" || strings.Contains(string(model.Encode(ready)), "text-secret-fixture") {
		t.Fatal(ready)
	}
}
