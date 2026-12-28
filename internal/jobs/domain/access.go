package domain

// Role is the acting user's role, as the identity module names it.
type Role string

// The roles (docs/domain.md).
const (
	RoleOwner   Role = "owner"
	RoleSales   Role = "sales"
	RoleFinance Role = "finance"
	RoleViewer  Role = "viewer"
)

// Action is something a user asks this module to do.
type Action string

// The actions.
const (
	ReadJobs Action = "read_jobs"
	// OpenFromQuote is opening the job of a quote, by winning it or afterwards.
	OpenFromQuote Action = "open_from_quote"
	OpenDirect    Action = "open_direct"
	ChangePlan    Action = "change_plan"
	CancelJob     Action = "cancel_job"
	UndoWin       Action = "undo_win"
)

// allowed is the whole permission matrix. What is not in it is refused; the viewer has no entry on purpose.
var allowed = map[Role]map[Action]bool{
	RoleOwner:   {ReadJobs: true, OpenFromQuote: true, OpenDirect: true, ChangePlan: true, CancelJob: true, UndoWin: true},
	RoleSales:   {ReadJobs: true, OpenFromQuote: true},
	RoleFinance: {ReadJobs: true},
}

// May reports whether a role may do a.
func (r Role) May(a Action) bool { return allowed[r][a] }

// SeesEveryJob reports whether a role that may read jobs sees the whole organization's. The others, sales
// today, see only the jobs of the quotes they are responsible for; a job without a quote is no one's.
func (r Role) SeesEveryJob() bool { return r == RoleOwner || r == RoleFinance }
