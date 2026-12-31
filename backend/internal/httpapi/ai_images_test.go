package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ozon-erp/backend/internal/model"
)

func TestAIImagesFeeConfirmationProviderAndTenantIsolation(t *testing.T) {
	f := setup(t)
	canvas := image.NewRGBA(image.Rect(0, 0, 8, 8))
	canvas.Set(2, 2, color.RGBA{R: 255, A: 255})
	var content bytes.Buffer
	if err := png.Encode(&content, canvas); err != nil {
		t.Fatal(err)
	}
	source, err := f.app.StoreFile(f.user.ID, "upload", content.Bytes(), ".png")
	if err != nil {
		t.Fatal(err)
	}
	fail := false
	calls := 0
	wantModel := "translate-image-test"
	wantPrompt := "Russian"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/images/edits" || r.Header.Get("Authorization") != "Bearer image-fixture" {
			t.Error("bad provider request")
		}
		if err := r.ParseMultipartForm(12 << 20); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		defer r.MultipartForm.RemoveAll()
		if r.FormValue("model") != wantModel || r.FormValue("n") != "1" || !strings.Contains(r.FormValue("prompt"), wantPrompt) {
			t.Error("incorrect image parameters")
		}
		file, header, err := r.FormFile("image[]")
		if err != nil {
			t.Error(err)
		} else {
			if header.Header.Get("Content-Type") != "image/png" {
				t.Error("wrong image MIME type")
			}
			file.Close()
		}
		if fail {
			w.WriteHeader(503)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(content.Bytes())}}})
	}))
	defer provider.Close()
	f.app.Config.AIImageURL = provider.URL
	f.app.Config.AIImageKey = "image-fixture"
	f.app.Config.AIImageModel = "image-test-model"
	f.app.Config.AIImageRedrawModel = "redraw-image-test"
	f.app.Config.AIImageTranslateModel = "translate-image-test"
	if err = f.app.DB.Model(f.user).Update("bean", 100).Error; err != nil {
		t.Fatal(err)
	}
	if err = f.app.DB.Create(&model.ConfigItem{Key: "ai_fees", Value: model.Encode(map[string]int{"image_translate": 7, "image_redraw": 10})}).Error; err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"type": "image_translate", "items": []any{map[string]any{"key": "a", "image": source, "to": "ru"}}, "expected_fee": "7", "confirmed": true}
	input["expected_fee"] = "6"
	if w := f.request(t, "POST", "/api.ai/image_batch", input, ""); w.Code == 200 {
		t.Fatal("accepted outdated fee")
	}
	input["expected_fee"] = "7"
	input["confirmed"] = false
	if w := f.request(t, "POST", "/api.ai/image_batch", input, ""); w.Code == 200 {
		t.Fatal("accepted unconfirmed fee")
	}
	input["confirmed"] = true
	id := dataMap(t, f.request(t, "POST", "/api.ai/image_batch", input, ""))["task_id"].(string)
	balance := func(want int64) {
		var u model.User
		f.app.DB.First(&u, f.user.ID)
		if u.Bean != want {
			t.Fatalf("balance %d want %d", u.Bean, want)
		}
	}
	balance(93)
	if err = f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	result := dataMap(t, f.request(t, "GET", "/api.ai/image_results?task_id="+id, nil, ""))
	rows := result["results"].([]any)
	row := rows[0].(map[string]any)
	if row["status"] != "success" || !strings.Contains(row["output"].(map[string]any)["url"].(string), "/upload/") {
		t.Fatal(result)
	}
	balance(93)
	if _, err = f.app.AIRefineResults(f.other.ID, id); err == nil {
		t.Fatal("cross tenant task access")
	}
	if calls != 1 {
		t.Fatal("unexpected provider requests", calls)
	}
	fail = true
	id = dataMap(t, f.request(t, "POST", "/api.ai/image_batch", input, ""))["task_id"].(string)
	balance(86)
	if err = f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	balance(93)
	if w := f.request(t, "POST", "/api.ai/generate_batch", input, ""); w.Code == 200 {
		t.Fatal("bypassed image fee confirmation")
	}
	fail = false
	wantModel, wantPrompt = "redraw-image-test", "Russian"
	input["type"], input["expected_fee"] = "image_redraw", "10"
	id = dataMap(t, f.request(t, "POST", "/api.ai/image_batch", input, ""))["task_id"].(string)
	if err = f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	result = dataMap(t, f.request(t, "GET", "/api.ai/image_results?task_id="+id, nil, ""))
	output := result["results"].([]any)[0].(map[string]any)["output"].(map[string]any)
	if output["model"] != wantModel {
		t.Fatal("wrong output model", output)
	}
	balance(83)
}

func TestAIRefineDraftPersistsPerSKUAndChecksOwnership(t *testing.T) {
	f := setup(t)
	shop := f.shop(t, f.user.ID, "refine-draft")
	collect := model.CollectItem{UserID: f.user.ID, Platform: "1688", Title: "烧烤刷", DetailJSON: model.Encode(map[string]any{})}
	if err := f.app.DB.Create(&collect).Error; err != nil {
		t.Fatal(err)
	}
	editor := map[string]any{"form": map[string]any{"name": "烧烤刷", "source_url": "https://detail.1688.com/offer/695240701862.html"}, "variants": []any{map[string]any{"name": "三头刷", "price": "1299", "weight": "350", "depth": "100", "width": "50", "height": "60", "purchase_price": "10.5"}}}
	payload := map[string]any{"collect_id": collect.ID, "shop_id": shop.ID, "editor": editor}
	data := dataMap(t, f.request(t, "POST", "/api.chrome/refine_draft", payload, ""))
	if data["collect_id"] != float64(collect.ID) {
		t.Fatal(data)
	}
	var draft model.CollectDraft
	f.app.DB.Where("collect_id = ?", collect.ID).Take(&draft)
	var body map[string]any
	_ = json.Unmarshal(draft.PayloadJSON, &body)
	v := body["editor"].(map[string]any)["variants"].([]any)[0].(map[string]any)
	if v["weight"] != "350" || v["purchase_price"] != "10.5" || v["price"] != "1299" {
		t.Fatal(body)
	}
	if err := f.app.DB.Model(&collect).Update("user_id", f.other.ID).Error; err != nil {
		t.Fatal(err)
	}
	if w := f.request(t, "POST", "/api.chrome/refine_draft", payload, ""); w.Code == 200 {
		t.Fatal("foreign collect saved")
	}
}

func TestAIImagesCapabilitiesAndProviderMissing(t *testing.T) {
	f := setup(t)
	d := dataMap(t, f.request(t, "GET", "/api.ai/image_capabilities", nil, ""))
	if d["configured"] != false {
		t.Fatal(d)
	}
	f.app.Config.AIImageKey = "image-secret"
	d = dataMap(t, f.request(t, "GET", "/api.ai/image_capabilities", nil, ""))
	b, _ := json.Marshal(d)
	if strings.Contains(string(b), "image-secret") {
		t.Fatal("key leak")
	}
	if err := f.app.ValidateAIImage(map[string]any{"operation": "image_redraw", "image": "http://127.0.0.1/a.png"}); err == nil {
		t.Fatal("allowed private image")
	}
}
