package testutil_test

import (
	"reflect"
	"testing"

	"govard/internal/testutil"
)

func TestParallelViolationsAcceptsParallelAndSerialTests(t *testing.T) {
	got, err := testutil.ParallelViolations("testdata/parallelguard/ok")
	if err != nil {
		t.Fatalf("ParallelViolations: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ParallelViolations(ok) = %v, want empty", got)
	}
}

func TestParallelViolationsReportsUndeclaredTests(t *testing.T) {
	got, err := testutil.ParallelViolations("testdata/parallelguard/bad")
	if err != nil {
		t.Fatalf("ParallelViolations: %v", err)
	}
	want := []string{"x_test.go:TestC", "x_test.go:TestD"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParallelViolations(bad) = %v, want %v", got, want)
	}
}
