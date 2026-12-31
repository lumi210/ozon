package service

import (
	"context"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
	"time"
)

func (a *App) ConsumeAdminView(ctx context.Context, raw, device, ip string) (*Tokens, error) {
	if len(raw) != 64 || device == "" || len(device) > 64 {
		return nil, apperr.Bad("查看凭证无效")
	}
	var result *Tokens
	err := a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var ticket model.AdminViewTicket
		if Locked(tx).Where("ticket_hash = ? AND used_at IS NULL AND expires_at > ?", cryptox.Hash(raw), time.Now().UTC()).Take(&ticket).Error != nil {
			return apperr.New(401, "INVALID_TICKET", "查看链接已使用或过期，请从后台重新进入")
		}
		var user model.User
		if tx.Where("id = ? AND status = 1 AND deleted_at IS NULL", ticket.UserID).Take(&user).Error != nil {
			return apperr.Forbidden()
		}
		expiry := time.Now().UTC().Add(30 * time.Minute)
		session := model.UserSession{UserID: user.ID, SessionID: cryptox.Random(16), DeviceID: device, IP: ip, RefreshTokenHash: cryptox.Hash(cryptox.Random(64)), RefreshExpireAt: &expiry}
		if err := tx.Create(&session).Error; err != nil {
			return err
		}
		updated := tx.Model(&ticket).Where("used_at IS NULL AND expires_at > ?", time.Now().UTC()).Updates(map[string]any{"used_at": Now(), "session_id": session.SessionID})
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return apperr.Forbidden()
		}
		var err error
		result, err = a.issue(session, user, ticket.AdminID)
		if err != nil {
			return err
		}
		result.ExpiresIn = 1800
		return tx.Create(&model.AuditLog{Module: "admin", Action: "tenant.enter.consume", TargetID: session.SessionID, IP: ip, UA: "admin-view", Result: "success"}).Error
	})
	return result, err
}
