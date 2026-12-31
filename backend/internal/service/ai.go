package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"
	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/apperr"
)

func (a *App) AIFees(db *gorm.DB) (map[string]int64, error) {
	raw, err := ConfigValue(db, "ai_fees")
	fees := map[string]int64{}
	if err == nil {
		if e := json.Unmarshal(raw, &fees); e != nil {
			return nil, e
		}
		if fees == nil {
			fees = map[string]int64{}
		}
	}
	settings, saved, configErr := a.loadAIImageSettings(db)
	if configErr != nil {
		return nil, configErr
	}
	if saved {
		if settings.ProductFee != nil {
			fees["refine_goods"] = *settings.ProductFee
		}
		if settings.RedrawFee != nil {
			fees["image_redraw"] = *settings.RedrawFee
		}
		if settings.TranslateFee != nil {
			fees["image_translate"] = *settings.TranslateFee
		}
	}
	if err != nil && len(fees) == 0 {
		return nil, err
	}
	for _, fee := range fees {
		if fee < 0 {
			return nil, apperr.Bad("AI 费率配置不能为负数")
		}
	}
	return fees, nil
}
func (a *App) GenerateText(ctx context.Context, kind string, input map[string]any) (any, error) {
	if a.Config.AIKey == "" {
		return nil, apperr.Integration("DeepSeek")
	}
	system := "你是 Ozon 商品运营助手。只返回合法 JSON，不要 Markdown。"
	user := ""
	switch kind {
	case "translate":
		system += "把输入文本翻译为目标语言，保持商品型号和数字不变。返回 {\"text\":\"译文\"}。"
		user = "目标语言：" + Str(input["to"]) + "\n" + Str(input["text"])
	case "goods_info":
		system += "生成真实准确的俄文商品标题和描述，不编造规格、品牌或认证。返回 {\"title\":\"\",\"description\":\"\",\"attributes\":[]}。"
		encoded, _ := json.Marshal(input)
		user = string(encoded)
	default:
		return nil, apperr.Bad("不支持的 AI 文本任务")
	}
	if strings.TrimSpace(user) == "" || len(user) > 40000 {
		return nil, apperr.Bad("AI 输入为空或过长")
	}
	payload, _ := json.Marshal(map[string]any{"model": a.Config.AIModel, "messages": []any{map[string]string{"role": "system", "content": system}, map[string]string{"role": "user", "content": user}}, "response_format": map[string]string{"type": "json_object"}, "max_tokens": 3000, "stream": false})
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(a.Config.AIURL, "/")+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.Config.AIKey)
	req.Header.Set("Content-Type", "application/json")
	response, err := a.HTTP.Do(req)
	if err != nil {
		return nil, apperr.Integration("AI")
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return nil, apperr.New(502, "AI_PROVIDER_ERROR", "AI 服务返回错误，请稍后重试")
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&result); err != nil || len(result.Choices) == 0 {
		return nil, apperr.New(502, "AI_PROVIDER_ERROR", "AI 未返回有效结果")
	}
	if result.Choices[0].FinishReason == "length" {
		return nil, apperr.New(502, "AI_TRUNCATED", "AI 结果不完整，请缩短输入后重试")
	}
	var output map[string]any
	if err := json.Unmarshal([]byte(result.Choices[0].Message.Content), &output); err != nil {
		return nil, apperr.New(502, "AI_INVALID_JSON", "AI 返回格式错误")
	}
	if kind == "translate" && strings.TrimSpace(Str(output["text"])) == "" {
		return nil, apperr.New(502, "AI_INVALID_RESULT", "AI 未返回译文")
	}
	if kind == "goods_info" && (Str(output["title"]) == "" || Str(output["description"]) == "") {
		return nil, apperr.New(502, "AI_INVALID_RESULT", "AI 未返回完整商品信息")
	}
	return output, nil
}
func (a *App) NewAI(db *gorm.DB, p Principal, kind string, inputs []map[string]any, trace string) (any, error) {
	if !imageTask(kind) && kind != "refine_goods" && a.Config.AIKey == "" {
		return nil, apperr.Integration("文本 AI")
	}
	if !imageTask(kind) && kind != "goods_info" && kind != "translate" && kind != "refine_goods" {
		return nil, apperr.Bad("不支持的 AI 任务类型")
	}
	if len(inputs) == 0 || len(inputs) > 300 {
		return nil, apperr.Bad("每批 1～300 条")
	}
	if imageTask(kind) {
		// Image tasks retain their own 20-image batch limit.
		if len(inputs) > 20 {
			return nil, apperr.Bad("单批最多20张图片")
		}
		for _, input := range inputs {
			input["operation"] = kind
			if err := a.ValidateAIImageDB(db, input); err != nil {
				return nil, err
			}
		}
	}
	if kind == "refine_goods" {
		if len(inputs) != 1 {
			return nil, apperr.Bad("每次补全一个商品")
		}
		if err := a.ValidateRefine(db, p.UserID, inputs[0]); err != nil {
			return nil, err
		}
		inputs[0]["editor_snapshot"] = string(model.Encode(inputs[0]["editor"]))
	}
	fees, err := a.AIFees(db)
	if err != nil {
		return nil, err
	}
	fee, ok := fees[kind]
	if !ok {
		return nil, apperr.Integration("AI 任务费率")
	}
	ids := []uint64{}
	for _, input := range inputs {
		record := model.AiTask{UserID: p.UserID, Type: kind, Status: "pending", InputJSON: model.Encode(input), Fee: fee}
		if err := db.Create(&record).Error; err != nil {
			return nil, err
		}
		if err := a.HoldBeans(db, p.UserID, fmt.Sprintf("ai:%d", record.ID), fee); err != nil {
			return nil, err
		}
		ids = append(ids, record.ID)
	}
	result, err := a.NewTask(db, p.UserID, "ai.text", "ai_task", ids, map[string]any{}, trace)
	if err != nil {
		return nil, err
	}
	id := Str(Map(result)["task_id"])
	if err := db.Model(&model.AiTask{}).Where("id IN ?", ids).Update("task_id", id).Error; err != nil {
		return nil, err
	}
	return result, nil
}
func (a *App) executeAI(ctx context.Context, task model.AsyncTask, job Job, item *model.AsyncTaskItem) (any, error) {
	var record model.AiTask
	if err := Owned(a.DB.WithContext(ctx), "ai_task", task.UserID).Where("id = ?", item.TargetID).Take(&record).Error; err != nil {
		return nil, err
	}
	if record.Status == "success" {
		return nil, nil
	}
	if record.Status == "canceled" {
		return nil, apperr.Conflict("AI 任务已取消")
	}
	err := a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current model.AsyncTask
		if err := Locked(tx).Where("task_id = ?", task.TaskID).Take(&current).Error; err != nil {
			return err
		}
		if current.Status != "running" {
			return apperr.Conflict("任务已取消")
		}
		if err := Locked(tx).First(&record, record.ID).Error; err != nil {
			return err
		}
		if record.Status == "canceled" {
			return apperr.Conflict("AI 任务已取消")
		}
		return tx.Model(&record).Update("status", "processing").Error
	})
	if err != nil {
		return nil, err
	}
	var input map[string]any
	if err := json.Unmarshal(record.InputJSON, &input); err != nil {
		return nil, err
	}
	var output any
	var providerErr error
	if record.Type == "refine_goods" {
		output, providerErr = a.GenerateRefine(ctx, task.UserID, input)
	} else if imageTask(record.Type) {
		output, providerErr = a.GenerateImage(ctx, task.UserID, input)
	} else {
		output, providerErr = a.GenerateText(ctx, record.Type, input)
	}
	cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = a.DB.WithContext(cleanup).Transaction(func(tx *gorm.DB) error {
		if err := a.SettleBeans(tx, task.UserID, fmt.Sprintf("ai:%d", record.ID), providerErr == nil); err != nil {
			return err
		}
		updates := map[string]any{"progress": 100, "status": "success", "fail_reason": "", "output_json": model.Encode(output)}
		if providerErr != nil {
			updates["status"] = "failed"
			updates["fail_reason"] = truncate(providerErr.Error(), 500)
		}
		return tx.Model(&record).Updates(updates).Error
	})
	if err != nil {
		return nil, err
	}
	return output, providerErr
}
