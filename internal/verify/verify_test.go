package verify

import (
	"testing"

	"eoi/internal/generator"
)

func TestGeneratedPackagePasses(t *testing.T) {
	pkg, err := generator.Generate(generator.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	report := Check(pkg)
	if !report.OK {
		t.Fatalf("generated package failed verification: %+v", report.Findings)
	}
	if report.Digest == "" {
		t.Fatal("verification did not compile the package")
	}
}

func TestMissingCommandAuthorityIsError(t *testing.T) {
	pkg, err := generator.Generate(generator.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	pkg.Commands[0].Permission = ""
	report := Check(pkg)
	if report.OK {
		t.Fatal("missing permission must fail verification")
	}
	if len(report.Findings) == 0 {
		t.Fatal("missing permission produced no finding")
	}
}

func TestInvalidPackageFailsAtCompile(t *testing.T) {
	pkg, err := generator.Generate(generator.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	mutated, err := generator.Mutate(pkg, generator.InvalidMutations[0])
	if err != nil {
		t.Fatal(err)
	}
	report := Check(mutated)
	if report.OK {
		t.Fatal("invalid package must fail verification")
	}
}
