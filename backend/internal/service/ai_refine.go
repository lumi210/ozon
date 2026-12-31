package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
	"ozon-erp/backend/pkg/platform/ozon"
)

type refineCategory struct {
	Category uint64           `json:"description_category_id"`
	Type     uint64           `json:"type_id"`
	Name     string           `json:"category_name"`
	TypeName string           `json:"type_name"`
	Disabled bool             `json:"disabled"`
	Children []refineCategory `json:"children"`
}
type refineAttribute struct {
	ID         uint64 `json:"id"`
	Complex    uint64 `json:"complex_id"`
	Name       string `json:"name"`
	Dictionary uint64 `json:"dictionary_id"`
	Required   bool   `json:"is_required"`
	Collection bool   `json:"is_collection"`
}

func (a *App) ValidateRefine(db *gorm.DB, user uint64, input map[string]any) error {
	if _, _, _, err := a.refineProvider(db); err != nil {
		return err
	}
	source := Map(input["source"])
	title := strings.TrimSpace(Str(source["title"]))
	if title == "" || len(title) > 3000 || len(model.Encode(source)) > 28000 {
		return apperr.Bad("请提供标题和不超过28KB的来源资料")
	}
	stage := Str(input["mode"])
	if stage != "title" && stage != "complete" && stage != "category" && stage != "tags" && stage != "description" {
		return apperr.Bad("请选择有效的商品资料生成方式")
	}
	if len(model.Encode(input["editor"])) > 1<<20 {
		return apperr.Bad("商品草稿过大")
	}
	if id := Uint(input["collect_id"]); id > 0 {
		if err := CheckIDs(db, "collect_item", user, []uint64{id}); err != nil {
			return err
		}
	}
	if stage == "complete" || stage == "category" || stage == "tags" {
		shop, err := Shop(db, user, Uint(input["shop_id"]))
		if err != nil {
			return err
		}
		if shop.Platform != "ozon" {
			return apperr.Bad("请选择 Ozon 店铺")
		}
	}
	if stage == "tags" && (Uint(Map(Map(input["editor"])["form"])["category_id"]) == 0 || Uint(Map(Map(input["editor"])["form"])["type_id"]) == 0) {
		return apperr.Bad("请先选择产品类目再生成主题标签")
	}
	if stage == "complete" {
		var variants []map[string]any
		if Decode(model.Encode(Map(input["editor"])["variants"]), &variants) != nil || len(variants) < 1 || len(variants) > 100 {
			return apperr.Bad("需要1～100个SKU")
		}
	}
	return nil
}

// categoryChoice tolerates common structured-output wrappers while still
// accepting only an explicitly true match and an in-range 1-based index.
func categoryChoice(out map[string]any, count int) (int, bool) {
	if out == nil || count < 1 {
		return 0, false
	}
	index := int(Uint(out["index"]))
	if index == 0 {
		index = int(Uint(out["selected_index"]))
	}
	matched := false
	switch value := out["match"].(type) {
	case bool:
		matched = value
	case string:
		matched = strings.EqualFold(strings.TrimSpace(value), "true")
	default:
		// Some providers omit the redundant flag after structured JSON mode
		// successfully selected a valid option. The bounded option index is
		// still the authoritative signal in that shape.
		matched = index > 0
	}
	if !matched || index < 1 || index > count {
		return 0, false
	}
	return index, true
}

// Match only category IDs from the target shop's live, enabled taxonomy.
func (a *App) selectRefineCategory(ctx context.Context, cred ozon.Credentials, source map[string]any, form map[string]any, choose func(any) (map[string]any, error)) (uint64, uint64, string, error) {
	var tree struct {
		Result []refineCategory `json:"result"`
	}
	if err := a.Ozon.Call(ctx, cred, "/v1/description-category/tree", map[string]any{"language": "ZH_HANS"}, &tree); err != nil {
		return 0, 0, "", err
	}
	var found *refineCategory
	var foundCategory uint64
	var foundPath string
	var visit func([]refineCategory, uint64, string)
	visit = func(nodes []refineCategory, parent uint64, path string) {
		for _, n := range nodes {
			if n.Disabled {
				continue
			}
			cat := n.Category
			if cat == 0 {
				cat = parent
			}
			name := n.Name
			if name == "" {
				name = n.TypeName
			}
			full := strings.Trim(path+" / "+name, " /")
			if n.Type == Uint(form["type_id"]) && cat == Uint(form["category_id"]) && n.Type > 0 {
				copy := n
				found = &copy
				foundCategory = cat
				foundPath = full
			}
			visit(n.Children, cat, full)
		}
	}
	visit(tree.Result, 0, "")
	if Uint(form["type_id"]) > 0 {
		if found == nil {
			return 0, 0, "", apperr.Bad("所选类目已失效，请重新选择")
		}
		return foundCategory, found.Type, foundPath, nil
	}
	nodes, parent, path := tree.Result, uint64(0), ""
	for depth := 0; depth < 8; depth++ {
		enabled := []refineCategory{}
		options := []any{}
		for _, n := range nodes {
			if n.Disabled {
				continue
			}
			enabled = append(enabled, n)
			name := n.Name
			if name == "" {
				name = n.TypeName
			}
			options = append(options, map[string]any{"index": len(enabled), "name": name})
		}
		if len(enabled) == 0 || len(enabled) > 700 {
			return 0, 0, "", apperr.Bad("未找到明确类目，请手动选择后再补全")
		}
		request := map[string]any{"stage": "category", "source": source, "parent_path": path, "options": options, "index_rule": "index is 1-based; the first option is 1"}
		var index int
		matched := false
		for attempt := 0; attempt < 2; attempt++ {
			if attempt == 1 {
				request["review"] = "The previous answer did not select a valid in-range option. Re-read the product title and facts, then choose the closest supported option if the product type is clear. Return match=false only when the supplied facts cannot distinguish any option. Copy the 1-based index exactly from the option list."
			}
			out, err := choose(request)
			if err != nil {
				return 0, 0, "", err
			}
			index, matched = categoryChoice(out, len(enabled))
			if matched {
				break
			}
		}
		if !matched {
			return 0, 0, "", apperr.Bad("AI无法确定商品类目，请手动选择后再补全")
		}
		n := enabled[index-1]
		if n.Category > 0 {
			parent = n.Category
		}
		name := n.Name
		if name == "" {
			name = n.TypeName
		}
		path = strings.Trim(path+" / "+name, " /")
		if n.Type > 0 && parent > 0 {
			return parent, n.Type, path, nil
		}
		nodes = n.Children
	}
	return 0, 0, "", apperr.Bad("类目层级过深，请手动选择")
}

var russianTitle = regexp.MustCompile(`[А-Яа-яЁё]`)
var hsName = regexp.MustCompile(`(?i)(тн.?вэд|hs.?code|海关|税号|customs|商品编码)`)

func (a *App) GenerateRefine(ctx context.Context, user uint64, input map[string]any) (any, error) {
	if err := a.ValidateRefine(a.DB.WithContext(ctx), user, input); err != nil {
		return nil, err
	}
	settings, key, textModel, err := a.refineProvider(a.DB.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	source := Map(input["source"])
	editor := Map(input["editor"])
	if editor == nil {
		editor = map[string]any{}
	}
	form := Map(editor["form"])
	if form == nil {
		form = map[string]any{}
	}
	instructions := `You prepare Ozon product cards from supplied product facts. For stage=category, select ONLY an index in options, return {"match":true,"index":1}; if uncertain return {"match":false}. For stage=content or title, write natural Russian, retain actual model numbers/quantities, no SEO spam or invented claims. Return {"title":"Russian title","description":"Russian description","attributes":[{"id":123,"value":"translated value","evidence":"exact substring from source proving this fact"}],"variants":[{"key":"input key","title":"Russian SKU title based on supplied facts"}]}. Fill attributes only from definitions and proven source facts. Never infer HS/customs codes, certificates, brand, power, dimensions or material. Do not change prices, images or SKU counts. Empty unknown fields.`
	choose := func(data any) (map[string]any, error) {
		return a.refineJSON(ctx, settings, key, textModel, instructions, data)
	}
	stage := Str(input["mode"])
	if stage == "category" || stage == "tags" || stage == "description" {
		return a.generateListingField(ctx, user, input, settings, key, textModel)
	}
	category, kind, path := uint64(0), uint64(0), ""
	var cred ozon.Credentials
	var defs struct {
		Result []refineAttribute `json:"result"`
	}
	if stage == "complete" {
		shop, e := Shop(a.DB.WithContext(ctx), user, Uint(input["shop_id"]))
		if e != nil {
			return nil, e
		}
		cred, e = a.Credentials(shop)
		if e != nil {
			return nil, e
		}
		category, kind, path, err = a.selectRefineCategory(ctx, cred, source, form, choose)
		if err != nil {
			return nil, err
		}
		if err = a.Ozon.Call(ctx, cred, "/v1/description-category/attribute", map[string]any{"description_category_id": category, "type_id": kind, "language": "ZH_HANS"}, &defs); err != nil {
			return nil, err
		}
	}
	var variants []map[string]any
	_ = Decode(model.Encode(editor["variants"]), &variants)
	names := []any{}
	for _, v := range variants {
		names = append(names, map[string]any{"key": v["key"], "name": v["name"]})
	}
	out, err := choose(map[string]any{"stage": map[bool]string{true: "title", false: "content"}[stage == "title"], "source": source, "category": path, "definitions": defs.Result, "variants": names})
	if err != nil {
		return nil, err
	}
	title, description := strings.TrimSpace(Str(out["title"])), strings.TrimSpace(Str(out["description"]))
	if !russianTitle.MatchString(title) || utf8.RuneCountInString(title) > 200 || len(description) > 20000 {
		return nil, apperr.New(502, "AI_REFINE_INVALID", "AI未返回有效俄文标题或描述")
	}
	if stage == "title" {
		return map[string]any{"title": title, "model": textModel, "mode": stage}, nil
	}
	if description == "" {
		return nil, apperr.New(502, "AI_REFINE_INVALID", "AI未返回商品描述")
	}
	form["name"], form["description"] = title, description
	form["category_id"], form["type_id"] = fmt.Sprint(category), fmt.Sprint(kind)
	editor["form"] = form
	attrs, missing, warnings := a.refineAttributes(ctx, cred, category, kind, defs.Result, source, out, editor)
	var suggested []map[string]any
	_ = Decode(model.Encode(out["variants"]), &suggested)
	for _, v := range variants {
		v["name"] = title
		for _, n := range suggested {
			if Str(n["key"]) == Str(v["key"]) && russianTitle.MatchString(Str(n["title"])) && utf8.RuneCountInString(Str(n["title"])) <= 200 {
				v["name"] = n["title"]
				break
			}
		}
	}
	editor["form"], editor["variants"], editor["attributes"] = form, variants, attrs
	review := map[string]any{"category": path, "missing": missing, "warnings": warnings, "model": textModel, "needs_review": true}
	editor["refine_review"] = review
	saved := false
	if id := Uint(input["collect_id"]); id > 0 {
		err = a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var draft model.CollectDraft
			if e := Locked(tx).Where("user_id = ? AND collect_id = ? AND status = 0", user, id).Take(&draft).Error; e != nil {
				return e
			}
			var previous map[string]any
			_ = Decode(draft.PayloadJSON, &previous)
			// A human edit made after task submission always wins over an AI result.
			if string(model.Encode(previous["editor"])) != Str(input["editor_snapshot"]) {
				warnings = append(warnings, "草稿已被修改，AI结果未覆盖；请在结果中核对")
				review["warnings"] = warnings
				return nil
			}
			draft.PayloadJSON = model.Encode(map[string]any{"editor": editor, "items": nil})
			draft.ShopIds = model.Encode([]uint64{Uint(input["shop_id"])})
			if e := tx.Save(&draft).Error; e != nil {
				return e
			}
			if e := tx.Model(&model.CollectItem{}).Where("id = ? AND user_id = ?", id, user).Update("title", title).Error; e != nil {
				return e
			}
			saved = true
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return map[string]any{"mode": stage, "title": title, "editor": editor, "review": review, "model": textModel, "collect_id": input["collect_id"], "draft_saved": saved}, nil
}

func (a *App) refineAttributes(ctx context.Context, cred ozon.Credentials, category, kind uint64, defs []refineAttribute, source, out, editor map[string]any) ([]map[string]any, []string, []string) {
	var proposals, existing []map[string]any
	_ = Decode(model.Encode(out["attributes"]), &proposals)
	_ = Decode(model.Encode(editor["attributes"]), &existing)
	attrs := []map[string]any{}
	missing, warnings := []string{}, []string{}
	evidenceText := string(model.Encode(source))
	form := Map(editor["form"])
	lookups := 0
	for _, d := range defs {
		var selected map[string]any
		for _, e := range existing {
			if Uint(e["id"]) == d.ID && Uint(e["complex_id"]) == d.Complex {
				selected = e
				break
			}
		}
		if selected != nil {
			attrs = append(attrs, selected)
			continue
		}
		value := ""
		if d.ID == 4191 {
			value = Str(form["description"])
		}
		if d.ID == 11254 {
			value = refineRichContent(Str(form["name"]), Str(form["description"]))
		}
		if hsName.MatchString(d.Name) {
			for k, v := range Map(source["attributes"]) {
				if hsName.MatchString(k) && regexp.MustCompile(`^[0-9]{10}$`).MatchString(Str(v)) {
					value = Str(v)
					break
				}
			}
		} else if value == "" {
			for _, p := range proposals {
				ev := strings.TrimSpace(Str(p["evidence"]))
				if Uint(p["id"]) == d.ID && len(ev) >= 2 && strings.Contains(evidenceText, ev) && len(Str(p["value"])) <= 1000 {
					value = strings.TrimSpace(Str(p["value"]))
					break
				}
			}
		}
		if value != "" {
			values := []any{map[string]any{"value": value}}
			if d.Dictionary > 0 {
				values = nil
				if lookups < 16 {
					lookups++
					var response struct {
						Result []struct {
							ID    uint64 `json:"id"`
							Value string `json:"value"`
						} `json:"result"`
					}
					e := a.Ozon.Call(ctx, cred, "/v1/description-category/attribute/values/search", map[string]any{"description_category_id": category, "type_id": kind, "attribute_id": d.ID, "value": value, "limit": 100, "language": "DEFAULT"}, &response)
					if e == nil {
						for _, v := range response.Result {
							if v.ID > 0 && strings.EqualFold(strings.TrimSpace(v.Value), value) {
								values = []any{map[string]any{"dictionary_value_id": v.ID, "value": v.Value}}
								break
							}
						}
					}
				}
			}
			if len(values) > 0 {
				attrs = append(attrs, map[string]any{"id": d.ID, "complex_id": d.Complex, "values": values})
				continue
			}
		}
		if d.Required {
			missing = append(missing, d.Name)
		}
		if hsName.MatchString(d.Name) && value == "" {
			warnings = append(warnings, "HS编码未从货源资料确认，请核实后填写")
		}
	}
	return attrs, missing, warnings
}

func refineRichContent(title, description string) string {
	text := func(s string, size string) map[string]any {
		return map[string]any{"content": strings.Split(s, "\n"), "size": size, "align": "left", "color": "color1"}
	}
	return string(model.Encode(map[string]any{"version": 0.3, "content": []any{map[string]any{"widgetName": "raTextBlock", "theme": "primary", "padding": "type2", "gapSize": "m", "title": text(title, "size4"), "text": text(description, "size2")}}}))
}
