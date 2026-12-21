//go:build integration
// +build integration

package integration

import (
	"os"
	"path/filepath"
	"testing"

	"govard/internal/engine"

	"gopkg.in/yaml.v3"

	"govard/tests/integration/harness"
)

func mergeEnvSlices(base []string, extra []string) []string {
	merged := append([]string{}, base...)
	merged = append(merged, extra...)
	return merged
}

func addTestRemotesToGovardConfig(t *testing.T, projectDir string) {
	t.Helper()

	config, _, err := engine.LoadConfigFromDir(projectDir, true)
	if err != nil {
		t.Fatalf("load govard config: %v", err)
	}

	config.Remotes = map[string]engine.RemoteConfig{
		"dev": {
			Host: "dev.example.com",
			User: "deploy",
			Path: "/var/www/html",
			Capabilities: &engine.RemoteCapabilities{
				Files: engine.BoolPtr(true),
				Media: engine.BoolPtr(true),
				DB:    engine.BoolPtr(true),
			},
		},
		"staging": {
			Host: "staging.example.com",
			User: "deploy",
			Path: "/srv/www/staging",
			Capabilities: &engine.RemoteCapabilities{
				Files: engine.BoolPtr(true),
				Media: engine.BoolPtr(true),
				DB:    engine.BoolPtr(true),
			},
		},
	}

	encoded, err := yaml.Marshal(&config)
	if err != nil {
		t.Fatalf("marshal updated govard config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, ".govard.yml"), encoded, 0o644); err != nil {
		t.Fatalf("write .govard.yml remotes: %v", err)
	}
}

func TestMagentoThreeEnvironmentInitBootstrapAndSyncOptions(t *testing.T) {
	env := harness.NewTestEnvironment(t)

	localProject := env.CreateProjectFromFixture(t, "magento2/options-local", "m2-local")
	devProject := env.CreateProjectFromFixture(t, "magento2/options-dev", "m2-dev")
	stagingProject := env.CreateProjectFromFixture(t, "magento2/options-staging", "m2-staging")

	projects := []string{localProject, devProject, stagingProject}
	for _, projectDir := range projects {
		initResult := env.RunGovard(t, projectDir, "init", "--framework", "magento2")
		initResult.AssertSuccess(t)

		configPath := filepath.Join(projectDir, ".govard.yml")
		configData, err := os.ReadFile(configPath)
		if err != nil {
			t.Fatalf("expected .govard.yml after init at %s: %v", configPath, err)
		}
		harness.AssertContains(t, string(configData), "framework: magento2")

		addTestRemotesToGovardConfig(t, projectDir)

		autoloadPath := filepath.Join(projectDir, "vendor", "autoload.php")
		if err := os.MkdirAll(filepath.Dir(autoloadPath), 0o755); err != nil {
			t.Fatalf("create vendor dir: %v", err)
		}
		if err := os.WriteFile(autoloadPath, []byte("<?php\n"), 0o644); err != nil {
			t.Fatalf("write vendor/autoload.php fixture: %v", err)
		}
	}

	seedDumpPath := filepath.Join(stagingProject, "fixtures", "seed.sql")
	if err := os.MkdirAll(filepath.Dir(seedDumpPath), 0o755); err != nil {
		t.Fatalf("create dump fixture dir: %v", err)
	}
	if err := os.WriteFile(seedDumpPath, []byte("CREATE TABLE seed_env(id INT);\n"), 0o644); err != nil {
		t.Fatalf("write dump fixture: %v", err)
	}

	shim := env.SetupRuntimeShims(t, map[string]int{"docker": 0, "ssh": 0, "rsync": 0})
	extraEnv := mergeEnvSlices(shim.Env(), harness.IsolatedHomeEnv(t))

	localBootstrap := env.RunGovardWithEnv(
		t,
		localProject,
		extraEnv,
		"bootstrap",
		"--clone",
		"--code-only",
		"--environment", "dev",
		"--no-up",
		"--no-composer",
		"--no-admin",
		"--yes",
	)
	localBootstrap.AssertSuccess(t)

	devBootstrap := env.RunGovardWithEnv(
		t,
		devProject,
		extraEnv,
		"bootstrap",
		"--clone",
		"--code-only",
		"--environment", "staging",
		"--no-up",
		"--no-composer",
		"--no-admin",
		"--yes",
	)
	devBootstrap.AssertSuccess(t)

	stagingBootstrap := env.RunGovardWithEnv(
		t,
		stagingProject,
		extraEnv,
		"bootstrap",
		"--clone",
		"--environment", "dev",
		"--no-up",
		"--no-media",
		"--db-dump", "fixtures/seed.sql",
		"--yes",
	)
	stagingBootstrap.AssertSuccess(t)

	bootstrapLogs := shim.ReadLog(t)
	harness.AssertContains(t, bootstrapLogs, "deploy@dev.example.com:'/var/www/html/'")
	harness.AssertContains(t, bootstrapLogs, "deploy@staging.example.com:'/srv/www/staging/'")
	harness.AssertContains(t, bootstrapLogs, "docker|exec -i -e MYSQL_PWD")

	syncPlan := env.RunGovardWithEnv(
		t,
		localProject,
		extraEnv,
		"sync",
		"--source", "staging",
		"--destination", "local",
		"--full",
		"--path", "app/code",
		"--include", "app/*",
		"--exclude", "vendor/",
		"--delete",
		"--plan",
	)
	syncPlan.AssertSuccess(t)
	planOut := syncPlan.Stdout
	harness.AssertContains(t, planOut, "Synchronization Plan Review")
	harness.AssertContains(t, planOut, "Scopes:      files, media (all), db")
	harness.AssertContains(t, planOut, "Path Filter: app/code")
	harness.AssertContains(t, planOut, "Includes:    app/*")
	harness.AssertContains(t, planOut, "Excludes:    vendor/")
	harness.AssertContains(t, planOut, "Delete Mode: Enabled")

	syncRun := env.RunGovardWithEnv(
		t,
		localProject,
		extraEnv,
		"sync",
		"--source", "dev",
		"--destination", "local",
		"--file",
		"--include", "app/*",
		"--exclude", "vendor/",
		"--delete",
		"--path", "app/code",
		"--yes",
	)
	syncRun.AssertSuccess(t)

	syncLogs := shim.ReadLog(t)
	harness.AssertContains(t, syncLogs, "rsync|")
	harness.AssertContains(t, syncLogs, "--include app/*")
	harness.AssertContains(t, syncLogs, "--exclude vendor/")
	harness.AssertContains(t, syncLogs, "--delete")
	harness.AssertContains(t, syncLogs, "deploy@dev.example.com:'/var/www/html/app/code/'")
}
