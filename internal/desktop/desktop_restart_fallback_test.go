package desktop_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/desktop"
)

// A successful stop+recreate fallback must not swallow the original restart
// failure: without it there is no trace of why the primary path failed.
func TestDesktopPkgRestartFallbackKeepsOriginalError(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".govard.yml"), []byte("project_name: fb\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	restore := desktop.SetRunGovardCommandForDesktopForTest(func(dir string, args []string) (string, error) {
		switch strings.Join(args, " ") {
		case "env restart":
			return "", fmt.Errorf("restart boom")
		case "env stop":
			return "stopped", nil
		case "up --force-recreate --remove-orphans":
			return "up ok", nil
		}
		return "", fmt.Errorf("unexpected args: %v", args)
	})
	defer restore()

	app := desktop.NewApp()
	message, err := app.Environment.RestartEnvironment(root)
	if err != nil {
		t.Fatalf("expected fallback success, got: %v", err)
	}
	if !strings.Contains(message, "restart boom") {
		t.Fatalf("fallback message lost the original failure: %q", message)
	}
}

// A hook that fails a restart must not be worked around: recreating would do
// what pre_restart refused, or run every hook a second time after post_restart.
func TestDesktopRestartDoesNotFallBackWhenAHookFails(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".govard.yml"), []byte("project_name: fb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, failure := range []string{"pre_restart hooks failed: hook pre_restart", "post_restart hooks failed: hook post_restart", "post-up hooks failed: hook post_up"} {
		var calls []string
		restore := desktop.SetRunGovardCommandForDesktopForTest(func(dir string, args []string) (string, error) {
			calls = append(calls, strings.Join(args, " "))
			return "", fmt.Errorf("exit status 1:  ERROR  %s", failure)
		})
		_, err := desktop.NewApp().Environment.RestartEnvironment(root)
		restore()
		if err == nil || !strings.Contains(err.Error(), failure) || len(calls) != 1 {
			t.Errorf("%s: err %v, ran %q", failure, err, calls)
		}
	}
}
