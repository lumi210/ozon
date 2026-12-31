package admin

import (
	"embed"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed webdist
var consoleFiles embed.FS

func (s *Server) registerConsole() {
	page := func(c *gin.Context) {
		data, err := consoleFiles.ReadFile("webdist/index.html")
		if err != nil {
			fail(c, 503, "管理页面尚未构建")
			return
		}
		c.Data(200, "text/html; charset=utf-8", data)
	}
	s.Router.GET("/", page)
	s.Router.GET("/login", page)
	s.Router.GET("/setup", page)
	s.Router.GET("/admin", page)
	s.Router.GET("/distributor", page)
	s.Router.GET("/distributor/*path", page)
	s.Router.GET("/admin/*path", page)
	files, _ := fs.Sub(consoleFiles, "webdist")
	s.Router.GET("/assets/*filepath", gin.WrapH(http.FileServer(http.FS(files))))
	s.Router.GET("/admin.api.setup/status", s.setupStatus)
	s.Router.POST("/admin.api.setup/create", s.setupCreate)
}

func (s *Server) setupAllowed(c *gin.Context) bool {
	ip := net.ParseIP(c.ClientIP())
	return s.App.Config.Env == "local" && ip != nil && ip.IsLoopback()
}
func (s *Server) setupStatus(c *gin.Context) {
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	var count int64
	if err := s.DB.Model(&User{}).Count(&count).Error; err != nil {
		fail(c, 500, "初始化状态查询失败")
		return
	}
	enabled := count == 0 && s.setupAllowed(c)
	if !enabled {
		ok(c, gin.H{"enabled": false})
		return
	}
	ok(c, gin.H{"enabled": true})
}
func (s *Server) setupCreate(c *gin.Context) {
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	var count int64
	if err := s.DB.Model(&User{}).Count(&count).Error; err != nil {
		fail(c, 500, "初始化状态查询失败")
		return
	}
	if count != 0 || !s.setupAllowed(c) {
		fail(c, 403, "初始化已关闭，请使用管理员登录")
		return
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if c.ShouldBindJSON(&in) != nil || len(strings.TrimSpace(in.Username)) == 0 || len(in.Username) > 64 {
		fail(c, 400, "管理员信息无效")
		return
	}
	user, _, err := CreateUser(s.App, s.DB, strings.TrimSpace(in.Username), in.Password, "")
	if err != nil {
		fail(c, 400, fmt.Sprintf("创建失败：%v", err))
		return
	}
	ok(c, user)
}
