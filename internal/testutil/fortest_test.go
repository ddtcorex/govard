package testutil_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"govard/internal/testutil"
)

func TestOwnPackageForTestListsOnlyOwnPackageCallers(t *testing.T) {
	got, err := testutil.OwnPackageForTest("testdata/fortest")
	if err != nil {
		t.Fatalf("OwnPackageForTest: %v", err)
	}
	want := []string{"a:DeadForTest", "a:MethodForTest", "a:OwnForTest"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("OwnPackageForTest(fortest) = %v, want %v", got, want)
	}
}

func TestOwnPackageForTestSkipsWrapperCalledBySameFileProductionCode(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	src := "package a\n\nfunc SameFileForTest() bool { return true }\n\nfunc prod() bool { return SameFileForTest() }\n"
	if err := os.WriteFile(filepath.Join(dir, "a", "a.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := testutil.OwnPackageForTest(dir)
	if err != nil {
		t.Fatalf("OwnPackageForTest: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("OwnPackageForTest = %v, want no entries", got)
	}
}
