package bad

import "testing"

func TestC(t *testing.T) {}

func TestD(t *testing.T) {
	// t.Parallel() would be wrong here.
	t.Log("plain")
}
