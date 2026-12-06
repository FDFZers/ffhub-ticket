package ticket

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"ffhub-ticket/internal/authz"
	"ffhub-ticket/internal/errs"
	"ffhub-ticket/internal/model"
	"ffhub-ticket/internal/platform/db"
)

// CreateMessage 在事务中写入消息并刷新工单活动时间；asAdmin 决定作者类型和权限。
func CreateMessage(ctx context.Context, session *model.Session, ticketID int64, body string, asAdmin bool) (*model.Message, *errs.Error) {
	tx, e := db.R.Pool.Begin(ctx)
	if e != nil {
		return nil, errs.CreateAndLogInternalError(e, "Failed to begin message transaction").AppendDetails("消息发送失败")
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		creatorID int64
		typ       string
		locked    bool
	)
	err := tx.QueryRow(ctx, `
SELECT creator_user_id, type::text, locked FROM tickets WHERE id = $1 FOR UPDATE`, ticketID).
		Scan(&creatorID, &typ, &locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errs.NotFoundError().AppendDetails("工单不存在").Seal()
	}
	if err != nil {
		return nil, errs.CreatePGError(err, "工单", "Failed to lock ticket").AppendDetails("消息发送失败")
	}

	light := &model.Ticket{ID: ticketID, CreatorUserID: creatorID, Type: model.TicketType(typ), Locked: locked}
	if !canReply(session, light, asAdmin) {
		return nil, errs.PermissionDeniedError().AppendDetails("当前状态不允许回复").Seal()
	}
	authorType := model.AuthorTypeUser
	if asAdmin {
		authorType = model.AuthorTypeAdmin
	}
	message := &model.Message{
		TicketID:     ticketID,
		AuthorUserID: session.UserID,
		AuthorType:   authorType,
		Body:         body,
	}
	err = tx.QueryRow(ctx, `
INSERT INTO ticket_messages (ticket_id, author_user_id, author_type, body)
VALUES ($1, $2, $3::ticket_author_type, $4)
RETURNING id, created_at`,
		ticketID, session.UserID, string(authorType), body,
	).Scan(&message.ID, &message.CreatedAt)
	if err != nil {
		return nil, errs.CreatePGError(err, "工单消息", "Failed to insert message").AppendDetails("消息发送失败")
	}

	if err := touchTicket(ctx, tx, ticketID); err != nil {
		return nil, errs.CreatePGError(err, "工单", "Failed to touch ticket").AppendDetails("消息发送失败")
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, errs.CreateAndLogInternalError(err, "Failed to commit message transaction").AppendDetails("消息发送失败")
	}
	return message, nil
}

// ListMessages 分页查询消息；afterID > 0 时只取更新的消息。
func ListMessages(ctx context.Context, ticketID, afterID int64, limit, offset int32) ([]*model.Message, int64, *errs.Error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}

	var count int64
	if err := db.R.QueryRow(ctx, `SELECT count(*) FROM ticket_messages WHERE ticket_id = $1`, ticketID).Scan(&count); err != nil {
		return nil, 0, errs.CreatePGError(err, "工单消息", "Failed to count messages").AppendDetails("消息总数获取失败")
	}

	query := `SELECT id, ticket_id, author_user_id, author_type::text, body, created_at
FROM ticket_messages WHERE ticket_id = $1`
	args := []any{ticketID}
	if afterID > 0 {
		query += ` AND id > $2 ORDER BY id LIMIT $3`
		args = append(args, afterID, limit)
	} else {
		query += ` ORDER BY id LIMIT $2 OFFSET $3`
		args = append(args, limit, offset)
	}
	rows, err := db.R.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, errs.CreatePGError(err, "工单消息", "Failed to list messages").AppendDetails("消息列表获取失败")
	}
	defer rows.Close()

	messages := make([]*model.Message, 0, limit)
	for rows.Next() {
		var m model.Message
		var typ string
		if err := rows.Scan(&m.ID, &m.TicketID, &m.AuthorUserID, &typ, &m.Body, &m.CreatedAt); err != nil {
			return nil, 0, errs.CreatePGError(err, "工单消息", "Failed to scan message").AppendDetails("消息解析失败")
		}
		m.AuthorType = model.AuthorType(typ)
		messages = append(messages, &m)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, errs.CreatePGError(err, "工单消息", "Failed to iterate messages").AppendDetails("消息列表读取失败")
	}
	return messages, count, nil
}

func canReply(session *model.Session, ticket *model.Ticket, asAdmin bool) bool {
	if asAdmin {
		return authz.CanWriteAny(session)
	}
	return authz.CanReply(session, ticket)
}
