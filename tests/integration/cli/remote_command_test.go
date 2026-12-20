//go:build integration
// +build integration

package integration

import (
	"testing"

	"govard/tests/integration/harness"
)

func TestRemoteCommandRuntimeWithShims(t *testing.T) {
	env := harness.NewTestEnvironment(t)

	t.Run("RemoteTestUsesSSHChecks", func(t *testing.T) {
		projectDir := env.CreateProjectFromFixture(t, "magento2/options-local", "remote-test-shims")
		shim := env.SetupRuntimeShims(t, map[string]int{"docker": 0, "ssh": 0, "rsync": 0})

		result := env.RunGovardWithEnv(t, projectDir, shim.Env(), "remote", "test", "dev")
		result.AssertSuccess(t)

		logs := shim.ReadLog(t)
		harness.AssertContains(t, logs, "ssh|")
		harness.AssertContains(t, logs, "govard-remote-ok")
		harness.AssertContains(t, logs, "govard-rsync-ok")
	})

	t.Run("RemoteExecUsesSSH", func(t *testing.T) {
		projectDir := env.CreateProjectFromFixture(t, "magento2/options-local", "remote-exec-shims")
		shim := env.SetupRuntimeShims(t, map[string]int{"docker": 0, "ssh": 0, "rsync": 0})

		result := env.RunGovardWithEnv(t, projectDir, shim.Env(), "remote", "exec", "dev", "--", "pwd")
		result.AssertSuccess(t)

		logs := shim.ReadLog(t)
		harness.AssertContains(t, logs, "ssh|")
		harness.AssertContains(t, logs, "pwd")
	})
}
