package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
)

var hashtagAttributeName = regexp.MustCompile(`(?i)(主题标签|话题标签|hashtags?|х[еэ]штег)`)
var listingHashtag = regexp.MustCompile(`^#[\p{L}\p{N}_]+$`)

// Field actions return proposals only. They never save drafts or publish.
func (a *App) generateListingField(ctx context.Context, user uint64, input map[string]any, settings aiImageSettings, key, modelName string) (any, error) {
	mode, source := Str(input["mode"]), Map(input["source"])
	instructions := `You prepare accurate Ozon product data in natural Russian from supplied facts. Never invent brand, specifications, certifications, popularity, search volume or traffic. Preserve model names, numbers and quantities. For stage=category select ONLY an index in options and return {"match":true,"index":1}, or {"match":false} if uncertain. For stage=description return {"description":"Russian product description"}. For stage=tags return {"tags":["#Russian_relevant_keyword"]}: 3 to 10 distinct, factual, relevant Russian hashtags, maximum 30 characters including # per tag, letters/numbers/underscore only, no spaces within a tag. No irrelevant trending words or promises of traffic.`
	choose := func(data any) (map[string]any, error) {
		return a.refineJSON(ctx, settings, key, modelName, instructions, data)
	}
	result := map[string]any{"mode": mode, "model": modelName}
	if mode == "description" {
		out, e := choose(map[string]any{"stage": mode, "source": source})
		if e != nil {
			return nil, e
		}
		description := strings.TrimSpace(Str(out["description"]))
		if !russianTitle.MatchString(description) || utf8.RuneCountInString(description) > 5000 {
			return nil, apperr.New(502, "AI_REFINE_INVALID", "AI未返回有效俄语简介")
		}
		result["description"] = description
		return result, nil
	}
	shop, e := Shop(a.DB.WithContext(ctx), user, Uint(input["shop_id"]))
	if e != nil {
		return nil, e
	}
	cred, e := a.Credentials(shop)
	if e != nil {
		return nil, e
	}
	form := Map(Map(input["editor"])["form"])
	if mode == "category" {
		form = map[string]any{}
	} // Match afresh even if a category is already selected.
	category, kind, path, e := a.selectRefineCategory(ctx, cred, source, form, choose)
	if e != nil {
		return nil, e
	}
	result["category_id"], result["type_id"], result["category"] = fmt.Sprint(category), fmt.Sprint(kind), path
	if mode == "category" {
		return result, nil
	}
	var definitions struct {
		Result []refineAttribute `json:"result"`
	}
	if e = a.Ozon.Call(ctx, cred, "/v1/description-category/attribute", map[string]any{"description_category_id": category, "type_id": kind, "language": "ZH_HANS"}, &definitions); e != nil {
		return nil, e
	}
	var target *refineAttribute
	for _, d := range definitions.Result {
		if hashtagAttributeName.MatchString(d.Name) && d.Dictionary == 0 {
			copy := d
			target = &copy
			break
		}
	}
	if target == nil {
		return nil, apperr.Bad("当前平台类目未提供可填写的主题标签属性")
	}
	out, e := choose(map[string]any{"stage": mode, "source": source, "category": path})
	if e != nil {
		return nil, e
	}
	var proposed []string
	if Decode(model.Encode(out["tags"]), &proposed) != nil {
		return nil, apperr.New(502, "AI_REFINE_INVALID", "AI未返回有效俄语主题标签")
	}
	tags := []string{}
	seen := map[string]bool{}
	for _, raw := range proposed {
		tag := strings.TrimSpace(raw)
		if !strings.HasPrefix(tag, "#") {
			tag = "#" + tag
		}
		if !listingHashtag.MatchString(tag) || !russianTitle.MatchString(tag) || utf8.RuneCountInString(tag) > 30 {
			return nil, apperr.New(502, "AI_REFINE_INVALID", "AI主题标签格式无效，请重试")
		}
		if !seen[strings.ToLower(tag)] {
			tags = append(tags, tag)
			seen[strings.ToLower(tag)] = true
		}
	}
	if len(tags) < 1 || len(tags) > 30 {
		return nil, apperr.New(502, "AI_REFINE_INVALID", "AI主题标签数量无效")
	}
	result["tags"], result["attribute_id"], result["complex_id"], result["is_collection"] = tags, target.ID, target.Complex, target.Collection
	return result, nil
}
