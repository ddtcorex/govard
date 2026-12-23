package desktop_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"govard/internal/deploy"
	"govard/internal/desktop"
	"govard/internal/engine"
)

// The app never changes its working directory to a project, so every call that
// targets the sandbox must name the project root itself.
func TestDeployReadCallsUseTheSelectedProjectRoot(t *testing.T) {
	root, _, _ := writeDeployReadonlyFixture(t)
	elsewhere := t.TempDir()
	if wd, err := os.Getwd(); err != nil || wd == root {
		t.Fatalf("the working directory must not be the project: %q %v", wd, err)
	}
	t.Chdir(elsewhere)

	var roots []string
	defer deploy.StubResolveSyntheticSandboxRemoteForTest(func(ctx context.Context, projectRoot, projectName string) (engine.RemoteConfig, deploy.SandboxLiveness, error) {
		roots = append(roots, projectRoot)
		return engine.RemoteConfig{
			Host: "127.0.0.1", User: deploy.SandboxUser, Path: "/home/deployer/public_html", Sandbox: true,
			Deploy: &engine.DeployConfig{DeployPath: "/home/deployer/.deployer", Branch: "main"},
		}, deploy.SandboxLivenessRunning, nil
	})()
	defer desktop.SetDeployCoreCheckForTest(func(context.Context, deploy.Host, deploy.Options, string) error { return nil })()
	defer desktop.SetDeployPublishStrategyForTest(func(deploy.Host, deploy.Options) (string, error) { return "atomic", nil })()
	defer desktop.SetDeployLiveReleaseForTest(func(context.Context, deploy.Host) (*deploy.Release, error) { return nil, nil })()
	defer desktop.SetDeployListReleasesForTest(func(context.Context, deploy.Host) ([]deploy.ReleaseEntry, error) { return nil, nil })()

	service := desktop.NewDeployService()
	project := filepath.Clean(root)
	calls := map[string]func() error{
		"DeployPlan":   func() error { _, err := service.DeployPlan(project, "sandbox"); return err },
		"DeployCheck":  func() error { _, err := service.DeployCheck(project, "sandbox"); return err },
		"DeployStatus": func() error { _, err := service.DeployStatus(project, "sandbox"); return err },
		"ListReleases": func() error { _, err := service.ListReleases(project, "sandbox"); return err },
		// No release to roll back to on this target: only the resolution matters.
		"PreviewRollback": func() error { _, _ = service.PreviewRollback(project, "sandbox", ""); return nil },
	}
	for name, call := range calls {
		roots = nil
		if err := call(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if len(roots) == 0 {
			t.Errorf("%s never resolved the sandbox", name)
		}
		for _, got := range roots {
			if got != project {
				t.Errorf("%s resolved the sandbox from %q, want %q", name, got, project)
			}
		}
	}
}
