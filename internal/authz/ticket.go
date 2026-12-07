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
	if typ == model.TicketTypeAppeal || s.IsTicket {
		return false
	}
	return s.HasPermission(studentid.PermTicketWrite) || CanWriteAny(s)
}

// CanReadOwn 判断当前会话是否可以读取自己的工单列表。
// 工单令牌和封禁用户只能查看自己的申诉；普通用户需要 ticket.read 或任一管理端读能力。
func CanReadOwn(s *model.Session) bool {
	if s == nil {
		return false
	}
	if s.Banned || s.IsTicket {
		return true
	}
	return s.HasPermission(studentid.PermTicketRead) || CanReadAny(s)
}

// CanReadTicket 判断当前会话是否可以读取指定工单。
func CanReadTicket(s *model.Session, ticket *model.Ticket) bool {
	if s == nil || ticket == nil {
		return false
	}
	if s.Banned {
		return ticket.CreatorUserID == s.UserID && ticket.Type == model.TicketTypeAppeal
	}
	if ticket.CreatorUserID == s.UserID {
		if s.IsTicket {
			return true
		}
		return s.HasPermission(studentid.PermTicketRead) || CanReadAny(s)
	}
	return CanReadAny(s)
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

// CanReply 判断当前会话是否能回复工单；关闭或锁定后都不能回复。
func CanReply(s *model.Session, ticket *model.Ticket) bool {
	if !canMutate(s, ticket) || ticket.Locked || ticket.Status != model.TicketStatusOpen {
		return false
	}
	return true
}

// CanClose 判断当前会话是否能关闭工单；只对未锁定的打开工单成立。
func CanClose(s *model.Session, ticket *model.Ticket) bool {
	if !canMutate(s, ticket) || ticket.Locked || ticket.Status != model.TicketStatusOpen {
		return false
	}
	return true
}

// CanReopen 判断当前会话是否能重开工单；关闭后只能重开，不能直接回复。
func CanReopen(s *model.Session, ticket *model.Ticket) bool {
	if !canMutate(s, ticket) || ticket.Locked || ticket.Status != model.TicketStatusClosed {
		return false
	}
	return true
}

func canMutate(s *model.Session, ticket *model.Ticket) bool {
	if s == nil || ticket == nil {
		return false
	}
	if s.Banned {
		return ticket.CreatorUserID == s.UserID && ticket.Type == model.TicketTypeAppeal
	}
	if s.IsTicket {
		return ticket.CreatorUserID == s.UserID
	}
	if ticket.CreatorUserID == s.UserID {
		return s.HasPermission(studentid.PermTicketWrite) || CanWriteAny(s)
	}
	return CanWriteAny(s)
}
