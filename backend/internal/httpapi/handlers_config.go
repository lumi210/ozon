package httpapi

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) registerConfigs() {
	for path, key := range map[string]string{
		"/api.config/get_ozon_cate_commission": "category_commission", "/api.config/get_ozon_logistics": "logistics", "/api.config/get_plugin_url": "plugin_url", "/api.config/get_plugin_version": "plugin_version",
		"/api.ozon/category": "ozon_category", "/api.ozon/category_version": "ozon_category_version", "/api.selection.plugin/rule_list": "plugin_rules",
	} {
		key := key
		s.add("GET", path, publicPath(path), false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			raw, err := service.ConfigValue(db, key)
			if err != nil {
				return nil, err
			}
			var value any
			err = json.Unmarshal(raw, &value)
			return value, err
		})
	}
	s.add("GET", "/api.config/get_advertising", true, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var rows []model.Advertising
		now := time.Now().Unix()
		q := db.Where("status = 1 AND (start_time = 0 OR start_time <= ?) AND (end_time = 0 OR end_time >= ?)", now, now)
		if in.String("position") != "" {
			q = q.Where("position = ?", in.String("position"))
		}
		if in.String("platform") != "" {
			q = q.Where("platform = ?", in.String("platform"))
		}
		err := q.Order("sort ASC,id ASC").Find(&rows).Error
		return rows, err
	})
	s.add("GET", "/api.exchange_rate/index", true, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var rows []model.ExchangeRate
		if err := db.Find(&rows).Error; err != nil {
			return nil, err
		}
		result := map[string]any{}
		for _, r := range rows {
			result[r.Pair] = map[string]any{"value": r.Value, "name": r.Name, "change": r.Change, "updated_at": r.UpdatedAt}
		}
		return result, nil
	})
	for _, path := range []string{"/api.tool/calc_profit", "/api.tool/calc_cp_profit", "/api.tool/calc_logistics", "/api.tool/calc_ChinaPost"} {
		path := path
		s.add("POST", path, true, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			if path == "/api.tool/calc_ChinaPost" {
				in["logistics"] = "ChinaPost"
			}
			return s.App.Calculate(db, in, path == "/api.tool/calc_cp_profit", path == "/api.tool/calc_logistics" || path == "/api.tool/calc_ChinaPost")
		})
	}
	s.add("GET", "/api.vip_plan/lists", true, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var plans []model.VipPlan
		err := db.Where("status = 1").Order("sort ASC").Find(&plans).Error
		return plans, err
	})
	for _, path := range []string{"/api.user/redeem_vip_code", "/api.user/redeem_union_vip_code"} {
		s.add("POST", path, false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			return s.App.RedeemVIP(db, p, in.String("code"))
		})
	}
	s.add("POST", "/api.user/set_referrer", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if p.Delegated() {
			return nil, apperr.Forbidden()
		}
		var user, ref model.User
		if err := service.Locked(db).First(&user, p.UserID).Error; err != nil {
			return nil, err
		}
		if user.ReferrerID != 0 {
			return nil, apperr.Conflict("已绑定邀请人")
		}
		if err := db.Where("invite_code = ? AND status = 1 AND deleted_at IS NULL", in.String("invite_code")).Take(&ref).Error; err != nil {
			return nil, apperr.Bad("邀请码无效")
		}
		if ref.ID == user.ID {
			return nil, apperr.Bad("不能绑定自己的邀请码")
		}
		return nil, db.Model(&user).Update("referrer_id", ref.ID).Error
	})
}

func (s *Server) OpenAPI() any {
	paths := map[string]any{}
	for _, r := range s.Routes {
		operation := map[string]any{"summary": r.Title, "operationId": r.Method + " " + r.Path, "x-implemented": r.Implemented, "responses": map[string]any{"200": map[string]any{"description": "统一响应 {code,msg,data}", "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/Envelope"}}}}, "400": map[string]string{"description": "参数错误"}, "401": map[string]string{"description": "会话无效"}, "403": map[string]string{"description": "租户或权限校验失败"}, "409": map[string]string{"description": "状态或幂等冲突"}, "501": map[string]string{"description": "功能尚未实现"}, "503": map[string]string{"description": "外部服务或配置尚未就绪"}}}
		endpoint, registered := s.Endpoints[r.Method+" "+r.Path]
		public := publicPath(r.Path)
		if registered {
			public = endpoint.Public
		}
		if !public {
			operation["security"] = []any{map[string]any{"bearerAuth": []string{}}}
			operation["parameters"] = []any{map[string]any{"in": "header", "name": "Client", "required": true, "schema": map[string]any{"type": "string", "enum": []string{"pc", "h5", "plugin"}}}, map[string]any{"in": "header", "name": "X-Device-Id", "required": true, "schema": map[string]string{"type": "string"}}}
		}
		method := "get"
		switch r.Method {
		case "POST":
			method = "post"
		case "PUT":
			method = "put"
		case "DELETE":
			method = "delete"
		}
		path := r.Path
		segments := strings.Split(path, "/")
		for i, segment := range segments {
			if strings.HasPrefix(segment, ":") {
				name := strings.TrimPrefix(segment, ":")
				segments[i] = "{" + name + "}"
				parameters, _ := operation["parameters"].([]any)
				operation["parameters"] = append(parameters, map[string]any{"in": "path", "name": name, "required": true, "schema": map[string]string{"type": "integer"}})
			}
		}
		path = strings.Join(segments, "/")
		if m, ok := paths[path].(map[string]any); ok {
			m[method] = operation
		} else {
			paths[path] = map[string]any{method: operation}
		}
	}
	return map[string]any{"openapi": "3.1.0", "info": map[string]string{"title": "Ozon ERP Backend", "version": "0.1.0", "description": "根据实际注册路由生成的接口清单；x-implemented 标记实现状态。请求字段参见仓库 06 文档与 backend/README。"}, "paths": paths, "components": map[string]any{"securitySchemes": map[string]any{"bearerAuth": map[string]string{"type": "http", "scheme": "bearer", "bearerFormat": "JWT"}}, "schemas": map[string]any{"Envelope": map[string]any{"type": "object", "required": []string{"code", "msg", "data"}, "properties": map[string]any{"code": map[string]string{"type": "integer"}, "msg": map[string]string{"type": "string"}, "data": map[string]any{}}}}}}
}
