// Package ticket 实现工单、消息、状态机与独立查询。
package ticket

import (
	"context"
	"errors"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	"ffhub-ticket/internal/authz"
	"ffhub-ticket/internal/errs"
	"ffhub-ticket/internal/model"
	"ffhub-ticket/internal/platform/db"
)

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

const ticketSelectColumns = `
t.id, t.type::text, t.status::text, t.locked,
t.creator_user_id,
t.title,
t.created_at, t.updated_at, t.last_activity_at,
t.closed_at, t.closed_by_user_id,
t.locked_at, t.locked_by_user_id,
(SELECT count(*) FROM ticket_messages m WHERE m.ticket_id = t.id) AS message_count`

const ticketFrom = ` tickets t `

func scanTicket(row pgx.Row) (*model.Ticket, error) {
	var t model.Ticket
	var typ, status string
	err := row.Scan(
		&t.ID, &typ, &status, &t.Locked,
		&t.CreatorUserID,
		&t.Title,
		&t.CreatedAt, &t.UpdatedAt, &t.LastActivityAt,
		&t.ClosedAt, &t.ClosedByUserID,
		&t.LockedAt, &t.LockedByUserID,
		&t.MessageCount,
	)
	if err != nil {
		return nil, err
	}
	t.Type = model.TicketType(typ)
	t.Status = model.TicketStatus(status)
	return &t, nil
}

// Create 在事务中创建工单、首条消息与 opened 事件。
func Create(ctx context.Context, session *model.Session, in *PreparedCreate) (*model.Ticket, *model.Message, *errs.Error) {
	tx, e := db.R.Pool.Begin(ctx)
	if e != nil {
		return nil, nil, errs.CreateAndLogInternalError(e, "Failed to begin ticket transaction").AppendDetails("工单创建失败")
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		ticketID int64
		now      time.Time
	)
	err := tx.QueryRow(ctx, `
INSERT INTO tickets (type, status, locked, creator_user_id, title)
VALUES ($1::ticket_type, 'open', false, $2, $3)
RETURNING id, created_at, updated_at, last_activity_at`,
		string(in.Type), session.UserID, in.Title,
	).Scan(&ticketID, &now, &now, &now)
	if err != nil {
		return nil, nil, errs.CreatePGError(err, "工单", "Failed to insert ticket").AppendDetails("工单创建失败")
	}

	message := &model.Message{
		TicketID:     ticketID,
		AuthorUserID: session.UserID,
		AuthorType:   model.AuthorTypeUser,
		Body:         in.Body,
	}
	err = tx.QueryRow(ctx, `
INSERT INTO ticket_messages (ticket_id, author_user_id, author_type, body)
VALUES ($1, $2, $3::ticket_author_type, $4)
RETURNING id, created_at`,
		ticketID, session.UserID, string(model.AuthorTypeUser), in.Body,
	).Scan(&message.ID, &message.CreatedAt)
	if err != nil {
		return nil, nil, errs.CreatePGError(err, "工单消息", "Failed to insert ticket message").AppendDetails("工单消息创建失败")
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO ticket_events (ticket_id, event_type, actor_user_id)
VALUES ($1, 'opened', $2)`, ticketID, session.UserID); err != nil {
		return nil, nil, errs.CreatePGError(err, "工单事件", "Failed to insert ticket event").AppendDetails("工单事件写入失败")
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, errs.CreateAndLogInternalError(err, "Failed to commit ticket transaction").AppendDetails("工单创建失败")
	}

	ticket := &model.Ticket{
		ID:             ticketID,
		Type:           in.Type,
		Status:         model.TicketStatusOpen,
		CreatorUserID:  session.UserID,
		Title:          in.Title,
		CreatedAt:      now,
		UpdatedAt:      now,
		LastActivityAt: now,
		MessageCount:   1,
	}
	return ticket, message, nil
}

// Get 按 ID 查询工单；不存在返回 (nil,nil)。
func Get(ctx context.Context, id int64) (*model.Ticket, *errs.Error) {
	t, err := scanTicket(db.R.QueryRow(ctx, `SELECT`+ticketSelectColumns+` FROM`+ticketFrom+`WHERE t.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, errs.CreatePGError(err, "工单", "Failed to get ticket").AppendDetails("工单获取失败")
	}
	return t, nil
}

func List(ctx context.Context, session *model.Session, filter *model.TicketFilter) ([]*model.Ticket, int64, *errs.Error) {
	if filter == nil {
		filter = &model.TicketFilter{}
	}
	if session.Banned || session.IsTicket {
		filter.CreatorUserID = session.UserID
		if session.Banned {
			filter.Types = []model.TicketType{model.TicketTypeAppeal}
		}
	}
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 500 {
		filter.Limit = 500
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	where := buildWhere(filter)
	countSQL, countArgs, e := psql.Select("COUNT(*)").From("tickets t").Where(where).ToSql()
	if e != nil {
		return nil, 0, errs.CreateAndLogInternalError(e, "Failed to build ticket count query").AppendDetails("工单查询构建失败")
	}
	var count int64
	if err := db.R.QueryRow(ctx, countSQL, countArgs...).Scan(&count); err != nil {
		return nil, 0, errs.CreatePGError(err, "工单", "Failed to count tickets").AppendDetails("工单总数获取失败")
	}

	dataSQL, dataArgs, e := psql.Select(ticketSelectColumns).
		From("tickets t").
		Where(where).
		OrderBy("t.last_activity_at DESC", "t.id DESC").
		Limit(uint64(filter.Limit)).
		Offset(uint64(filter.Offset)).
		ToSql()
	if e != nil {
		return nil, 0, errs.CreateAndLogInternalError(e, "Failed to build ticket query").AppendDetails("工单查询构建失败")
	}

	rows, err := db.R.Query(ctx, dataSQL, dataArgs...)
	if err != nil {
		return nil, 0, errs.CreatePGError(err, "工单", "Failed to list tickets").AppendDetails("工单列表获取失败")
	}
	defer rows.Close()
	tickets := make([]*model.Ticket, 0, filter.Limit)
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, 0, errs.CreatePGError(err, "工单", "Failed to scan ticket").AppendDetails("工单解析失败")
		}
		tickets = append(tickets, t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, errs.CreatePGError(err, "工单", "Failed to iterate tickets").AppendDetails("工单列表读取失败")
	}
	return tickets, count, nil
}

func buildWhere(filter *model.TicketFilter) sq.Sqlizer {
	conditions := make([]sq.Sqlizer, 0, 6)
	if filter.CreatorUserID > 0 {
		conditions = append(conditions, sq.Eq{"t.creator_user_id": filter.CreatorUserID})
	}
	if filter.Status != "" {
		conditions = append(conditions, sq.Expr("t.status::text = ?", string(filter.Status)))
	}
	if len(filter.Types) > 0 {
		values := make([]string, 0, len(filter.Types))
		for _, typ := range filter.Types {
			values = append(values, string(typ))
		}
		conditions = append(conditions, sq.Expr("t.type::text = ANY(?::text[])", values))
	}
	if filter.Locked != nil {
		conditions = append(conditions, sq.Eq{"t.locked": *filter.Locked})
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		conditions = append(conditions, sq.Expr("strpos(lower(t.title), lower(?)) > 0", q))
	}
	if len(conditions) == 0 {
		return sq.Expr("1=1")
	}
	return sq.And(conditions)
}

func touchTicket(ctx context.Context, tx pgx.Tx, ticketID int64) error {
	_, err := tx.Exec(ctx, `UPDATE tickets SET last_activity_at = now(), updated_at = now() WHERE id = $1`, ticketID)
	return err
}

// SetClosed 关闭或重开；asAdmin 为 true 时要求 tickets.write。
func SetClosed(ctx context.Context, session *model.Session, ticketID int64, closed, asAdmin bool) (*model.Ticket, *errs.Error) {
	tx, e := db.R.Pool.Begin(ctx)
	if e != nil {
		return nil, errs.CreateAndLogInternalError(e, "Failed to begin status transaction").AppendDetails("工单状态修改失败")
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		creatorID int64
		typ       string
		status    string
		locked    bool
	)
	err := tx.QueryRow(ctx, `SELECT creator_user_id, type::text, status::text, locked FROM tickets WHERE id = $1 FOR UPDATE`, ticketID).
		Scan(&creatorID, &typ, &status, &locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errs.NotFoundError().AppendDetails("工单不存在").Seal()
	}
	if err != nil {
		return nil, errs.CreatePGError(err, "工单", "Failed to lock ticket").AppendDetails("工单状态修改失败")
	}
	ticket := &model.Ticket{ID: ticketID, CreatorUserID: creatorID, Type: model.TicketType(typ), Locked: locked}
	if !canModifyStatus(session, ticket, asAdmin) {
		return nil, errs.PermissionDeniedError().AppendDetails("权限不足").Seal()
	}
	if locked && !authz.CanWriteAny(session) {
		return nil, errs.IllegalStateError().AppendDetails("工单已锁定，只有管理员可以操作").Seal()
	}

	target := model.TicketStatusOpen
	event := model.EventTypeReopened
	if closed {
		target = model.TicketStatusClosed
		event = model.EventTypeClosed
	}
	if model.TicketStatus(status) != target {
		if closed {
			_, err = tx.Exec(ctx, `
UPDATE tickets
SET status = 'closed', closed_at = now(), closed_by_user_id = $2, updated_at = now(), last_activity_at = now()
WHERE id = $1`, ticketID, session.UserID)
		} else {
			_, err = tx.Exec(ctx, `
UPDATE tickets
SET status = 'open', closed_at = NULL, closed_by_user_id = NULL, updated_at = now(), last_activity_at = now()
WHERE id = $1`, ticketID)
		}
		if err != nil {
			return nil, errs.CreatePGError(err, "工单", "Failed to update ticket status").AppendDetails("工单状态修改失败")
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO ticket_events (ticket_id, event_type, actor_user_id)
VALUES ($1, $2::ticket_event_type, $3)`, ticketID, string(event), session.UserID); err != nil {
			return nil, errs.CreatePGError(err, "工单事件", "Failed to insert ticket event").AppendDetails("工单事件写入失败")
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, errs.CreateAndLogInternalError(err, "Failed to commit status transaction").AppendDetails("工单状态修改失败")
	}
	return Get(ctx, ticketID)
}

// SetLocked 锁定或解锁；只允许 tickets.lock。
func SetLocked(ctx context.Context, session *model.Session, ticketID int64, locked bool) (*model.Ticket, *errs.Error) {
	if !authz.CanLock(session) {
		return nil, errs.PermissionDeniedError().AppendDetails("权限不足").Seal()
	}
	tx, e := db.R.Pool.Begin(ctx)
	if e != nil {
		return nil, errs.CreateAndLogInternalError(e, "Failed to begin lock transaction").AppendDetails("工单锁定失败")
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT true FROM tickets WHERE id = $1 FOR UPDATE`, ticketID).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.NotFoundError().AppendDetails("工单不存在").Seal()
		}
		return nil, errs.CreatePGError(err, "工单", "Failed to lock ticket").AppendDetails("工单锁定失败")
	}

	event := model.EventTypeUnlocked
	if locked {
		event = model.EventTypeLocked
		_, err := tx.Exec(ctx, `
UPDATE tickets
SET locked = true, locked_at = now(), locked_by_user_id = $2, updated_at = now()
WHERE id = $1`, ticketID, session.UserID)
		if err != nil {
			return nil, errs.CreatePGError(err, "工单", "Failed to lock ticket").AppendDetails("工单锁定失败")
		}
	} else {
		_, err := tx.Exec(ctx, `
UPDATE tickets
SET locked = false, locked_at = NULL, locked_by_user_id = NULL, updated_at = now()
WHERE id = $1`, ticketID)
		if err != nil {
			return nil, errs.CreatePGError(err, "工单", "Failed to unlock ticket").AppendDetails("工单解锁失败")
		}
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO ticket_events (ticket_id, event_type, actor_user_id)
VALUES ($1, $2::ticket_event_type, $3)`, ticketID, string(event), session.UserID); err != nil {
		return nil, errs.CreatePGError(err, "工单事件", "Failed to insert ticket event").AppendDetails("工单事件写入失败")
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, errs.CreateAndLogInternalError(err, "Failed to commit lock transaction").AppendDetails("工单锁定失败")
	}
	return Get(ctx, ticketID)
}

func Events(ctx context.Context, ticketID int64) ([]*model.Event, *errs.Error) {
	rows, err := db.R.Query(ctx, `
SELECT id, ticket_id, event_type::text, actor_user_id, created_at
FROM ticket_events WHERE ticket_id = $1 ORDER BY id`, ticketID)
	if err != nil {
		return nil, errs.CreatePGError(err, "工单事件", "Failed to list ticket events").AppendDetails("工单事件获取失败")
	}
	defer rows.Close()
	var events []*model.Event
	for rows.Next() {
		var ev model.Event
		var typ string
		if err := rows.Scan(&ev.ID, &ev.TicketID, &typ, &ev.ActorUserID, &ev.CreatedAt); err != nil {
			return nil, errs.CreatePGError(err, "工单事件", "Failed to scan ticket event").AppendDetails("工单事件读取失败")
		}
		ev.EventType = model.EventType(typ)
		events = append(events, &ev)
	}
	if err := rows.Err(); err != nil {
		return nil, errs.CreatePGError(err, "工单事件", "Failed to iterate ticket events").AppendDetails("工单事件读取失败")
	}
	return events, nil
}

func canModifyStatus(session *model.Session, ticket *model.Ticket, asAdmin bool) bool {
	if session == nil || ticket == nil {
		return false
	}
	if session.Banned {
		return ticket.CreatorUserID == session.UserID && ticket.Type == model.TicketTypeAppeal
	}
	if asAdmin {
		return authz.CanWriteAny(session)
	}
	if ticket.CreatorUserID != session.UserID {
		return false
	}
	return session.IsTicket || session.HasPermission("student_id:ticket.write") || authz.CanWriteAny(session)
}
