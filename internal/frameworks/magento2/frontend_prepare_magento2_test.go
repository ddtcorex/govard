package magento2_test

import (
	"context"
	"strings"
	"testing"

	"govard/internal/engine"
	"govard/internal/frameworks/magento2"
	"govard/internal/testutil"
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

func TestPrepareHyvaIsNoop(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFrontendSyncTheme(t, root, "Vendor", "Theme", "theme-lock")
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
}
