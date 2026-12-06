package ticket

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"ffhub-ticket/internal/api/httpx"
	"ffhub-ticket/internal/errs"
	"ffhub-ticket/internal/model"
)

func parseFilter(c *gin.Context, session *model.Session, admin bool) (*model.TicketFilter, *errs.Error) {
	limit, offset := httpx.ParseQueryPagination(c)
	filter := &model.TicketFilter{Limit: limit, Offset: offset}

	switch raw := strings.TrimSpace(c.Query("status")); raw {
	case "", "all":
	case "open":
		filter.Status = model.TicketStatusOpen
	case "closed":
		filter.Status = model.TicketStatusClosed
	default:
		return nil, errs.BadRequestError().AppendDetails("status 参数格式错误")
	}

	for _, raw := range c.QueryArray("type") {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			typ := model.TicketType(part)
			if !typ.IsValid() {
				return nil, errs.BadRequestError().AppendDetails("工单类型参数错误")
			}
			filter.Types = append(filter.Types, typ)
		}
	}

	locked, err := httpx.ParseQueryBool(c, "locked")
	if err != nil {
		return nil, err
	}
	filter.Locked = locked

	q := strings.TrimSpace(c.Query("q"))
	if len([]rune(q)) > 200 {
		return nil, errs.BadRequestError().AppendDetails("搜索关键词过长")
	}
	filter.Query = q

	if admin {
		if raw := strings.TrimSpace(c.Query("creator_user_id")); raw != "" {
			id, e := strconv.ParseInt(raw, 10, 64)
			if e != nil || id <= 0 {
				return nil, errs.BadRequestError().AppendDetails("creator_user_id 参数格式错误")
			}
			filter.CreatorUserID = id
		}
	} else {
		filter.CreatorUserID = session.UserID
	}
	if session.Banned {
		filter.CreatorUserID = session.UserID
		filter.Types = []model.TicketType{model.TicketTypeAppeal}
	}
	return filter, nil
}

func parseAfterID(c *gin.Context) (int64, *errs.Error) {
	raw := strings.TrimSpace(c.Query("after_id"))
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 0 {
		return 0, errs.BadRequestError().AppendDetails("after_id 参数格式错误")
	}
	return id, nil
}
