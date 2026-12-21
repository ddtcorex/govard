package magento2_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/engine"
	"govard/internal/frameworks/magento2"
	"govard/internal/testutil"

	"github.com/pterm/pterm"
)

func TestPrepareLumaDeploysEachLessThemeSource(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFrontendSyncLumaRoot(t, root)
	config := frontendSyncRenderConfig()
	composePath := "/generated/frontend.yml"

	var composeCalls []string
	var execCalls [][]string
	restoreCompose := magento2.SetFrontendPrepareComposeRunnerForTest(func(_ context.Context, gotRoot string, gotConfig engine.Config, gotComposePath string) (string, error) {
		composeCalls = append(composeCalls, gotRoot+"|"+gotConfig.ProjectName+"|"+gotComposePath)
		return `{"luma":{"area":"frontend","name":"Magento/luma","locale":"en_US","files":["css/styles-m","css/styles-l"],"dsl":"less"},"x":{"area":"frontend","name":"Acme/x","locale":"fr_FR","files":["css/styles-m"],"dsl":"sass"}}`, nil
	})
	defer restoreCompose()
	restoreExec := magento2.SetFrontendPrepareDockerExecForTest(func(_ context.Context, args []string) error {
		execCalls = append(execCalls, append([]string(nil), args...))
		return nil
	})
	defer restoreExec()

	if err := magento2.PrepareFrontendRuntime(context.Background(), root, config, composePath); err != nil {
		t.Fatalf("prepare frontend runtime: %v", err)
	}
	if len(composeCalls) != 1 || composeCalls[0] != root+"|"+config.ProjectName+"|"+composePath {
		t.Fatalf("compose calls = %#v", composeCalls)
	}
	if len(execCalls) != 1 {
		t.Fatalf("exec calls = %d, want 1: %#v", len(execCalls), execCalls)
	}
	joined := strings.Join(execCalls[0], " ")
	wantSuffix := "dev:source-theme:deploy css/styles-m css/styles-l --type=less --locale=en_US --area=frontend --theme=Magento/luma"
	if !strings.HasSuffix(joined, wantSuffix) {
		t.Fatalf("exec args = %q, want suffix %q", joined, wantSuffix)
	}
}

func TestPrepareLumaRejectsThemeWithoutName(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFrontendSyncLumaRoot(t, root)
	config := frontendSyncRenderConfig()

	restoreCompose := magento2.SetFrontendPrepareComposeRunnerForTest(func(context.Context, string, engine.Config, string) (string, error) {
		return `{"broken":{"area":"frontend","locale":"en_US","files":["css/styles-m"],"dsl":"less"}}`, nil
	})
	defer restoreCompose()
	restoreExec := magento2.SetFrontendPrepareDockerExecForTest(func(context.Context, []string) error {
		t.Fatal("no theme command should run when a theme has no name")
		return nil
	})
	defer restoreExec()

	err := magento2.PrepareFrontendRuntime(context.Background(), root, config, "/generated/frontend.yml")
	if err == nil {
		t.Fatal("expected a nameless Luma theme to be rejected")
	}
	if !strings.Contains(err.Error(), "broken") {
		t.Fatalf("error = %v, want the theme key", err)
	}
}

func TestPrepareLumaWrapsInvalidThemeJSON(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFrontendSyncLumaRoot(t, root)
	config := frontendSyncRenderConfig()

	restoreCompose := magento2.SetFrontendPrepareComposeRunnerForTest(func(context.Context, string, engine.Config, string) (string, error) {
		return "not json", nil
	})
	defer restoreCompose()

	err := magento2.PrepareFrontendRuntime(context.Background(), root, config, "/generated/frontend.yml")
	if err == nil {
		t.Fatal("expected invalid theme JSON to be rejected")
	}
	if !strings.Contains(err.Error(), "read Luma theme config") {
		t.Fatalf("error = %v, want read Luma theme config", err)
	}
}

func TestPrepareHyvaCreatesNodeModulesMountPoints(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFrontendSyncTheme(t, root, "VendorA", "ThemeA", "theme-lock-a")
	testutil.WriteFrontendSyncThemeWithoutBrowserSync(t, root, "VendorB", "ThemeB", "theme-lock-b")
	config := frontendSyncRenderConfig()

	restoreCompose := magento2.SetFrontendPrepareComposeRunnerForTest(func(context.Context, string, engine.Config, string) (string, error) {
		t.Fatal("Hyva prepare must not run the compose theme reader")
		return "", nil
	})
	defer restoreCompose()
	restoreExec := magento2.SetFrontendPrepareDockerExecForTest(func(context.Context, []string) error {
		t.Fatal("Hyva prepare must not run docker exec")
		return nil
	})
	defer restoreExec()

	if err := magento2.PrepareFrontendRuntime(context.Background(), root, config, "/generated/frontend.yml"); err != nil {
		t.Fatalf("Hyva prepare = %v, want nil", err)
	}

	paths := []string{
		filepath.Join(root, "app", "design", "frontend", "VendorA", "ThemeA", "web", "tailwind", "node_modules"),
		filepath.Join(root, "app", "design", "frontend", "VendorB", "ThemeB", "web", "tailwind", "node_modules"),
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("expected node_modules at %s: %v", path, err)
		}
		if !info.IsDir() {
			t.Fatalf("%s is not a directory", path)
		}
		if got := info.Mode().Perm(); got != 0o755 {
			t.Errorf("%s mode = %o, want 755", path, got)
		}
		uid, err := engine.FileOwnerUID(path)
		if err != nil {
			t.Fatalf("read owner of %s: %v", path, err)
		}
		if uid != os.Getuid() {
			t.Errorf("%s owner uid = %d, want %d", path, uid, os.Getuid())
		}
	}
}

func TestPrepareLumaCreatesRootNodeModules(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFrontendSyncLumaRoot(t, root)
	config := frontendSyncRenderConfig()

	nodeModules := filepath.Join(root, "node_modules")
	checked := false
	restoreCompose := magento2.SetFrontendPrepareComposeRunnerForTest(func(context.Context, string, engine.Config, string) (string, error) {
		info, err := os.Stat(nodeModules)
		if err != nil {
			t.Fatalf("root node_modules must exist before the compose run: %v", err)
		}
		if !info.IsDir() {
			t.Fatalf("%s is not a directory", nodeModules)
		}
		if got := info.Mode().Perm(); got != 0o755 {
			t.Errorf("%s mode = %o, want 755", nodeModules, got)
		}
		uid, err := engine.FileOwnerUID(nodeModules)
		if err != nil {
			t.Fatalf("read owner of %s: %v", nodeModules, err)
		}
		if uid != os.Getuid() {
			t.Errorf("%s owner uid = %d, want %d", nodeModules, uid, os.Getuid())
		}
		checked = true
		return `{}`, nil
	})
	defer restoreCompose()
	restoreExec := magento2.SetFrontendPrepareDockerExecForTest(func(context.Context, []string) error {
		t.Fatal("no Luma theme command should run for an empty theme map")
		return nil
	})
	defer restoreExec()

	if err := magento2.PrepareFrontendRuntime(context.Background(), root, config, "/generated/frontend.yml"); err != nil {
		t.Fatalf("Luma prepare = %v, want nil", err)
	}
	if !checked {
		t.Fatal("compose theme reader was never called")
	}
}

func TestPrepareKeepsExistingNodeModules(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFrontendSyncLumaRoot(t, root)
	config := frontendSyncRenderConfig()

	nodeModules := filepath.Join(root, "node_modules")
	if err := os.MkdirAll(nodeModules, 0o755); err != nil {
		t.Fatalf("create node_modules: %v", err)
	}
	marker := filepath.Join(nodeModules, "existing.txt")
	if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	restoreCompose := magento2.SetFrontendPrepareComposeRunnerForTest(func(context.Context, string, engine.Config, string) (string, error) {
		return `{}`, nil
	})
	defer restoreCompose()
	restoreExec := magento2.SetFrontendPrepareDockerExecForTest(func(context.Context, []string) error {
		return nil
	})
	defer restoreExec()

	if err := magento2.PrepareFrontendRuntime(context.Background(), root, config, "/generated/frontend.yml"); err != nil {
		t.Fatalf("Luma prepare = %v, want nil", err)
	}
	content, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("existing file inside node_modules was removed: %v", err)
	}
	if string(content) != "keep" {
		t.Fatalf("existing file content = %q, want keep", content)
	}
}

func TestPrepareWarnsOnUnwritableNodeModules(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to a 0555 directory")
	}
	root := t.TempDir()
	testutil.WriteFrontendSyncLumaRoot(t, root)
	config := frontendSyncRenderConfig()

	nodeModules := filepath.Join(root, "node_modules")
	if err := os.MkdirAll(nodeModules, 0o555); err != nil {
		t.Fatalf("create node_modules: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(nodeModules, 0o755) })

	var warning strings.Builder
	originalWarning := pterm.Warning
	pterm.Warning.Writer = &warning
	defer func() { pterm.Warning = originalWarning }()

	restoreCompose := magento2.SetFrontendPrepareComposeRunnerForTest(func(context.Context, string, engine.Config, string) (string, error) {
		return `{}`, nil
	})
	defer restoreCompose()
	restoreExec := magento2.SetFrontendPrepareDockerExecForTest(func(context.Context, []string) error {
		return nil
	})
	defer restoreExec()

	if err := magento2.PrepareFrontendRuntime(context.Background(), root, config, "/generated/frontend.yml"); err != nil {
		t.Fatalf("Luma prepare = %v, want nil (warning only)", err)
	}
	got := warning.String()
	if !strings.Contains(got, "chown -R") || !strings.Contains(got, "$(id -u):$(id -g)") || !strings.Contains(got, nodeModules) {
		t.Fatalf("warning = %q, want chown -R with the node_modules path %s", got, nodeModules)
	}
}
