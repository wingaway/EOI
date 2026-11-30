package organization

import (
	"fmt"
	"strings"
	"time"
)

// Member binds a real person (a SCIM/OIDC user id) to a place in the
// organization tree. Before this existed the tree only described units, so
// "who works where, with which role" had no home in the system of record and
// device/offline accountability could only name an opaque actor string.
type Member struct {
	TenantID  string    `json:"tenant_id"`
	MemberID  string    `json:"member_id"`
	NodeID    string    `json:"node_id"`
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	Title     string    `json:"title,omitempty"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ValidateMember keeps identity records honest: a member must name a person, a
// node and a role, and the role is a closed set so authorization never has to
// guess what an unknown string means.
func ValidateMember(m Member) (Member, error) {
	m.MemberID = strings.TrimSpace(m.MemberID)
	m.NodeID = strings.TrimSpace(m.NodeID)
	m.UserID = strings.TrimSpace(m.UserID)
	m.Name = strings.TrimSpace(m.Name)
	m.Role = strings.ToLower(strings.TrimSpace(m.Role))
	if m.MemberID == "" || m.NodeID == "" || m.UserID == "" || m.Name == "" {
		return m, fmt.Errorf("%w: member_id, node_id, user_id and name are required", ErrNode)
	}
	if m.Role == "" {
		m.Role = "member"
	}
	switch m.Role {
	case "owner", "admin", "manager", "member", "viewer":
	default:
		return m, fmt.Errorf("%w: role %q must be owner/admin/manager/member/viewer", ErrNode, m.Role)
	}
	return m, nil
}
