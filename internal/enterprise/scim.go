package enterprise

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

var (
	ErrSCIMInvalid  = errors.New("invalid scim resource")
	ErrSCIMConflict = errors.New("scim resource conflict")
)

type SCIMUser struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenant_id"`
	ExternalID string    `json:"external_id,omitempty"`
	UserName   string    `json:"user_name"`
	Active     bool      `json:"active"`
	Emails     []string  `json:"emails,omitempty"`
	Groups     []string  `json:"groups,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type SCIMGroup struct {
	ID       string   `json:"id"`
	TenantID string   `json:"tenant_id"`
	Name     string   `json:"name"`
	Members  []string `json:"members,omitempty"`
}

type Filter struct {
	Attribute string
	Operator  string
	Value     string
}

func ParseFilter(raw string) (Filter, error) {
	parts := strings.SplitN(strings.TrimSpace(raw), " ", 3)
	if len(parts) != 3 {
		return Filter{}, fmt.Errorf("%w: filter must be attribute eq value", ErrSCIMInvalid)
	}
	f := Filter{Attribute: parts[0], Operator: strings.ToLower(parts[1]), Value: strings.Trim(parts[2], `"`)}
	if f.Operator != "eq" && f.Operator != "co" {
		return Filter{}, fmt.Errorf("%w: only eq and co are supported", ErrSCIMInvalid)
	}
	switch f.Attribute {
	case "userName", "externalId", "active", "emails":
	default:
		return Filter{}, fmt.Errorf("%w: unsupported filter attribute %s", ErrSCIMInvalid, f.Attribute)
	}
	return f, nil
}

func (f Filter) Match(u SCIMUser) bool {
	var value string
	switch f.Attribute {
	case "userName":
		value = u.UserName
	case "externalId":
		value = u.ExternalID
	case "active":
		value = fmt.Sprintf("%t", u.Active)
	case "emails":
		for _, email := range u.Emails {
			if matchString(email, f) {
				return true
			}
		}
		return false
	default:
		return false
	}
	return matchString(value, f)
}

func matchString(value string, f Filter) bool {
	if f.Operator == "eq" {
		return strings.EqualFold(value, f.Value)
	}
	return strings.Contains(strings.ToLower(value), strings.ToLower(f.Value))
}

type Directory struct {
	mu     sync.RWMutex
	users  map[string]SCIMUser
	groups map[string]SCIMGroup
}

func NewDirectory() *Directory {
	return &Directory{users: map[string]SCIMUser{}, groups: map[string]SCIMGroup{}}
}

func key(tenantID, id string) string { return tenantID + "\x00" + id }

func (d *Directory) PutUser(u SCIMUser) (*SCIMUser, error) {
	if u.TenantID == "" || u.ID == "" || u.UserName == "" {
		return nil, fmt.Errorf("%w: tenant, id and userName are required", ErrSCIMInvalid)
	}
	if len(u.Emails) == 0 && !strings.Contains(u.UserName, "@") {
		return nil, fmt.Errorf("%w: user must have an email or email-shaped userName", ErrSCIMInvalid)
	}
	now := time.Now().UTC()
	d.mu.Lock()
	defer d.mu.Unlock()
	if old, ok := d.users[key(u.TenantID, u.ID)]; ok {
		u.CreatedAt = old.CreatedAt
	} else {
		u.CreatedAt = now
	}
	u.UpdatedAt = now
	d.users[key(u.TenantID, u.ID)] = u
	copy := u
	return &copy, nil
}

func (d *Directory) User(tenantID, id string) (*SCIMUser, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	u, ok := d.users[key(tenantID, id)]
	if !ok {
		return nil, fmt.Errorf("scim user %s not found", id)
	}
	copy := u
	return &copy, nil
}

func (d *Directory) ListUsers(tenantID string, filter Filter) []SCIMUser {
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := []SCIMUser{}
	for _, u := range d.users {
		if u.TenantID == tenantID && filter.Match(u) {
			out = append(out, u)
		}
	}
	return out
}

func (d *Directory) Deactivate(tenantID, id string) (*SCIMUser, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	u, ok := d.users[key(tenantID, id)]
	if !ok {
		return nil, fmt.Errorf("scim user %s not found", id)
	}
	u.Active = false
	u.UpdatedAt = time.Now().UTC()
	d.users[key(tenantID, id)] = u
	copy := u
	return &copy, nil
}

func (d *Directory) PutGroup(g SCIMGroup) (*SCIMGroup, error) {
	if g.TenantID == "" || g.ID == "" || g.Name == "" {
		return nil, fmt.Errorf("%w: tenant, id and name are required", ErrSCIMInvalid)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.groups[key(g.TenantID, g.ID)] = g
	copy := g
	return &copy, nil
}

func (d *Directory) Group(tenantID, id string) (*SCIMGroup, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	g, ok := d.groups[key(tenantID, id)]
	if !ok {
		return nil, fmt.Errorf("scim group %s not found", id)
	}
	copy := g
	return &copy, nil
}
