// Package studentid 校验 student-id 签发的 user/ticket JWT，并解析权限、封禁与用户资料。
// JWT 直接使用共享目录中的公钥本地验签，不依赖 JWKS 接口。
package studentid

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"ffhub-ticket/internal/errs"
	"ffhub-ticket/internal/platform/cfg"
	cryptosvc "ffhub-ticket/internal/platform/crypto"
	"ffhub-ticket/internal/platform/db"
)

const maxResponseBytes = 1 << 20

// Token 是本地验签后的身份。
type Token struct {
	UserID    int64
	TokenType string
	Banned    bool
	ExpiresAt time.Time
	ID        string
	Raw       string
}

// Client 调用 student-id 的 claims/ban/profile 接口，并缓存结果。
type Client struct {
	httpClient *http.Client
	cfg        cfg.Config
}

var defaultClient *Client

// Init 使用全局配置初始化客户端；不发起网络请求。
func Init() {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// student-id 是内部服务，绕过系统代理。
	transport.Proxy = nil
	defaultClient = &Client{
		httpClient: &http.Client{Timeout: cfg.C.StudentIDTimeout, Transport: transport},
		cfg:        *cfg.C,
	}
}

// Verify 校验 RS512 签名、issuer、有效期与 token_type。
func Verify(ctx context.Context, raw string) (*Token, *errs.Error) {
	if defaultClient == nil {
		return nil, errs.ServiceUnavailableError().AppendDetails("student-id 客户端未初始化").Seal()
	}
	return defaultClient.Verify(ctx, raw)
}

// GetPermissions 解析 user 令牌拥有的权限串；ticket 令牌返回空。
func GetPermissions(ctx context.Context, token *Token) ([]string, *errs.Error) {
	if defaultClient == nil {
		return nil, errs.ServiceUnavailableError().AppendDetails("student-id 客户端未初始化").Seal()
	}
	return defaultClient.GetPermissions(ctx, token)
}

// GetBanned 查询 user 令牌对应用户当前是否被封禁；ticket 令牌直接返回 claim。
func GetBanned(ctx context.Context, token *Token) (bool, *errs.Error) {
	if defaultClient == nil {
		return false, errs.ServiceUnavailableError().AppendDetails("student-id 客户端未初始化").Seal()
	}
	return defaultClient.GetBanned(ctx, token)
}

// Verify 使用共享目录中的公钥本地验签。
func (c *Client) Verify(ctx context.Context, raw string) (*Token, *errs.Error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errs.InvalidTokenError().AppendDetails("未提供令牌").Seal()
	}

	claims, err := cryptosvc.ParseJWT(raw)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, errs.TokenExpiredError().AppendDetails("student-id 令牌已过期").Seal()
		}
		return nil, errs.InvalidTokenError().AppendDetails("student-id 令牌无效").Seal()
	}
	if claims.UserID <= 0 {
		return nil, errs.InvalidTokenError().AppendDetails("student-id 令牌缺少用户信息").Seal()
	}
	if claims.TokenType != TokenTypeUser && claims.TokenType != TokenTypeTicket {
		return nil, errs.InvalidTokenError().AppendDetails("student-id 令牌类型错误").Seal()
	}

	result := &Token{
		UserID:    claims.UserID,
		TokenType: claims.TokenType,
		Banned:    claims.Banned,
		ID:        claims.ID,
		Raw:       raw,
	}
	if claims.ExpiresAt != nil {
		result.ExpiresAt = claims.ExpiresAt.Time
	}
	return result, nil
}

// GetPermissions 读取 /auth/claims，按令牌哈希缓存。
func (c *Client) GetPermissions(ctx context.Context, token *Token) ([]string, *errs.Error) {
	if token.TokenType != TokenTypeUser {
		return []string{}, nil
	}
	key := claimsCacheKey(token.Raw)
	if cached, found, e := db.GetRedisFound[[]string](ctx, key); e != nil {
		slog.Warn("Failed to read claims cache", "error", e)
	} else if found {
		if cached == nil {
			return []string{}, nil
		}
		return *cached, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.StudentIDClaimsURL, nil)
	if err != nil {
		return nil, errs.CreateAndLogInternalError(err, "Failed to create claims request").AppendDetails("student-id 权限获取失败").Seal()
	}
	req.Header.Set("Authorization", "Bearer "+token.Raw)
	req.Header.Set("Accept", "application/json")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, errs.ServiceUnavailableError().AppendDetails("student-id 服务不可用").Seal()
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return nil, errs.CreateAndLogInternalError(err, "Failed to read claims response").AppendDetails("student-id 权限获取失败").Seal()
	}
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return nil, errs.InvalidTokenError().AppendDetails("student-id 令牌无效").Seal()
	}
	if res.StatusCode != http.StatusOK {
		return nil, errs.ServiceUnavailableError().AppendDetails("student-id 权限获取失败").Seal()
	}
	var response struct {
		Permissions []string `json:"permissions"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, errs.CreateAndLogInternalError(err, "Failed to parse claims response").AppendDetails("student-id 权限解析失败").Seal()
	}
	if response.Permissions == nil {
		response.Permissions = []string{}
	}
	_ = db.SetRedis(ctx, key, response.Permissions, cacheTTL(c.cfg.StudentIDClaimsTTL, token.ExpiresAt))
	return response.Permissions, nil
}

// GetBanned 查询 /user/ban；ticket 令牌用 claim。
func (c *Client) GetBanned(ctx context.Context, token *Token) (bool, *errs.Error) {
	if token.TokenType == TokenTypeTicket {
		return token.Banned, nil
	}
	key := banCacheKey(token.UserID)
	if cached, found, e := db.GetRedisFound[bool](ctx, key); e != nil {
		slog.Warn("Failed to read ban cache", "error", e)
	} else if found {
		if cached == nil {
			return false, nil
		}
		return *cached, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.cfg.StudentIDAPIBaseURL, "/")+"/api/v1/user/ban", nil)
	if err != nil {
		return false, errs.CreateAndLogInternalError(err, "Failed to create ban request").AppendDetails("封禁信息获取失败").Seal()
	}
	req.Header.Set("Authorization", "Bearer "+token.Raw)
	req.Header.Set("Accept", "application/json")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return false, errs.ServiceUnavailableError().AppendDetails("student-id 服务不可用").Seal()
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return false, errs.CreateAndLogInternalError(err, "Failed to read ban response").AppendDetails("封禁信息获取失败").Seal()
	}
	// 无法确认封禁状态时不能按未封禁放行，否则被封禁账号可绕过申诉限制。
	if res.StatusCode == http.StatusForbidden {
		slog.Warn("No permission to query ban status", "user_id", token.UserID)
		return false, errs.PermissionDeniedError().AppendDetails("无法确认账号封禁状态").Seal()
	}
	if res.StatusCode != http.StatusOK {
		return false, errs.ServiceUnavailableError().AppendDetails("student-id 封禁信息获取失败").Seal()
	}
	var response struct {
		Banned bool `json:"banned"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return false, errs.CreateAndLogInternalError(err, "Failed to parse ban response").AppendDetails("封禁信息解析失败").Seal()
	}
	_ = db.SetRedis(ctx, key, response.Banned, time.Minute)
	return response.Banned, nil
}

func cacheTTL(base time.Duration, expiresAt time.Time) time.Duration {
	if expiresAt.IsZero() {
		return base
	}
	remaining := time.Until(expiresAt) - 5*time.Second
	if remaining <= 0 {
		return time.Second
	}
	if remaining < base {
		return remaining
	}
	return base
}

func claimsCacheKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return "ticket:studentid_cache:claims:" + hex.EncodeToString(sum[:])
}

func banCacheKey(userID int64) string {
	return fmt.Sprintf("ticket:studentid_cache:ban:%d", userID)
}

func profileCacheKey(userID int64) string {
	return fmt.Sprintf("ticket:studentid_cache:profile:%d", userID)
}
