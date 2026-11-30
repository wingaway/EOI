package enterprise

import (
	"testing"
)

func TestSCIMProvisionFilterAndDeactivate(t *testing.T) {
	d := NewDirectory()
	u, err := d.PutUser(SCIMUser{TenantID: "t1", ID: "u1", ExternalID: "okta-1", UserName: "Alice@Example.com", Active: true, Emails: []string{"alice@example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	if u.CreatedAt.IsZero() {
		t.Fatal("created_at must be set")
	}
	if _, err := d.PutUser(SCIMUser{TenantID: "t1", ID: "u2", UserName: "no-email"}); err == nil {
		t.Fatal("user without email must fail")
	}
	filter, err := ParseFilter(`userName eq "alice@example.com"`)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.ListUsers("t1", filter); len(got) != 1 || got[0].ID != "u1" {
		t.Fatalf("filtered users = %+v", got)
	}
	co, _ := ParseFilter(`emails co "example"`)
	if got := d.ListUsers("t1", co); len(got) != 1 {
		t.Fatalf("contains filter = %+v", got)
	}
	if _, err := d.Deactivate("t1", "u1"); err != nil {
		t.Fatal(err)
	}
	off, _ := ParseFilter("active eq false")
	if got := d.ListUsers("t1", off); len(got) != 1 {
		t.Fatalf("deactivated = %+v", got)
	}
	if _, err := d.PutGroup(SCIMGroup{TenantID: "t1", ID: "g1", Name: "finance", Members: []string{"u1"}}); err != nil {
		t.Fatal(err)
	}
	if g, err := d.Group("t1", "g1"); err != nil || len(g.Members) != 1 {
		t.Fatalf("group = %+v, %v", g, err)
	}
}
