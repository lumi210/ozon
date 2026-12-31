package httpapi

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) registerAI() {
	s.registerAIImages()
	s.registerListingAI()
	s.add("GET", "/api.ailisting.draft/fee_info", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return s.App.AIFees(db)
	})
	for path, kind := range map[string]string{"/api.ai/translate": "translate", "/api.ai/generate_goods_info": "goods_info"} {
		kind := kind
		s.add("POST", path, false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
			if s.App.Config.AIKey == "" {
				return nil, apperr.Integration("DeepSeek")
			}
			fees, err := s.App.AIFees(db)
			if err != nil {
				return nil, err
			}
			fee, ok := fees[kind]
			if !ok {
				return nil, apperr.Integration("AI 费率")
			}
			if kind == "translate" && in.String("text") == "" {
				return nil, apperr.Bad("翻译文本必填")
			}
			if in["to"] == nil {
				in["to"] = "ru"
			}
			record := model.AiTask{UserID: p.UserID, Type: kind, Status: "pending", InputJSON: model.Encode(in), Fee: fee}
			if err := db.Create(&record).Error; err != nil {
				return nil, err
			}
			biz := fmt.Sprintf("ai:%d", record.ID)
			if err := s.App.HoldBeans(db, p.UserID, biz, fee); err != nil {
				return nil, err
			}
			output, err := s.App.GenerateText(c.Request.Context(), kind, in)
			if err != nil {
				return nil, err
			}
			if err := s.App.SettleBeans(db, p.UserID, biz, true); err != nil {
				return nil, err
			}
			if err := db.Model(&record).Updates(map[string]any{"status": "success", "progress": 100, "output_json": model.Encode(output)}).Error; err != nil {
				return nil, err
			}
			return output, nil
		})
	}
	s.add("POST", "/api.ai/generate_batch", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var inputs []map[string]any
		if err := decode(in["items"], &inputs); err != nil {
			return nil, err
		}
		kind := in.String("type")
		if kind == "" {
			kind = "goods_info"
		}
		if kind != "goods_info" && kind != "translate" {
			return nil, apperr.Bad("图片任务请通过图片处理入口确认费用后提交")
		}
		return s.App.NewAI(db, p, kind, inputs, c.GetString("trace_id"))
	})
	s.add("GET", "/api.ai/batch_status", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return s.App.TaskStatus(db, p.UserID, in.String("task_id"))
	})
}
