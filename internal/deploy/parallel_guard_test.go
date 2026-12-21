package deploy_test

import (
	"strings"
	"testing"

	"govard/internal/testutil"
)

func TestEveryDeployTestDeclaresParallelism(t *testing.T) {
	t.Parallel()
	violations, err := testutil.ParallelViolations(".")
	if err != nil {
		t.Fatalf("ParallelViolations: %v", err)
	}
	if len(violations) > 0 {
		t.Fatalf("tests need t.Parallel() or a // serial: <reason> doc line:\n%s", strings.Join(violations, "\n"))
	}
}
