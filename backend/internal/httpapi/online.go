package httpapi

import (
	"gorm.io/gorm"
	"ozon-erp/backend/internal/service"
)

var readyStatuses = []string{"created", "ready", "imported", "price_sent", "processing", "pending", "moderating", "moderated"}
var errorStatuses = []string{"error", "failed", "failed_moderation", "import_failed"}
var offlineStatuses = []string{"not_selling", "hidden", "offline", "out_of_stock"}

func onlineStatusQuery(q *gorm.DB, group string) *gorm.DB {
	switch group {
	case "archived":
		return q.Where("archived = 1 OR status = 'archived'")
	case "selling":
		return q.Where("archived = 0 AND status = 'selling' AND has_error = 0")
	case "error":
		return q.Where("archived = 0 AND status <> 'archived' AND (has_error = 1 OR status IN ?)", errorStatuses)
	case "ready":
		return q.Where("archived = 0 AND has_error = 0 AND status IN ?", readyStatuses)
	case "offline":
		return q.Where("archived = 0 AND has_error = 0 AND status IN ?", offlineStatuses)
	case "other":
		known := append([]string{"archived", "selling"}, readyStatuses...)
		known = append(known, errorStatuses...)
		known = append(known, offlineStatuses...)
		return q.Where("archived = 0 AND has_error = 0 AND status NOT IN ?", known)
	}
	return q
}
func onlineProductStatus(m map[string]any) string {
	if service.Uint(m["archived"]) == 1 || service.Str(m["status"]) == "archived" {
		return "archived"
	}
	if service.Uint(m["has_error"]) == 1 {
		return "error"
	}
	status := service.Str(m["status"])
	if status == "selling" {
		return "selling"
	}
	for group, values := range map[string][]string{"ready": readyStatuses, "error": errorStatuses, "offline": offlineStatuses} {
		for _, v := range values {
			if v == status {
				return group
			}
		}
	}
	return "other"
}
