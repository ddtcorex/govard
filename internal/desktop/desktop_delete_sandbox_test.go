package desktop_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/deploy"
	"govard/internal/desktop"
)

func TestDeleteProjectRemovesItsSandbox(t *testing.T) {
	desktop.ResetStateForTest()
	t.Setenv("GOVARD_HOME_DIR", t.TempDir())
	root := t.TempDir()
	writeDesktopProjectConfigForTest(t, root, "sample-project", "generic", "sample-project.test")
	registerDesktopProjectForTest(t, root, "sample-project", "sample-project.test", "generic")
	container := deploy.SandboxContainerName("sample-project", root)
	state := deploy.SandboxStateDir(root)
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}

	shimDir := t.TempDir()
	log := filepath.Join(shimDir, "docker.log")
	script := "#!/bin/sh\necho \"$@\" >> \"" + log + "\"\n" +
		"case \"$*\" in *inspect*Running*) echo true ;; esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(shimDir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	if _, err := desktop.NewApp().Environment.DeleteProject(root); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}

	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	removed := false
	for _, call := range strings.Split(string(calls), "\n") {
		if strings.HasPrefix(call, "rm ") && strings.HasSuffix(call, container) {
			removed = true
		}
	}
	if !removed {
		t.Errorf("the sandbox container %s was not removed; docker calls:\n%s", container, calls)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Errorf("the sandbox state directory is still there: %v", err)
	}
}
