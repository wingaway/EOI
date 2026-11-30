package kernel

import "testing"

func TestValidateEOMRefRejectsUnknownKindAndAllowsRuntimeKinds(t *testing.T) {
	pkg := Package{ID: "pkg"}
	if err := validateEOMRef(pkg, "unknown:thing"); err == nil {
		t.Fatal("unknown reference kind must be rejected")
	}
	for _, ref := range []string{"objective:o1", "activity:a1", "task:t1", "execution:e1", "session:s1", "device:d1", "role:manager"} {
		if err := validateEOMRef(pkg, ref); err != nil {
			t.Fatalf("runtime ref %s should be allowed: %v", ref, err)
		}
	}
	if err := validateEOMRef(pkg, "entity:Missing"); err == nil {
		t.Fatal("unresolved structural ref must be rejected")
	}
}
