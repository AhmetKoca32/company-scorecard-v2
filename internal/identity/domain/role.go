package domain

// Role is one of the four fixed roles.
type Role string

// The roles (docs/domain.md).
const (
	RoleOwner   Role = "owner"
	RoleSales   Role = "sales"
	RoleFinance Role = "finance"
	RoleViewer  Role = "viewer"
)

// Roles lists every valid role.
var Roles = []Role{RoleOwner, RoleSales, RoleFinance, RoleViewer}

// ParseRole accepts exactly the four role names.
func ParseRole(s string) (Role, error) {
	for _, r := range Roles {
		if string(r) == s {
			return r, nil
		}
	}
	return "", ErrInvalidRole
}

// Profile is what one user of an organization may see of another: no e-mail, no credentials.
type Profile struct {
	ID   string
	Name string
	Role Role
}

// User is an account of an organization.
type User struct {
	ID               string
	OrganizationID   string
	OrganizationName string
	Name             string // display name (spec 0003)
	Email            string // normalized
	PasswordHash     string
	Role             Role
	Disabled         bool
}
