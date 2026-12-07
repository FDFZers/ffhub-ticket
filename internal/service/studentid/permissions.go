package studentid

// TokenType 是 student-id JWT 的 token_type。
const (
	TokenTypeUser   = "user"
	TokenTypeTicket = "ticket"
)

// 权限串。
const (
	PermTicketRead   = "ffhub_ticket:ticket.read"
	PermTicketWrite  = "ffhub_ticket:ticket.write"
	PermTicketsList  = "ffhub_ticket:tickets.list"
	PermTicketsRead  = "ffhub_ticket:tickets.read"
	PermTicketsWrite = "ffhub_ticket:tickets.write"
	PermTicketsLock  = "ffhub_ticket:tickets.lock"
	PermUserBanRead  = "student_id:user.ban.read"
	PermUsersBanRead = "student_id:users.ban.read"
)
