package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
)

type Claims struct {
	AdminID uint64 `json:"admin_view,omitempty"`
	jwt.RegisteredClaims
	SessionID string `json:"sid"`
	DeviceID  string `json:"dev"`
	ActAs     uint64 `json:"act_as,omitempty"`
}
type Tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	User         any    `json:"user"`
}

func (a *App) Issue(session model.UserSession, user model.User) (*Tokens, error) {
	return a.issue(session, user, 0)
}
func (a *App) issue(session model.UserSession, user model.User, adminID uint64) (*Tokens, error) {
	now := time.Now().UTC()
	claims := Claims{RegisteredClaims: jwt.RegisteredClaims{Subject: strconv.FormatUint(user.ID, 10), Issuer: "ozon-erp", Audience: jwt.ClaimStrings{"app"}, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(2 * time.Hour)), ID: cryptox.Random(16)}, SessionID: session.SessionID, DeviceID: session.DeviceID, ActAs: session.ActAsUserID}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(a.Config.JWTSecret)
	if adminID > 0 {
		claims.AdminID = adminID
		claims.ExpiresAt = jwt.NewNumericDate(*session.RefreshExpireAt)
		token, err = jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(a.Config.JWTSecret)
	}
	return &Tokens{AccessToken: token, ExpiresIn: 7200, User: UserView(user)}, err
}
func UserView(u model.User) any {
	m := Map(u)
	if len(u.Mobile) >= 7 {
		m["mobile"] = u.Mobile[:3] + "****" + u.Mobile[len(u.Mobile)-4:]
	}
	return m
}
func (a *App) Authenticate(ctx context.Context, token, device string) (Principal, error) {
	deny := apperr.New(401, "UNAUTHORIZED", "登录已过期，请重新登录")
	var claims Claims
	_, err := jwt.ParseWithClaims(token, &claims, func(t *jwt.Token) (any, error) { return a.Config.JWTSecret, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithAudience("app"), jwt.WithIssuer("ozon-erp"), jwt.WithExpirationRequired())
	if err != nil || device == "" || device != claims.DeviceID {
		return Principal{}, deny
	}
	userID, _ := strconv.ParseUint(claims.Subject, 10, 64)
	if userID == 0 {
		return Principal{}, deny
	}
	var session model.UserSession
	if err := a.DB.WithContext(ctx).Where("session_id = ? AND user_id = ? AND device_id = ? AND revoked_at IS NULL AND refresh_expire_at > ?", claims.SessionID, userID, device, time.Now().UTC()).Take(&session).Error; err != nil {
		return Principal{}, deny
	}
	var user model.User
	if err := a.DB.WithContext(ctx).Where("id = ? AND status = 1 AND deleted_at IS NULL", userID).Take(&user).Error; err != nil {
		return Principal{}, deny
	}
	p := Principal{UserID: userID, ActorID: userID, SessionID: session.SessionID, DeviceID: device, Role: 3}
	if claims.AdminID > 0 {
		var ticket model.AdminViewTicket
		if a.DB.WithContext(ctx).Where("session_id = ? AND admin_id = ? AND user_id = ? AND used_at IS NOT NULL", session.SessionID, claims.AdminID, userID).Take(&ticket).Error != nil {
			return Principal{}, deny
		}
		p.AdminID = claims.AdminID
		p.Role = 1
	}
	if claims.ActAs > 0 {
		var grant model.Delegation
		if err := a.DB.WithContext(ctx).Where("owner_user_id = ? AND member_user_id = ? AND status = 1", claims.ActAs, userID).Take(&grant).Error; err != nil {
			return Principal{}, apperr.Forbidden()
		}
		var target model.User
		if err := a.DB.WithContext(ctx).Where("id = ? AND status = 1 AND deleted_at IS NULL", claims.ActAs).Take(&target).Error; err != nil {
			return Principal{}, apperr.Forbidden()
		}
		p.UserID = claims.ActAs
		p.Role = grant.Role
	}
	return p, nil
}
func PasswordValid(password string) bool { return len(password) >= 8 && len(password) <= 72 }
func (a *App) CreateUser(db *gorm.DB, mobile, password, nickname string) (*model.User, error) {
	if !regexp.MustCompile(`^\+?[0-9]{8,20}$`).MatchString(mobile) || !PasswordValid(password) {
		return nil, apperr.Bad("手机号格式错误，或密码长度不在 8～72 字节之间")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	u := model.User{Mobile: mobile, PasswordHash: string(hash), Nickname: nickname, InviteCode: strings.ToUpper(cryptox.Random(6)), Status: 1}
	if u.Nickname == "" {
		u.Nickname = "卖家" + mobile[len(mobile)-4:]
	}
	if err := db.Create(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(err.Error(), "UNIQUE") {
			return nil, apperr.Conflict("该手机号已注册")
		}
		return nil, err
	}
	return &u, nil
}
func (a *App) Login(ctx context.Context, account, password, device, ip, ua string) (*Tokens, error) {
	if device == "" || len(device) > 64 {
		return nil, apperr.Bad("device_id 必填且最多 64 字符")
	}
	var result *Tokens
	err := a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := Locked(tx).Where("mobile = ? AND status = 1 AND deleted_at IS NULL", account).Take(&user).Error; err != nil {
			// Equal-cost verification for unknown accounts reduces account enumeration.
			_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$7EqJtq98hPqEX7fNZaFWoO5ycKVxLLYMneDvUPcujMtySaU6NpVyK"), []byte(password))
			return apperr.New(401, "INVALID_CREDENTIALS", "账号或密码错误")
		}
		if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
			return apperr.New(401, "INVALID_CREDENTIALS", "账号或密码错误")
		}
		limit := int64(2)
		var plan model.VipPlan
		if user.VipExpireAt != nil && user.VipExpireAt.After(time.Now()) && tx.Where("level = ? AND status = 1", user.VipLevel).Take(&plan).Error == nil {
			limit = plan.DeviceLimit
		}
		var existing int64
		if err := tx.Model(&model.UserDevice{}).Where("user_id = ? AND device_id = ?", user.ID, device).Count(&existing).Error; err != nil {
			return err
		}
		var total int64
		if err := tx.Model(&model.UserDevice{}).Where("user_id = ?", user.ID).Count(&total).Error; err != nil {
			return err
		}
		if existing == 0 && limit > 0 && total >= limit {
			return apperr.New(403, "DEVICE_LIMIT", "设备数量已达上限，请先移除其他设备")
		}
		d := model.UserDevice{UserID: user.ID, DeviceID: device, IP: ip, UA: truncate(ua, 255), LastActiveAt: Now()}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}, {Name: "device_id"}}, DoUpdates: clause.AssignmentColumns([]string{"ip", "ua", "last_active_at"})}).Create(&d).Error; err != nil {
			return err
		}
		refresh := cryptox.Random(64)
		session := model.UserSession{UserID: user.ID, SessionID: cryptox.Random(16), DeviceID: device, IP: ip, RefreshTokenHash: cryptox.Hash(refresh), RefreshExpireAt: future(30 * 24 * time.Hour)}
		if err := tx.Create(&session).Error; err != nil {
			return err
		}
		if err := tx.Model(&user).Update("last_login_at", Now()).Error; err != nil {
			return err
		}
		var err error
		result, err = a.Issue(session, user)
		if err == nil {
			result.RefreshToken = refresh
		}
		return err
	})
	return result, err
}
func (a *App) Refresh(ctx context.Context, raw, device string) (*Tokens, error) {
	if len(raw) != 128 || device == "" {
		return nil, apperr.New(401, "INVALID_REFRESH", "刷新凭证无效")
	}
	var result *Tokens
	var authErr error
	err := a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		hash := cryptox.Hash(raw)
		var old model.RefreshHistory
		if tx.Where("token_hash = ?", hash).Take(&old).Error == nil {
			if err := tx.Model(&model.UserSession{}).Where("session_id = ?", old.SessionID).Update("revoked_at", Now()).Error; err != nil {
				return err
			}
			authErr = apperr.New(401, "REFRESH_REUSED", "检测到刷新凭证重复使用，请重新登录")
			return nil
		}
		var session model.UserSession
		if err := Locked(tx).Where("refresh_token_hash = ? AND device_id = ? AND revoked_at IS NULL AND refresh_expire_at > ?", hash, device, time.Now().UTC()).Take(&session).Error; err != nil {
			authErr = apperr.New(401, "INVALID_REFRESH", "刷新凭证已过期")
			return nil
		}
		var user model.User
		if err := tx.Where("id = ? AND status = 1 AND deleted_at IS NULL", session.UserID).Take(&user).Error; err != nil {
			authErr = apperr.New(401, "INVALID_REFRESH", "账号已停用")
			return nil
		}
		if err := tx.Create(&model.RefreshHistory{SessionID: session.SessionID, TokenHash: hash, ExpiresAt: *session.RefreshExpireAt}).Error; err != nil {
			return err
		}
		refresh := cryptox.Random(64)
		session.RefreshTokenHash = cryptox.Hash(refresh)
		if err := tx.Model(&session).Update("refresh_token_hash", session.RefreshTokenHash).Error; err != nil {
			return err
		}
		var err error
		result, err = a.Issue(session, user)
		if err == nil {
			result.RefreshToken = refresh
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, authErr
}
func (a *App) SMSHash(mobile, scene, code string) string {
	h := hmac.New(sha256.New, a.Config.JWTSecret)
	h.Write([]byte(mobile + ":" + scene + ":" + code))
	return hex.EncodeToString(h.Sum(nil))
}
func (a *App) SendSMS(ctx context.Context, mobile, scene, ip string) (any, error) {
	if !regexp.MustCompile(`^\+?[0-9]{8,20}$`).MatchString(mobile) || !contains([]string{"register", "reset", "device"}, scene) {
		return nil, apperr.Bad("手机号或短信场景无效")
	}
	if a.Config.SMSURL == "" && a.Config.Env != "local" {
		return nil, apperr.Integration("短信")
	}
	var data map[string]any
	err := a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Locking the user (when present) plus API IP/mobile rate limits prevents bursts.
		var count int64
		if err := tx.Model(&model.SMSCode{}).Where("target = ? AND created_at > ?", mobile, time.Now().UTC().Add(-60*time.Second)).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return apperr.New(429, "SMS_RATE_LIMIT", "请在 60 秒后重试")
		}
		if err := tx.Model(&model.SMSCode{}).Where("target = ? AND created_at > ?", mobile, time.Now().UTC().Add(-24*time.Hour)).Count(&count).Error; err != nil {
			return err
		}
		if count >= 5 {
			return apperr.New(429, "SMS_DAILY_LIMIT", "今日短信发送次数已达上限")
		}
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if err != nil {
			return err
		}
		code := fmt.Sprintf("%06d", n.Int64())
		if a.Config.SMSURL != "" {
			body, _ := json.Marshal(map[string]string{"mobile": mobile, "scene": scene, "code": code})
			request, err := http.NewRequestWithContext(ctx, "POST", a.Config.SMSURL, bytes.NewReader(body))
			if err != nil {
				return err
			}
			request.Header.Set("Authorization", "Bearer "+a.Config.SMSToken)
			request.Header.Set("Content-Type", "application/json")
			resp, err := a.HTTP.Do(request)
			if err != nil {
				return apperr.Integration("短信")
			}
			resp.Body.Close()
			if resp.StatusCode/100 != 2 {
				return apperr.Integration("短信")
			}
		}
		if err := tx.Create(&model.SMSCode{Scene: scene, Target: mobile, CodeHash: a.SMSHash(mobile, scene, code), IP: ip, ExpireAt: future(5 * time.Minute)}).Error; err != nil {
			return err
		}
		data = map[string]any{"expires_in": 300}
		if a.Config.Env == "local" && a.Config.SMSURL == "" {
			data["dev_code"] = code
		}
		return nil
	})
	return data, err
}
func (a *App) ConsumeSMS(tx *gorm.DB, mobile, scene, code string) error {
	if len(code) != 6 {
		return apperr.Bad("短信验证码错误或已过期")
	}
	var sms model.SMSCode
	if err := Locked(tx).Where("target = ? AND scene = ? AND code_hash = ? AND used_at IS NULL AND expire_at > ?", mobile, scene, a.SMSHash(mobile, scene, code), time.Now().UTC()).Order("id DESC").Take(&sms).Error; err != nil {
		return apperr.Bad("短信验证码错误或已过期")
	}
	result := tx.Model(&model.SMSCode{}).Where("id = ? AND used_at IS NULL", sms.ID).Update("used_at", Now())
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return apperr.Conflict("验证码已使用")
	}
	return nil
}
func future(d time.Duration) *time.Time { v := time.Now().UTC().Add(d); return &v }
func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
