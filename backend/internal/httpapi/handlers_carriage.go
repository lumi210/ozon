package httpapi

import (
	"bytes"
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) registerCarriage() {
	s.add("POST", "/api.order.ozonCarriage/check", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if err := s.App.ValidateCarriage(db, p.UserID, in); err != nil {
			return nil, err
		}
		return map[string]any{"valid": true, "posting_numbers": in["posting_numbers"]}, nil
	})
	s.add("POST", "/api.order.ozonCarriage/submit", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if err := s.App.ValidateCarriage(db, p.UserID, in); err != nil {
			return nil, err
		}
		if in["arrival_passes"] != nil {
			var passes []map[string]any
			if err := decode(in["arrival_passes"], &passes); err != nil || len(passes) == 0 || len(passes) > 20 {
				return nil, apperr.Bad("通行证格式错误")
			}
			for _, pass := range passes {
				for _, field := range []string{"driver_name", "driver_phone", "vehicle_license_plate", "vehicle_model"} {
					if service.Str(pass[field]) == "" {
						return nil, apperr.Bad("通行证司机姓名、电话、车牌、车型必填")
					}
				}
			}
		}
		return s.App.NewTask(db, p.UserID, "carriage.create", "shop", []uint64{in.Uint("shop_id")}, in, c.GetString("trace_id"))
	})
	s.add("POST", "/api.order.ozonCarriage/sync_shop", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return s.App.NewTask(db, p.UserID, "carriage.sync", "shop", []uint64{in.Uint("shop_id")}, in, c.GetString("trace_id"))
	})
	for operation, path := range map[string]string{"postings": "/v1/posting/carriage-available/list", "delivery_list": "/v1/carriage/delivery/list", "pass_list": "/v1/pass/list"} {
		operation, path := operation, path
		s.add("GET", "/api.order.ozonCarriage/"+operation, false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			shop, err := service.Shop(db, p.UserID, in.Uint("shop_id"))
			if err != nil {
				return nil, err
			}
			cred, err := s.App.Credentials(shop)
			if err != nil {
				return nil, err
			}
			payload := map[string]any{}
			if operation == "pass_list" {
				payload["limit"] = 100
				payload["cursor"] = in.String("cursor")
				payload["filter"] = map[string]any{"only_active_passes": true}
			} else {
				payload["delivery_method_id"] = in.Uint("delivery_method_id")
				payload["departure_date"] = in.String("departure_date")
			}
			var result any
			err = s.App.Ozon.Call(c.Request.Context(), cred, path, payload, &result)
			return result, err
		})
	}
	s.add("GET", "/api.order.ozonCarriage/documents", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var carriage model.OglCarriage
		if err := service.Owned(db, "ogl_carriage", p.UserID).Where("id = ?", in.Uint("id")).Take(&carriage).Error; err != nil {
			return nil, apperr.Missing()
		}
		shop, err := service.Shop(db, p.UserID, carriage.ShopID)
		if err != nil {
			return nil, err
		}
		cred, err := s.App.Credentials(shop)
		if err != nil {
			return nil, err
		}
		path := "/v2/posting/fbs/act/get-pdf"
		if in.String("type") == "labels" {
			path = "/v2/posting/fbs/act/get-container-labels"
		}
		data, err := s.App.Ozon.Raw(c.Request.Context(), cred, path, map[string]any{"id": carriage.CarriageID})
		if err != nil {
			return nil, err
		}
		if !bytes.HasPrefix(data, []byte("%PDF-")) {
			return nil, apperr.New(502, "DOCUMENT_NOT_READY", "平台尚未返回 PDF，请稍后重试")
		}
		key, err := s.App.StoreFile(p.UserID, "carriage", data, ".pdf")
		if err != nil {
			return nil, err
		}
		return map[string]any{"url": s.App.SignedURL(p.UserID, key), "carriage_id": fmt.Sprint(carriage.CarriageID)}, nil
	})
}
