package clitests

import (
	"strings"
	"testing"

	"govard/internal/testutil"
)

func TestNoForTestWrapperServesOnlyItsOwnPackage(t *testing.T) {
	got, err := testutil.OwnPackageForTest(testutil.RepoRoot())
	if err != nil {
		t.Fatalf("OwnPackageForTest: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("move these own-package ForTest wrappers to their package's export_test.go: %s", strings.Join(got, ", "))
	}
}
