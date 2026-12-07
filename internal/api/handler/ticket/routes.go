// Package ticket 注册 ffhub-ticket HTTP 路由。
package ticket

import (
	"github.com/gin-gonic/gin"

	"ffhub-ticket/internal/api/httpx"
	"ffhub-ticket/internal/api/middleware"
	"ffhub-ticket/internal/service/studentid"
)

func InitRoutes(api, internal *gin.RouterGroup) {
	user := api.Group("/tickets", middleware.ParseSession())
	user.POST("", httpx.Wrap("工单创建失败", createTicketHandler))
	user.GET("", httpx.Wrap("工单列表获取失败", listMyTicketsHandler))
	user.GET("/:ticketID", httpx.Wrap("工单获取失败", getMyTicketHandler))
	user.GET("/:ticketID/messages", httpx.Wrap("工单消息获取失败", listMyMessagesHandler))
	user.POST("/:ticketID/messages", httpx.Wrap("消息发送失败", createMyMessageHandler))
	user.PATCH("/:ticketID/status", httpx.Wrap("工单状态修改失败", updateMyTicketStatusHandler))

	registerAdmin(api.Group("/admin/tickets", middleware.ParseSession()))
	registerAdmin(internal.Group("/tickets", middleware.ParseSession()))
}

func registerAdmin(admin *gin.RouterGroup) {
	admin.GET("", middleware.RequirePermission(studentid.PermTicketsList), httpx.Wrap("工单列表获取失败", listAllTicketsHandler))
	admin.GET("/:ticketID", middleware.RequireAnyPermission(studentid.PermTicketsRead, studentid.PermTicketsWrite, studentid.PermTicketsLock), httpx.Wrap("工单获取失败", getAnyTicketHandler))
	admin.GET("/:ticketID/messages", middleware.RequireAnyPermission(studentid.PermTicketsRead, studentid.PermTicketsWrite, studentid.PermTicketsLock), httpx.Wrap("工单消息获取失败", listAnyMessagesHandler))
	admin.POST("/:ticketID/messages", middleware.RequirePermission(studentid.PermTicketsWrite), httpx.Wrap("消息发送失败", createAdminMessageHandler))
	admin.PATCH("/:ticketID/status", middleware.RequireAnyPermission(studentid.PermTicketsWrite, studentid.PermTicketsLock), httpx.Wrap("工单状态修改失败", updateAnyTicketStatusHandler))
}
