// Package router 装配 ffhub-ticket 的 HTTP 路由与 CORS。
package router

import (
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"ffhub-ticket/internal/api/handler/healthcheck"
	"ffhub-ticket/internal/api/handler/misc"
	tickethandler "ffhub-ticket/internal/api/handler/ticket"
	"ffhub-ticket/internal/api/middleware"
	"ffhub-ticket/internal/errs"
	"ffhub-ticket/internal/platform/cfg"
)

// InitRouter 注册全部路由。
func InitRouter(r *gin.Engine) {
	r.Use(middleware.DefaultLimitSize())
	r.Use(cors.New(cors.Config{
		AllowOriginFunc: func(origin string) bool {
			if origin == "https://fdfz.top" {
				return true
			}
			if !cfg.IsProd && (strings.HasPrefix(origin, "http://localhost:") ||
				origin == "http://localhost" ||
				strings.HasPrefix(origin, "http://127.0.0.1:") ||
				origin == "http://127.0.0.1") {
				return true
			}
			return strings.HasPrefix(origin, "https://") && strings.HasSuffix(origin, ".fdfz.top")
		},
		AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Origin", "Content-Length", "Content-Type", "Authorization"},
		MaxAge:       12 * time.Hour,
	}))
	r.Use(func(c *gin.Context) {
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	api := r.Group("/api/v1")
	internal := r.Group("/api/internal")
	misc.InitRoutes(api, internal)
	tickethandler.InitRoutes(api, internal)

	r.NoRoute(func(c *gin.Context) {
		c.JSON(404, errs.ErrorInfo{Error: "not_found"})
	})
}

// InitHealthCheckRouter 注册健康检查路由，供独立探针端口使用。
func InitHealthCheckRouter(r *gin.Engine) {
	healthcheck.RegisterHealthCheckRoutes(r)
}
