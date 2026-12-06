// Package authz 集中工单权限判定。
package authz

import (
	"ffhub-ticket/internal/model"
	"ffhub-ticket/internal/service/studentid"
)

// CanListAll 判断是否可以列出全部工单。
func CanListAll(s *model.Session) bool {
	return s != nil && !s.IsTicket && !s.Banned && s.HasPermission(studentid.PermTicketsList)
}

// CanReadAny 判断是否可以查看任意工单。
func CanReadAny(s *model.Session) bool {
	return s != nil && !s.IsTicket && !s.Banned && s.HasAnyPermission(
		studentid.PermTicketsRead, studentid.PermTicketsList,
		studentid.PermTicketsWrite, studentid.PermTicketsLock,
	)
}

// CanWriteAny 判断是否可以回复/关闭/重开任意工单。
func CanWriteAny(s *model.Session) bool {
	return s != nil && !s.IsTicket && !s.Banned && s.HasPermission(studentid.PermTicketsWrite)
}

// CanLock 判断是否可以锁定/解锁。
func CanLock(s *model.Session) bool {
	return s != nil && !s.IsTicket && !s.Banned && s.HasPermission(studentid.PermTicketsLock)
}

// IsAdmin 判断是否具备任一管理端能力。
func IsAdmin(s *model.Session) bool {
	return CanListAll(s) || CanReadAny(s) || CanWriteAny(s) || CanLock(s)
}

// CanCreateType 判断当前会话是否可创建指定类型。
// 封禁用户只能创建 appeal；普通用户不能创建 appeal。
func CanCreateType(s *model.Session, typ model.TicketType) bool {
	if s == nil {
		return false
	}
	if s.Banned {
		return typ == model.TicketTypeAppeal
	}
	if typ == model.TicketTypeAppeal {
		return false
	}
	if s.IsTicket {
		return true
	}
	return s.HasPermission(studentid.PermTicketWrite) || CanWriteAny(s)
}

// CanAccessTicket 判断当前会话是否可查看工单。
func CanAccessTicket(s *model.Session, ticket *model.Ticket) bool {
	if s == nil || ticket == nil {
		return false
	}
	if s.Banned {
		return ticket.CreatorUserID == s.UserID && ticket.Type == model.TicketTypeAppeal
	}
	if ticket.CreatorUserID == s.UserID {
		return true
	}
	return CanReadAny(s)
}

// CanReply 判断当前会话是否能回复工单。
func CanReply(s *model.Session, ticket *model.Ticket) bool {
	if s == nil || ticket == nil {
		return false
	}
	if s.Banned {
		return ticket.CreatorUserID == s.UserID && ticket.Type == model.TicketTypeAppeal && !ticket.Locked
	}
	if ticket.Locked {
		return CanWriteAny(s)
	}
	if ticket.CreatorUserID == s.UserID {
		return s.IsTicket || s.HasPermission(studentid.PermTicketWrite) || CanWriteAny(s)
	}
	return CanWriteAny(s)
}

// CanClose 判断当前会话是否能关闭/重开工单。
func CanClose(s *model.Session, ticket *model.Ticket) bool {
	return CanReply(s, ticket)
}
