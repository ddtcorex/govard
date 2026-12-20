//go:build integration
// +build integration

package integration

import (
	"testing"

	"govard/tests/integration/harness"
)

func TestMain(m *testing.M) {
	harness.Main(m, harness.Options{Sandbox: false})
}
