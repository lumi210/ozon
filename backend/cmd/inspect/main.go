package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gorm.io/gorm"
	"ozon-erp/backend/internal/config"
	"ozon-erp/backend/internal/httpapi"
	"ozon-erp/backend/internal/service"
)

func main() {
	out := flag.String("out", "../docs/backend", "documentation output directory")
	flag.Parse()
	app, err := service.New(config.Config{Env: "local", EncryptionKey: bytes.Repeat([]byte{1}, 32)}, &gorm.DB{})
	if err != nil {
		panic(err)
	}
	server, err := httpapi.New(app)
	if err != nil {
		panic(err)
	}
	if err := os.MkdirAll(*out, 0755); err != nil {
		panic(err)
	}
	sort.Slice(server.Routes, func(i, j int) bool {
		return server.Routes[i].Path+server.Routes[i].Method < server.Routes[j].Path+server.Routes[j].Method
	})
	encoded, _ := json.MarshalIndent(server.OpenAPI(), "", "  ")
	if err := os.WriteFile(filepath.Join(*out, "openapi.json"), encoded, 0644); err != nil {
		panic(err)
	}
	implemented := 0
	var pending []string
	var lines []string
	for _, r := range server.Routes {
		state := "待实现（501）"
		if r.Implemented {
			implemented++
			state = "已接入处理器"
		} else {
			pending = append(pending, r.Method+" "+r.Path)
		}
		lines = append(lines, fmt.Sprintf("| %s | `%s` | %s | %s |", r.Method, r.Path, r.Title, state))
	}
	text := fmt.Sprintf("# 后端接口实现清单\n\n由 `go run ./cmd/inspect` 生成。已接入处理器 %d / %d；该计数代表代码路由覆盖，不代表外部平台联调或生产验收。外部服务未配置返回 503，未实现返回 501，均不伪造成功。\n\n| 方法 | 路径 | 功能 | 状态 |\n|---|---|---|---|\n", implemented, len(server.Routes)) + strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(*out, "接口实现清单.md"), []byte(text), 0644); err != nil {
		panic(err)
	}
	fmt.Printf("Registered handlers: %d / %d\nPending routes:\n%s\n", implemented, len(server.Routes), strings.Join(pending, "\n"))
}
