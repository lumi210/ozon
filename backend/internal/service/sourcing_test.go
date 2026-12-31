package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSourcingCropAndGateway(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 400; x++ {
			img.Set(x, y, color.White)
		}
	}
	for y := 100; y < 350; y++ {
		for x := 160; x < 280; x++ {
			img.Set(x, y, color.RGBA{220, 30, 20, 255})
		}
	}
	crop := SuggestSourceCrop(img)
	if crop.X < 0.3 || crop.Y < 0.15 || crop.Width > 0.5 || crop.Height < 0.6 {
		t.Fatal(crop)
	}
	data, err := SourceJPEG(img, crop)
	if err != nil {
		t.Fatal(err)
	}
	out, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil || out.Bounds().Dx() >= 400 {
		t.Fatal(err)
	}
	if _, e := SourceJPEG(img, SourceCrop{X: 0.9, Width: 0.5, Height: 1}); e == nil {
		t.Fatal("invalid crop accepted")
	}
	ak := base64.RawURLEncoding.EncodeToString([]byte("12345678901234567890123456789012test-id"))
	id, secret, e := DecodeSourceAK(ak)
	if e != nil || id != "test-id" || len(secret) != 32 {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != sourceAPIPath || r.Header.Get("x-csk-sign") == "" || r.Header.Get("x-csk-ak") != "test-id" {
			t.Error("missing signed authorization")
		}
		var payload map[string]any
		json.NewDecoder(r.Body).Decode(&payload)
		if payload["imgBase64"] == "" || payload["imageUrl"] != nil {
			t.Error("must search actual cropped bytes")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"success":true,"model":{"data":[{"itemId":9007199254740993,"title":"Matched","currentPrice":12.5,"company":"Supplier"}]}}`))
	}))
	defer server.Close()
	rows, e := SearchSourceProducts(context.Background(), server.Client(), server.URL, ak, data, "")
	if e != nil || len(rows) != 1 || Str(rows[0]["itemId"]) != "9007199254740993" {
		t.Fatalf("%v %+v", e, rows)
	}
}
