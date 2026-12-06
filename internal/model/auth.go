package model

import "github.com/golang-jwt/jwt/v5"

// student-id 令牌类型。
const (
	TokenTypeUser   = "user"
	TokenTypeTicket = "ticket"
)

// TokenClaims 是 ffhub-ticket 关心的 student-id JWT 自定义声明。
type TokenClaims struct {
	UserID      int64   `json:"user_id"`
	TokenType   string  `json:"token_type"`
	Permissions []int64 `json:"permissions,omitempty"`
	Banned      bool    `json:"banned,omitempty"`
}

// RegisteredTokenClaims 是标准声明与 TokenClaims 的组合，用于本地验签。
type RegisteredTokenClaims struct {
	TokenClaims
	jwt.RegisteredClaims
}
