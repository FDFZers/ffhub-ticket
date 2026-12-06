package studentid

// TokenType 是 student-id JWT 的 token_type。
const (
	TokenTypeUser   = "user"
	TokenTypeTicket = "ticket"
)

// 权限串。
const (
	PermTicketRead   = "student_id:ticket.read"
	PermTicketWrite  = "student_id:ticket.write"
	PermTicketsList  = "student_id:tickets.list"
	PermTicketsRead  = "student_id:tickets.read"
	PermTicketsWrite = "student_id:tickets.write"
	PermTicketsLock  = "student_id:tickets.lock"
	PermUserBanRead  = "student_id:user.ban.read"
	PermUsersBanRead = "student_id:users.ban.read"
)
