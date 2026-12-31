package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ozon-erp/backend/internal/model"
)

func TestAIImageCompletionReferencesMissingCountAndPartialRefund(t *testing.T) {
	f := setup(t)
	refs := []string{}
	var output bytes.Buffer
	for i := 0; i < 6; i++ {
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				img.Set(x, y, color.RGBA{R: uint8(30 * (i + 1)), A: 255})
			}
		}
		output.Reset()
		if err := png.Encode(&output, img); err != nil {
			t.Fatal(err)
		}
		key, err := f.app.StoreFile(f.user.ID, "upload", output.Bytes(), ".png")
		if err != nil {
			t.Fatal(err)
		}
		refs = append(refs, key)
	}
	output.Reset()
	if err := png.Encode(&output, image.NewNRGBA(image.Rect(0, 0, 60, 80))); err != nil {
		t.Fatal(err)
	}
	calls := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if err := r.ParseMultipartForm(12 << 20); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		defer r.MultipartForm.RemoveAll()
		prompt := r.FormValue("prompt")
		slot := 7
		if calls > 1 {
			slot = 8
		}
		theme := "BENEFIT HERO"
		if calls > 1 {
			theme = "USE-CASE SCENE"
		}
		if !strings.Contains(prompt, fmt.Sprintf("slot %d of 8", slot)) || !strings.Contains(prompt, "TOP LEFT") || !strings.Contains(prompt, "NOT a grid") || !strings.Contains(prompt, "Russian headline") || !strings.Contains(prompt, theme) || r.FormValue("model") != "redraw-completion" || r.FormValue("size") != "768x1024" {
			t.Error("wrong completion instruction")
		}
		file, _, err := r.FormFile("image[]")
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		sheet, err := png.Decode(file)
		file.Close()
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if sheet.Bounds().Dx() != 1920 || sheet.Bounds().Dy() != 1280 {
			t.Error("missing reference sheet")
		}
		for i := 0; i < 6; i++ {
			r, _, _, _ := sheet.At((i%3)*640+320, (i/3)*640+320).RGBA()
			if uint8(r>>8) != uint8(30*(i+1)) {
				t.Errorf("reference %d missing or out of order", i)
			}
		}
		if calls == 2 {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":{"code":"invalid_request_error","message":"model request failed; secret-key"}}`)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(output.Bytes())}}})
	}))
	defer provider.Close()
	f.app.Config.AIImageURL, f.app.Config.AIImageKey, f.app.Config.AIImageRedrawModel = provider.URL, "completion-fixture", "redraw-completion"
	if err := f.app.DB.Model(f.user).Update("bean", 100).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.app.DB.Create(&model.ConfigItem{Key: "ai_fees", Value: model.Encode(map[string]int{"image_redraw": 10})}).Error; err != nil {
		t.Fatal(err)
	}
	request := func(images []string, fee string, confirmed bool) *httptest.ResponseRecorder {
		return f.request(t, "POST", "/api.ai/image_complete", map[string]any{"images": images, "expected_fee": fee, "confirmed": confirmed}, "")
	}
	invalid := []struct {
		images    []string
		fee       string
		confirmed bool
	}{
		{nil, "80", true}, {append(append([]string{}, refs...), refs[0], refs[1]), "0", true},
		{[]string{refs[0], refs[0]}, "60", true}, {refs, "10", true}, {refs, "20", false},
		{[]string{refs[0], "http://127.0.0.1/private.png"}, "60", true},
		{[]string{refs[0], fmt.Sprintf("%d/upload/foreign.png", f.other.ID)}, "60", true},
		{[]string{refs[0], fmt.Sprintf("http://localhost/files/%d/upload/foreign.png", f.other.ID)}, "60", true},
	}
	for i, bad := range invalid {
		if w := request(bad.images, bad.fee, bad.confirmed); w.Code == 200 {
			t.Fatalf("accepted invalid completion %d", i)
		}
	}
	var u model.User
	f.app.DB.First(&u, f.user.ID)
	if u.Bean != 100 {
		t.Fatal("invalid request charged", u.Bean)
	}
	w := request(refs, "20", true)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	id := dataMap(t, w)["task_id"].(string)
	var records []model.AiTask
	f.app.DB.Where("task_id = ?", id).Find(&records)
	if len(records) != 2 {
		t.Fatal("must generate only two missing images", len(records))
	}
	f.app.DB.First(&u, f.user.ID)
	if u.Bean != 80 {
		t.Fatal("incorrect initial charge", u.Bean)
	}
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatal("wrong number of provider calls", calls)
	}
	f.app.DB.First(&u, f.user.ID)
	if u.Bean != 90 {
		t.Fatal("failed image fee not refunded", u.Bean)
	}
	result := dataMap(t, f.request(t, "GET", "/api.ai/image_results?task_id="+id, nil, ""))
	rows := result["results"].([]any)
	if rows[0].(map[string]any)["status"] != "success" || rows[1].(map[string]any)["status"] != "failed" {
		t.Fatal(result)
	}
	portrait := rows[0].(map[string]any)["output"].(map[string]any)
	if portrait["width"] != float64(900) || portrait["height"] != float64(1200) {
		t.Fatal("completion did not return the promised portrait size", portrait)
	}
	if _, err := f.app.AIRefineResults(f.other.ID, id); err == nil {
		t.Fatal("cross tenant result access")
	}
	if failure := rows[1].(map[string]any)["error"].(string); !strings.Contains(failure, "未返回可识别的具体原因") || strings.Contains(failure, "Images Edits") || strings.Contains(failure, "secret-key") {
		t.Fatal("misleading or unsafe failure reason", failure)
	}
	retry := func(target uint64) *httptest.ResponseRecorder {
		return f.request(t, "POST", "/api.async_task/retry", map[string]any{"task_id": id, "ids": []string{fmt.Sprint(target)}}, "")
	}
	if w := retry(records[0].ID); w.Code == 200 {
		t.Fatal("retried an already successful image")
	}
	if err := f.app.DB.Model(&model.User{}).Where("id = ?", f.user.ID).Update("bean", 0).Error; err != nil {
		t.Fatal(err)
	}
	if w := retry(records[1].ID); w.Code == 200 {
		t.Fatal("retried without sufficient balance")
	}
	if err := f.app.DB.Model(&model.User{}).Where("id = ?", f.user.ID).Update("bean", 90).Error; err != nil {
		t.Fatal(err)
	}
	if w := retry(records[1].ID); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := retry(records[1].ID); w.Code == 200 {
		t.Fatal("accepted duplicate retry while queued")
	}
	f.app.DB.First(&u, f.user.ID)
	if u.Bean != 80 {
		t.Fatal("retry must charge only one failed image once", u.Bean)
	}
	var pending model.AiTask
	f.app.DB.First(&pending, records[1].ID)
	if pending.Status != "pending" || pending.Progress != 0 || pending.FailReason != "" {
		t.Fatal("retry kept stale failure state", pending.Status, pending.Progress, pending.FailReason)
	}
	if err := f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Fatal("successful image was generated again", calls)
	}
	result = dataMap(t, f.request(t, "GET", "/api.ai/image_results?task_id="+id, nil, ""))
	retried := result["results"].([]any)
	for _, row := range retried {
		if row.(map[string]any)["status"] != "success" || row.(map[string]any)["error"] != "" {
			t.Fatal("retry did not clear failed state", row)
		}
	}
	before, _ := json.Marshal(rows[0])
	after, _ := json.Marshal(retried[0])
	if !bytes.Equal(before, after) {
		t.Fatal("retry changed the successful result")
	}
	f.app.DB.First(&u, f.user.ID)
	if u.Bean != 80 {
		t.Fatal("incorrect settled retry fee", u.Bean)
	}
}

func TestAIImageCompletionRejectsWrongAspectAndRefunds(t *testing.T) {
	f := setup(t)
	if err := f.app.DB.Model(f.user).Update("bean", 20).Error; err != nil {
		t.Fatal(err)
	}
	f.app.DB.Create(&model.ConfigItem{Key: "ai_fees", Value: model.Encode(map[string]int64{"image_redraw": 10})})
	var source bytes.Buffer
	png.Encode(&source, image.NewNRGBA(image.Rect(0, 0, 20, 20)))
	key, err := f.app.StoreFile(f.user.ID, "upload", source.Bytes(), ".png")
	if err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(source.Bytes())}}})
	}))
	defer provider.Close()
	f.app.Config.AIImageURL, f.app.Config.AIImageKey, f.app.Config.AIImageRedrawModel = provider.URL, "fixture", "portrait-completion"
	input := map[string]any{"images": []string{key}, "confirmed": true, "expected_fee": "70"}
	// Use seven distinct local references so only one image is charged.
	refs := []string{key}
	for len(refs) < 7 {
		ref, e := f.app.StoreFile(f.user.ID, "upload", source.Bytes(), ".png")
		if e != nil {
			t.Fatal(e)
		}
		refs = append(refs, ref)
	}
	input["images"], input["expected_fee"] = refs, "10"
	w := f.request(t, "POST", "/api.ai/image_complete", input, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	id := dataMap(t, w)["task_id"].(string)
	if err = f.app.RunTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	result := dataMap(t, f.request(t, "GET", "/api.ai/image_results?task_id="+id, nil, ""))
	row := result["results"].([]any)[0].(map[string]any)
	if row["status"] != "failed" || !strings.Contains(row["error"].(string), "3:4") {
		t.Fatal("wrong ratio accepted or obscured", row)
	}
	var user model.User
	f.app.DB.First(&user, f.user.ID)
	if user.Bean != 20 {
		t.Fatal("wrong ratio did not refund", user.Bean)
	}
	var media int64
	f.app.DB.Model(&model.MediaRecord{}).Where("user_id = ?", f.user.ID).Count(&media)
	if media != 0 {
		t.Fatal("wrong ratio stored as a generated result")
	}
}
