package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/netip"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/cryptox"
)

func allowedIP(ip string, cidrs []string) bool {
	address, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, raw := range cidrs {
		if prefix, err := netip.ParsePrefix(raw); err == nil && prefix.Contains(address.Unmap()) {
			return true
		}
		if match, err := netip.ParseAddr(raw); err == nil && match == address {
			return true
		}
	}
	return false
}
func (s *Server) receiveEvent(c *gin.Context, shop model.Shop, in Params) error {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	encoded, _ := json.Marshal(in["payload"])
	hash := cryptox.Hash(string(encoded))
	encrypted, err := s.App.Vault.Encrypt(string(encoded), fmt.Sprintf("event:%d:%s", shop.ID, hash))
	if err != nil {
		return err
	}
	return s.App.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		event := model.OzonEvent{ShopID: shop.ID, NotifyID: in.String("notify_id"), EventType: in.String("type"), PayloadHash: hash, PayloadJSON: model.Encode(map[string]any{"encrypted": base64.StdEncoding.EncodeToString(encrypted)})}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&event)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		biz := eventBiz(event.EventType)
		if biz == "" {
			return nil
		}
		_, err := s.App.NewTask(tx, shop.UserID, biz, "shop", []uint64{shop.ID}, map[string]any{"event_id": event.ID}, c.GetString("trace_id"))
		return err
	})
}
