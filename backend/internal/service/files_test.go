package service

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"ozon-erp/backend/internal/config"
)

func TestListingImageLinksAreScopedAndLongLived(t *testing.T) {
	a := &App{Config: config.Config{DataDir: t.TempDir(), PublicURL: "https://erp.example", JWTSecret: []byte("test-secret")}}
	key := "42/watermark/20261126/test.png"
	link, err := url.Parse(a.listingImageURL(42, key))
	if err != nil || link.Host != "erp.example" {
		t.Fatal(link, err)
	}
	q := link.Query()
	if _, err := a.VerifyFile(key, q.Get("expires"), q.Get("signature")); err != nil {
		t.Fatal(err)
	}
	if a.listingImageURL(43, key) != "" || a.listingImageURL(42, "42/export/private.xlsx") != "" {
		t.Fatal("link escaped watermark ownership scope")
	}
	if _, err := a.VerifyFile("42/export/private.xlsx", q.Get("expires"), q.Get("signature")); err == nil {
		t.Fatal("signature reused for private file")
	}
	exp := strconv.FormatInt(time.Now().Add(24*time.Hour).Unix(), 10)
	if _, err := a.VerifyFile(key, exp, a.fileSignature(key, exp)); err == nil {
		t.Fatal("ordinary download accepted extended expiry")
	}
	exp = strconv.FormatInt(time.Now().Add(8*24*time.Hour).Unix(), 10)
	if _, err := a.VerifyFile(key, exp, a.fileSignature("listing-image:"+key, exp)); err == nil {
		t.Fatal("listing download accepted excessive expiry")
	}
}
