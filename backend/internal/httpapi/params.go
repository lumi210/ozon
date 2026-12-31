package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"ozon-erp/backend/internal/service"
	"ozon-erp/backend/pkg/apperr"
)

type Params map[string]any

func Parse(c *gin.Context) (Params, error) {
	p := Params{}
	for key, values := range c.Request.URL.Query() {
		key = strings.TrimSuffix(key, "[]")
		if len(values) > 1 {
			p[key] = values
		} else if len(values) == 1 {
			p[key] = values[0]
		}
	}
	if c.Request.Method != "GET" && c.Request.Method != "HEAD" {
		if strings.HasPrefix(c.ContentType(), "multipart/") {
			return p, nil
		}
		if c.ContentType() == "application/x-www-form-urlencoded" {
			if err := c.Request.ParseForm(); err != nil {
				return nil, apperr.Bad("表单格式错误")
			}
			for key, values := range c.Request.PostForm {
				key = strings.TrimSuffix(key, "[]")
				if len(values) > 1 {
					p[key] = values
				} else if len(values) == 1 {
					p[key] = values[0]
				}
			}
		} else if c.Request.ContentLength != 0 {
			decoder := json.NewDecoder(c.Request.Body)
			decoder.UseNumber()
			var body map[string]any
			if err := decoder.Decode(&body); err != nil && err != io.EOF {
				return nil, apperr.Bad("JSON 格式错误")
			}
			if body != nil {
				for key, value := range body {
					p[strings.TrimSuffix(key, "[]")] = value
				}
			}
			var tail any
			if err := decoder.Decode(&tail); err != io.EOF {
				return nil, apperr.Bad("只允许一个 JSON 对象")
			}
		}
	}
	for _, param := range c.Params {
		if param.Key != "filepath" {
			p[param.Key] = param.Value
		}
	}
	return p, nil
}
func (p Params) String(key string) string { return service.Str(p[key]) }
func (p Params) Uint(key string) uint64   { return service.Uint(p[key]) }
func (p Params) Int(key string, def int) int {
	if p[key] == nil {
		return def
	}
	n, err := strconv.Atoi(p.String(key))
	if err != nil {
		return def
	}
	return n
}
func (p Params) Float(key string) float64 {
	if p[key] == nil {
		return 0
	}
	f, err := strconv.ParseFloat(p.String(key), 64)
	if err != nil {
		return 0
	}
	return f
}
func (p Params) Strings(key string) []string {
	value := p[key]
	switch v := value.(type) {
	case []string:
		return v
	case []any:
		result := make([]string, 0, len(v))
		for _, x := range v {
			result = append(result, service.Str(x))
		}
		return result
	case string:
		if strings.HasPrefix(v, "[") {
			var list []any
			decoder := json.NewDecoder(strings.NewReader(v))
			decoder.UseNumber()
			if decoder.Decode(&list) == nil {
				return Params{"x": list}.Strings("x")
			}
		}
		if v == "" {
			return nil
		}
		return strings.Split(v, ",")
	}
	return nil
}
func (p Params) IDs(key string) ([]uint64, error) {
	values := p.Strings(key)
	if len(values) == 0 && p[key] != nil {
		values = []string{p.String(key)}
	}
	ids := make([]uint64, 0, len(values))
	for _, value := range values {
		id, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
		if err != nil || id == 0 {
			return nil, apperr.Bad(fmt.Sprintf("%s 必须为正整数数组", key))
		}
		ids = append(ids, id)
	}
	return service.Unique(ids), nil
}
func bodyLimit(c *gin.Context) {
	size := int64(2 << 20)
	if strings.HasPrefix(c.Request.URL.Path, "/api.upload/") || strings.HasSuffix(c.Request.URL.Path, "/import") || strings.HasSuffix(c.Request.URL.Path, "/import_legacy") {
		size = 52 << 20
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, size)
	c.Next()
}
