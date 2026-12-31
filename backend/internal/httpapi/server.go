package httpapi

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/database"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/cryptox"
)

//go:embed routes_gen.json
var routeJSON []byte

//go:embed console.html
var consoleHTML []byte

// Vite can emit shared chunks whose names start with an underscore.
//go:embed all:webdist
var frontendFiles embed.FS

type Route struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Title       string `json:"title"`
	Async       bool   `json:"async"`
	Implemented bool   `json:"implemented"`
}
type Handler func(*gin.Context, *gorm.DB, service.Principal, Params) (any, error)
type Endpoint struct {
	Handler        Handler
	Public, Atomic bool
}
type Server struct {
	App       *service.App
	Router    *gin.Engine
	Endpoints map[string]Endpoint
	Routes    []Route
	Redis     *redis.Client
	limiter   *Limiter
}

func New(app *service.App) (*Server, error) {
	gin.SetMode(gin.ReleaseMode)
	decimal.MarshalJSONWithoutQuotes = true
	s := &Server{App: app, Router: gin.New(), Endpoints: map[string]Endpoint{}}
	if app.Config.RedisURL != "" {
		options, err := redis.ParseURL(app.Config.RedisURL)
		if err != nil {
			return nil, err
		}
		s.Redis = redis.NewClient(options)
	}
	s.limiter = NewLimiter(s.Redis, app.Config.Env == "local")
	if err := s.Router.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	s.Router.Use(s.middleware(), bodyLimit)
	registry := prometheus.NewRegistry()
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "http_request_duration_seconds", Help: "HTTP duration by route and status", Buckets: prometheus.DefBuckets}, []string{"route", "method", "status"})
	registry.MustRegister(duration, prometheus.NewGoCollector(), prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
	s.Router.Use(func(c *gin.Context) {
		start := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		duration.WithLabelValues(route, c.Request.Method, strconv.Itoa(c.Writer.Status())).Observe(time.Since(start).Seconds())
	})
	s.register()
	s.add("POST", "/api.auth/admin_view", true, false, func(c *gin.Context, _ *gorm.DB, _ service.Principal, in Params) (any, error) {
		return s.App.ConsumeAdminView(c.Request.Context(), in.String("ticket"), c.GetHeader("X-Device-Id"), c.ClientIP())
	})
	if err := json.Unmarshal(routeJSON, &s.Routes); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i, r := range s.Routes {
		key := r.Method + " " + r.Path
		endpoint, ok := s.Endpoints[key]
		if !ok {
			endpoint = Endpoint{Handler: unimplemented(r.Title), Public: publicPath(r.Path)}
		} else {
			s.Routes[i].Implemented = true
		}
		s.Router.Handle(r.Method, r.Path, s.serve(endpoint))
		seen[key] = true
	}
	for key, endpoint := range s.Endpoints {
		if seen[key] {
			continue
		}
		parts := strings.SplitN(key, " ", 2)
		s.Router.Handle(parts[0], parts[1], s.serve(endpoint))
		s.Routes = append(s.Routes, Route{Method: parts[0], Path: parts[1], Implemented: true})
	}
	s.Router.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	s.Router.GET("/", s.frontend)
	webFiles, err := fs.Sub(frontendFiles, "webdist")
	if err != nil {
		return nil, err
	}
	s.Router.GET("/assets/*filepath", gin.WrapH(http.FileServer(http.FS(webFiles))))
	s.Router.GET("/downloads/*filepath", gin.WrapH(http.FileServer(http.FS(webFiles))))
	s.Router.GET("/dev/api", func(c *gin.Context) {
		if s.App.Config.Env != "local" {
			writeError(c, apperr.Missing())
			return
		}
		c.Data(200, "text/html; charset=utf-8", consoleHTML)
	})
	s.Router.GET("/readyz", s.ready)

	s.Router.GET("/metrics", gin.WrapH(promhttp.HandlerFor(registry, promhttp.HandlerOpts{})))
	s.Router.GET("/openapi.json", func(c *gin.Context) { c.JSON(200, s.OpenAPI()) })
	s.Router.GET("/api-manifest", func(c *gin.Context) {
		if s.App.Config.Env != "local" {
			c.Status(404)
			return
		}
		c.JSON(200, s.Routes)
	})
	s.Router.GET("/files/*filepath", s.download)
	s.Router.POST("/notify/ozon", s.webhook)
	s.Router.POST("/notify/pay", s.payNotify)
	s.Router.NoRoute(func(c *gin.Context) {
		if c.Request.Method == "GET" && frontendPath(c.Request.URL.Path) {
			s.frontend(c)
			return
		}
		writeError(c, apperr.Missing())
	})
	return s, nil
}

func frontendPath(path string) bool {
	if path == "/login" || path == "/dashboard" || path == "/tasks" || path == "/notifications" || path == "/vip" {
		return true
	}
	for _, prefix := range []string{"/product/", "/order/", "/actions/", "/ad/", "/shop/", "/source/", "/tool/", "/settings/", "/selection/", "/labeling/", "/vip/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func (s *Server) frontend(c *gin.Context) {
	page, err := frontendFiles.ReadFile("webdist/index.html")
	if err != nil {
		writeError(c, apperr.New(503, "FRONTEND_UNAVAILABLE", "请先构建前端"))
		return
	}
	c.Data(200, "text/html; charset=utf-8", page)
}
func (s *Server) add(method, path string, public, atomic bool, handler Handler) {
	s.Endpoints[method+" "+path] = Endpoint{handler, public, atomic}
}
func unimplemented(title string) Handler {
	return func(_ *gin.Context, _ *gorm.DB, _ service.Principal, _ Params) (any, error) {
		return nil, apperr.New(501, "FEATURE_NOT_IMPLEMENTED", title+"尚未实现")
	}
}
func publicPath(path string) bool {
	return strings.HasPrefix(path, "/api.auth/") || strings.HasPrefix(path, "/api.tool/calc_") || strings.HasPrefix(path, "/api.config/") || path == "/api.exchange_rate/index" || path == "/api.tool/get_category_by_sku" || strings.HasPrefix(path, "/api.ozon/")
}

func (s *Server) middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		trace := c.GetHeader("X-Trace-Id")
		if len(trace) < 8 || len(trace) > 64 || strings.ContainsAny(trace, "\r\n") {
			trace = cryptox.Random(16)
		}
		c.Set("trace_id", trace)
		c.Header("X-Trace-Id", trace)
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("Cache-Control", "no-store")
		if s.App.Config.Env != "local" {
			c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		origin := c.GetHeader("Origin")
		if origin != "" {
			allowed := origin == strings.TrimRight(s.App.Config.PublicURL, "/")
			// Side-loaded extension IDs vary. These two routes expose no tenant
			// data without a signed, payload-bound, single-use browser ticket.
			if (c.Request.URL.Path == "/api.chrome/execute" || c.Request.URL.Path == "/api.chrome/check_update") && regexp.MustCompile(`^chrome-extension://[a-p]{32}$`).MatchString(origin) {
				allowed = true
			}
			for _, value := range s.App.Config.Origins {
				if origin == strings.TrimSpace(value) {
					allowed = true
					break
				}
			}
			if !allowed {
				writeError(c, apperr.Forbidden())
				c.Abort()
				return
			}
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type,Client,X-Device-Id,X-Trace-Id,Idempotency-Key")
			c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
			c.Header("Access-Control-Expose-Headers", "X-Trace-Id,Retry-After,Content-Disposition")
		}
		if c.Request.Method == "OPTIONS" {
			c.Status(204)
			c.Abort()
			return
		}
		defer func() {
			if recover() != nil {
				slog.Error("http panic", "trace_id", trace, "route", c.FullPath())
				if !c.Writer.Written() {
					writeError(c, apperr.New(500, "INTERNAL", "系统繁忙，请稍后重试"))
				}
				c.Abort()
			}
			slog.Info("http", "trace_id", trace, "method", c.Request.Method, "route", c.FullPath(), "status", c.Writer.Status(), "elapsed_ms", time.Since(start).Milliseconds())
		}()
		c.Next()
	}
}

func (s *Server) serve(endpoint Endpoint) gin.HandlerFunc {
	return func(c *gin.Context) {
		input, err := Parse(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var principal service.Principal
		if !endpoint.Public {
			client := c.GetHeader("Client")
			if client != "pc" && client != "h5" && client != "plugin" {
				writeError(c, apperr.Bad("Client 请求头必须为 pc、h5 或 plugin"))
				return
			}
			header := c.GetHeader("Authorization")
			if !strings.HasPrefix(header, "Bearer ") {
				writeError(c, apperr.New(401, "UNAUTHORIZED", "请先登录"))
				return
			}
			principal, err = s.App.Authenticate(c.Request.Context(), strings.TrimPrefix(header, "Bearer "), c.GetHeader("X-Device-Id"))
			if err != nil {
				writeError(c, err)
				return
			}
			if endpoint.Atomic && !principal.CanWrite() && !(principal.AdminID > 0 && c.FullPath() == "/api.user/logout") {
				writeError(c, apperr.Forbidden())
				return
			}
			if principal.AdminID > 0 && c.Request.Method != "GET" && c.FullPath() != "/api.user/logout" {
				writeError(c, apperr.New(403, "ADMIN_VIEW_READ_ONLY", "当前为管理员查看模式，只能查看用户数据"))
				return
			}
		}
		limit, window := 120, time.Minute
		bucket := "ip:" + c.ClientIP()
		if principal.UserID > 0 {
			bucket = fmt.Sprintf("user:%d", principal.UserID)
			limit = 60
			if endpoint.Atomic {
				limit = 20
			}
		}
		if strings.HasPrefix(c.FullPath(), "/api.auth/") {
			bucket = "auth:" + c.ClientIP() + ":" + c.FullPath()
			limit = 10
			window = 10 * time.Minute
		}
		if err := s.limiter.Allow(c.Request.Context(), bucket, limit, window); err != nil {
			c.Header("Retry-After", strconv.Itoa(int(window.Seconds())))
			writeError(c, err)
			return
		}
		if c.FullPath() == "/api.feedback/submit" {
			key := "feedback:" + c.ClientIP() + ":" + cryptox.Hash(c.GetHeader("X-Device-Id"))
			if err := s.limiter.Allow(c.Request.Context(), key, 5, 10*time.Minute); err != nil {
				c.Header("Retry-After", "600")
				writeError(c, err)
				return
			}
		}
		if c.FullPath() == "/api.auth/login" {
			if err := s.limiter.Allow(c.Request.Context(), "login:"+cryptox.Hash(input.String("account")), 10, 10*time.Minute); err != nil {
				writeError(c, err)
				return
			}
		}
		if c.FullPath() == "/api.auth/send_sms_code" {
			if err := s.limiter.Allow(c.Request.Context(), "sms:"+cryptox.Hash(input.String("mobile")), 1, time.Minute); err != nil {
				writeError(c, err)
				return
			}
		}
		db := s.App.DB.WithContext(c.Request.Context())
		var data any
		if endpoint.Atomic {
			key := c.GetHeader("Idempotency-Key")
			if len(key) > 64 {
				writeError(c, apperr.Bad("Idempotency-Key 最多 64 字符"))
				return
			}
			payload, _ := json.Marshal(input)
			hash := cryptox.Hash(c.Request.Method + " " + c.FullPath() + " " + string(payload) + fmt.Sprintf(" actor:%d", principal.ActorID))
			err = db.Transaction(func(tx *gorm.DB) error {
				var idem model.Idempotency
				if key != "" {
					find := tx.Where(map[string]any{"user_id": principal.UserID, "key": key}).Take(&idem).Error
					if find == nil && idem.ExpireAt != nil && idem.ExpireAt.Before(time.Now()) {
						if err := tx.Delete(&idem).Error; err != nil {
							return err
						}
						idem = model.Idempotency{}
					} else if find != nil && !errors.Is(find, gorm.ErrRecordNotFound) {
						return find
					}
					if idem.ID > 0 {
						if idem.RequestHash != hash {
							return apperr.Conflict("同一幂等键不能用于不同请求")
						}
						return json.Unmarshal(idem.RespJSON, &data)
					}
					expires := time.Now().UTC().Add(24 * time.Hour)
					idem = model.Idempotency{Key: key, UserID: principal.UserID, RequestHash: hash, ExpireAt: &expires}
					if err := tx.Create(&idem).Error; err != nil {
						return apperr.Conflict("相同请求正在处理，请稍后重试")
					}
				}
				var err error
				data, err = endpoint.Handler(c, tx, principal, input)
				if err != nil {
					return err
				}
				if key != "" {
					if err := tx.Model(&idem).Updates(map[string]any{"resp_json": model.Encode(data), "http_status": 200}).Error; err != nil {
						return err
					}
				}
				return tx.Create(&model.AuditLog{UserID: principal.ActorID, ActAsUserID: principal.UserID, Module: module(c.FullPath()), Action: c.FullPath(), IP: c.ClientIP(), UA: limitString(c.GetHeader("User-Agent"), 255), ReqDigest: hash, Result: "success"}).Error
			})
			if err != nil {
				_ = db.Create(&model.AuditLog{UserID: principal.ActorID, ActAsUserID: principal.UserID, Module: module(c.FullPath()), Action: c.FullPath(), IP: c.ClientIP(), ReqDigest: hash, Result: "failed"}).Error
			}
		} else {
			data, err = endpoint.Handler(c, db, principal, input)
		}
		if err != nil {
			writeError(c, err)
			return
		}
		if c.Writer.Written() {
			return
		}
		success(c, data)
	}
}
func success(c *gin.Context, data any) {
	if data == nil {
		data = map[string]any{}
	}
	c.JSON(200, gin.H{"code": 1, "msg": "ok", "data": normalize(data)})
}
func writeError(c *gin.Context, err error) {
	var appErr *apperr.Error
	if !errors.As(err, &appErr) {
		slog.Error("request failed", "trace_id", c.GetString("trace_id"), "error", err.Error())
		appErr = apperr.New(500, "INTERNAL", "系统繁忙，请稍后重试")
	}
	data := map[string]any{"err_code": appErr.Code}
	if appErr.Data != nil {
		for k, v := range service.Map(appErr.Data) {
			data[k] = v
		}
	}
	if appErr.Status >= 500 {
		data["trace_id"] = c.GetString("trace_id")
	}
	code := appErr.Status
	if code == 400 {
		code = 0
	}
	c.JSON(appErr.Status, gin.H{"code": code, "msg": appErr.Message, "data": data})
}
func normalize(data any) any {
	encoded, err := json.Marshal(data)
	if err != nil {
		return data
	}
	var result any
	decoder := json.NewDecoder(strings.NewReader(string(encoded)))
	decoder.UseNumber()
	if decoder.Decode(&result) != nil {
		return data
	}
	return normalizeValue(result)
}
func normalizeValue(value any) any {
	switch v := value.(type) {
	case []any:
		for i, x := range v {
			v[i] = normalizeValue(x)
		}
		return v
	case map[string]any:
		for key, x := range v {
			if text, ok := x.(string); ok && (strings.HasSuffix(key, "_at") || strings.HasSuffix(key, "_time")) {
				if t, err := time.Parse(time.RFC3339Nano, text); err == nil {
					zone, _ := time.LoadLocation("Asia/Shanghai")
					v[key] = t.In(zone).Format("2006-01-02 15:04:05")
					continue
				}
			}
			v[key] = normalizeValue(x)
		}
		return v
	}
	return value
}
func module(path string) string {
	path = strings.TrimPrefix(path, "/api.")
	if i := strings.IndexByte(path, '/'); i >= 0 {
		path = path[:i]
	}
	return limitString(path, 40)
}
func limitString(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
func (s *Server) ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	db, err := s.App.DB.DB()
	if err == nil {
		err = db.PingContext(ctx)
	}
	if err == nil && s.Redis != nil {
		err = s.Redis.Ping(ctx).Err()
	}
	if err == nil && s.App.Config.Driver == "mysql" {
		err = database.CheckSchema(s.App.DB.WithContext(ctx), database.BusinessSchemaVersion)
	}
	if err == nil && s.App.Config.RabbitURL != "" {
		var connection *amqp.Connection
		connection, err = amqp.DialConfig(s.App.Config.RabbitURL, amqp.Config{Dial: func(network, address string) (net.Conn, error) {
			conn, e := (&net.Dialer{}).DialContext(ctx, network, address)
			if e == nil {
				deadline, _ := ctx.Deadline()
				_ = conn.SetDeadline(deadline)
			}
			return conn, e
		}})
		if connection != nil {
			_ = connection.Close()
		}
	}
	if err != nil {
		c.JSON(503, gin.H{"status": "unavailable"})
		return
	}
	c.JSON(200, gin.H{"status": "ready"})
}
func (s *Server) download(c *gin.Context) {
	key := strings.TrimPrefix(c.Param("filepath"), "/")
	path, err := s.App.VerifyFile(key, c.Query("expires"), c.Query("signature"))
	if err != nil {
		writeError(c, apperr.Forbidden())
		return
	}
	c.Header("Content-Disposition", "attachment")
	c.File(path)
}
