package model

import (
	"testing"

	"eoi/internal/kernel"
)

func loadSalesPackage(t *testing.T) kernel.Package {
	t.Helper()
	c, err := Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	return c.Package
}

func TestCompilerResolvesReferenceAndEnumTypes(t *testing.T) {
	pkg := loadSalesPackage(t)
	for i := range pkg.Entities {
		if pkg.Entities[i].Name == "SalesOrder" {
			pkg.Entities[i].Attributes = append(pkg.Entities[i].Attributes, kernel.Attribute{Name: "bad_ref", Type: "reference<MissingEntity>"})
		}
	}
	if _, err := CompileDetailed(pkg); err == nil {
		t.Fatal("unknown reference target must fail")
	}

	pkg = loadSalesPackage(t)
	for i := range pkg.Entities {
		if pkg.Entities[i].Name == "SalesOrder" {
			pkg.Entities[i].Attributes = append(pkg.Entities[i].Attributes, kernel.Attribute{Name: "status_enum", Type: "enum<draft|confirmed|confirmed>"})
		}
	}
	if _, err := CompileDetailed(pkg); err == nil {
		t.Fatal("duplicate enum value must fail")
	}
}

func TestCompilerExecutesTestsAndRecordsResults(t *testing.T) {
	pkg := loadSalesPackage(t)
	report, err := CompileDetailed(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.TestResults) == 0 {
		t.Fatal("compiler did not execute any tests")
	}
	for _, r := range report.TestResults {
		if r.Status != "passed" {
			t.Fatalf("test %s = %s", r.TestID, r.Status)
		}
	}
}

func TestSignedCompilationCarriesVerifiableSignature(t *testing.T) {
	pkg := loadSalesPackage(t)
	signer := HMACSigner{KeyID: "test-key", Secret: []byte("test-secret")}
	report, err := CompileDetailedSigned(pkg, signer)
	if err != nil {
		t.Fatal(err)
	}
	if report.Artifact.Signature == nil {
		t.Fatal("signed compilation has no signature")
	}
	if err := VerifyArtifact(pkg, report.Artifact, signer); err != nil {
		t.Fatal(err)
	}
}
