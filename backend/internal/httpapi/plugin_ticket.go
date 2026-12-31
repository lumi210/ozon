package httpapi

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
)

// Only these operations can be delegated to the browser. A ticket authorizes
// one exact payload, for ten minutes, using the issuing session's permissions.
var pluginActions = map[string]bool{
	"POST /api.chrome/refine_prepare": true,
	"GET /api.ai/image_capabilities":  true, "POST /api.ai/image_batch": true, "GET /api.ai/image_results": true, "POST /api.chrome/refine_draft": true, "GET /api.ozon/category_tree": true,
	"GET /api.config/get_ozon_logistics":          true,
	"POST /api.tool/calc_profit":                  true,
	"POST /api.tool/calc_cp_profit":               true,
	"POST /api.chrome/publish_sku":                true,
	"GET /api.chrome/patrol_state":                true,
	"POST /api.chrome/listing_draft":              true,
	"GET /api.chrome/check_update":                true,
	"POST /api.chrome/check_data":                 true,
	"POST /api.chrome/collect":                    true,
	"POST /api.chrome/favorite":                   true,
	"GET /api.selection.plugin/rule_list":         true,
	"GET /api.product.favorite/skus":              true,
	"POST /api.product.favorite/toggle":           true,
	"POST /api.shop/set_cookies":                  true,
	"POST /api.kick_follow_sell/create":           true,
	"POST /api.kick_follow_sell/refresh":          true,
	"POST /api.kick_follow_sell/cancel":           true,
	"GET /api.product.import_logs/cookie_payload": true,
	"POST /api.product.import_logs/cookie_result": true,
}

type pluginTicket struct {
	jwt.RegisteredClaims
	Session service.Claims `json:"session"`
	Method  string         `json:"method"`
	Path    string         `json:"path"`
	ShopID  uint64         `json:"shop_id"`
	Hash    string         `json:"hash"`
}

func pluginShop(db *gorm.DB, p service.Principal, path string, body Params) (uint64, error) {
	switch path {
	case "/api.product.import_logs/cookie_payload", "/api.product.import_logs/cookie_result":
		var row model.ImportLog
		if err := service.Owned(db, "import_log", p.UserID).Where("id = ? AND import_type = ?", body.Uint("id"), "cookie").Take(&row).Error; err != nil {
			return 0, apperr.Missing()
		}
		return row.ShopID, nil
	case "/api.kick_follow_sell/refresh", "/api.kick_follow_sell/cancel", "/api.chrome/patrol_state":
		var row model.PatrolTask
		if err := service.Owned(db, "patrol_task", p.UserID).Where("task_id = ?", body.String("task_id")).Take(&row).Error; err != nil {
			return 0, apperr.Missing()
		}
		var scope Params
		if err := json.Unmarshal(row.ResultJSON, &scope); err != nil {
			return 0, err
		}
		return scope.Uint("shop_id"), nil
	}
	return body.Uint("shop_id"), nil
}

func (s *Server) registerPluginTickets() {
	s.add("POST", "/api.chrome/ticket", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		method, path := in.String("method"), in.String("path")
		if !pluginActions[method+" "+path] || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(in.String("body_hash")) {
			return nil, apperr.Bad("不支持的插件操作或数据摘要")
		}
		endpoint, ok := s.Endpoints[method+" "+path]
		if !ok || (endpoint.Atomic && !p.CanWrite()) {
			return nil, apperr.Forbidden()
		}
		shopID, err := pluginShop(db, p, path, Params{"shop_id": in["shop_id"], "id": in["resource_id"], "task_id": in["resource_id"]})
		if err != nil {
			return nil, err
		}
		if shopID > 0 {
			if _, err := service.Shop(db, p.UserID, shopID); err != nil {
				return nil, err
			}
		}
		if path == "/api.shop/set_cookies" || path == "/api.kick_follow_sell/create" || path == "/api.chrome/listing_draft" || path == "/api.chrome/publish_sku" {
			if shopID == 0 {
				return nil, apperr.Bad("操作需要绑定店铺")
			}
		}
		var parent service.Claims
		_, err = jwt.ParseWithClaims(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "), &parent, func(t *jwt.Token) (any, error) { return s.App.Config.JWTSecret, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithAudience("app"))
		if err != nil {
			return nil, apperr.Forbidden()
		}
		now := time.Now().UTC()
		expiry := now.Add(10 * time.Minute)
		if parent.ExpiresAt.Time.Before(expiry) {
			expiry = parent.ExpiresAt.Time
		}
		claims := pluginTicket{RegisteredClaims: jwt.RegisteredClaims{Issuer: "ozon-erp", Audience: jwt.ClaimStrings{"plugin-task"}, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(expiry), ID: cryptox.Random(20)}, Session: parent, Method: method, Path: path, ShopID: shopID, Hash: in.String("body_hash")}
		raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.App.Config.JWTSecret)
		return map[string]any{"ticket": raw, "expires_at": expiry}, err
	})
	s.add("POST", "/api.chrome/execute", true, false, func(c *gin.Context, db *gorm.DB, _ service.Principal, in Params) (any, error) {
		var ticket pluginTicket
		_, err := jwt.ParseWithClaims(in.String("ticket"), &ticket, func(t *jwt.Token) (any, error) { return s.App.Config.JWTSecret, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithAudience("plugin-task"), jwt.WithIssuer("ozon-erp"), jwt.WithExpirationRequired())
		if err != nil {
			return nil, apperr.New(401, "PLUGIN_TICKET_EXPIRED", "插件操作授权过期，请保持 ERP 登录后重试")
		}
		payload := in.String("payload")
		if len(payload) > 2<<20 || cryptox.Hash(payload) != ticket.Hash || !pluginActions[ticket.Method+" "+ticket.Path] {
			return nil, apperr.Forbidden()
		}
		decoder := json.NewDecoder(strings.NewReader(payload))
		decoder.UseNumber()
		body := Params{}
		if err := decoder.Decode(&body); err != nil || body == nil {
			return nil, apperr.Bad("插件参数格式错误")
		}
		// Reuse normal session/device/delegation checks; logout/freeze/revocation
		// invalidates already issued browser tickets too.
		parent, err := jwt.NewWithClaims(jwt.SigningMethodHS256, ticket.Session).SignedString(s.App.Config.JWTSecret)
		if err != nil {
			return nil, err
		}
		p, err := s.App.Authenticate(c.Request.Context(), parent, ticket.Session.DeviceID)
		if err != nil {
			return nil, err
		}
		shopID, err := pluginShop(db, p, ticket.Path, body)
		if err != nil {
			return nil, err
		}
		if shopID != ticket.ShopID {
			return nil, apperr.Forbidden()
		}
		if shopID > 0 {
			if _, err := service.Shop(db, p.UserID, shopID); err != nil {
				return nil, err
			}
		}
		endpoint, ok := s.Endpoints[ticket.Method+" "+ticket.Path]
		if !ok || (endpoint.Atomic && !p.CanWrite()) {
			return nil, apperr.Forbidden()
		}
		if err := s.limiter.Allow(c.Request.Context(), "plugin:"+ticket.Session.Subject, 60, time.Minute); err != nil {
			return nil, err
		}
		var data any
		// Consume before dispatch, including failed operations. A retry needs a new
		// ticket. No response or sensitive operation payload is persisted here.
		marker := model.Idempotency{UserID: p.UserID, Key: "plugin:" + ticket.ID, RequestHash: ticket.Hash, ExpireAt: &ticket.ExpiresAt.Time, RespJSON: model.JSON("null")}
		if err := db.Create(&marker).Error; err != nil {
			return nil, apperr.Conflict("插件授权已使用，请重新发起操作")
		}
		err = db.Transaction(func(tx *gorm.DB) error {
			var inner error
			data, inner = endpoint.Handler(c, tx, p, body)
			if inner != nil {
				return inner
			}
			return tx.Create(&model.AuditLog{UserID: p.ActorID, ActAsUserID: p.UserID, Module: "plugin", Action: ticket.Path, IP: c.ClientIP(), ReqDigest: ticket.Hash, Result: "success"}).Error
		})
		return data, err
	})
}
