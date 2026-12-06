//go:generate go tool go-enum --names --values --marshal --sql
package model

import (
	"time"

	"github.com/guregu/null/v6"
)

// TicketType 工单类型。
// ENUM(OAuthAppCreation = oauth_app_creation, Feedback = feedback, FeatureRequest = feature_request, ReportUser = report_user, ReportFile = report_file, ReportContent = report_content, ReportComment = report_comment, Appeal = appeal, Other = other)
type TicketType string

func (t TicketType) IsReport() bool {
	return t == TicketTypeReportUser || t == TicketTypeReportFile ||
		t == TicketTypeReportContent || t == TicketTypeReportComment
}

// TicketStatus 工单状态。
// ENUM(Open = open, Closed = closed)
type TicketStatus string

// AuthorType 消息作者类型。
// ENUM(User = user, Admin = admin, System = system)
type AuthorType string

// EventType 工单状态事件类型。
// ENUM(Opened = opened, Closed = closed, Reopened = reopened, Locked = locked, Unlocked = unlocked)
type EventType string

type Ticket struct {
	ID     int64        `json:"id"`
	Type   TicketType   `json:"type"`
	Status TicketStatus `json:"status"`
	Locked bool         `json:"locked"`

	CreatorUserID int64 `json:"creator_user_id"`

	Title string `json:"title"`

	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	LastActivityAt time.Time `json:"last_activity_at"`

	ClosedAt       null.Time  `json:"closed_at"`
	ClosedByUserID null.Int64 `json:"closed_by_user_id"`

	LockedAt       null.Time  `json:"locked_at"`
	LockedByUserID null.Int64 `json:"locked_by_user_id"`

	MessageCount int64 `json:"message_count"`
}

// Message 工单消息；前端按 is_self 与 author_type 显示“自己/管理员”。
type Message struct {
	ID           int64      `json:"id"`
	TicketID     int64      `json:"ticket_id"`
	AuthorUserID int64      `json:"author_user_id"`
	AuthorType   AuthorType `json:"author_type"`
	Body         string     `json:"body"`
	CreatedAt    time.Time  `json:"created_at"`
}

type Event struct {
	ID          int64     `json:"id"`
	TicketID    int64     `json:"ticket_id"`
	EventType   EventType `json:"event_type"`
	ActorUserID int64     `json:"actor_user_id"`
	CreatedAt   time.Time `json:"created_at"`
}

type Session struct {
	UserID      int64
	TokenType   string // user / ticket
	RawToken    string
	Banned      bool
	Permissions []string
	IsTicket    bool
}

// HasPermission 判断 user 令牌是否拥有权限；ticket 令牌永远返回 false。
func (s *Session) HasPermission(permission string) bool {
	if s == nil || s.IsTicket {
		return false
	}
	for _, p := range s.Permissions {
		if p == permission {
			return true
		}
	}
	return false
}

func (s *Session) HasAnyPermission(permissions ...string) bool {
	for _, p := range permissions {
		if s.HasPermission(p) {
			return true
		}
	}
	return false
}

type TicketFilter struct {
	CreatorUserID int64
	Types         []TicketType
	Status        TicketStatus
	Locked        *bool
	Query         string
	Limit         int32
	Offset        int32
}
