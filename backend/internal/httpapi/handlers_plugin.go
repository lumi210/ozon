package httpapi

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

// Self-developed extension endpoints. Matching an official plugin URL alone
// does not establish compatibility with its opaque request contracts.
func (s *Server) registerPlugin() {
	s.registerPluginTickets()
	s.add("POST", "/api.chrome/publish_sku", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		// One target shop per ticket: ownership is checked again at execution.
		shop, err := service.Shop(db, p.UserID, in.Uint("shop_id"))
		if err != nil {
			return nil, err
		}
		if shop.Platform != "ozon" {
			return nil, apperr.Bad("请选择 Ozon 店铺")
		}
		sku := in.String("sku")
		if len(sku) == 0 || len(sku) > 20 || strings.Trim(sku, "0123456789") != "" {
			return nil, apperr.Bad("请选择有效的 Ozon SKU")
		}
		item := map[string]any{"sku": sku, "price": in.String("price")}
		if in.String("offer_id") != "" {
			item["offer_id"] = in.String("offer_id")
		}
		return s.App.SubmitListing(db, p, []uint64{in.Uint("shop_id")}, []map[string]any{item}, true, c.GetString("trace_id"))
	})
	s.add("GET", "/api.chrome/patrol_state", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var row model.PatrolTask
		if err := service.Owned(db, "patrol_task", p.UserID).Where("task_id = ?", in.String("task_id")).Take(&row).Error; err != nil {
			return nil, apperr.Missing()
		}
		return row, nil
	})
	s.add("POST", "/api.chrome/listing_draft", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var items []map[string]any
		if err := decode(in["items"], &items); err != nil {
			return nil, apperr.Bad("商品草稿格式无效")
		}
		return s.App.SubmitBrowserListing(db, p, in.Uint("shop_id"), items, c.GetString("trace_id"))
	})
	s.add("GET", "/api.chrome/check_update", true, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		v := struct {
			Version    string `json:"version"`
			MinVersion string `json:"min_version"`
			URL        string `json:"url"`
			Notes      string `json:"notes"`
		}{Version: "1.9.39", MinVersion: "1.1.0", URL: s.App.Config.PublicURL + "/downloads/ozon-erp-extension-1.9.39.zip", Notes: "修复重新连接ERP、切换卖家来源及重开增强后读取队列阻塞；取消旧请求并忽略迟到响应，更新后重新加载扩展并刷新商品页"}
		if raw, cfgErr := service.ConfigValue(db, "plugin_version"); cfgErr == nil && len(raw) > 0 {
			_ = json.Unmarshal(raw, &v)
		}
		current := in.String("version")
		force := v.MinVersion != "" && current != "" && versionLess(current, v.MinVersion)
		return map[string]any{
			"latest":      v.Version,
			"min_version": v.MinVersion,
			"url":         v.URL,
			"notes":       v.Notes,
			"force":       force,
			"up_to_date":  current == v.Version,
		}, nil
	})

	s.add("POST", "/api.chrome/check_data", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var shops []model.Shop
		if err := service.Owned(db, "shop", p.UserID).Where("deleted_at IS NULL").Find(&shops).Error; err != nil {
			return nil, err
		}
		var user model.User
		if err := db.First(&user, p.UserID).Error; err != nil {
			return nil, err
		}
		apiInvalid, cookieMissing := 0, 0
		list := make([]map[string]any, 0, len(shops))
		for _, sh := range shops {
			if sh.APIStatus != 1 {
				apiInvalid++
			}
			if sh.CookieStatus == 0 {
				cookieMissing++
			}
			list = append(list, map[string]any{
				"id": sh.ID, "name": sh.Name, "api_client_id": sh.APIClientID,
				"api_status": sh.APIStatus, "cookie_status": sh.CookieStatus,
				"currency": sh.Currency, "platform": sh.Platform,
			})
		}
		quota := user.DailyListingQuota
		return map[string]any{
			"user":           map[string]any{"id": user.ID, "nickname": user.Nickname, "vip_level": user.VipLevel, "bean": user.Bean},
			"shops":          list,
			"shop_total":     len(shops),
			"api_invalid":    apiInvalid,
			"cookie_missing": cookieMissing,
			"daily_quota":    quota,
			"server_time":    time.Now().Format("2006-01-02 15:04:05"),
		}, nil
	})

	s.add("POST", "/api.chrome/collect", false, true, s.collectProduct(false))
	s.add("POST", "/api.chrome/favorite", false, true, s.collectProduct(true))

	s.add("POST", "/api.chrome/wb_sales", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return nil, apperr.New(501, "WB_NOT_ENABLED", "WB 销量适配尚未开通")
	})

	s.add("POST", "/api.shop/set_cookies", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		id := in.Uint("shop_id")
		if id == 0 {
			id = in.Uint("id")
		}
		cookie := in.String("cookie")
		if cookie == "" || len(cookie) > 64<<10 || strings.ContainsAny(cookie, "\r\n") {
			return nil, apperr.Bad("Cookie 必须为单行且不超过 64KB")
		}
		shop, err := service.Shop(db, p.UserID, id)
		if err != nil {
			return nil, err
		}
		enc, err := s.App.Vault.Encrypt(cookie, fmt.Sprintf("shop:%d:cookie", shop.ID))
		if err != nil {
			return nil, err
		}
		if err := db.Model(shop).Updates(map[string]any{
			"cookie_enc": enc, "cookie_status": 2, "cred_key_id": s.App.Vault.KeyID,
		}).Error; err != nil {
			return nil, err
		}
		if err := db.Create(&model.ShopCheckLog{ShopID: shop.ID, CheckType: "cookie", Ok: 1, Message: "用户通过插件授权上传，待校验"}).Error; err != nil {
			return nil, err
		}
		return map[string]any{"shop_id": shop.ID, "cookie_status": 2}, nil
	})

	s.add("GET", "/api.product.favorite/skus", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var rows []model.FavoriteItem
		if err := service.Owned(db, "favorite_item", p.UserID).Order("id DESC").Limit(500).Find(&rows).Error; err != nil {
			return nil, err
		}
		skus := make([]string, 0, len(rows))
		for _, r := range rows {
			skus = append(skus, r.ItemID)
		}
		return map[string]any{"skus": skus, "items": rows}, nil
	})

	s.add("POST", "/api.product.favorite/toggle", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		itemID := in.String("item_id")
		if itemID == "" {
			return nil, apperr.Bad("item_id 不能为空")
		}
		var existing model.FavoriteItem
		err := service.Owned(db, "favorite_item", p.UserID).Where("item_id = ?", itemID).First(&existing).Error
		if err == nil {
			if err := db.Delete(&existing).Error; err != nil {
				return nil, err
			}
			return map[string]any{"item_id": itemID, "favorited": false}, nil
		}
		if err != gorm.ErrRecordNotFound {
			return nil, err
		}
		row := &model.FavoriteItem{
			UserID: p.UserID, Platform: in.String("platform"), ItemID: itemID,
			Title: in.String("title"), Image: in.String("image"),
			Price: decimal.NewFromFloat(in.Float("price")), CreatedAt: service.Now(),
		}
		if row.Platform == "" {
			row.Platform = "ozon"
		}
		if err := db.Create(row).Error; err != nil {
			return nil, err
		}
		return map[string]any{"item_id": itemID, "favorited": true, "id": row.ID}, nil
	})

	// 采集规则：服务端下发，插件只执行。存 config_item.plugin_rules。
	s.add("POST", "/api.selection.plugin/add_rule", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return nil, apperr.New(403, "ADMIN_REQUIRED", "全局插件规则请在平台管理后台配置中心维护 plugin_rules")
	})
	s.add("POST", "/api.selection.plugin/delete_rule", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return nil, apperr.New(403, "ADMIN_REQUIRED", "全局插件规则请在平台管理后台配置中心维护 plugin_rules")
	})
	s.add("POST", "/api.selection.plugin/toggle_rule", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return nil, apperr.New(403, "ADMIN_REQUIRED", "全局插件规则请在平台管理后台配置中心维护 plugin_rules")
	})

	s.add("GET", "/api.shop", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var shops []model.Shop
		if err := service.Owned(db, "shop", p.UserID).Where("deleted_at IS NULL").Order("id ASC").Find(&shops).Error; err != nil {
			return nil, err
		}
		list := make([]map[string]any, 0, len(shops))
		for _, sh := range shops {
			list = append(list, map[string]any{"id": sh.ID, "name": sh.Name, "platform": sh.Platform, "currency": sh.Currency, "api_status": sh.APIStatus, "cookie_status": sh.CookieStatus})
		}
		return map[string]any{"lists": list}, nil
	})
	s.add("GET", "/api.shop_group", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var groups []model.ShopGroup
		if err := service.Owned(db, "shop_group", p.UserID).Order("id ASC").Find(&groups).Error; err != nil {
			return nil, err
		}
		return map[string]any{"lists": groups}, nil
	})

	// WB 尚未开通：给出明确业务错误，避免插件静默失败。
	for _, path := range []string{"/api.wb.shop", "/api.wb.shop/simple_lists", "/api/wb.shop_group"} {
		path := path
		s.add("GET", path, false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			return nil, apperr.New(501, "WB_NOT_ENABLED", "WB 站点尚未开通")
		})
	}
	for _, path := range []string{"/api.wb.collect/direct_to_draft", "/api.wb.collect/publish_direct"} {
		path := path
		s.add("POST", path, false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			return nil, apperr.New(501, "WB_NOT_ENABLED", "WB 站点尚未开通")
		})
	}
}

// versionLess 比较 a.b.c 形态的版本号，a 小于 b 时返回 true。
func versionLess(a, b string) bool {
	pa, pb := splitVersion(a), splitVersion(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x < y
		}
	}
	return false
}

func splitVersion(v string) []int {
	out := []int{}
	cur := 0
	has := false
	for _, r := range v {
		if r >= '0' && r <= '9' {
			cur = cur*10 + int(r-'0')
			has = true
			continue
		}
		if has {
			out = append(out, cur)
			cur, has = 0, false
		}
	}
	if has {
		out = append(out, cur)
	}
	return out
}

func (s *Server) collectProduct(favoriteOnly bool) Handler {
	return func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		platform := in.String("platform")
		title := in.String("title")
		if !contains([]string{"1688", "taobao", "tmall", "pdd", "jd", "aliexpress", "amazon", "ozon", "wb", "other"}, platform) || strings.TrimSpace(title) == "" || utf8.RuneCountInString(title) > 500 || len(in.String("item_id")) > 120 || utf8.RuneCountInString(in.String("remark")) > 255 {
			return nil, apperr.Bad("商品平台、标题或字段长度无效")
		}
		price, err := decimal.NewFromString(in.String("price"))
		if platform == "pdd" && (contains([]string{"拼多多", "拼多多商城", "拼多多购物", "拼多多商品详情", "商品详情", "登录", "pinduoduo"}, strings.ToLower(strings.TrimSpace(title))) || err == nil && price.IsZero()) {
			return nil, apperr.Bad("未读取到真实拼多多商品标题或价格，请更新插件并重新采集")
		}
		if err != nil || price.IsNegative() || price.GreaterThan(decimal.NewFromInt(99999999999999)) || in.Int("sku_count", 1) < 1 || in.Int("sku_count", 1) > 10000 {
			return nil, apperr.Bad("价格或 SKU 数量无效")
		}
		image := in.String("cover_image")
		if image != "" {
			u, err := url.Parse(image)
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(image) > 500 {
				return nil, apperr.Bad("商品图片地址无效或过长")
			}
		}
		details := map[string]any{}
		if in["detail"] != nil {
			if err := decode(in["detail"], &details); err != nil {
				return nil, apperr.Bad("商品详情格式错误")
			}
		}
		if in.String("url") != "" {
			u, err := url.Parse(in.String("url"))
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || len(in.String("url")) > 2048 {
				return nil, apperr.Bad("商品地址无效")
			}
			details["url"] = in.String("url")
		}
		detail, err := json.Marshal(details)
		if err != nil || len(detail) > 1<<20 {
			return nil, apperr.Bad("商品详情最多 1MB")
		}
		item := &model.CollectItem{
			UserID:     p.UserID,
			Platform:   platform,
			ItemID:     in.String("item_id"),
			Title:      title,
			CoverImage: in.String("cover_image"),
			Price:      price.Round(4),
			SKUCount:   int64(in.Int("sku_count", 1)),
			DetailJSON: detail,
			Remark:     in.String("remark"),
			CreatedAt:  service.Now(),
			UpdatedAt:  service.Now(),
		}
		favorited := false
		err = db.Transaction(func(tx *gorm.DB) error {
			if !favoriteOnly {
				if err := tx.Create(item).Error; err != nil {
					return err
				}
			}
			rule, _ := details["collection_rule"].(map[string]any)
			if rule["auto_favorite"] != true {
				if favoriteOnly {
					return apperr.Bad("未开启匹配规则的自动收藏")
				}
				return nil
			}
			if item.ItemID == "" {
				return apperr.Bad("自动收藏需要商品编号")
			}
			if err := service.Locked(tx).Select("id").First(&model.User{}, p.UserID).Error; err != nil {
				return err
			}
			snapshot := map[string]any{"detail": details, "url": details["url"], "collect_id": item.ID}
			if _, err := saveFavorite(tx, p.UserID, item.Platform, item.ItemID, item.Title, item.CoverImage, item.Price, snapshot); err != nil {
				return err
			}

			favorited = true
			return nil
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": item.ID, "collected": !favoriteOnly, "favorited": favorited}, nil
	}
}
