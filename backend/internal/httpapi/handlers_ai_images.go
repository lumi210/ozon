package httpapi

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
	"strings"
)

func (s *Server) registerAIImages() {
	s.add("POST", "/api.ai/image_complete", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if in["confirmed"] != true {
			return nil, apperr.Bad("请确认AI补图费用")
		}
		var refs []string
		if err := decode(in["images"], &refs); err != nil || len(refs) < 1 || len(refs) >= service.ImageCompletionTarget {
			return nil, apperr.Bad("当前图片须为1至7张，已有8张时无需补图")
		}
		seen := map[string]bool{}
		for i, ref := range refs {
			source, err := s.App.ListingImageSource(p.UserID, ref)
			if err != nil {
				return nil, err
			}
			if !strings.HasPrefix(source, "http://") && !strings.HasPrefix(source, "https://") && !strings.HasPrefix(source, fmt.Sprintf("%d/", p.UserID)) {
				return nil, apperr.Forbidden()
			}
			if seen[source] {
				return nil, apperr.Bad("参考图片不能重复")
			}
			seen[source], refs[i] = true, source
		}
		fees, err := s.App.AIFees(db)
		if err != nil {
			return nil, err
		}
		unit, ok := fees["image_redraw"]
		if !ok || unit < 0 || unit > 1000000 {
			return nil, apperr.Integration("图片重绘费率")
		}
		count := service.ImageCompletionTarget - len(refs)
		if in.String("expected_fee") != fmt.Sprint(unit*int64(count)) {
			return nil, apperr.Conflict("费用已变更，请刷新后重新确认")
		}
		items := make([]map[string]any, 0, count)
		for index := len(refs) + 1; index <= service.ImageCompletionTarget; index++ {
			items = append(items, map[string]any{"key": fmt.Sprintf("completion-%d", index), "image": refs[0], "references": refs, "purpose": "gallery_complete", "gallery_index": index})
		}
		return s.App.NewAI(db, p, "image_redraw", items, c.GetString("trace_id"))
	})
	s.add("POST", "/api.chrome/refine_prepare", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if in["confirmed"] != true {
			return nil, apperr.Bad("请确认商品资料补全费用")
		}
		fees, err := s.App.AIFees(db)
		if err != nil {
			return nil, err
		}
		fee, ok := fees["refine_goods"]
		if !ok || fee < 0 || fee > 1000000 {
			return nil, apperr.Integration("商品资料补全费率")
		}
		if in.String("expected_fee") != fmt.Sprint(fee) {
			return nil, apperr.Conflict("商品资料费用已变化，请刷新后确认")
		}
		return s.App.NewAI(db, p, "refine_goods", []map[string]any{{"source": in["source"], "editor": in["editor"], "collect_id": in["collect_id"], "mode": in["mode"], "shop_id": in["shop_id"]}}, c.GetString("trace_id"))
	})
	s.add("GET", "/api.ai/image_capabilities", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		cap := s.App.AIImageCapabilitiesDB(db)
		fees, err := s.App.AIFees(db)
		if err != nil {
			cap["fees"] = map[string]int64{}
			cap["fee_error"] = "尚未配置图片处理费率"
		} else {
			cap["fees"] = fees
		}
		var user model.User
		if err = db.First(&user, p.UserID).Error; err != nil {
			return nil, err
		}
		cap["balance"] = user.Bean
		return cap, nil
	})
	s.add("POST", "/api.ai/image_batch", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		if in["confirmed"] != true {
			return nil, apperr.Bad("请确认图片处理费用")
		}
		var items []map[string]any
		if err := decode(in["items"], &items); err != nil || len(items) == 0 || len(items) > 20 {
			return nil, apperr.Bad("请选择1至20张图片")
		}
		kind := in.String("type")
		if kind != "image_redraw" && kind != "image_translate" {
			return nil, apperr.Bad("图片处理类型无效")
		}
		fees, err := s.App.AIFees(db)
		if err != nil {
			return nil, err
		}
		unit, ok := fees[kind]
		if !ok || unit < 0 || unit > 1000000 {
			return nil, apperr.Integration("图片处理费率")
		}
		expected := unit * int64(len(items))
		if in.String("expected_fee") != fmt.Sprint(expected) {
			return nil, apperr.Conflict("费用已变更，请刷新后重新确认")
		}
		keys := map[string]bool{}
		for _, item := range items {
			source, sourceErr := s.App.ListingImageSource(p.UserID, service.Str(item["image"]))
			if sourceErr != nil {
				return nil, sourceErr
			}
			item["image"] = source
			key := service.Str(item["key"])
			if key == "" || len(key) > 80 || keys[key] {
				return nil, apperr.Bad("图片标识无效或重复")
			}
			keys[key] = true
			item["operation"] = kind
			if err = s.App.ValidateAIImageDB(db, item); err != nil {
				return nil, err
			}
		}
		return s.App.NewAI(db, p, kind, items, c.GetString("trace_id"))
	})
	s.add("GET", "/api.ai/image_results", false, false, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		return s.App.AIRefineResultsDB(db, p.UserID, in.String("task_id"))
	})
	s.add("POST", "/api.chrome/refine_draft", false, true, func(c *gin.Context, db *gorm.DB, p service.Principal, in Params) (any, error) {
		id := in.Uint("collect_id")
		if err := service.CheckIDs(db, "collect_item", p.UserID, []uint64{id}); err != nil {
			return nil, err
		}
		shop := in.Uint("shop_id")
		if _, err := service.Shop(db, p.UserID, shop); err != nil {
			return nil, err
		}
		editor := service.Map(in["editor"])
		form := service.Map(editor["form"])
		if strings.TrimSpace(service.Str(form["name"])) == "" {
			return nil, apperr.Bad("商品标题必填")
		}
		var variants []map[string]any
		if err := decode(editor["variants"], &variants); err != nil || len(variants) == 0 || len(variants) > 100 {
			return nil, apperr.Bad("需要1至100个SKU")
		}
		if len(model.Encode(editor)) > 2<<20 {
			return nil, apperr.Bad("精铺草稿超过2MB")
		}
		// Draft only; actual publishing still validates category, attributes and quota.
		for _, v := range variants {
			if len(service.Str(v["name"])) > 2000 {
				return nil, apperr.Bad("SKU标题过长")
			}
		}
		return s.Endpoints["POST /api.product.listing/save_draft"].Handler(c, db, p, Params{"collect_id": id, "shop_ids": []any{shop}, "editor": editor})
	})
}
