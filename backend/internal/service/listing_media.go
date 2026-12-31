package service

import (
	"encoding/json"
	"gorm.io/gorm"
	"net/url"
	"ozon-erp/backend/internal/model"
	"strings"
)

// Renew uploaded media when a saved editor draft is finally submitted.
func (a *App) renewListingMedia(db *gorm.DB, user uint64, item map[string]any) error {
	cache := map[string]string{}
	var visit func(any) (any, error)
	visit = func(value any) (any, error) {
		switch v := value.(type) {
		case string:
			prefix := strings.TrimRight(a.Config.PublicURL, "/") + "/files/"
			if !strings.HasPrefix(v, prefix) {
				return v, nil
			}
			parsed, err := url.Parse(v)
			if err != nil {
				return v, nil
			}
			key := strings.TrimPrefix(parsed.Path, "/files/")
			watermark := a.ListingImageURL(user, key) != ""
			if a.ListingMediaURL(user, key) == "" && !watermark {
				return v, nil
			}
			if link := cache[key]; link != "" {
				return link, nil
			}
			link := ""
			if watermark {
				var row model.WatermarkLog
				if err := Owned(db, "watermark_log", user).Where("result_url = ?", key).Take(&row).Error; err != nil {
					return nil, err
				}
				link = a.ListingImageURL(user, key)
			} else {
				var row model.MediaRecord
				if err := Owned(db, "media_record", user).Where("url = ? AND source = ?", key, "upload").Take(&row).Error; err != nil {
					return nil, err
				}
				link = a.ListingMediaURL(user, key)
			}
			cache[key] = link
			return link, nil
		case []any:
			for i, entry := range v {
				next, err := visit(entry)
				if err != nil {
					return nil, err
				}
				v[i] = next
			}
			return v, nil
		case map[string]any:
			// Rich content is JSON encoded inside attribute 11254's string value.
			if Uint(v["id"]) == 11254 {
				if values, ok := v["values"].([]any); ok {
					for _, entry := range values {
						value := Map(entry)
						var content any
						if json.Unmarshal([]byte(Str(value["value"])), &content) == nil {
							updated, err := visit(content)
							if err != nil {
								return nil, err
							}
							encoded, err := json.Marshal(updated)
							if err != nil {
								return nil, err
							}
							if actual, ok := entry.(map[string]any); ok {
								actual["value"] = string(encoded)
							}
						}
					}
				}
			}
			for k, entry := range v {
				next, err := visit(entry)
				if err != nil {
					return nil, err
				}
				v[k] = next
			}
			return v, nil
		}
		return value, nil
	}
	_, err := visit(item)
	return err
}
