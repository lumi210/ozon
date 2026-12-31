package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"ozon-erp/backend/pkg/platform/ozon"
)

func TestSelectRefineCategoryRetriesAValidPlatformOption(t *testing.T) {
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/description-category/tree" {
			t.Errorf("unexpected platform path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"result":[{"description_category_id":123,"type_id":456,"type_name":"台灯"}]}`)
	}))
	defer platform.Close()
	app := &App{Ozon: ozon.New(platform.URL)}
	choices := 0
	category, kind, path, err := app.selectRefineCategory(context.Background(), ozon.Credentials{}, map[string]any{"title": "桌面阅读台灯"}, map[string]any{}, func(input any) (map[string]any, error) {
		choices++
		data, ok := input.(map[string]any)
		if !ok || data["index_rule"] != "index is 1-based; the first option is 1" {
			t.Fatalf("missing category response contract: %#v", input)
		}
		if choices == 1 {
			return map[string]any{"match": false}, nil
		}
		if data["review"] == nil {
			t.Fatal("second category attempt must include a review request")
		}
		return map[string]any{"match": "true", "index": "1"}, nil
	})
	if err != nil || category != 123 || kind != 456 || path != "台灯" || choices != 2 {
		t.Fatalf("category=%d type=%d path=%q choices=%d err=%v", category, kind, path, choices, err)
	}
}

func TestCategoryChoiceAcceptsOnlyExplicitValidOneBasedSelection(t *testing.T) {
	tests := []struct {
		name string
		out  map[string]any
		want int
		ok   bool
	}{
		{name: "boolean", out: map[string]any{"match": true, "index": float64(1)}, want: 1, ok: true},
		{name: "string flag", out: map[string]any{"match": "true", "index": "2"}, want: 2, ok: true},
		{name: "index without redundant flag", out: map[string]any{"index": float64(2)}, want: 2, ok: true},
		{name: "selected index alias", out: map[string]any{"match": true, "selected_index": "1"}, want: 1, ok: true},
		{name: "explicit uncertainty", out: map[string]any{"match": false, "index": float64(1)}, ok: false},
		{name: "zero index", out: map[string]any{"match": true, "index": float64(0)}, ok: false},
		{name: "out of range", out: map[string]any{"match": true, "index": float64(3)}, ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := categoryChoice(tt.out, 2)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("categoryChoice(%v) = %d, %v; want %d, %v", tt.out, got, ok, tt.want, tt.ok)
			}
		})
	}
}
