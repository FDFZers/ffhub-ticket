// Package permsync 用工单应用密钥同步 student-id 中的权限定义。
package permsync

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"ffhub-ticket/internal/platform/cfg"
)

const namespace = "ffhub_ticket"

type permissionDef struct {
	Permission  string `json:"permission"`
	Description string `json:"description"`
	Requestable bool   `json:"requestable"`
}

type syncRequest struct {
	Permissions []permissionDef `json:"permissions"`
}

var definitions = []permissionDef{
	{Permission: "ffhub_ticket:ticket.read", Description: "查看自己的工单"},
	{Permission: "ffhub_ticket:ticket.write", Description: "创建、回复、关闭或重开自己的工单"},
	{Permission: "ffhub_ticket:tickets.list", Description: "查看全部工单列表"},
	{Permission: "ffhub_ticket:tickets.read", Description: "查看任意工单"},
	{Permission: "ffhub_ticket:tickets.write", Description: "回复、关闭或重开任意工单"},
	{Permission: "ffhub_ticket:tickets.lock", Description: "锁定或解锁工单"},
}

var httpClient = func() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &http.Client{Timeout: 10 * time.Second, Transport: transport}
}()

// Sync 把工单应用的权限定义全量同步到 student-id。密钥只用于 Basic 认证，不换取 OAuth 令牌。
func Sync(ctx context.Context) error {
	body, err := json.Marshal(syncRequest{Permissions: definitions})
	if err != nil {
		return fmt.Errorf("marshal permission defs: %w", err)
	}
	url := strings.TrimRight(cfg.C.StudentIDAPIBaseURL, "/") + "/api/v1/app/permissions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create permission sync request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(namespace, cfg.C.StudentIDAppSecret)

	res, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("sync permission defs: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return fmt.Errorf("sync permission defs: student-id returned %d: %s", res.StatusCode, strings.TrimSpace(string(raw)))
	}
	return syncRoleGrants(ctx)
}

type roleGrant struct {
	App         string   `json:"app"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

type roleGrantsRequest struct {
	Grants []roleGrant `json:"grants"`
}

func syncRoleGrants(ctx context.Context) error {
	body, err := json.Marshal(roleGrantsRequest{Grants: []roleGrant{
		{App: "student_id", Role: "user", Permissions: []string{namespace + ":ticket.**"}},
		{App: "student_id", Role: "admin", Permissions: []string{namespace + ":**"}},
	}})
	if err != nil {
		return fmt.Errorf("marshal role grants: %w", err)
	}
	url := strings.TrimRight(cfg.C.StudentIDAPIBaseURL, "/") + "/api/v1/app/permissions/grants"
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create role grant request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(namespace, cfg.C.StudentIDAppSecret)

	res, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("sync role grants: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return fmt.Errorf("sync role grants: student-id returned %d: %s", res.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}
