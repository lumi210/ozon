package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"ozon-erp/backend/internal/httpapi"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
)

func imageConfigInput() map[string]any {
	return map[string]any{"enabled": true, "base_url": "https://api.openai.com/v1", "model": "image-fixture-model", "api_key": "image-settings-test-secret", "image_redraw_fee": 12, "image_translate_fee": 6, "expected_version": 0, "reason": "configure image service"}
}

func TestAIImageSettingsEncryptedHotReloadAndClear(t *testing.T) {
	f := newFixture(t)
	f.app.Config.AIImageKey = "environment-test-secret"
	if err := f.app.DB.Create(&model.ConfigItem{Key: "ai_fees", Value: model.Encode(map[string]int64{"translate": 3, "image_redraw": 99})}).Error; err != nil {
		t.Fatal(err)
	}
	input := imageConfigInput()
	data(t, f.request("/admin.api.ai_image/config", f.token1, input))
	var stored model.ConfigItem
	if err := f.app.DB.Where(map[string]any{"key": service.AIImageConfigKey}).Take(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stored.Value), input["api_key"].(string)) || strings.Contains(string(stored.Value), "environment-test-secret") {
		t.Fatal("stored plaintext credential")
	}
	var encrypted struct {
		Key []byte `json:"key_cipher"`
	}
	if err := json.Unmarshal(stored.Value, &encrypted); err != nil {
		t.Fatal(err)
	}
	key, err := f.app.Vault.Decrypt(encrypted.Key, "config:ai_image_service:api_key")
	if err != nil || key != input["api_key"] {
		t.Fatal("credential did not round trip")
	}
	for _, path := range []string{"/admin.api.ai_image/config", "/admin.api.config/lists", "/admin.api.audit/lists"} {
		w := f.request(path, f.token1, nil)
		if w.Code != 200 || strings.Contains(w.Body.String(), key) || strings.Contains(w.Body.String(), "key_cipher") {
			t.Fatalf("sensitive config exposed on %s", path)
		}
	}
	var revisions []ConfigRevision
	f.server.DB.Find(&revisions)
	for _, r := range revisions {
		if strings.Contains(string(r.Value), key) || strings.Contains(string(r.Value), "key_cipher") {
			t.Fatal("secret copied into revision")
		}
	}
	worker, err := service.New(f.app.Config, f.app.DB)
	if err != nil {
		t.Fatal(err)
	}
	if worker.AIImageCapabilities()["configured"] != true || worker.AIImageCapabilities()["model"] != input["model"] {
		t.Fatal("worker did not read DB settings")
	}
	fees, err := worker.AIFees(worker.DB)
	if err != nil || fees["translate"] != 3 || fees["image_redraw"] != 12 || fees["image_translate"] != 6 {
		t.Fatal("incorrect merged fees", fees, err)
	}
	input["expected_version"], input["api_key"], input["model"] = 1, "", "changed-image-model"
	data(t, f.request("/admin.api.ai_image/config", f.token1, input))
	if worker.AIImageCapabilities()["model"] != "changed-image-model" || worker.AIImageCapabilities()["configured"] != true {
		t.Fatal("worker cached old model")
	}
	if w := f.request("/admin.api.ai_image/config", f.token2, input); w.Code != 409 {
		t.Fatal("stale save was accepted", w.Code)
	}
	input["expected_version"], input["enabled"], input["clear_key"] = 2, false, true
	data(t, f.request("/admin.api.ai_image/config", f.token1, input))
	if worker.AIImageCapabilities()["configured"] != false {
		t.Fatal("cleared key fell back to environment")
	}
	if err := worker.ValidateAIImage(map[string]any{"operation": "image_redraw", "image": "https://example.com/a.png"}); err == nil {
		t.Fatal("disabled service accepted task")
	}
	input["expected_version"], input["enabled"], input["clear_key"] = 3, true, false
	if w := f.request("/admin.api.ai_image/config", f.token1, input); w.Code != 400 {
		t.Fatal("enabled service without key", w.Code)
	}
}

func TestAIImageSettingsDriveTenantCapabilitiesAndTaskFees(t *testing.T) {
	f := newFixture(t)
	data(t, f.request("/admin.api.ai_image/config", f.token1, imageConfigInput()))
	if err := f.app.DB.Model(f.tenant).Update("bean", 100).Error; err != nil {
		t.Fatal(err)
	}
	tokens, err := f.app.Login(context.Background(), f.tenant.Mobile, "test-password-999", "image-config-test", "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	api, err := httpapi.New(f.app)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path string, body any) *httptest.ResponseRecorder {
		encoded, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(encoded))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Client", "pc")
		r.Header.Set("X-Device-Id", "image-config-test")
		r.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
		w := httptest.NewRecorder()
		api.Router.ServeHTTP(w, r)
		return w
	}
	w := request("GET", "/api.ai/image_capabilities", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "image-fixture-model") || strings.Contains(w.Body.String(), "image-settings-test-secret") {
		t.Fatal("tenant did not receive safe DB configuration", w.Code)
	}
	w = request("POST", "/api.ai/image_batch", map[string]any{"type": "image_redraw", "confirmed": true, "expected_fee": "12", "items": []any{map[string]any{"key": "main", "image": "https://example.com/product.png"}}})
	if w.Code != 200 {
		t.Fatal("could not submit DB-configured task", w.Code, w.Body.String())
	}
	var tenant model.User
	f.app.DB.First(&tenant, f.tenant.ID)
	if tenant.Bean != 88 {
		t.Fatal("DB image fee did not apply", tenant.Bean)
	}
}

func TestAIImageSettingsValidationAndPermissions(t *testing.T) {
	f := newFixture(t)
	for _, patch := range []map[string]any{
		{"base_url": "http://api.openai.com/v1"}, {"base_url": "https://127.0.0.1/v1"},
		{"base_url": "https://user:pass@example.com/v1"}, {"base_url": "https://example.com/v1?api_key=bad"},
		{"image_redraw_fee": -1}, {"image_translate_fee": 2.5}, {"image_redraw_fee": nil},
		{"clear_key": true}, {"model": ""}, {"api_key": "bad\nkey"}, {"reason": " "},
	} {
		in := imageConfigInput()
		for k, v := range patch {
			in[k] = v
		}
		if w := f.request("/admin.api.ai_image/config", f.token1, in); w.Code != 400 {
			t.Fatalf("invalid patch accepted: %v status %d", patch, w.Code)
		}
	}
	if err := f.server.DB.Model(&User{}).Where("username = ?", "operator2").Update("permissions", model.Encode([]string{"admin:config:read"})).Error; err != nil {
		t.Fatal(err)
	}
	if w := f.request("/admin.api.ai_image/config", f.token2, nil); w.Code != 200 {
		t.Fatal("read access denied")
	}
	if w := f.request("/admin.api.ai_image/config", f.token2, imageConfigInput()); w.Code != 403 {
		t.Fatal("read-only administrator could write")
	}
	f.server.DB.Model(&User{}).Where("username = ?", "operator2").Update("distributor_id", 123)
	if w := f.request("/admin.api.ai_image/config", f.token2, nil); w.Code != 403 {
		t.Fatal("distributor read settings")
	}
}

func TestAIImageSettingsFirstSaveMigratesEnvironmentKeyAndSupportsZeroFees(t *testing.T) {
	f := newFixture(t)
	f.app.Config.AIImageKey = "environment-test-secret"
	in := imageConfigInput()
	in["api_key"], in["image_redraw_fee"], in["image_translate_fee"] = "", 0, 0
	data(t, f.request("/admin.api.ai_image/config", f.token1, in))
	f.app.Config.AIImageKey = ""
	if f.app.AIImageCapabilities()["configured"] != true {
		t.Fatal("environment key was not retained securely")
	}
	fees, err := f.app.AIFees(f.app.DB)
	if err != nil || fees["image_redraw"] != 0 || fees["image_translate"] != 0 || len(fees) != 2 {
		t.Fatal("zero fees require unrelated text config", fees, err)
	}
}

func TestAIImageSettingsSeparateModelsAndLegacyCompatibility(t *testing.T) {
	f := newFixture(t)
	input := imageConfigInput()
	data(t, f.request("/admin.api.ai_image/config", f.token1, input))
	view := data(t, f.request("/admin.api.ai_image/config", f.token1, nil))
	if string(view["redraw_model"]) != `"image-fixture-model"` || string(view["translate_model"]) != `"image-fixture-model"` {
		t.Fatal("legacy model was not expanded")
	}
	input["expected_version"], input["api_key"] = 1, ""
	delete(input, "model")
	input["redraw_model"], input["translate_model"] = "redraw-model-v1", "translate-model-v1"
	data(t, f.request("/admin.api.ai_image/config", f.token1, input))
	worker, err := service.New(f.app.Config, f.app.DB)
	if err != nil {
		t.Fatal(err)
	}
	models := worker.AIImageCapabilities()["models"].(map[string]string)
	if models["image_redraw"] != "redraw-model-v1" || models["image_translate"] != "translate-model-v1" {
		t.Fatal("worker ignored separate models", models)
	}
	input["translate_model"], input["expected_version"] = "translate-model-v2", 2
	data(t, f.request("/admin.api.ai_image/config", f.token1, input))
	models = worker.AIImageCapabilities()["models"].(map[string]string)
	if models["image_redraw"] != "redraw-model-v1" || models["image_translate"] != "translate-model-v2" {
		t.Fatal("updating translation affected redraw", models)
	}
	oldClient := imageConfigInput()
	oldClient["expected_version"] = 3
	if w := f.request("/admin.api.ai_image/config", f.token1, oldClient); w.Code != 409 {
		t.Fatal("old client overwrote independent models", w.Code)
	}
	input["expected_version"], input["translate_model"] = 3, ""
	if w := f.request("/admin.api.ai_image/config", f.token1, input); w.Code != 400 {
		t.Fatal("accepted missing translation model", w.Code)
	}
}

func TestAIImageTranslationURLAndKeyStayIndependentEncryptedAndRedacted(t *testing.T) {
	f := newFixture(t)
	in := imageConfigInput()
	in["translate_base_url"], in["translate_api_key"] = "https://translation.example/v1", "translation-key-fixture-only"
	in["redraw_protocol"], in["translate_protocol"] = "openai_json", "gemini"
	data(t, f.request("/admin.api.ai_image/config", f.token1, in))
	var stored model.ConfigItem
	f.app.DB.Where(map[string]any{"key": service.AIImageConfigKey}).Take(&stored)
	var raw struct {
		Key         []byte `json:"key_cipher"`
		Translation []byte `json:"translate_key_cipher"`
		URL         string `json:"translate_base_url"`
		Independent bool   `json:"translate_independent"`
	}
	if json.Unmarshal(stored.Value, &raw) != nil || !raw.Independent || raw.URL != "https://translation.example/v1" {
		t.Fatal("translation config missing")
	}
	if strings.Contains(string(stored.Value), "translation-key-fixture-only") {
		t.Fatal("plaintext translation key stored")
	}
	key, e := f.app.Vault.Decrypt(raw.Translation, "config:ai_image_service:translate_api_key")
	if e != nil || key != "translation-key-fixture-only" {
		t.Fatal("translation key lost")
	}
	if _, e = f.app.Vault.Decrypt(raw.Translation, "config:ai_image_service:api_key"); e == nil {
		t.Fatal("transplanted translation key accepted")
	}
	in["expected_version"], in["api_key"], in["translate_api_key"] = 1, "changed-redraw-key-fixture", ""
	delete(in, "translate_base_url")
	delete(in, "translate_protocol")
	data(t, f.request("/admin.api.ai_image/config", f.token1, in))
	f.app.DB.Where(map[string]any{"key": service.AIImageConfigKey}).Take(&stored)
	json.Unmarshal(stored.Value, &raw)
	key, e = f.app.Vault.Decrypt(raw.Translation, "config:ai_image_service:translate_api_key")
	if e != nil || key != "translation-key-fixture-only" || raw.URL != "https://translation.example/v1" {
		t.Fatal("redraw update overwrote translation")
	}
	for _, path := range []string{"/admin.api.ai_image/config", "/admin.api.config/lists", "/admin.api.audit/lists"} {
		w := f.request(path, f.token1, nil)
		if w.Code != 200 || strings.Contains(w.Body.String(), "translation-key-fixture-only") || strings.Contains(w.Body.String(), "changed-redraw-key-fixture") || strings.Contains(w.Body.String(), "key_cipher") {
			t.Fatal("translation secret leaked", path)
		}
	}
	in["expected_version"], in["enabled"], in["clear_translate_key"] = 2, false, true
	data(t, f.request("/admin.api.ai_image/config", f.token1, in))
	view := data(t, f.request("/admin.api.ai_image/config", f.token1, nil))
	if string(view["translate_key_set"]) != "false" || string(view["key_set"]) != "true" {
		t.Fatal("clearing translation changed redraw")
	}
}

func TestAIImageTranslationDifferentURLRequiresNewKeyAndRejectsUnsafeURL(t *testing.T) {
	f := newFixture(t)
	in := imageConfigInput()
	data(t, f.request("/admin.api.ai_image/config", f.token1, in))
	in["expected_version"], in["api_key"], in["translate_base_url"] = 1, "", "https://other.example/v1"
	if w := f.request("/admin.api.ai_image/config", f.token1, in); w.Code != 400 {
		t.Fatal("old key silently sent to new translation host", w.Code)
	}
	in["translate_api_key"] = "translation-fixture"
	for _, v := range []string{"https://127.0.0.1/v1", "http://other.example/v1", "https://user:key@other.example/v1"} {
		in["translate_base_url"] = v
		if w := f.request("/admin.api.ai_image/config", f.token1, in); w.Code != 400 {
			t.Fatal("unsafe translation URL accepted")
		}
	}
}

func TestAIImageProductFeeRequiresAnActualTextModel(t *testing.T) {
	f := newFixture(t)
	f.app.Config.AIKey = ""
	in := imageConfigInput()
	in["product_fee"] = 30
	if w := f.request("/admin.api.ai_image/config", f.token1, in); w.Code != 400 {
		t.Fatal("fee-only product config accepted", w.Code)
	}
	in["product_model"] = "text-model-fixture"
	data(t, f.request("/admin.api.ai_image/config", f.token1, in))
	view := data(t, f.request("/admin.api.ai_image/config", f.token1, nil))
	if string(view["product_model"]) != `"text-model-fixture"` {
		t.Fatal("text model not saved", view)
	}
}
