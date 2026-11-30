package capability

import (
	"testing"
	"time"
)

func TestNetworkOnlyShowsExplicitlySharedOffers(t *testing.T) {
	n := NewNetwork()
	pub, err := n.Publish(NetworkOffer{ID: "offer-1", OwnerTenant: "t1", Capability: "clinic.visit", Name: "Visit capacity"})
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Visible("t2", time.Now()).Offers) != 0 {
		t.Fatal("private offer must not be visible to another tenant")
	}
	if _, err := n.Share(pub.ID, "t2", "t3", "human:owner", time.Time{}); err == nil {
		t.Fatal("non-owner must not share")
	}
	if _, err := n.Share(pub.ID, "t1", "t2", "human:owner", time.Time{}); err != nil {
		t.Fatal(err)
	}
	view := n.Visible("t2", time.Now())
	if len(view.Offers) != 1 || view.Offers[0].ID != "offer-1" {
		t.Fatalf("explicit share must be visible: %+v", view)
	}
	if _, ok := n.Get("t3", "offer-1", time.Now()); ok {
		t.Fatal("unshared tenant must not read the offer")
	}
	if err := n.RevokeShare("offer-1", "t1", "t2"); err != nil {
		t.Fatal(err)
	}
	if len(n.Visible("t2", time.Now()).Offers) != 0 {
		t.Fatal("revoked share must disappear")
	}
}
