//go:build integration
// +build integration

package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/tests/integration/harness"
)

func TestExtensionsAndCustomCommandsLifecycle(t *testing.T) {
	env := harness.NewTestEnvironment(t)
	projectDir := env.CreateProjectFromFixture(t, "magento2/options-local", "extensions-custom-m2")

	initResult := env.RunGovard(t, projectDir, "extensions", "init")
	initResult.AssertSuccess(t)
	harness.AssertContains(t, initResult.Stdout+initResult.Stderr, "Extension contract scaffolded")

	requiredFiles := []string{
		filepath.Join(projectDir, ".govard", ".govard.local.yml"),
		filepath.Join(projectDir, ".govard", "docker-compose.override.yml"),
		filepath.Join(projectDir, ".govard", "hooks", "pre_up.sh"),
		filepath.Join(projectDir, ".govard", "commands", "hello"),
	}
	for _, path := range requiredFiles {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected scaffold file %s: %v", path, err)
		}
	}

	listResult := env.RunGovard(t, projectDir, "custom", "list")
	listResult.AssertSuccess(t)
	harness.AssertContains(t, listResult.Stdout+listResult.Stderr, "hello")

	helloResult := env.RunGovard(t, projectDir, "custom", "hello", "one", "two")
	helloResult.AssertSuccess(t)
	harness.AssertContains(t, helloResult.Stdout, "Hello from .govard/commands/hello")
	harness.AssertContains(t, helloResult.Stdout, "Args: one two")

	subdirectory := filepath.Join(projectDir, "app")
	if err := os.MkdirAll(subdirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	rootLevel := env.RunGovard(t, subdirectory, "hello", "three")
	rootLevel.AssertSuccess(t)
	harness.AssertContains(t, rootLevel.Stdout, "Args: three")

	fallbackPath := filepath.Join(projectDir, ".govard", "commands", "fallback")
	fallbackScript := "#!/usr/bin/env bash\nset -euo pipefail\necho \"fallback:$*\"\n"
	if err := os.WriteFile(fallbackPath, []byte(fallbackScript), 0o644); err != nil {
		t.Fatalf("failed to write fallback script: %v", err)
	}
	fallbackResult := env.RunGovard(t, projectDir, "custom", "fallback", "alpha")
	fallbackResult.AssertSuccess(t)
	harness.AssertContains(t, fallbackResult.Stdout, "fallback:alpha")

	helloPath := filepath.Join(projectDir, ".govard", "commands", "hello")
	customHello := "#!/usr/bin/env bash\nset -euo pipefail\necho 'custom hello preserved'\n"
	if err := os.WriteFile(helloPath, []byte(customHello), 0o755); err != nil {
		t.Fatalf("failed to customize hello command: %v", err)
	}

	withoutForce := env.RunGovard(t, projectDir, "extensions", "init")
	withoutForce.AssertSuccess(t)
	harness.AssertContains(t, withoutForce.Stdout+withoutForce.Stderr, "No files changed")

	helloContent, err := os.ReadFile(helloPath)
	if err != nil {
		t.Fatalf("failed to read hello script: %v", err)
	}
	if !strings.Contains(string(helloContent), "custom hello preserved") {
		t.Fatalf("expected custom hello script to be preserved without --force, got:\n%s", string(helloContent))
	}

	withForce := env.RunGovard(t, projectDir, "extensions", "init", "--force")
	withForce.AssertSuccess(t)
	harness.AssertContains(t, withForce.Stdout+withForce.Stderr, "Extension contract scaffolded")

	forcedHelloContent, err := os.ReadFile(helloPath)
	if err != nil {
		t.Fatalf("failed to read hello script after --force: %v", err)
	}
	harness.AssertContains(t, string(forcedHelloContent), "Hello from .govard/commands/hello")
}
