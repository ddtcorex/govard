package engine_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"govard/internal/engine"
	"govard/internal/testutil"
)

const fileProjectConfig = "project_name: demo\ndomain: demo.test\nframework: wordpress\n"

// fileProject is a project in a new working directory with its own Govard home.
func fileProject(t *testing.T, hooks string) (root, home string) {
	t.Helper()
	root, home = t.TempDir(), t.TempDir()
	t.Setenv("GOVARD_HOME_DIR", home)
	t.Setenv("GOVARD_ENV", "")
	t.Chdir(root)
	testutil.WriteRuntimeConfig(t, root, fileProjectConfig+hooks)
	return root, home
}

func writeHookFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func projectHooks(root string) string { return filepath.Join(root, ".govard", "hooks") }

func runEvent(t *testing.T, event string, stderr io.Writer) (string, error) {
	t.Helper()
	_ = os.Remove("order")
	config, _, err := engine.LoadConfigFromDirWithProfile(".", true, "")
	if err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	err = engine.RunHooks(config, engine.HookRun{Event: event, Stdout: &stdout, Stderr: stderr})
	if strings.Contains(stdout.String(), "from-file") {
		t.Errorf("file output on stdout: %q", stdout.String())
	}
	data, _ := os.ReadFile("order")
	return string(data), err
}

func TestHookFileOrder(t *testing.T) {
	root, home := fileProject(t, "hooks:\n  post_up:\n    - run: echo yaml >> order\n")
	writeHookFile(t, filepath.Join(home, "hooks"), "post_up.sh", "echo global >> order\n")
	writeHookFile(t, projectHooks(root), "post_up.sh", "echo project >> order; echo from-file\n")
	writeHookFile(t, projectHooks(root), "helper.sh", "echo helper >> order\n")
	var stderr bytes.Buffer
	got, err := runEvent(t, "post_up", &stderr)
	if err != nil || got != "global\nyaml\nproject\n" {
		t.Fatalf("order %q, err %v", got, err)
	}
	if !strings.Contains(stderr.String(), "from-file") {
		t.Errorf("stderr = %q", stderr.String())
	}

	// A directory that is not a project runs only the global file.
	if err := os.Remove(filepath.Join(root, ".govard.yml")); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove("order")
	if err := engine.RunHooks(engine.Config{}, engine.HookRun{Event: "post_up", OutsideProject: true, Stdout: io.Discard, Stderr: io.Discard}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile("order"); string(data) != "global\n" {
		t.Errorf("outside a project: %q", data)
	}
}

func TestHookFileCalledFromYAMLRunsOnce(t *testing.T) {
	root, home := fileProject(t, "hooks:\n  pre_up:\n    - run: bash .govard/hooks/pre_up.sh\n")
	writeHookFile(t, projectHooks(root), "pre_up.sh", "echo project >> order\n")
	writeHookFile(t, filepath.Join(home, "hooks"), "pre_up.sh", "echo global >> order\n")
	got, err := runEvent(t, "pre_up", io.Discard)
	if err != nil || got != "global\nproject\n" {
		t.Fatalf("order %q, err %v: the project file runs once, the global one still runs", got, err)
	}
	files, err := engine.DiscoverHookFiles(root, "pre_up")
	if err != nil || len(files) != 2 || files[0].State != engine.HookStateActive || files[1].State != engine.HookStateCalledFromYAML {
		t.Fatalf("files %+v, err %v", files, err)
	}

	// A call to the global file must not turn the project file off.
	testutil.WriteRuntimeConfig(t, root, fileProjectConfig+"hooks:\n  pre_up:\n    - run: bash \"$HOME\"/.govard/hooks/pre_up.sh || true\n")
	got, err = runEvent(t, "pre_up", io.Discard)
	if err != nil || !strings.HasSuffix(got, "project\n") || strings.Contains(got, "global") {
		t.Fatalf("order %q, err %v", got, err)
	}
}

func TestDisabledYAMLStepDoesNotStartItsFile(t *testing.T) {
	root, _ := fileProject(t, "hooks:\n  post_up:\n    - {name: build, run: bash .govard/hooks/post_up.sh}\n")
	writeHookFile(t, projectHooks(root), "post_up.sh", "echo project >> order\n")
	local := "hooks:\n  post_up:\n    - {name: build, disabled: true}\n"
	if err := os.WriteFile(filepath.Join(root, ".govard.local.yml"), []byte(local), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := runEvent(t, "post_up", io.Discard); err != nil || got != "" {
		t.Fatalf("order %q, err %v", got, err)
	}
}

func TestDisabledFileNameTurnsFileOff(t *testing.T) {
	root, home := fileProject(t, "hooks:\n  post_up:\n    - {name: post_up.sh, disabled: true}\n")
	writeHookFile(t, projectHooks(root), "post_up.sh", "echo project >> order\n")
	writeHookFile(t, filepath.Join(home, "hooks"), "post_up.sh", "echo global >> order\n")
	if got, err := runEvent(t, "post_up", io.Discard); err != nil || got != "" {
		t.Fatalf("order %q, err %v", got, err)
	}
}

func TestHookFileServiceHeader(t *testing.T) {
	args, stdin := fakeDocker(t, "echo from-file")
	root, _ := fileProject(t, "")
	content := "#!/usr/bin/env bash\n## Service: php\necho hi\n"
	writeHookFile(t, projectHooks(root), "post_up.sh", content)
	var stderr bytes.Buffer
	if _, err := runEvent(t, "post_up", &stderr); err != nil {
		t.Fatal(err)
	}
	if got := args(); !strings.Contains(got, "\nphp\nbash\n-c\n"+content) {
		t.Errorf("docker args:\n%s", got)
	}
	if stdin() != "" || !strings.Contains(stderr.String(), "from-file") {
		t.Errorf("stdin %q, stderr %q", stdin(), stderr.String())
	}

	writeHookFile(t, projectHooks(root), "post_up.sh", "## Service: php\necho hi\n")
	if _, err := runEvent(t, "post_up", io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(args(), "\nphp\nsh\n-c\n") {
		t.Errorf("without a bash shebang:\n%s", args())
	}

	writeHookFile(t, projectHooks(root), "pre_up.sh", "## Service: php\necho hi\n")
	if _, err := runEvent(t, "pre_up", io.Discard); err == nil || !strings.Contains(err.Error(), "pre_up.sh") || !strings.Contains(err.Error(), "service") {
		t.Errorf("service before containers exist: %v", err)
	}
}

func TestCRLFHookFileIsReported(t *testing.T) {
	root, _ := fileProject(t, "")
	writeHookFile(t, projectHooks(root), "post_up.sh", "## Service: php\r\necho hi\r\n")
	_, err := runEvent(t, "post_up", io.Discard)
	if err == nil || !strings.Contains(err.Error(), "post_up.sh") || !strings.Contains(err.Error(), "CRLF") {
		t.Fatalf("error = %v", err)
	}
}

func TestHookFileNames(t *testing.T) {
	root, home := fileProject(t, "")
	writeHookFile(t, projectHooks(root), "post_upp.sh", "")
	writeHookFile(t, projectHooks(root), "lib.sh", "")
	writeHookFile(t, filepath.Join(home, "hooks"), "pre_snapshot_restore.sh", "")
	if got, want := engine.HookFileEvents(root), []string{"post_upp", "pre_snapshot_restore"}; !slices.Equal(got, want) {
		t.Fatalf("HookFileEvents = %v, want %v", got, want)
	}
	files, err := engine.DiscoverHookFiles(root, "post_upp")
	if err != nil || len(files) != 1 || files[0].State != engine.HookStateUnknown {
		t.Fatalf("files %+v, err %v", files, err)
	}
}
