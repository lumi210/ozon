package service

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAIProviderErrorClassificationDoesNotExposeRawSecrets(t *testing.T) {
	for _, c := range []struct {
		status     int
		code, want string
	}{{400, "model_not_found", "模型不存在"}, {401, "invalid_api_key", "密钥无效"}, {429, "insufficient_quota", "额度不足"}, {429, "rate_limit", "限流"}, {404, "not_found", "接口不存在"}} {
		response := &http.Response{StatusCode: c.status, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"` + c.code + `","message":"secret-key-must-never-be-shown"}}`))}
		err := aiProviderError(response, "图像服务")
		if !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "secret-key") {
			t.Fatal(err)
		}
	}
	a := &App{HTTP: &http.Client{}}
	client := a.imageProviderClient(aiImageSettings{adminConfigured: true})
	if client.Timeout < 300*time.Second || client.Transport.(*http.Transport).ResponseHeaderTimeout < 300*time.Second {
		t.Fatal("image request retains 10s header timeout")
	}
}

func TestAIProviderBadRequestUsesSpecificEvidenceInsteadOfAssumingModelFailure(t *testing.T) {
	for _, c := range []struct {
		name, body, want string
	}{
		{"unclassified", `{"error":{"code":"invalid_request_error","message":"model request rejected: secret-key"}}`, "未返回可识别的具体原因"},
		{"empty", ``, "未返回可识别的具体原因"},
		{"non-json", `<html>secret-key</html>`, "未返回可识别的具体原因"},
		{"policy", `{"error":{"code":"content_policy_violation","message":"model safety filter: secret-key"}}`, "内容审核拦截"},
		{"image", `{"error":{"code":"invalid_image_format","message":"secret-key"}}`, "无法读取参考图片"},
		{"size", `{"error":{"param":"size","message":"secret-key"}}`, "尺寸或比例"},
		{"parameter", `{"error":{"code":"unsupported_parameter","param":"secret-key","message":"secret-key"}}`, "核对接口协议"},
		{"transient", `{"error":{"code":"image_generation_failed","message":"model upstream failed: secret-key"}}`, "本次生成失败"},
		{"model", `{"error":{"code":"model_not_found","message":"secret-key"}}`, "模型不存在"},
		{"numeric-code", `{"code":400,"message":"content policy blocked model: secret-key"}`, "内容审核拦截"},
		{"string-error", `{"error":"upstream model request failed: secret-key"}`, "未返回可识别的具体原因"},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := aiProviderError(&http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(c.body))}, "GPT 图像服务")
			if !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "HTTP 400") || strings.Contains(err.Error(), "secret-key") {
				t.Fatal(err)
			}
			if c.name != "model" && strings.Contains(err.Error(), "Images Edits") {
				t.Fatal("400 incorrectly diagnosed as unsupported model", err)
			}
		})
	}
}
