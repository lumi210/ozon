package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"ozon-erp/backend/pkg/platform/ozon"
)

func TestListingBrandUsesCanonicalDictionaryValue(t *testing.T) {
	for _, mode := range []string{"none", "custom"} {
		t.Run(mode, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				var payload map[string]any
				_ = json.NewDecoder(r.Body).Decode(&payload)
				switch r.URL.Path {
				case "/v1/description-category/attribute":
					fmt.Fprint(w, `{"result":[{"id":85,"name":"Бренд","dictionary_id":28732849}]}`)
				case "/v1/description-category/attribute/values/search":
					if payload["attribute_id"] != float64(85) {
						t.Error(payload)
					}
					// Actual production response: a synonym query can return the
					// canonical name, which must not match a custom brand choice.
					fmt.Fprint(w, `{"result":[{"id":126745801,"value":"Нет бренда"}]}`)
				default:
					t.Error("unexpected endpoint", r.URL.Path)
					w.WriteHeader(400)
				}
			}))
			defer server.Close()
			app := &App{Ozon: ozon.New(server.URL)}
			attr, id, name, err := app.listingBrandValue(context.Background(), ozon.Credentials{}, 1, 2, mode, "Без бренда")
			if mode == "custom" {
				if err == nil {
					t.Fatal("custom brands must match exactly")
				}
			} else if err != nil || attr != 85 || id != 126745801 || name != "Нет бренда" {
				t.Fatal(attr, id, name, err)
			}
		})
	}
}
