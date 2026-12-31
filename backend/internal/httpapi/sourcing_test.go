package httpapi

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"ozon-erp/backend/internal/model"
	"strings"
	"testing"
)

func TestSourceConfigIsolationAndMissingAuthorization(t *testing.T) {
	f := setup(t)
	ak := base64.RawURLEncoding.EncodeToString([]byte("12345678901234567890123456789012test-ak-id"))
	w := f.request(t, "GET", "/api.source.image/config", nil, "")
	if w.Code != 200 || dataMap(t, w)["configured"] != false {
		t.Fatal(w.Body)
	}
	w = f.request(t, "POST", "/api.source.image/config", map[string]any{"ak": ak}, "")
	if w.Code != 200 || strings.Contains(w.Body.String(), ak) {
		t.Fatal(w.Body)
	}
	var stored model.ConfigItem
	f.app.DB.Where("`key` = ?", sourceConfigKey(f.user.ID)).Take(&stored)
	if strings.Contains(string(stored.Value), ak) || strings.Contains(string(stored.Value), "test-ak-id") {
		t.Fatal("secret stored unencrypted")
	}
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	var buffer bytes.Buffer
	png.Encode(&buffer, img)
	key, _ := f.app.StoreFile(f.user.ID, "upload", buffer.Bytes(), ".png")
	own := model.FavoriteItem{UserID: f.user.ID, ItemID: "own", Image: f.app.ListingMediaURL(f.user.ID, key)}
	f.app.DB.Create(&own)
	w = f.request(t, "POST", "/api.source.image/prepare", map[string]any{"favorite_id": own.ID}, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "data:image/jpeg;base64,") {
		t.Fatal(w.Body)
	}
	w = f.request(t, "POST", "/api.source.image/search", map[string]any{"favorite_id": own.ID, "crop": map[string]any{"x": 0.9, "y": 0, "width": 0.5, "height": 1}}, "")
	if w.Code != 400 {
		t.Fatal(w.Body)
	}
	actual, e := f.s.sourceAK(f.app.DB, f.user.ID)
	if e != nil || actual != ak {
		t.Fatal(e)
	}
	other, e := f.s.sourceAK(f.app.DB, f.other.ID)
	if e != nil || other != "" {
		t.Fatal("cross tenant credential")
	}
	favorite := model.FavoriteItem{UserID: f.other.ID, Platform: "ozon", ItemID: "1", Image: "https://example.com/a.jpg"}
	f.app.DB.Create(&favorite)
	w = f.request(t, "POST", "/api.source.image/prepare", map[string]any{"favorite_id": favorite.ID}, "")
	if w.Code != 404 {
		t.Fatal(w.Body)
	}
	w = f.request(t, "POST", "/api.source.image/config", map[string]any{"ak": "bad"}, "")
	if w.Code != 400 {
		t.Fatal(fmt.Sprint(w.Body))
	}
}
