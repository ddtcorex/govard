//go:build integration
// +build integration

package integration

import (
	"testing"

	"govard/tests/integration/harness"
)

func TestCompletionCommandIsAvailable(t *testing.T) {
	env := harness.NewTestEnvironment(t)
	projectDir := env.CreateProjectFromFixture(t, "magento2/options-local", "completion-m2")

	result := env.RunGovard(t, projectDir, "completion", "bash")
	result.AssertSuccess(t)
	harness.AssertContains(t, result.Stdout, "bash completion V2 for govard")
}
