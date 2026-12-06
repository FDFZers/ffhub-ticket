package ticket

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"ffhub-ticket/internal/errs"
	"ffhub-ticket/internal/model"
)

const (
	maxTitleRunes = 200
	maxBodyRunes  = 20000
)

// CreateInput 是创建工单的原始请求；表单和附件引用全部由前端生成到 body Markdown。
type CreateInput struct {
	Type  model.TicketType
	Title string
	Body  string
}

type PreparedCreate struct {
	Type  model.TicketType
	Title string
	Body  string
}

func ValidateCreate(session *model.Session, in *CreateInput) (*PreparedCreate, *errs.Error) {
	if in == nil {
		return nil, errs.BadRequestError().AppendDetails("请求为空")
	}
	if !in.Type.IsValid() {
		return nil, errs.BadRequestError().AppendDetails("工单类型错误")
	}
	if in.Type == model.TicketTypeReportContent || in.Type == model.TicketTypeReportComment {
		return nil, errs.BadRequestError().AppendDetails("内容/评论举报暂未开放")
	}
	if !canCreateType(session, in.Type) {
		if in.Type == model.TicketTypeAppeal {
			return nil, errs.ForbiddenError().AppendDetails("申诉工单仅对封禁用户开放")
		}
		return nil, errs.ForbiddenError().AppendDetails("当前账号只能提交申诉")
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, errs.BadRequestError().AppendDetails("工单标题不能为空")
	}
	if utf8.RuneCountInString(title) > maxTitleRunes {
		return nil, errs.BadRequestError().AppendDetails(fmt.Sprintf("工单标题不能超过 %d 个字符", maxTitleRunes))
	}
	body := strings.TrimSpace(in.Body)
	if body == "" {
		return nil, errs.BadRequestError().AppendDetails("工单内容不能为空")
	}
	if utf8.RuneCountInString(body) > maxBodyRunes {
		return nil, errs.BadRequestError().AppendDetails(fmt.Sprintf("工单内容不能超过 %d 个字符", maxBodyRunes))
	}

	return &PreparedCreate{Type: in.Type, Title: title, Body: body}, nil
}

func ValidateMessage(session *model.Session, ticket *model.Ticket, body string) (string, *errs.Error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return "", errs.BadRequestError().AppendDetails("消息内容不能为空")
	}
	if utf8.RuneCountInString(body) > maxBodyRunes {
		return "", errs.BadRequestError().AppendDetails(fmt.Sprintf("消息内容不能超过 %d 个字符", maxBodyRunes))
	}
	return body, nil
}

func canCreateType(session *model.Session, typ model.TicketType) bool {
	if session == nil {
		return false
	}
	if session.Banned {
		return typ == model.TicketTypeAppeal
	}
	if typ == model.TicketTypeAppeal {
		return false
	}
	return true
}
