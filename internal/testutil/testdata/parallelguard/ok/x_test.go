package ok

import "testing"

func TestA(t *testing.T) {
	t.Parallel()
}

// serial: uses t.Setenv.
func TestB(t *testing.T) {
	t.Setenv("GOVARD_PARALLEL_GUARD_FIXTURE", "1")
}

func TestMain(m *testing.M) {}

func helper(t *testing.T) {
	t.Helper()
}
