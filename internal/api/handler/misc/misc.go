// Package misc 注册服务入口与版本信息。
package misc

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"ffhub-ticket/internal/platform/cfg"
)

func InitRoutes(api, internal *gin.RouterGroup) {
	api.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "欢迎来到 FFHub 工单，你遇到了什么问题捏？"})
	})

	internal.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "你来这里做什么？！"})
	})

	api.GET("/version", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"commit":     cfg.Commit,
			"build_time": cfg.BuildTime,
			"is_prod":    cfg.IsProd,
		})
	})
}
