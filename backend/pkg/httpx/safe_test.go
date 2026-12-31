package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestSSRFNetworksAndRedirects(t *testing.T) {
	for _, url := range []string{"file:///etc/passwd", "https://user:pass@example.com/image", "http://127.0.0.1/image", "http://[::ffff:127.0.0.1]/image", "http://169.254.169.254/metadata", "https://10.0.0.1/image", "http://example.com:8080/image"} {
		if ValidateURL(url) == nil {
			t.Fatalf("unsafe URL accepted: %s", url)
		}
	}
	for _, ip := range []string{"0.0.0.0", "100.64.0.1", "198.18.0.1", "::1", "fe80::1", "fd00::1", "64:ff9b::7f00:1"} {
		if public(netip.MustParseAddr(ip)) {
			t.Fatalf("unsafe network allowed: %s", ip)
		}
	}
	if err := ValidateURL("https://images.example.com/path.png"); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("private server must never be contacted") }))
	defer server.Close()
	if _, err := SafeClient().Get(server.URL); err == nil {
		t.Fatal("dial-time private IP accepted")
	}
	client := SafeClient()
	req, _ := http.NewRequest("GET", "http://127.0.0.1", nil)
	if err := client.CheckRedirect(req, []*http.Request{{}}); err == nil {
		t.Fatal("private redirect accepted")
	}
}
