package ozon

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRetriesDoNotDuplicateWrites(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(503)
		fmt.Fprint(w, `{"message":"temporary failure secret-value"}`)
	}))
	defer server.Close()
	client := New(server.URL)
	err := client.Call(context.Background(), Credentials{"one", "secret-value"}, "/v1/chat/send/message", map[string]any{}, nil)
	if calls.Load() != 1 || err == nil || strings.Contains(err.Error(), "secret-value") {
		t.Fatal("write retried or key leaked", calls.Load(), err)
	}
	calls.Store(0)
	if err := client.Call(context.Background(), Credentials{"one", "secret-value"}, "/v3/product/list", map[string]any{}, nil); err == nil || calls.Load() != 4 {
		t.Fatal("read retries", calls.Load(), err)
	}
}
func TestMethodPrecisionAndCredentialRedirect(t *testing.T) {
	var redirected atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected.Add(1) }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/actions" {
			if r.Method != "GET" {
				t.Error("actions must use GET")
			}
			fmt.Fprint(w, `{"id":9007199254740993}`)
			return
		}
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	client := New(server.URL)
	var result map[string]any
	if err := client.Call(context.Background(), Credentials{"one", "secret"}, "/v1/actions", nil, &result); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(result["id"]) != "9007199254740993" {
		t.Fatal("platform identifier precision lost")
	}
	if err := client.Call(context.Background(), Credentials{"one", "secret"}, "/v1/chat/start", nil, nil); err == nil || redirected.Load() != 0 {
		t.Fatal("platform credential followed redirect")
	}
}
func TestPerformanceRefreshesExpiredTokenOnce(t *testing.T) {
	var tokens, requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/client/token" {
			id := tokens.Add(1)
			fmt.Fprintf(w, `{"access_token":"token%d","expires_in":3600}`, id)
			return
		}
		requests.Add(1)
		if r.Header.Get("Authorization") == "Bearer token1" {
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, `{"list":[]}`)
	}))
	defer server.Close()
	client := NewPerformance(server.URL)
	var result any
	if err := client.Call(context.Background(), "id", "secret", "GET", "/api/client/campaign", nil, &result); err != nil {
		t.Fatal(err)
	}
	if err := client.Call(context.Background(), "id", "secret", "GET", "/api/client/campaign", nil, &result); err != nil {
		t.Fatal(err)
	}
	if tokens.Load() != 2 || requests.Load() != 3 {
		t.Fatal(tokens.Load(), requests.Load())
	}
}
