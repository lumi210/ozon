package service

import (
	"path/filepath"
	"strings"
	"testing"

	"ozon-erp/backend/internal/config"
	"ozon-erp/backend/internal/database"
	"ozon-erp/backend/internal/model"
)

func TestPreviousSKUListingKeepsCreatedProductAndOriginalTask(t *testing.T) {
	db, err := database.Open(config.Config{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "listing.db")})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err = db.AutoMigrate(&model.ImportLog{}, &model.ImportLogItem{}); err != nil {
		t.Fatal(err)
	}
	old := model.ImportLog{UserID: 1, ShopID: 2, SourceSKU: "123", OfferID: "ORIGINAL", TaskID: "T-original", ImportStatus: "failed", FailReason: "商品已创建，后续设置未完成：库存失败"}
	if err = db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}
	// A more recent failed attempt must not hide the original created product.
	db.Create(&model.ImportLog{UserID: 1, ShopID: 2, SourceSKU: "123", OfferID: "SECOND", ImportStatus: "failed", FailReason: "SKU conflict"})
	err = checkPreviousSKUListing(db, 1, 2, "123")
	if err == nil || !strings.Contains(err.Error(), "T-original") || !strings.Contains(err.Error(), "ORIGINAL") {
		t.Fatal(err)
	}
	for _, args := range []struct {
		user, shop uint64
		sku        string
	}{{2, 2, "123"}, {1, 3, "123"}, {1, 2, "456"}} {
		if err := checkPreviousSKUListing(db, args.user, args.shop, args.sku); err != nil {
			t.Fatal("cross-shop/user/SKU isolation", err)
		}
	}
	db.Create(&model.ImportLog{UserID: 1, ShopID: 2, SourceSKU: "456", ImportStatus: "failed", FailReason: "price invalid"})
	if err := checkPreviousSKUListing(db, 1, 2, "456"); err != nil {
		t.Fatal("definitive failed creation must remain resubmittable", err)
	}
	db.Create(&model.ImportLog{UserID: 1, ShopID: 2, SourceSKU: "789", TaskID: "T-pending", ImportStatus: "pending"})
	if err := checkPreviousSKUListing(db, 1, 2, "789"); err == nil || !strings.Contains(err.Error(), "T-pending") {
		t.Fatal(err)
	}
}
