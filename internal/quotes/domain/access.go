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
	ReadCustomers Action = "read_customers"
	AddCustomer   Action = "add_customer"
	ReadQuotes    Action = "read_quotes"
	OpenQuote     Action = "open_quote"
	// ChangeQuote is marking, revising and concluding a quote the role sees.
	ChangeQuote Action = "change_quote"
	// UndoWin is taking a win back.
	UndoWin Action = "undo_win"
)

// allowed is the whole permission matrix. What is not in it is refused: an unknown role, a role added
// later, and the viewer, who has no entry on purpose.
var allowed = map[Role]map[Action]bool{
	RoleOwner:   {ReadCustomers: true, AddCustomer: true, ReadQuotes: true, OpenQuote: true, ChangeQuote: true, UndoWin: true},
	RoleSales:   {ReadCustomers: true, AddCustomer: true, ReadQuotes: true, OpenQuote: true, ChangeQuote: true},
	RoleFinance: {ReadCustomers: true, ReadQuotes: true},
}

// May reports whether a role may do a.
func (r Role) May(a Action) bool { return allowed[r][a] }

// SeesEveryQuote reports whether a role that may read quotes sees the whole organization's. The
// others, sales today, see only the ones they are responsible for.
func (r Role) SeesEveryQuote() bool { return r == RoleOwner || r == RoleFinance }
