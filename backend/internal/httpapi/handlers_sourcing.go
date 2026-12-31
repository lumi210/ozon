package httpapi

import (
	"encoding/base64"
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"net/url"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
	"strings"
	"time"
)

func sourceConfigKey(user uint64) string { return fmt.Sprintf("source_1688_%d", user) }
func (s *Server) sourceAK(db *gorm.DB, user uint64) (string, error) {
	var row model.ConfigItem
	if err := db.Where("`key` = ?", sourceConfigKey(user)).Take(&row).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return "", nil
		}
		return "", err
	}
	var data struct {
		Cipher string `json:"cipher"`
	}
	if err := service.Decode(row.Value, &data); err != nil {
		return "", err
	}
	encrypted, e := base64.StdEncoding.DecodeString(data.Cipher)
	if e != nil {
		return "", e
	}
	plain, e := s.App.Vault.Decrypt(encrypted, sourceConfigKey(user))
	return string(plain), e
}
func (s *Server) registerSourcing() {
	s.add("GET", "/api.source.image/config", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		ak, e := s.sourceAK(db, p.UserID)
		return map[string]any{"configured": ak != "", "can_configure": !p.Delegated()}, e
	})
	s.add("POST", "/api.source.image/config", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if p.Delegated() {
			return nil, apperr.Forbidden()
		}
		ak := strings.TrimSpace(in.String("ak"))
		if _, _, e := service.DecodeSourceAK(ak); e != nil {
			return nil, e
		}
		encrypted, e := s.App.Vault.Encrypt(ak, sourceConfigKey(p.UserID))
		if e != nil {
			return nil, e
		}
		row := model.ConfigItem{Key: sourceConfigKey(p.UserID), Value: model.Encode(map[string]any{"cipher": base64.StdEncoding.EncodeToString(encrypted)}), Remark: "加密的1688搜图授权"}
		e = db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"})}).Create(&row).Error
		return map[string]any{"configured": true}, e
	})
	for _, operation := range []string{"prepare", "search"} {
		op := operation
		s.add("POST", "/api.source.image/"+op, false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			var favorite model.FavoriteItem
			if e := service.Owned(db, "favorite_item", p.UserID).Where("id = ?", in.Uint("favorite_id")).Take(&favorite).Error; e != nil {
				return nil, apperr.Missing()
			}
			if favorite.Image == "" {
				return nil, apperr.Bad("商品没有可用图片")
			}
			// Only the selected owned favorite image is fetched; no arbitrary proxy URL.
			source := favorite.Image
			if parsed, e := url.Parse(source); e == nil {
				base, _ := url.Parse(s.App.Config.PublicURL)
				if base != nil && parsed.Host == base.Host && strings.HasPrefix(parsed.Path, "/files/") {
					path := strings.TrimPrefix(parsed.Path, "/files/")
					if !strings.HasPrefix(path, fmt.Sprintf("%d/", p.UserID)) {
						return nil, apperr.Forbidden()
					}
					source = path
				}
			}
			original, e := s.App.ReadImage(c.Request.Context(), p.UserID, source)
			if e != nil {
				return nil, e
			}
			crop := service.SuggestSourceCrop(original)
			if op == "prepare" {
				data, e := service.SourceJPEG(original, service.SourceCrop{Width: 1, Height: 1})
				if e != nil {
					return nil, e
				}
				return map[string]any{"image": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data), "crop": crop, "title": favorite.Title, "width": original.Bounds().Dx(), "height": original.Bounds().Dy()}, nil
			}
			ak, e := s.sourceAK(db, p.UserID)
			if e != nil {
				return nil, e
			}
			if ak == "" {
				return nil, apperr.New(422, "SOURCE_NOT_CONFIGURED", "尚未配置1688搜图授权，请由主账号在抽屉中配置AK后搜索")
			}
			if e = decode(in["crop"], &crop); e != nil || !service.ValidSourceCrop(crop) {
				return nil, apperr.Bad("请确认主体框选区域")
			}
			data, e := service.SourceJPEG(original, crop)
			if e != nil {
				return nil, e
			}
			rows, e := service.SearchSourceProducts(c.Request.Context(), &http.Client{Timeout: 35 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, "https://gateway.1688.com", ak, data, in.String("sort"))
			if e != nil {
				return nil, e
			}
			return map[string]any{"list": rows, "total": len(rows)}, nil
		})
	}
}
