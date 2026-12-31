package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/config"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
	"ozon-erp/backend/pkg/platform/ozon"
)

type App struct {
	Config      config.Config
	DB          *gorm.DB
	Vault       *cryptox.Vault
	Ozon        *ozon.Client
	Performance *ozon.Performance
	HTTP        *http.Client
}

func New(c config.Config, db *gorm.DB) (*App, error) {
	v, err := cryptox.New(c.EncryptionKey)
	if err != nil {
		return nil, err
	}
	return &App{Config: c, DB: db, Vault: v, Ozon: ozon.New(c.OzonURL), Performance: ozon.NewPerformance(c.PerformanceURL), HTTP: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

type Principal struct {
	AdminID             uint64
	UserID, ActorID     uint64
	SessionID, DeviceID string
	Role                int64
}

func (p Principal) Delegated() bool { return p.ActorID != p.UserID }
func (p Principal) CanWrite() bool  { return p.AdminID == 0 && (!p.Delegated() || p.Role >= 2) }
func Locked(db *gorm.DB) *gorm.DB   { return db.Clauses(clause.Locking{Strength: "UPDATE"}) }
func Now() *time.Time               { t := time.Now().UTC(); return &t }
func Owned(db *gorm.DB, table string, userID uint64) *gorm.DB {
	q := db.Table(table).Where(map[string]any{"user_id": userID})
	if table == "shop" || table == "product" {
		q = q.Where("deleted_at IS NULL")
	}
	// Deleting a shop also makes its live products/orders inaccessible.
	if table != "shop" && (table == "product" || table == "order" || table == "refund" || table == "ad_campaign") {
		q = q.Where("shop_id IN (?)", db.Model(&model.Shop{}).Select("id").Where("user_id = ? AND deleted_at IS NULL", userID))
	}
	return q
}
func Shop(db *gorm.DB, userID, shopID uint64) (*model.Shop, error) {
	var shop model.Shop
	if err := Owned(db, "shop", userID).Where("id = ?", shopID).Take(&shop).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.Forbidden()
		}
		return nil, err
	}
	return &shop, nil
}
func CheckShops(db *gorm.DB, userID uint64, ids []uint64) error {
	for _, id := range Unique(ids) {
		if _, err := Shop(db, userID, id); err != nil {
			return err
		}
	}
	return nil
}
func CheckIDs(db *gorm.DB, table string, userID uint64, ids []uint64) error {
	ids = Unique(ids)
	if len(ids) == 0 {
		return apperr.Bad("请选择至少一条记录")
	}
	if len(ids) > 5000 {
		return apperr.Bad("单次最多操作 5000 条")
	}
	var count int64
	if err := Owned(db, table, userID).Where("id IN ?", ids).Count(&count).Error; err != nil {
		return err
	}
	if int(count) != len(ids) {
		return apperr.Forbidden()
	}
	return nil
}
func Unique(ids []uint64) []uint64 {
	out := make([]uint64, 0, len(ids))
	seen := map[uint64]bool{}
	for _, id := range ids {
		if id > 0 && !seen[id] {
			out = append(out, id)
			seen[id] = true
		}
	}
	return out
}
func (a *App) Credentials(shop *model.Shop) (ozon.Credentials, error) {
	key, err := a.Vault.Decrypt(shop.APIKeyEnc, fmt.Sprintf("shop:%d:api_key", shop.ID))
	if err != nil {
		return ozon.Credentials{}, err
	}
	return ozon.Credentials{ClientID: shop.APIClientID, APIKey: key}, nil
}
func Map(v any) map[string]any {
	b, _ := json.Marshal(v)
	m := map[string]any{}
	decoder := json.NewDecoder(strings.NewReader(string(b)))
	decoder.UseNumber()
	_ = decoder.Decode(&m)
	return m
}
func Uint(v any) uint64 {
	switch t := v.(type) {
	case json.Number:
		n, _ := strconv.ParseUint(t.String(), 10, 64)
		return n
	case float64:
		return uint64(t)
	case uint64:
		return t
	case string:
		n, _ := strconv.ParseUint(t, 10, 64)
		return n
	}
	return 0
}
func Str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func Bool(v any) bool { return v == true || Str(v) == "1" || Str(v) == "true" }
func Decode(data model.JSON, to any) error {
	if len(data) == 0 {
		return nil
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	return decoder.Decode(to)
}
func WithContext(ctx context.Context, db *gorm.DB) *gorm.DB { return db.WithContext(ctx) }
