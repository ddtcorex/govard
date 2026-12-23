//go:build integration
// +build integration

package integration

import (
	"os"
	"path/filepath"
	"testing"

	"govard/tests/integration/harness"
)

func TestSvcCommandsWithShims(t *testing.T) {
	env := harness.NewTestEnvironment(t)
	projectDir := env.CreateProjectFromFixture(t, "magento2/options-local", "proxy-m2")
	shim := env.SetupRuntimeShims(t, map[string]int{"docker": 0, "ssh": 0, "rsync": 0})
	homeDir := filepath.Join(projectDir, ".home")
	if err := os.MkdirAll(filepath.Join(homeDir, ".govard", "proxy"), 0o755); err != nil {
		t.Fatalf("failed to create global proxy directory: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(homeDir, ".govard", "proxy", "docker-compose.yml"),
		[]byte("services: {}\n"),
		0o644,
	); err != nil {
		t.Fatalf("failed to write global proxy compose fixture: %v", err)
	}
	envVars := append(shim.Env(), "HOME="+homeDir, "GOVARD_HOME_DIR="+filepath.Join(homeDir, ".govard"))

	downResult := env.RunGovardWithEnv(t, projectDir, envVars, "svc", "down")
	downResult.AssertSuccess(t)

	psResult := env.RunGovardWithEnv(t, projectDir, envVars, "svc", "ps")
	psResult.AssertSuccess(t)

	logsResult := env.RunGovardWithEnv(t, projectDir, envVars, "svc", "logs")
	logsResult.AssertSuccess(t)

	pullResult := env.RunGovardWithEnv(t, projectDir, envVars, "svc", "pull")
	pullResult.AssertSuccess(t)

	logs := shim.ReadLog(t)
	harness.AssertContains(t, logs, "docker|compose --project-directory")
	harness.AssertContains(t, logs, " -p proxy ")
	harness.AssertContains(t, logs, " down")
	harness.AssertContains(t, logs, " ps")
	harness.AssertContains(t, logs, " logs")
	harness.AssertContains(t, logs, " pull")
}
