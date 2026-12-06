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
	ticket, err := loadAccessibleTicket(c, session, id)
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
	if _, err := loadAccessibleTicket(c, session, id); err != nil {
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

func closeMyTicketHandler(c *gin.Context) *errs.Error {
	return setMyTicketStatus(c, true)
}

func reopenMyTicketHandler(c *gin.Context) *errs.Error {
	return setMyTicketStatus(c, false)
}

func setMyTicketStatus(c *gin.Context, closed bool) *errs.Error {
	session := httpx.MustSession(c)
	id, err := httpx.ParseID(c, "ticketID", "工单")
	if err != nil {
		return err
	}
	ticket, err := loadAccessibleTicket(c, session, id)
	if err != nil {
		return err
	}
	if !authz.CanClose(session, ticket) {
		return errs.IllegalStateError().AppendDetails("当前状态不允许该操作").Seal()
	}
	updated, err := ticketsvc.SetClosed(c.Request.Context(), session, id, closed, false)
	if err != nil {
		return err
	}
	c.JSON(http.StatusOK, gin.H{"ticket": dto.TicketJSON(session, updated)})
	return nil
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
