package ticket

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"ffhub-ticket/internal/api/dto"
	"ffhub-ticket/internal/api/httpx"
	"ffhub-ticket/internal/errs"
	notifysvc "ffhub-ticket/internal/service/notify"
	ticketsvc "ffhub-ticket/internal/service/ticket"
)

func listAllTicketsHandler(c *gin.Context) *errs.Error {
	session := httpx.MustSession(c)
	filter, err := parseFilter(c, session, true)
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

func getAnyTicketHandler(c *gin.Context) *errs.Error {
	session := httpx.MustSession(c)
	id, err := httpx.ParseID(c, "ticketID", "工单")
	if err != nil {
		return err
	}
	ticket, err := ticketsvc.Get(c.Request.Context(), id)
	if err != nil {
		return err
	}
	if ticket == nil {
		return errs.NotFoundError().AppendDetails("工单不存在").Seal()
	}
	return respondTicketBundle(c, session, ticket)
}

func listAnyMessagesHandler(c *gin.Context) *errs.Error {
	session := httpx.MustSession(c)
	id, err := httpx.ParseID(c, "ticketID", "工单")
	if err != nil {
		return err
	}
	ticket, err := ticketsvc.Get(c.Request.Context(), id)
	if err != nil {
		return err
	}
	if ticket == nil {
		return errs.NotFoundError().AppendDetails("工单不存在").Seal()
	}
	return respondMessages(c, session, id)
}

type adminMessageRequest struct {
	Body string `json:"body"`
}

func createAdminMessageHandler(c *gin.Context) *errs.Error {
	session := httpx.MustSession(c)
	id, err := httpx.ParseID(c, "ticketID", "工单")
	if err != nil {
		return err
	}
	ticket, err := ticketsvc.Get(c.Request.Context(), id)
	if err != nil {
		return err
	}
	if ticket == nil {
		return errs.NotFoundError().AppendDetails("工单不存在").Seal()
	}

	var req adminMessageRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	body, err := ticketsvc.ValidateMessage(session, ticket, req.Body)
	if err != nil {
		return err
	}
	message, err := ticketsvc.CreateMessage(c.Request.Context(), session, id, body, true)
	if err != nil {
		return err
	}
	if ticket.CreatorUserID != session.UserID {
		notifysvc.SendReplyAsync(c.Request.Context(), ticket.CreatorUserID, ticket.ID)
	}
	c.JSON(http.StatusOK, gin.H{"message": dto.MessageJSON(session, message)})
	return nil
}

func closeAnyTicketHandler(c *gin.Context) *errs.Error { return setAnyStatus(c, true) }

func reopenAnyTicketHandler(c *gin.Context) *errs.Error { return setAnyStatus(c, false) }

func setAnyStatus(c *gin.Context, closed bool) *errs.Error {
	session := httpx.MustSession(c)
	id, err := httpx.ParseID(c, "ticketID", "工单")
	if err != nil {
		return err
	}
	updated, err := ticketsvc.SetClosed(c.Request.Context(), session, id, closed, true)
	if err != nil {
		return err
	}
	if updated.CreatorUserID != session.UserID {
		if closed {
			notifysvc.SendStatusAsync(c.Request.Context(), updated.CreatorUserID, updated.ID,
				"工单已关闭", "你的工单已被关闭", "你的工单 #"+strconv.FormatInt(updated.ID, 10)+" 已被关闭。")
		} else {
			notifysvc.SendStatusAsync(c.Request.Context(), updated.CreatorUserID, updated.ID,
				"工单已重开", "你的工单已被重新打开", "你的工单 #"+strconv.FormatInt(updated.ID, 10)+" 已被重新打开。")
		}
	}
	c.JSON(http.StatusOK, gin.H{"ticket": dto.TicketJSON(session, updated)})
	return nil
}

func lockTicketHandler(c *gin.Context) *errs.Error { return setLocked(c, true) }

func unlockTicketHandler(c *gin.Context) *errs.Error { return setLocked(c, false) }

func setLocked(c *gin.Context, locked bool) *errs.Error {
	session := httpx.MustSession(c)
	id, err := httpx.ParseID(c, "ticketID", "工单")
	if err != nil {
		return err
	}
	updated, err := ticketsvc.SetLocked(c.Request.Context(), session, id, locked)
	if err != nil {
		return err
	}
	if updated.CreatorUserID != session.UserID {
		if locked {
			notifysvc.SendStatusAsync(c.Request.Context(), updated.CreatorUserID, updated.ID,
				"工单已锁定", "你的工单已被锁定", "你的工单 #"+strconv.FormatInt(updated.ID, 10)+" 已被锁定。")
		} else {
			notifysvc.SendStatusAsync(c.Request.Context(), updated.CreatorUserID, updated.ID,
				"工单已解锁", "你的工单已解锁", "你的工单 #"+strconv.FormatInt(updated.ID, 10)+" 已解锁。")
		}
	}
	c.JSON(http.StatusOK, gin.H{"ticket": dto.TicketJSON(session, updated)})
	return nil
}
