// Package notify 调用 student-id 的工单通知接口。
package notify

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"ffhub-ticket/internal/platform/cfg"
)

type request struct {
	UserID   int64          `json:"user_id"`
	Channels []string       `json:"channels"`
	Icon     string         `json:"icon"`
	Title    string         `json:"title"`
	Desc     string         `json:"desc"`
	Content  string         `json:"content"`
	Ext      map[string]any `json:"ext"`
}

type Client struct {
	httpClient *http.Client
	baseURL    string
	secret     string
}

var defaultClient *Client

// Init 初始化工单通知客户端；未配置密钥时所有发送静默跳过。
func Init() {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	defaultClient = &Client{
		httpClient: &http.Client{Timeout: 10 * time.Second, Transport: transport},
		baseURL:    strings.TrimRight(cfg.C.StudentIDAPIBaseURL, "/"),
		secret:     strings.TrimSpace(cfg.C.TicketServiceSecret),
	}
}

// SendReplyAsync 通知工单创建者收到管理员回复。
func SendReplyAsync(ctx context.Context, userID, ticketID int64) {
	sendAsync(ctx, request{
		UserID:   userID,
		Channels: []string{"inapp", "instant"},
		Icon:     "ticket",
		Title:    "工单有新回复",
		Desc:     "你的工单收到新回复",
		Content:  fmt.Sprintf("你的工单 #%d 收到新回复。", ticketID),
		Ext:      map[string]any{"ticket_id": ticketID},
	})
}

// SendStatusAsync 通知工单创建者状态变化。
func SendStatusAsync(ctx context.Context, userID, ticketID int64, title, desc, content string) {
	sendAsync(ctx, request{
		UserID:   userID,
		Channels: []string{"inapp", "instant"},
		Icon:     "ticket",
		Title:    title,
		Desc:     desc,
		Content:  content,
		Ext:      map[string]any{"ticket_id": ticketID},
	})
}

func sendAsync(ctx context.Context, req request) {
	if defaultClient == nil || defaultClient.secret == "" || req.UserID <= 0 {
		return
	}
	ctx = context.WithoutCancel(ctx)
	go func() {
		if err := defaultClient.send(ctx, req); err != nil {
			slog.Warn("Failed to send ticket notification", "user_id", req.UserID, "error", err)
		}
	}()
}

func (c *Client) send(ctx context.Context, req request) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	url := c.baseURL + "/api/internal/notifications/ticket"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Ticket-Service-Secret", c.secret)

	res, err := c.httpClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("student-id returned %d", res.StatusCode)
	}
	return nil
}
