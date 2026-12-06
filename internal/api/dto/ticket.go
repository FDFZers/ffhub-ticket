// Package dto 构造 ffhub-ticket 的 JSON 视图。
package dto

import (
	"time"

	"github.com/gin-gonic/gin"

	"ffhub-ticket/internal/authz"
	"ffhub-ticket/internal/model"
)

type userRef struct {
	ID     int64 `json:"id"`
	IsSelf bool  `json:"is_self"`
}

type authorView struct {
	ID     int64            `json:"id"`
	Type   model.AuthorType `json:"type"`
	IsSelf bool             `json:"is_self"`
}

type eventView struct {
	ID        int64           `json:"id"`
	Type      model.EventType `json:"event_type"`
	ActorID   int64           `json:"actor_user_id"`
	IsSelf    bool            `json:"is_self"`
	CreatedAt time.Time       `json:"created_at"`
}

type viewerView struct {
	IsAdmin   bool `json:"is_admin"`
	CanReply  bool `json:"can_reply"`
	CanClose  bool `json:"can_close"`
	CanReopen bool `json:"can_reopen"`
	CanLock   bool `json:"can_lock"`
}

func TicketJSON(session *model.Session, t *model.Ticket) gin.H {
	isSelf := func(userID int64) bool { return session != nil && session.UserID == userID }
	creator := userRef{ID: t.CreatorUserID, IsSelf: isSelf(t.CreatorUserID)}
	var closedBy *userRef
	if t.ClosedByUserID.Valid {
		closedBy = &userRef{ID: t.ClosedByUserID.Int64, IsSelf: isSelf(t.ClosedByUserID.Int64)}
	}
	var lockedBy *userRef
	if t.LockedByUserID.Valid {
		lockedBy = &userRef{ID: t.LockedByUserID.Int64, IsSelf: isSelf(t.LockedByUserID.Int64)}
	}
	return gin.H{
		"id":               t.ID,
		"type":             t.Type,
		"status":           t.Status,
		"locked":           t.Locked,
		"title":            t.Title,
		"creator":          creator,
		"message_count":    t.MessageCount,
		"created_at":       t.CreatedAt,
		"updated_at":       t.UpdatedAt,
		"last_activity_at": t.LastActivityAt,
		"closed_at":        t.ClosedAt,
		"closed_by":        closedBy,
		"locked_at":        t.LockedAt,
		"locked_by":        lockedBy,
		"viewer": viewerView{
			IsAdmin:   authz.IsAdmin(session),
			CanReply:  authz.CanReply(session, t),
			CanClose:  authz.CanClose(session, t),
			CanReopen: t.Status == model.TicketStatusClosed && authz.CanClose(session, t),
			CanLock:   authz.CanLock(session),
		},
	}
}

func MessageJSON(session *model.Session, message *model.Message) gin.H {
	return gin.H{
		"id":         message.ID,
		"author":     authorView{ID: message.AuthorUserID, Type: message.AuthorType, IsSelf: session != nil && session.UserID == message.AuthorUserID},
		"body":       message.Body,
		"created_at": message.CreatedAt,
	}
}

func MessagesJSON(session *model.Session, messages []*model.Message) []gin.H {
	out := make([]gin.H, 0, len(messages))
	for _, message := range messages {
		out = append(out, MessageJSON(session, message))
	}
	return out
}

func EventsJSON(events []*model.Event, session *model.Session) []eventView {
	out := make([]eventView, 0, len(events))
	for _, event := range events {
		out = append(out, eventView{
			ID: event.ID, Type: event.EventType, ActorID: event.ActorUserID,
			IsSelf: session != nil && session.UserID == event.ActorUserID, CreatedAt: event.CreatedAt,
		})
	}
	return out
}
