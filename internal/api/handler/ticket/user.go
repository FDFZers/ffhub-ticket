package ticket

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"ffhub-ticket/internal/api/dto"
	"ffhub-ticket/internal/api/httpx"
	"ffhub-ticket/internal/authz"
	"ffhub-ticket/internal/errs"
	"ffhub-ticket/internal/model"
	ticketsvc "ffhub-ticket/internal/service/ticket"
)

type createTicketRequest struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

func createTicketHandler(c *gin.Context) *errs.Error {
	session := httpx.MustSession(c)
	var req createTicketRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	prepared, err := ticketsvc.ValidateCreate(session, &ticketsvc.CreateInput{
		Type: model.TicketType(req.Type), Title: req.Title, Body: req.Body,
	})
	if err != nil {
		return err
	}
	ticket, message, err := ticketsvc.Create(c.Request.Context(), session, prepared)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, gin.H{
		"ticket":  dto.TicketJSON(session, ticket),
		"message": dto.MessageJSON(session, message),
	})
	return nil
}

func listMyTicketsHandler(c *gin.Context) *errs.Error {
	session := httpx.MustSession(c)
	if !authz.CanReadOwn(session) {
		return errs.PermissionDeniedError().AppendDetails("权限不足").Seal()
	}
	filter, err := parseFilter(c, session, false)
	if err != nil {
		return err
	}
	tickets, count, err := ticketsvc.List(c.Request.Context(), session, filter)
	if err != nil {
		return err
	}
	data := make([]gin.H, 0, len(tickets))
	for _, t := range tickets {
		data = append(data, dto.TicketJSON(session, t))
	}
	httpx.RespondList(c, count, data)
	return nil
}

func getMyTicketHandler(c *gin.Context) *errs.Error {
	session := httpx.MustSession(c)
	id, err := httpx.ParseID(c, "ticketID", "工单")
	if err != nil {
		return err
	}
	ticket, err := loadReadableTicket(c, session, id)
	if err != nil {
		return err
	}
	return respondTicketBundle(c, session, ticket)
}

func listMyMessagesHandler(c *gin.Context) *errs.Error {
	session := httpx.MustSession(c)
	id, err := httpx.ParseID(c, "ticketID", "工单")
	if err != nil {
		return err
	}
	if _, err := loadReadableTicket(c, session, id); err != nil {
		return err
	}
	return respondMessages(c, session, id)
}

type createMessageRequest struct {
	Body string `json:"body"`
}

func createMyMessageHandler(c *gin.Context) *errs.Error {
	session := httpx.MustSession(c)
	id, err := httpx.ParseID(c, "ticketID", "工单")
	if err != nil {
		return err
	}
	ticket, err := loadAccessibleTicket(c, session, id)
	if err != nil {
		return err
	}
	if err := requireTicketOwner(session, ticket); err != nil {
		return err
	}
	if !authz.CanReply(session, ticket) {
		return errs.IllegalStateError().AppendDetails("当前状态不允许回复").Seal()
	}

	var req createMessageRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	body, err := ticketsvc.ValidateMessage(session, ticket, req.Body)
	if err != nil {
		return err
	}
	message, err := ticketsvc.CreateMessage(c.Request.Context(), session, id, body, false)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, gin.H{"message": dto.MessageJSON(session, message)})
	return nil
}

type updateStatusRequest struct {
	Status *string `json:"status"`
	Locked *bool   `json:"locked"`
}

func (r updateStatusRequest) stateUpdate(asAdmin bool) (ticketsvc.StateUpdate, *errs.Error) {
	if r.Status == nil && r.Locked == nil {
		return ticketsvc.StateUpdate{}, errs.BadRequestError().AppendDetails("没有需要修改的状态")
	}
	if !asAdmin && r.Locked != nil {
		return ticketsvc.StateUpdate{}, errs.ForbiddenError().AppendDetails("只有管理员可以锁定或解锁工单").Seal()
	}
	var status *model.TicketStatus
	if r.Status != nil {
		value := model.TicketStatus(*r.Status)
		if !value.IsValid() {
			return ticketsvc.StateUpdate{}, errs.BadRequestError().AppendDetails("工单状态取值错误")
		}
		status = &value
	}
	return ticketsvc.StateUpdate{Status: status, Locked: r.Locked}, nil
}

func updateMyTicketStatusHandler(c *gin.Context) *errs.Error {
	session := httpx.MustSession(c)
	id, err := httpx.ParseID(c, "ticketID", "工单")
	if err != nil {
		return err
	}
	ticket, err := loadAccessibleTicket(c, session, id)
	if err != nil {
		return err
	}
	if err := requireTicketOwner(session, ticket); err != nil {
		return err
	}
	var req updateStatusRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	update, err := req.stateUpdate(false)
	if err != nil {
		return err
	}
	updated, _, err := ticketsvc.SetState(c.Request.Context(), session, id, update, false)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, gin.H{"ticket": dto.TicketJSON(session, updated)})
	return nil
}

func loadReadableTicket(c *gin.Context, session *model.Session, id int64) (*model.Ticket, *errs.Error) {
	ticket, err := loadAccessibleTicket(c, session, id)
	if err != nil {
		return nil, err
	}
	if !authz.CanReadTicket(session, ticket) {
		return nil, errs.NotFoundError().AppendDetails("工单不存在").Seal()
	}
	return ticket, nil
}

func loadAccessibleTicket(c *gin.Context, session *model.Session, id int64) (*model.Ticket, *errs.Error) {
	ticket, err := ticketsvc.Get(c.Request.Context(), id)
	if err != nil {
		return nil, err
	}
	if ticket == nil {
		return nil, errs.NotFoundError().AppendDetails("工单不存在").Seal()
	}
	if !authz.CanAccessTicket(session, ticket) {
		return nil, errs.NotFoundError().AppendDetails("工单不存在").Seal()
	}
	return ticket, nil
}

func respondTicketBundle(c *gin.Context, session *model.Session, ticket *model.Ticket) *errs.Error {
	messages, count, err := ticketsvc.ListMessages(c.Request.Context(), ticket.ID, 0, 100, 0)
	if err != nil {
		return err
	}
	events, err := ticketsvc.Events(c.Request.Context(), ticket.ID)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, gin.H{
		"ticket":        dto.TicketJSON(session, ticket),
		"messages":      dto.MessagesJSON(session, messages),
		"events":        dto.EventsJSON(events, session),
		"message_count": count,
	})
	return nil
}

func respondMessages(c *gin.Context, session *model.Session, ticketID int64) *errs.Error {
	afterID, err := parseAfterID(c)
	if err != nil {
		return err
	}
	limit, offset := httpx.ParseQueryPagination(c)
	messages, count, err := ticketsvc.ListMessages(c.Request.Context(), ticketID, afterID, limit, offset)
	if err != nil {
		return err
	}
	httpx.RespondList(c, count, dto.MessagesJSON(session, messages))
	return nil
}

// requireTicketOwner 保证用户侧写接口只能修改自己的工单，管理员必须走 admin 路由。
func requireTicketOwner(session *model.Session, ticket *model.Ticket) *errs.Error {
	if session == nil || ticket == nil || ticket.CreatorUserID != session.UserID {
		return errs.NotFoundError().AppendDetails("工单不存在").Seal()
	}
	return nil
}
