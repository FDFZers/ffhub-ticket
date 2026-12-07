// Package middleware 提供 Bearer 会话解析与权限门禁。
package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"ffhub-ticket/internal/api/httpx"
	"ffhub-ticket/internal/errs"
	"ffhub-ticket/internal/model"
	"ffhub-ticket/internal/service/studentid"
)

// ParseSession 解析 Authorization: Bearer 中的 user/ticket 令牌，并加载权限与封禁状态。
func ParseSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := bearerToken(c)
		if !ok || raw == "" {
			errs.InvalidTokenError().AppendDetails("未提供令牌").Abort(c)
			return
		}
		token, err := studentid.Verify(c.Request.Context(), raw)
		if err != nil {
			err.Abort(c)
			return
		}

		session := &model.Session{
			UserID:    token.UserID,
			TokenType: token.TokenType,
			RawToken:  raw,
			Banned:    token.Banned,
			IsTicket:  token.TokenType == studentid.TokenTypeTicket,
		}
		if !session.IsTicket {
			permissions, e := studentid.GetPermissions(c.Request.Context(), token)
			if e != nil {
				e.Abort(c)
				return
			}
			banned, e := studentid.GetBanned(c.Request.Context(), token)
			if e != nil {
				e.Abort(c)
				return
			}
			session.Permissions = permissions
			session.Banned = banned
		}

		httpx.SetSession(c, session)
		c.Next()
	}
}

// RequirePermission 要求当前 user 令牌拥有全部指定权限；ticket 令牌或封禁用户直接拒绝。
func RequirePermission(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		session := httpx.GetSession(c)
		if session == nil {
			errs.InvalidTokenError().AppendDetails("未提供令牌").Abort(c)
			return
		}
		if session.IsTicket || session.Banned {
			errs.PermissionDeniedError().AppendDetails("当前账号无权执行该操作").Abort(c)
			return
		}
		for _, permission := range permissions {
			if !session.HasPermission(permission) {
				errs.PermissionDeniedError().AppendDetails("权限不足").Abort(c)
				return
			}
		}
		c.Next()
	}
}

// RequireAnyPermission 要求 user 令牌至少拥有一个指定权限。
func RequireAnyPermission(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		session := httpx.GetSession(c)
		if session == nil {
			errs.InvalidTokenError().AppendDetails("未提供令牌").Abort(c)
			return
		}
		if session.IsTicket || session.Banned {
			errs.PermissionDeniedError().AppendDetails("当前账号无权执行该操作").Abort(c)
			return
		}
		for _, permission := range permissions {
			if session.HasPermission(permission) {
				c.Next()
				return
			}
		}
		errs.PermissionDeniedError().AppendDetails("权限不足").Abort(c)
	}
}

func bearerToken(c *gin.Context) (string, bool) {
	header := c.GetHeader("Authorization")
	token, found := strings.CutPrefix(header, "Bearer ")
	if !found {
		return "", false
	}
	return strings.TrimSpace(token), true
}
