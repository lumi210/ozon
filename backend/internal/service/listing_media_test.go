package service

import (
	"net/url"
	"strings"
	"testing"
)

func TestListingMediaSignaturePurposeAndScope(t *testing.T) {
	a := &App{}
	a.Config.PublicURL = "https://example.com"
	a.Config.JWTSecret = []byte(strings.Repeat("x", 32))
	link := a.ListingMediaURL(7, "7/upload/20261128/image.png")
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if _, err = a.VerifyFile("7/upload/20261128/image.png", q.Get("expires"), q.Get("signature")); err != nil {
		t.Fatal(err)
	}
	if _, err = a.VerifyFile("7/template/20261128/image.png", q.Get("expires"), q.Get("signature")); err == nil {
		t.Fatal("signature reused for other purpose")
	}
	if a.ListingMediaURL(8, "7/upload/20261128/image.png") != "" {
		t.Fatal("cross user link")
	}
}
