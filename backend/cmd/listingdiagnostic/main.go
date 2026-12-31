// listingdiagnostic reads the existing listing task and platform product state.
// It never submits products, images, or stock changes, and never prints credentials.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"ozon-erp/backend/internal/bootstrap"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
)

func main() {
	task := flag.String("task", "", "existing listing task ID")
	brands := flag.Bool("brands", false, "read category brand dictionaries")
	reconcile := flag.Bool("reconcile-local-sync", false, "repair completed listing ERP projection only, without platform writes")
	flag.Parse()
	if *task == "" {
		os.Exit(2)
	}
	ctx, cancel, app, err := bootstrap.Open()
	if err != nil {
		panic("diagnostic startup failed")
	}
	defer cancel()
	if *reconcile {
		if err := app.ReconcileListingSyncFailure(ctx, *task); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	var logs []model.ImportLog
	if err := app.DB.Where("task_id = ?", *task).Find(&logs).Error; err != nil {
		panic(err)
	}
	for _, log := range logs {
		shop, err := service.Shop(app.DB, log.UserID, log.ShopID)
		if err != nil {
			panic(err)
		}
		cred, err := app.Credentials(shop)
		if err != nil {
			panic("credentials unavailable")
		}
		var result map[string]any
		err = app.Ozon.Call(ctx, cred, "/v3/product/info/list", map[string]any{"offer_id": []string{log.OfferID}}, &result)
		out := map[string]any{"log_id": log.ID, "shop_id": log.ShopID, "offer_id": log.OfferID, "import_status": log.ImportStatus, "fail_reason": log.FailReason}
		var detail model.ImportLogItem
		if app.DB.Where("import_log_id = ?", log.ID).Take(&detail).Error == nil {
			var payload map[string]any
			_ = service.Decode(detail.RawJSON, &payload)
			out["listing_options"] = payload["_listing"]
		}
		if err != nil {
			out["error"] = err.Error()
		} else {
			var items []any
			for _, value := range func() []any { rows, _ := result["items"].([]any); return rows }() {
				row := service.Map(value)
				clean := map[string]any{}
				for _, key := range []string{"id", "product_id", "offer_id", "statuses", "errors", "stocks", "is_archived", "is_autoarchived", "price", "old_price", "min_price", "weight", "currency_code"} {
					if v, ok := row[key]; ok {
						clean[key] = v
					}
				}
				if *brands {
					category, typ := service.Uint(row["description_category_id"]), service.Uint(row["type_id"])
					clean["category"], clean["type"] = category, typ
					var attributes struct {
						Result []struct {
							ID           uint64 `json:"id"`
							Name         string `json:"name"`
							DictionaryID uint64 `json:"dictionary_id"`
						} `json:"result"`
					}
					if e := app.Ozon.Call(ctx, cred, "/v1/description-category/attribute", map[string]any{"description_category_id": category, "type_id": typ, "language": "DEFAULT"}, &attributes); e != nil {
						clean["brand_schema_error"] = e.Error()
					} else {
						var matching []any
						for _, attr := range attributes.Result {
							if attr.ID != 85 && attr.ID != 31 && attr.Name != "Бренд" {
								continue
							}
							entry := map[string]any{"id": attr.ID, "name": attr.Name, "dictionary_id": attr.DictionaryID}
							for _, query := range []string{"Нет бренда", "Без бренда"} {
								var values any
								if e := app.Ozon.Call(ctx, cred, "/v1/description-category/attribute/values/search", map[string]any{"description_category_id": category, "type_id": typ, "attribute_id": attr.ID, "value": query, "limit": 100, "language": "DEFAULT"}, &values); e != nil {
									entry[query] = e.Error()
								} else {
									entry[query] = values
								}
							}
							matching = append(matching, entry)
						}
						clean["brand_dictionaries"] = matching
					}
				}
				items = append(items, clean)
			}
			out["items"] = items
		}
		data, _ := json.Marshal(out)
		fmt.Println(string(data))
	}
}
