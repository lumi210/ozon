package admin

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
)

type User struct {
	DistributorID  uint64     `gorm:"index" json:"distributor_id"`
	ID             uint64     `gorm:"primaryKey" json:"id"`
	Username       string     `gorm:"size:64;uniqueIndex" json:"username"`
	PasswordHash   string     `gorm:"size:120" json:"-"`
	TOTPSecret     []byte     `json:"-"`
	LastTOTPStep   int64      `json:"-"`
	Permissions    model.JSON `json:"permissions"`
	Status         int        `json:"status"`
	FailedAttempts int        `json:"-"`
	LockedUntil    *time.Time `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
}

func (User) TableName() string { return "admin_user" }

type Session struct {
	ID            uint64 `gorm:"primaryKey"`
	UserID        uint64 `gorm:"index"`
	SessionID     string `gorm:"size:32;uniqueIndex"`
	IdleExpiresAt time.Time
	ExpiresAt     time.Time
	Revoked       bool
	IP            string `gorm:"size:45"`
	CreatedAt     time.Time
}

func (Session) TableName() string { return "admin_session" }

type Audit struct {
	ID          uint64    `gorm:"primaryKey" json:"id"`
	UserID      uint64    `gorm:"index" json:"admin_user_id"`
	Action      string    `gorm:"size:120" json:"action"`
	TargetID    string    `gorm:"size:80" json:"target_id"`
	IP          string    `gorm:"size:45" json:"ip"`
	TraceID     string    `gorm:"size:64" json:"trace_id"`
	RequestHash string    `gorm:"size:64" json:"request_hash"`
	Result      string    `gorm:"size:24" json:"result"`
	CreatedAt   time.Time `json:"created_at"`
}

func (Audit) TableName() string { return "admin_audit_log" }

type ConfigRevision struct {
	ID        uint64 `gorm:"primaryKey"`
	Key       string `gorm:"size:80;index"`
	Version   int64
	Value     model.JSON
	AdminID   uint64
	CreatedAt time.Time
}

func (ConfigRevision) TableName() string { return "config_revision" }

type Approval struct {
	ID          uint64     `gorm:"primaryKey" json:"id"`
	RequesterID uint64     `json:"requester_id"`
	ApproverID  uint64     `json:"approver_id"`
	Action      string     `gorm:"size:80" json:"action"`
	Payload     model.JSON `json:"payload"`
	PayloadHash string     `gorm:"size:64" json:"payload_hash"`
	Status      string     `gorm:"size:24;index" json:"status"`
	Reason      string     `gorm:"size:500" json:"reason"`
	ExpiresAt   time.Time  `json:"expires_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (Approval) TableName() string { return "approval" }

func Models() []any { return []any{&User{}, &Session{}, &Audit{}, &ConfigRevision{}, &Approval{}} }

type Server struct {
	App     *service.App
	DB      *gorm.DB
	Key     []byte
	Router  *gin.Engine
	CIDRs   []string
	limiter map[string]int
	setupMu sync.Mutex
}
type claims struct {
	jwt.RegisteredClaims
	SessionID string `json:"sid"`
}

func New(app *service.App, db *gorm.DB, key []byte) (*Server, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("admin JWT key must be 32 bytes")
	}
	if hmac.Equal(key, app.Config.JWTSecret) {
		return nil, fmt.Errorf("admin and app JWT keys must differ")
	}
	gin.SetMode(gin.ReleaseMode)
	s := &Server{App: app, DB: db, Key: key, Router: gin.New(), CIDRs: app.Config.AdminCIDRs}
	_ = s.Router.SetTrustedProxies(nil)
	s.Router.Use(gin.Recovery(), s.network)
	s.registerConsole()
	s.Router.POST("/admin.api.auth/login", s.login)
	s.Router.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	group := s.Router.Group("/")
	group.Use(s.auth)
	group.GET("/admin.api.auth/info", func(c *gin.Context) { ok(c, c.MustGet("admin").(User)) })
	group.POST("/admin.api.auth/logout", func(c *gin.Context) {
		if err := s.DB.Model(&Session{}).Where("session_id = ?", c.GetString("sid")).Update("revoked", true).Error; err != nil {
			fail(c, 500, "退出失败")
			return
		}
		ok(c, nil)
	})
	group.GET("/admin.api.tenant/lists", s.permit("admin:tenant:read"), s.tenants)
	group.GET("/admin.api.tenant/detail", s.permit("admin:tenant:read"), s.tenantDetail)
	s.registerManagement(group)
	s.registerDistributors(group)
	group.GET("/admin.api.config/lists", s.permit("admin:config:read"), s.configs)
	group.POST("/admin.api.config/save", s.permit("admin:config:write"), s.saveConfig)
	group.GET("/admin.api.ai_image/config", s.permit("admin:config:read"), s.aiImageSettings)
	group.POST("/admin.api.ai_image/config", s.permit("admin:config:write"), s.saveAIImageSettings)
	group.GET("/admin.api.ai_image/models", s.permit("admin:config:write"), s.aiImageModels)
	group.GET("/admin.api.audit/lists", s.permit("admin:audit:read"), s.audits)
	group.GET("/admin.api.approval/lists", s.permit("admin:approval:read"), s.approvals)
	group.POST("/admin.api.approval/request", s.permit("admin:approval:request"), s.requestApproval)
	group.POST("/admin.api.approval/approve", s.permit("admin:approval:approve"), s.approve)
	s.Router.NoRoute(func(c *gin.Context) { fail(c, 404, "接口不存在") })
	return s, nil
}
func (s *Server) network(c *gin.Context) {
	allowed := false
	ip, err := netip.ParseAddr(c.ClientIP())
	if err == nil {
		for _, raw := range s.CIDRs {
			prefix, e := netip.ParsePrefix(strings.TrimSpace(raw))
			if e == nil && prefix.Contains(ip.Unmap()) {
				allowed = true
				break
			}
		}
	}
	if !allowed {
		fail(c, 403, "后台仅限白名单网络访问")
		c.Abort()
		return
	}
	if origin := c.GetHeader("Origin"); origin != "" && origin != "http://"+c.Request.Host && origin != "https://"+c.Request.Host {
		fail(c, 403, "不允许的请求来源")
		c.Abort()
		return
	}
	c.Request.Body = httpBodyLimit(c)
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("X-Frame-Options", "DENY")
	c.Header("Referrer-Policy", "no-referrer")
	c.Next()
}
func (s *Server) auth(c *gin.Context) {
	var claim claims
	raw := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	_, err := jwt.ParseWithClaims(raw, &claim, func(_ *jwt.Token) (any, error) { return s.Key, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("ozon-erp-admin"), jwt.WithAudience("admin"), jwt.WithExpirationRequired())
	if err != nil {
		fail(c, 401, "后台登录已过期")
		c.Abort()
		return
	}
	id, _ := strconv.ParseUint(claim.Subject, 10, 64)
	var session Session
	if err := s.DB.Where("user_id = ? AND session_id = ? AND revoked = ? AND idle_expires_at > ? AND expires_at > ?", id, claim.SessionID, false, time.Now().UTC(), time.Now().UTC()).Take(&session).Error; err != nil {
		fail(c, 401, "后台会话已过期")
		c.Abort()
		return
	}
	var user User
	if err := s.DB.Where("id = ? AND status = 1", id).Take(&user).Error; err != nil {
		fail(c, 403, "后台账号不可用")
		c.Abort()
		return
	}
	if err := s.DB.Model(&session).Update("idle_expires_at", time.Now().UTC().Add(30*time.Minute)).Error; err != nil {
		fail(c, 503, "会话服务不可用")
		c.Abort()
		return
	}
	if user.DistributorID > 0 {
		var d model.Distributor
		if s.App.DB.Where("id = ? AND status = 1", user.DistributorID).Take(&d).Error != nil {
			fail(c, 403, "分销商已停用")
			c.Abort()
			return
		}
	}
	c.Set("admin", user)
	c.Set("sid", claim.SessionID)
	c.Next()
}
func (s *Server) permit(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := c.MustGet("admin").(User)
		if user.DistributorID > 0 {
			fail(c, 403, "分销商无平台管理权限")
			c.Abort()
			return
		}
		var permissions []string
		_ = json.Unmarshal(user.Permissions, &permissions)
		for _, v := range permissions {
			if v == permission {
				c.Next()
				return
			}
		}
		fail(c, 403, "没有后台操作权限")
		c.Abort()
	}
}
func ok(c *gin.Context, data any) {
	if data == nil {
		data = gin.H{}
	}
	c.JSON(200, gin.H{"code": 1, "msg": "ok", "data": data})
}
func fail(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"code": status, "msg": message, "data": gin.H{}})
}

func TOTP(secret string, step int64) (string, error) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimRight(secret, "=")))
	if err != nil {
		return "", err
	}
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(step))
	h := hmac.New(sha1.New, key)
	h.Write(b[:])
	sum := h.Sum(nil)
	offset := sum[len(sum)-1] & 15
	value := (binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff) % 1000000
	return fmt.Sprintf("%06d", value), nil
}
func VerifyTOTP(secret, code string, last int64) (int64, bool) {
	if len(code) != 6 {
		return 0, false
	}
	step := time.Now().Unix() / 30
	for _, candidate := range []int64{step, step - 1, step + 1} {
		if candidate <= last {
			continue
		}
		expected, err := TOTP(secret, candidate)
		if err == nil && hmac.Equal([]byte(code), []byte(expected)) {
			return candidate, true
		}
	}
	return 0, false
}
func CreateUser(app *service.App, db *gorm.DB, username, password, secret string) (*User, string, error) {
	if username == "" || len(password) < 12 || len(password) > 72 {
		return nil, "", fmt.Errorf("admin username required; password must be 12–72 bytes")
	}
	if secret == "" {
		b := make([]byte, 20)
		if _, err := rand.Read(b); err != nil {
			return nil, "", err
		}
		secret = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
	}
	if _, err := TOTP(secret, 1); err != nil {
		return nil, "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}
	user := User{Username: username, PasswordHash: string(hash), Status: 1, Permissions: model.Encode([]string{"admin:tenant:read", "admin:config:read", "admin:config:write", "admin:audit:read", "admin:approval:read", "admin:approval:request", "admin:approval:approve"})}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		encrypted, err := app.Vault.Encrypt(secret, fmt.Sprintf("admin:%d:totp", user.ID))
		if err != nil {
			return err
		}
		return tx.Model(&user).Update("totp_secret", encrypted).Error
	})
	return &user, secret, err
}
