package httpapi

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	_ "golang.org/x/image/webp"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) registerMedia() {
	s.add("POST", "/api.product.listing/edit_images", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if !p.CanWrite() {
			return nil, apperr.Forbidden()
		}
		var edit service.ListingImageEdit
		if err := decode(in["edit"], &edit); err != nil {
			return nil, apperr.Bad("图片编辑参数无效")
		}
		images, err := s.App.EditListingImages(c.Request.Context(), p.UserID, in.Strings("images"), edit)
		if err != nil {
			return nil, err
		}
		return map[string]any{"images": images}, nil
	})
	s.add("POST", "/api.product.listing/watermark_images", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if !p.CanWrite() {
			return nil, apperr.Forbidden()
		}
		sources := in.Strings("images")
		if len(sources) == 0 || len(sources) > 15 {
			return nil, apperr.Bad("请选择1～15张图片")
		}
		var template model.WatermarkTemplate
		if err := service.Owned(db, "watermark_template", p.UserID).Where("id = ?", in.Uint("template_id")).Take(&template).Error; err != nil {
			return nil, apperr.Missing()
		}
		base, _ := url.Parse(s.App.Config.PublicURL)
		for i, source := range sources {
			parsed, err := url.Parse(source)
			if err != nil {
				return nil, apperr.Bad("图片地址无效")
			}
			if base != nil && parsed.Host == base.Host && strings.HasPrefix(parsed.Path, "/files/") {
				key := strings.TrimPrefix(parsed.Path, "/files/")
				if !strings.HasPrefix(key, fmt.Sprintf("%d/", p.UserID)) {
					return nil, apperr.Forbidden()
				}
				// ReadImage performs path validation; expired owned media can still be edited.
				sources[i] = key
			}
		}
		keys, err := s.App.ApplyWatermarkImages(c.Request.Context(), p.UserID, template, sources)
		if err != nil {
			return nil, err
		}
		urls := []string{}
		for _, key := range keys {
			urls = append(urls, s.App.ListingImageURL(p.UserID, key))
		}
		return map[string]any{"images": urls}, nil
	})

	s.add("POST", "/api.upload/listing_urls", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		paths := in.Strings("paths")
		if len(paths) == 0 || len(paths) > 200 {
			return nil, apperr.Bad("请选择 1～200 个已上传文件")
		}
		var records []model.MediaRecord
		if err := service.Owned(db, "media_record", p.UserID).Where("url IN ? AND source = ?", paths, "upload").Find(&records).Error; err != nil {
			return nil, err
		}
		urls := map[string]string{}
		for _, record := range records {
			urls[record.URL] = s.App.ListingMediaURL(p.UserID, record.URL)
		}
		for _, path := range paths {
			if urls[path] == "" {
				return nil, apperr.Missing()
			}
		}
		return urls, nil
	})
	s.add("POST", "/api.upload/user", false, false, s.upload(false))
	s.add("POST", "/api.upload/video", false, false, s.upload(true))
	s.add("POST", "/api.watermark/apply", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if err := service.CheckIDs(db, "watermark_template", p.UserID, []uint64{in.Uint("template_id")}); err != nil {
			return nil, err
		}
		ids, err := in.IDs("media_ids")
		if err != nil {
			return nil, err
		}
		resource := "media_record"
		if len(ids) == 0 {
			ids, err = in.IDs("product_ids")
			if err != nil {
				return nil, err
			}
			resource = "product"
		}
		if len(ids) > 200 {
			return nil, apperr.Bad("单次最多 200 条")
		}
		return s.App.NewTask(db, p.UserID, "watermark.apply", resource, ids, in, c.GetString("trace_id"))
	})

}
func (s *Server) upload(video bool) Handler {
	return func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if !p.CanWrite() {
			return nil, apperr.Forbidden()
		}
		if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
			return nil, apperr.Bad("上传表单错误或文件过大")
		}
		if c.Request.MultipartForm != nil {
			defer c.Request.MultipartForm.RemoveAll()
		}
		file, _, err := c.Request.FormFile("file")
		if err != nil {
			return nil, apperr.Bad("file 必填")
		}
		defer file.Close()
		limit := int64(10 << 20)
		if video {
			limit = 50 << 20
		}
		data, err := io.ReadAll(io.LimitReader(file, limit+1))
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > limit {
			return nil, apperr.Bad("文件超过大小限制")
		}
		kind, extension, mime := "image", ".jpg", "image/jpeg"
		if video {
			if len(data) < 16 || string(data[4:8]) != "ftyp" {
				return nil, apperr.Bad("仅支持 MP4 视频")
			}
			kind = "video"
			extension = ".mp4"
			mime = "video/mp4"
		} else {
			config, format, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || !contains([]string{"jpeg", "png", "webp"}, format) {
				return nil, apperr.Bad("仅支持有效的 JPEG、PNG 或 WebP 图片")
			}
			if config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 40000000 {
				return nil, apperr.Bad("图片像素数超过限制")
			}
			decoded, _, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				return nil, apperr.Bad("图片内容损坏")
			}
			var output bytes.Buffer
			if format == "png" {
				extension = ".png"
				mime = "image/png"
				err = png.Encode(&output, decoded)
			} else {
				err = jpeg.Encode(&output, decoded, &jpeg.Options{Quality: 90})
			}
			if err != nil {
				return nil, err
			}
			data = output.Bytes()
		}
		key, err := s.App.StoreFile(p.UserID, "upload", data, extension)
		if err != nil {
			return nil, err
		}
		record := model.MediaRecord{UserID: p.UserID, Type: kind, Source: "upload", URL: key, MetaJSON: model.Encode(map[string]any{"mime": mime, "size": len(data)})}
		if err := db.Create(&record).Error; err != nil {
			return nil, err
		}
		return map[string]any{"url": s.App.SignedURL(p.UserID, key), "path": key, "size": len(data), "mime": mime}, nil
	}
}

func (s *Server) webhook(c *gin.Context) {
	if len(s.App.Config.WebhookCIDRs) == 0 {
		writeError(c, apperr.Integration("Ozon Webhook 来源白名单"))
		return
	}
	if !allowedIP(c.ClientIP(), s.App.Config.WebhookCIDRs) {
		writeError(c, apperr.Forbidden())
		return
	}
	in, err := Parse(c)
	if err != nil {
		writeError(c, err)
		return
	}
	notify := in.String("notify_id")
	eventType := in.String("type")
	if s.App.VerifyCallback(in.Uint("shop_id"), in.String("token")) {
		var shop model.Shop
		if err := s.App.DB.Where("id = ? AND deleted_at IS NULL", in.Uint("shop_id")).Take(&shop).Error; err != nil {
			writeError(c, apperr.Missing())
			return
		}
		if eventType == "TYPE_PING" {
			c.JSON(200, gin.H{"result": true})
			return
		}
		if shop.NotifyEnabled != 1 {
			c.JSON(200, gin.H{"result": true})
			return
		}
		if eventType == "" {
			writeError(c, apperr.Bad("type 必填"))
			return
		}
		in["notify_id"] = shop.NotifyID
		delete(in, "token")
		delete(in, "shop_id")
		if in["payload"] == nil {
			in["payload"] = pick(in, "posting_number", "product_id", "sku", "data")
		}
		if err := s.receiveEvent(c, shop, in); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(200, gin.H{"result": true})
		return
	}
	if notify == "" || eventType == "" {
		writeError(c, apperr.Bad("notify_id 和 type 必填"))
		return
	}
	var shop model.Shop
	if err := s.App.DB.Where("notify_id = ? AND notify_enabled = 1 AND deleted_at IS NULL", notify).Take(&shop).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(200, gin.H{"result": true})
			return
		}
		writeError(c, err)
		return
	}
	if eventType == "TYPE_PING" {
		c.JSON(200, gin.H{"result": true})
		return
	}
	if err := s.receiveEvent(c, shop, in); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(200, gin.H{"result": true})
}
func eventBiz(kind string) string {
	if strings.Contains(kind, "POSTING") || strings.Contains(kind, "ORDER") {
		return "order.sync_shop"
	}
	if strings.Contains(kind, "ITEM") || strings.Contains(kind, "STOCK") || strings.Contains(kind, "PRICE") {
		return "product.sync_shop"
	}
	return ""
}
