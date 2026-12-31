package httpapi

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

func (s *Server) registerRepairs() {
	s.add("POST", "/api.product.online/repair_images", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		ids, err := in.IDs("ids")
		if err != nil {
			return nil, err
		}
		return s.App.NewTask(db, p.UserID, "product.repair_images", "product", ids, in, c.GetString("trace_id"))
	})
	s.add("POST", "/api.product.import_logs/repair_images", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		ids, err := in.IDs("ids")
		if err != nil {
			return nil, err
		}
		if err := service.CheckIDs(db, "import_log", p.UserID, ids); err != nil {
			return nil, err
		}
		var logs []model.ImportLog
		if err := service.Owned(db, "import_log", p.UserID).Where("id IN ?", ids).Find(&logs).Error; err != nil {
			return nil, err
		}
		products := []uint64{}
		for _, log := range logs {
			var product model.Product
			if err := service.Owned(db, "product", p.UserID).Where("shop_id = ? AND offer_id = ?", log.ShopID, log.OfferID).Take(&product).Error; err != nil {
				return nil, apperr.Bad("请先同步刊登商品，图片修复需要平台商品 ID")
			}
			products = append(products, product.ID)
		}
		return s.App.NewTask(db, p.UserID, "product.repair_images", "product", products, in, c.GetString("trace_id"))
	})
	s.add("POST", "/api.ai/retry_rich_text", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		var task model.AsyncTask
		if err := service.Owned(db, "async_task", p.UserID).Where("task_id = ? AND biz = 'ai.text'", in.String("task_id")).Take(&task).Error; err != nil {
			return nil, apperr.Missing()
		}
		ids, err := in.IDs("ids")
		if err != nil {
			return nil, err
		}
		return s.App.RetryTask(db, p.UserID, task.TaskID, ids)
	})
}
