package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"github.com/shopspring/decimal"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"ozon-erp/backend/internal/model"
	"testing"
	"time"
)

func TestListingImageWatermarkSelectionOrderAndOwnership(t *testing.T) {
	f := setup(t)
	f.app.Config.PublicURL = "https://erp.example.com"
	var sources []string
	for _, ink := range []color.Color{color.White, color.RGBA{R: 0, G: 200, B: 0, A: 255}} {
		img := image.NewRGBA(image.Rect(0, 0, 160, 160))
		for y := 0; y < 160; y++ {
			for x := 0; x < 160; x++ {
				img.Set(x, y, ink)
			}
		}
		var content bytes.Buffer
		_ = png.Encode(&content, img)
		key, err := f.app.StoreFile(f.user.ID, "upload", content.Bytes(), ".png")
		if err != nil {
			t.Fatal(err)
		}
		f.app.DB.Create(&model.MediaRecord{UserID: f.user.ID, Source: "upload", Type: "image", URL: key})
		sources = append(sources, f.app.ListingMediaURL(f.user.ID, key))
	}
	template := model.WatermarkTemplate{UserID: f.user.ID, Name: "Mark", Type: "text", Content: "TEST", FontSize: 18, Position: 5, Color: "#FF0000", Opacity: decimal.NewFromInt(1)}
	f.app.DB.Create(&template)
	w := f.request(t, "POST", "/api.product.listing/watermark_images", map[string]any{"template_id": template.ID, "images": sources}, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	images := dataMap(t, w)["images"].([]any)
	if len(images) != 2 {
		t.Fatal(images)
	}
	for i, link := range images {
		parsed, _ := url.Parse(link.(string))
		key := parsed.Path[len("/files/"):]
		if _, err := f.app.VerifyFile(key, parsed.Query().Get("expires"), parsed.Query().Get("signature")); err != nil {
			t.Fatal(err)
		}
		img, err := f.app.ReadImage(context.Background(), f.user.ID, key)
		if err != nil {
			t.Fatal(err)
		}
		r, g, _, _ := img.At(0, 0).RGBA()
		if (i == 0 && r != 65535) || (i == 1 && (r != 0 || g == 65535)) {
			t.Fatal("image order changed")
		}
	}
	other := model.WatermarkTemplate{UserID: f.other.ID, Name: "foreign", Type: "text"}
	f.app.DB.Create(&other)
	if w = f.request(t, "POST", "/api.product.listing/watermark_images", map[string]any{"template_id": other.ID, "images": sources}, ""); w.Code == 200 {
		t.Fatal("foreign template allowed")
	}
	if w = f.request(t, "POST", "/api.product.listing/watermark_images", map[string]any{"template_id": template.ID, "images": []string{fmt.Sprintf("https://erp.example.com/files/%d/upload/image.png", f.other.ID)}}, ""); w.Code != 403 {
		t.Fatal(w.Body.String())
	}
	// A saved watermarked image gets a renewed URL when submitting the draft.
	expires := time.Now().Add(time.Hour)
	f.app.DB.Model(f.user).Updates(map[string]any{"vip_level": 1, "vip_expire_at": expires})
	shop := f.shop(t, f.user.ID, "mark-submit")
	parsed, _ := url.Parse(images[0].(string))
	oldLink := "https://erp.example.com" + parsed.Path + "?expires=1&signature=old"
	w = f.request(t, "POST", "/api.product.ai/submit", map[string]any{"shop_ids": []uint64{shop.ID}, "items": []any{map[string]any{"name": "Marked", "offer_id": "marked-1", "price": "50", "description_category_id": 123, "type_id": 456, "images": []string{oldLink}}}}, "marked-renew")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var detail model.ImportLogItem
	f.app.DB.First(&detail)
	if bytes.Contains(detail.RawJSON, []byte("signature=old")) {
		t.Fatal("watermark link not renewed")
	}
}

func TestListingImageEditorUsesOwnedExpiredURLsAndSeparateOutputs(t *testing.T) {
	f := setup(t)
	f.app.Config.PublicURL = "https://erp.example.com"
	original := image.NewRGBA(image.Rect(0, 0, 160, 80))
	var content bytes.Buffer
	_ = png.Encode(&content, original)
	key, err := f.app.StoreFile(f.user.ID, "upload", content.Bytes(), ".png")
	if err != nil {
		t.Fatal(err)
	}
	source := "https://erp.example.com/files/" + key + "?expires=1&signature=expired"
	body := map[string]any{"images": []string{source}, "edit": map[string]any{"ratio": "3:4", "fit": "cover", "crop": map[string]any{"x": 10, "y": 10, "width": 80, "height": 80}}}
	w := f.request(t, "POST", "/api.product.listing/edit_images", body, "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	output := dataMap(t, w)["images"].([]any)[0].(string)
	parsed, _ := url.Parse(output)
	outKey := parsed.Path[len("/files/"):]
	if outKey == key {
		t.Fatal("overwrote original")
	}
	img, e := f.app.ReadImage(context.Background(), f.user.ID, outKey)
	if e != nil || img.Bounds().Dx() != 900 || img.Bounds().Dy() != 1200 {
		t.Fatal("incorrect ratio output", e)
	}
	img, e = f.app.ReadImage(context.Background(), f.user.ID, key)
	if e != nil || img.Bounds().Dx() != 160 {
		t.Fatal("original changed")
	}
	body["images"] = []string{fmt.Sprintf("https://erp.example.com/files/%d/upload/test.png", f.other.ID)}
	if w = f.request(t, "POST", "/api.product.listing/edit_images", body, ""); w.Code != 403 {
		t.Fatal("foreign source accepted", w.Body.String())
	}
	body["images"] = []string{"http://127.0.0.1/image.png"}
	if w = f.request(t, "POST", "/api.product.listing/edit_images", body, ""); w.Code == 200 {
		t.Fatal("private source accepted")
	}
	body["images"] = []string{source}
	body["edit"] = map[string]any{"rotate": 45}
	if w = f.request(t, "POST", "/api.product.listing/edit_images", body, ""); w.Code == 200 {
		t.Fatal("invalid rotation accepted")
	}
}
