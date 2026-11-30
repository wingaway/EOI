package capability

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrNetwork = errors.New("capability network error")

// NetworkOffer is a capability deliberately exposed beyond its owner tenant.
// Nothing becomes visible merely because it exists; a Share edge is required.
type NetworkOffer struct {
	ID           string    `json:"id"`
	OwnerTenant  string    `json:"owner_tenant"`
	OwnerNodeID  string    `json:"owner_node_id,omitempty"`
	Capability   string    `json:"capability"`
	Name         string    `json:"name"`
	Environments []string  `json:"environments"`
	Visibility   string    `json:"visibility"` // private | shared
	Quality      int       `json:"quality,omitempty"`
	Price        int64     `json:"price_cents,omitempty"`
	Currency     string    `json:"currency,omitempty"`
	ContractID   string    `json:"contract_id,omitempty"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

type Share struct {
	OfferID   string    `json:"offer_id"`
	ToTenant  string    `json:"to_tenant"`
	GrantedBy string    `json:"granted_by"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Network struct {
	mu     sync.RWMutex
	offers map[string]NetworkOffer
	shares map[string]map[string]Share // offer -> viewer tenant -> share
}

func NewNetwork() *Network {
	return &Network{offers: map[string]NetworkOffer{}, shares: map[string]map[string]Share{}}
}

func (n *Network) Publish(o NetworkOffer) (*NetworkOffer, error) {
	if strings.TrimSpace(o.ID) == "" || strings.TrimSpace(o.OwnerTenant) == "" || strings.TrimSpace(o.Capability) == "" {
		return nil, fmt.Errorf("%w: offer id, owner tenant and capability are required", ErrNetwork)
	}
	if o.Visibility == "" {
		o.Visibility = "private"
	}
	if o.Visibility != "private" && o.Visibility != "shared" {
		return nil, fmt.Errorf("%w: visibility must be private or shared", ErrNetwork)
	}
	o.Status = "published"
	o.CreatedAt = time.Now().UTC()
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, ok := n.offers[o.ID]; ok {
		return nil, fmt.Errorf("%w: offer %s already exists", ErrNetwork, o.ID)
	}
	copy := o
	n.offers[o.ID] = copy
	return &copy, nil
}

// Share creates an explicit, revocable edge. Only the owner tenant may share.
func (n *Network) Share(offerID, ownerTenant, toTenant, grantedBy string, expires time.Time) (*Share, error) {
	if strings.TrimSpace(toTenant) == "" || strings.TrimSpace(grantedBy) == "" {
		return nil, fmt.Errorf("%w: target tenant and grantor are required", ErrNetwork)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	o, ok := n.offers[offerID]
	if !ok {
		return nil, fmt.Errorf("%w: offer %s not found", ErrNetwork, offerID)
	}
	if o.OwnerTenant != ownerTenant {
		return nil, fmt.Errorf("%w: only the owner tenant can share offer %s", ErrNetwork, offerID)
	}
	if toTenant == ownerTenant {
		return nil, fmt.Errorf("%w: owner already sees its own offer", ErrNetwork)
	}
	s := Share{OfferID: offerID, ToTenant: toTenant, GrantedBy: grantedBy, ExpiresAt: expires, CreatedAt: time.Now().UTC()}
	if n.shares[offerID] == nil {
		n.shares[offerID] = map[string]Share{}
	}
	n.shares[offerID][toTenant] = s
	copy := s
	return &copy, nil
}

func (n *Network) RevokeShare(offerID, ownerTenant, toTenant string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	o, ok := n.offers[offerID]
	if !ok || o.OwnerTenant != ownerTenant {
		return fmt.Errorf("%w: offer not owned by tenant", ErrNetwork)
	}
	delete(n.shares[offerID], toTenant)
	return nil
}

type NetworkView struct {
	TenantID string         `json:"tenant_id"`
	Offers   []NetworkOffer `json:"offers"`
}

// Visible returns only the viewer's own offers and offers explicitly shared
// with it. Private offers owned by other tenants are never returned.
func (n *Network) Visible(viewerTenant string, now time.Time) NetworkView {
	n.mu.RLock()
	defer n.mu.RUnlock()
	view := NetworkView{TenantID: viewerTenant, Offers: []NetworkOffer{}}
	for id, o := range n.offers {
		if o.OwnerTenant == viewerTenant {
			view.Offers = append(view.Offers, o)
			continue
		}
		s, ok := n.shares[id][viewerTenant]
		if !ok {
			continue
		}
		if !s.ExpiresAt.IsZero() && !s.ExpiresAt.After(now) {
			continue
		}
		view.Offers = append(view.Offers, o)
	}
	sort.Slice(view.Offers, func(i, j int) bool { return view.Offers[i].ID < view.Offers[j].ID })
	return view
}

func (n *Network) Get(viewerTenant, offerID string, now time.Time) (NetworkOffer, bool) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	o, ok := n.offers[offerID]
	if !ok {
		return NetworkOffer{}, false
	}
	if o.OwnerTenant == viewerTenant {
		return o, true
	}
	s, shared := n.shares[offerID][viewerTenant]
	if !shared {
		return NetworkOffer{}, false
	}
	if !s.ExpiresAt.IsZero() && !s.ExpiresAt.After(now) {
		return NetworkOffer{}, false
	}
	return o, true
}
