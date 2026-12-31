package httpapi

import (
	"encoding/json"
	"fmt"
	"github.com/shopspring/decimal"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) register() {
	s.registerPlugin()
	s.add("POST", "/api.feedback/submit", true, true, submitFeedback)
	for path, r := range resources {
		s.add("GET", path, false, false, s.list(r))
	}
	s.add("GET", "/api.selection.category/lists", false, false, s.selectionCategories)
	s.add("GET", "/api.selection.top/lists", false, false, s.selectionTopLists)
	s.add("GET", "/api.selection.top/progress", false, false, s.selectionTopProgress)
	s.add("GET", "/api.selection.condition/lists", false, false, s.selectionConditionLists)
	s.add("POST", "/api.selection.condition/save", false, true, s.selectionConditionSave)
	s.add("POST", "/api.selection.condition/enrich", false, true, s.selectionConditionEnrich)
	s.add("POST", "/api.selection.top/import", false, true, s.selectionTopImport)
	s.add("GET", "/api.selection.category/tree", false, false, s.selectionCategoryTree)
	s.add("POST", "/api.selection.category/sync_catalog", false, true, s.selectionSyncCatalog)
	s.add("POST", "/api.selection.category/import_market", false, true, s.selectionImportMarket)
	s.add("POST", "/api.selection.category/import_shares", false, true, s.selectionImportShares)
	s.add("POST", "/api.ozon_eye/import", false, true, s.analyticsEyeImport)
	s.add("GET", "/api.ozon_eye/lists", false, false, s.analyticsEyeLists)
	s.add("POST", "/api.source.goods/lists", false, false, s.list(resources["/api.source.goods/lists"]))
	s.add("POST", "/api.auth/login", true, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return s.App.Login(c.Request.Context(), in.String("account"), in.String("password"), in.String("device_id"), c.ClientIP(), c.GetHeader("User-Agent"))
	})
	s.add("POST", "/api.auth/refresh", true, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		device := in.String("device_id")
		if device == "" {
			device = c.GetHeader("X-Device-Id")
		}
		return s.App.Refresh(c.Request.Context(), in.String("refresh_token"), device)
	})
	s.add("POST", "/api.auth/send_sms_code", true, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return s.App.SendSMS(c.Request.Context(), in.String("mobile"), in.String("scene"), c.ClientIP())
	})
	s.add("POST", "/api.auth/register", true, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if err := s.App.ConsumeSMS(db, in.String("mobile"), "register", in.String("code")); err != nil {
			return nil, err
		}
		u, err := s.App.CreateUser(db, in.String("mobile"), in.String("password"), in.String("nickname"))
		if err != nil {
			return nil, err
		}
		return service.UserView(*u), nil
	})
	s.add("POST", "/api.auth/forget_password", true, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if !service.PasswordValid(in.String("password")) {
			return nil, apperr.Bad("密码长度须为 8～72 字节")
		}
		if err := s.App.ConsumeSMS(db, in.String("mobile"), "reset", in.String("code")); err != nil {
			return nil, err
		}
		var u model.User
		if err := service.Locked(db).Where("mobile = ? AND deleted_at IS NULL", in.String("mobile")).Take(&u).Error; err != nil {
			return nil, apperr.Bad("账号不存在")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.String("password")), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		if err := db.Model(&u).Update("password_hash", string(hash)).Error; err != nil {
			return nil, err
		}
		return nil, db.Model(&model.UserSession{}).Where("user_id = ? AND revoked_at IS NULL", u.ID).Update("revoked_at", service.Now()).Error
	})
	s.add("GET", "/api.user/info", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var u model.User
		if err := db.First(&u, p.UserID).Error; err != nil {
			return nil, err
		}
		result := service.Map(service.UserView(u))
		var shops int64
		if err := service.Owned(db, "shop", p.UserID).Count(&shops).Error; err != nil {
			return nil, err
		}
		result["shop_count"] = shops
		result["permissions"] = permissions(p)
		return result, nil
	})
	s.add("POST", "/api.user/update_user_info", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if p.Delegated() {
			return nil, apperr.Forbidden()
		}
		nickname := strings.TrimSpace(in.String("nickname"))
		if nickname == "" || len([]rune(nickname)) > 60 {
			return nil, apperr.Bad("昵称长度须为 1～60 字符")
		}
		return nil, db.Model(&model.User{}).Where("id = ?", p.UserID).Updates(map[string]any{"nickname": nickname, "avatar": in.String("avatar")}).Error
	})
	s.add("POST", "/api.user/change_password", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if p.Delegated() {
			return nil, apperr.Forbidden()
		}
		if !service.PasswordValid(in.String("new_password")) {
			return nil, apperr.Bad("密码长度须为 8～72 字节")
		}
		var u model.User
		if err := service.Locked(db).First(&u, p.UserID).Error; err != nil {
			return nil, err
		}
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.String("old_password"))) != nil {
			return nil, apperr.Bad("旧密码错误")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.String("new_password")), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		if err := db.Model(&u).Update("password_hash", string(hash)).Error; err != nil {
			return nil, err
		}
		return nil, db.Model(&model.UserSession{}).Where("user_id = ? AND revoked_at IS NULL", p.UserID).Update("revoked_at", service.Now()).Error
	})
	s.add("POST", "/api.user/logout", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return nil, db.Model(&model.UserSession{}).Where("session_id = ? AND user_id = ?", p.SessionID, p.ActorID).Update("revoked_at", service.Now()).Error
	})
	s.add("POST", "/api.device/remove_device", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if p.Delegated() {
			return nil, apperr.Forbidden()
		}
		if in.String("device_id") == "" {
			return nil, apperr.Bad("device_id 必填")
		}
		if err := db.Where("user_id = ? AND device_id = ?", p.UserID, in.String("device_id")).Delete(&model.UserDevice{}).Error; err != nil {
			return nil, err
		}
		return nil, db.Model(&model.UserSession{}).Where("user_id = ? AND device_id = ?", p.UserID, in.String("device_id")).Update("revoked_at", service.Now()).Error
	})
	s.add("GET", "/api.device/get_device_limit", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var u model.User
		if err := db.First(&u, p.UserID).Error; err != nil {
			return nil, err
		}
		limit := int64(2)
		var plan model.VipPlan
		if u.VipExpireAt != nil && u.VipExpireAt.After(time.Now()) && db.Where("level = ? AND status = 1", u.VipLevel).Take(&plan).Error == nil {
			limit = plan.DeviceLimit
		}
		return map[string]any{"limit": limit, "device_limit": limit}, nil
	})
	s.add("GET", "/api.menu/all", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return map[string]any{"menus": menu(), "permissions": permissions(p)}, nil
	})
	s.add("GET", "/api.delegation/list", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var grants []model.Delegation
		err := db.Where("(owner_user_id = ? OR member_user_id = ?) AND status = 1", p.ActorID, p.ActorID).Find(&grants).Error
		return grants, err
	})
	s.add("POST", "/api.delegation/switch_account", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if p.Delegated() {
			return nil, apperr.Forbidden()
		}
		target := in.Uint("target_user_id")
		var grant model.Delegation
		if err := db.Where("owner_user_id = ? AND member_user_id = ? AND status = 1", target, p.ActorID).Take(&grant).Error; err != nil {
			return nil, apperr.Forbidden()
		}
		var u, owner model.User
		var session model.UserSession
		if err := db.First(&u, p.ActorID).Error; err != nil {
			return nil, err
		}
		if err := db.Where("id = ? AND status = 1 AND deleted_at IS NULL", target).Take(&owner).Error; err != nil {
			return nil, apperr.Forbidden()
		}
		if err := db.Where("session_id = ?", p.SessionID).Take(&session).Error; err != nil {
			return nil, err
		}
		session.ActAsUserID = target
		tokens, err := s.App.Issue(session, u)
		if err != nil {
			return nil, err
		}
		tokens.User = service.UserView(owner)
		return tokens, nil
	})
	s.add("POST", "/api.shop/add", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		input := service.ShopInput{ID: in.Uint("id"), Name: in.String("name"), ClientID: in.String("clientId"), APIKey: in.String("apiKey"), Currency: in.String("currency"), Remark: in.String("remark"), Cookie: in.String("cookie"), IsDefault: service.Bool(in["is_default"]), IsEdit: service.Bool(in["is_edit"]), ForceAdd: service.Bool(in["force_add"])}
		return s.App.SaveShop(c.Request.Context(), db, p, input)
	})
	s.add("DELETE", "/api.shop/delete", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if p.Delegated() {
			return nil, apperr.Forbidden()
		}
		shop, err := service.Shop(db, p.UserID, in.Uint("id"))
		if err != nil {
			return nil, err
		}
		return nil, db.Model(shop).Update("deleted_at", service.Now()).Error
	})
	s.add("POST", "/api.shop/check_api", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return s.App.CheckAPI(c.Request.Context(), db, p, in.Uint("id"))
	})
	s.add("GET", "/api.shop/stats", false, false, s.shopStats)
	for path, action := range service.Actions {
		action := action
		s.add("POST", path, false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			ids, err := in.IDs("ids")
			if err != nil {
				return nil, err
			}
			if len(ids) == 0 {
				ids, err = in.IDs("shop_ids")
				if err != nil {
					return nil, err
				}
			}
			if len(ids) == 0 && in.Uint("id") > 0 {
				ids = []uint64{in.Uint("id")}
			}
			return s.App.NewTask(db, p.UserID, action.Biz, action.Resource, ids, in, c.GetString("trace_id"))
		})
	}
	s.add("GET", "/api.product.online/get_counts", false, false, s.counts(Resource{Table: "product"}))
	s.add("GET", "/api.order.ozon/get_counts", false, false, s.counts(Resource{Table: "order", Mode: "fbs"}))
	s.add("GET", "/api.order.ozon_fbp/get_count", false, false, s.counts(Resource{Table: "order", Mode: "fbp"}))
	s.add("GET", "/api.async_task/batch_status", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return s.App.TaskStatus(db, p.UserID, in.String("task_id"))
	})
	s.add("POST", "/api.order.ozon/print_label_get", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return s.App.TaskStatus(db, p.UserID, in.String("task_id"))
	})
	s.add("POST", "/api.async_task/cancel", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return nil, s.App.CancelTask(db, p.UserID, in.String("task_id"))
	})
	s.add("POST", "/api.async_task/retry", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		ids, err := in.IDs("ids")
		if err != nil {
			return nil, err
		}
		return s.App.RetryTask(db, p.UserID, in.String("task_id"), ids)
	})
	s.add("GET", "/api.product.online/detail", false, false, s.productDetail)
	s.add("GET", "/api.order.ozon/detail", false, false, s.orderDetail)
	s.add("POST", "/api.product.online/save_source_info", false, true, s.productSource)
	s.add("POST", "/api.order.ozon/update_product_source", false, true, s.orderSource)
	s.add("POST", "/api.order.ozon_fbp/update_product_source", false, true, s.orderSource)
	for _, path := range []string{"/api.order.ozon/update_color_tag", "/api.order.ozon_fbp/update_color_tag"} {
		s.add("POST", path, false, true, s.orderColor)
	}
	s.registerLocal()
	s.registerConfigs()
	s.registerCommerce()
	s.registerMedia()
	s.registerSourcing()
	s.registerListing()
	s.registerOnlineEditor()
	s.registerAI()
	s.registerAd()
	s.registerWorkflows()
	s.registerImports()
	s.registerPromotions()
	s.registerPlatform()
	s.registerCarriage()
	s.registerRepairs()
	s.registerFavorites()
}

func permissions(p service.Principal) []string {
	result := []string{"product:read", "order:read", "shop:read", "task:read", "notification:read"}
	if p.CanWrite() {
		result = append(result, "product:write", "order:write", "shop:write", "task:write")
	}
	return result
}
func menu() []any {
	result := []any{}
	children := map[string][][2]string{
		"product":   {{"在线商品", "/product/online"}, {"商品透视", "/product/eye"}, {"采集箱", "/product/collect/box"}, {"收藏夹", "/product/favorites"}, {"商品刊登", "/product/listing"}, {"上架记录", "/product/import-history"}},
		"order":     {{"我的订单", "/order/list"}, {"FBP 订单", "/order/fbp"}, {"退货申请", "/order/refund"}, {"OGL 组包", "/order/ogl-package"}},
		"shop":      {{"店铺列表", "/shop/list"}, {"店铺分组", "/shop/group"}},
		"selection": {{"条件选品", "/selection/conditions"}, {"类目分析", "/selection/category"}, {"榜单选品", "/selection/top-list"}},
		"source":    {{"货源库", "/source/goods"}, {"采购订单", "/source/purchase"}},
	}
	for _, item := range [][4]string{{"dashboard", "大盘", "/dashboard", "dashboard-outline"}, {"product", "商品", "/product/online", "inventory-2-outline"}, {"order", "订单", "/order/list", "receipt-long-outline"}, {"promotion", "促销", "/actions/activity", "sell-outline"}, {"ad", "广告", "/ad/campaign", "campaign-outline"}, {"labeling", "贴单预报", "/labeling/forecast-records", "local-shipping-outline"}, {"selection", "选品", "/selection/top-list", "trending-up"}, {"shop", "店铺", "/shop/list", "storefront-outline"}, {"source", "货源", "/source/goods", "warehouse-outline"}, {"tool", "工具", "/tool/calc", "build-outline"}, {"vip", "会员", "/vip", "workspace-premium-outline"}, {"settings", "设置", "/settings/profile", "settings-outline"}, {"task", "任务中心", "/tasks", "assignment-outline"}, {"notification", "消息中心", "/notifications", "notifications-outline"}} {
		row := map[string]any{"name": item[0], "title": item[1], "path": item[2], "icon": item[3]}
		if list := children[item[0]]; len(list) > 0 {
			row["children"] = list
		}
		result = append(result, row)
	}
	return result
}
func (s *Server) shopStats(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	var shops []model.Shop
	if err := service.Owned(db, "shop", p.UserID).Find(&shops).Error; err != nil {
		return nil, err
	}
	var invalid, cookie, expired int
	for _, shop := range shops {
		if shop.APIStatus != 1 {
			invalid++
		}
		if shop.CookieStatus != 1 {
			cookie++
		}
		if shop.APIExpiresAt != nil && shop.APIExpiresAt.Before(time.Now().Add(7*24*time.Hour)) {
			expired++
		}
	}
	return map[string]any{"total": len(shops), "api_invalid": invalid, "cookie_invalid": cookie, "expiring": expired}, nil
}
func (s *Server) productDetail(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	var product model.Product
	if err := service.Owned(db, "product", p.UserID).Where("id = ?", in.Uint("id")).Take(&product).Error; err != nil {
		return nil, apperr.Missing()
	}
	var skus []model.ProductSKU
	if err := db.Where("product_id = ?", product.ID).Find(&skus).Error; err != nil {
		return nil, err
	}
	return map[string]any{"product": product, "skus": skus}, nil
}
func (s *Server) orderDetail(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	var order model.Order
	if err := service.Owned(db, "order", p.UserID).Where("id = ?", in.Uint("id")).Take(&order).Error; err != nil {
		return nil, apperr.Missing()
	}
	var items []model.OrderItem
	if err := db.Where("order_id = ?", order.ID).Find(&items).Error; err != nil {
		return nil, err
	}
	return map[string]any{"order": order, "items": items}, nil
}
func (s *Server) productSource(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	if err := service.CheckIDs(db, "product", p.UserID, []uint64{in.Uint("id")}); err != nil {
		return nil, err
	}
	if raw := in.String("source_price"); raw != "" {
		price, err := decimal.NewFromString(raw)
		if err != nil || price.IsNegative() {
			return nil, apperr.Bad("采购价须为非负数")
		}
	}
	if len(in.String("source_url")) > 500 || len(in.String("source_remark")) > 255 {
		return nil, apperr.Bad("货源链接或备注过长")
	}
	values := pick(in, "source_price", "source_url", "source_express_no", "source_remark")
	return nil, service.Owned(db, "product", p.UserID).Where("id = ?", in.Uint("id")).Updates(values).Error
}
func (s *Server) orderSource(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	if err := service.CheckIDs(db, "order", p.UserID, []uint64{in.Uint("order_id")}); err != nil {
		return nil, err
	}
	if raw := in.String("source_price"); raw != "" {
		price, err := decimal.NewFromString(raw)
		if err != nil || price.IsNegative() {
			return nil, apperr.Bad("采购价须为非负数")
		}
	}
	if len(in.String("source_url")) > 500 || len(in.String("source_remark")) > 255 {
		return nil, apperr.Bad("货源链接或备注过长")
	}
	values := pick(in, "source_price", "source_url", "source_express_no", "source_remark")
	result := db.Model(&model.OrderItem{}).Where("order_id = ? AND offer_id = ?", in.Uint("order_id"), in.String("offer_id")).Updates(values)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, apperr.Missing()
	}
	return nil, nil
}
func (s *Server) orderColor(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
	ids, err := in.IDs("ids")
	if err != nil {
		return nil, err
	}
	if err := service.CheckIDs(db, "order", p.UserID, ids); err != nil {
		return nil, err
	}
	tag := in.String("color_tag")
	if len(tag) > 24 {
		return nil, apperr.Bad("颜色标记过长")
	}
	return nil, service.Owned(db, "order", p.UserID).Where("id IN ?", ids).Update("color_tag", tag).Error
}
func pick(input Params, keys ...string) map[string]any {
	result := map[string]any{}
	for _, key := range keys {
		if value, ok := input[key]; ok {
			result[key] = value
		}
	}
	return result
}
func decode(input any, target any) error {
	b, err := json.Marshal(input)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, target); err != nil {
		return apperr.Bad(fmt.Sprintf("参数格式错误: %s", err))
	}
	return nil
}
