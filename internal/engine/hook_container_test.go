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
)

// fakeDocker puts a `docker` stand-in first on PATH. It records its arguments,
// one per line, and what it could read from stdin, then runs body.
func fakeDocker(t *testing.T, body string) (args, stdin func() string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + dir + "/args'\ncat > '" + dir + "/stdin'\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	read := func(name string) func() string {
		return func() string {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatalf("docker was not run: %v", err)
			}
			return string(data)
		}
	}
	return read("args"), read("stdin")
}

func containerHookConfig(step engine.HookStep) engine.Config {
	return engine.Config{
		ProjectName: "demo",
		Domain:      "demo.test",
		Framework:   "magento2",
		Profile:     "upgrade",
		Stack:       engine.Stack{UserID: 1001, GroupID: 1002},
		Hooks:       map[string][]engine.HookStep{engine.HookPostDeploy: {step}},
	}
}

func TestContainerHookComposeArguments(t *testing.T) {
	args, _ := fakeDocker(t, "echo from-container; echo to-err >&2")
	root := t.TempDir()
	cfg := containerHookConfig(engine.HookStep{Service: "php", Run: "bin/x --all"})
	var stdout, stderr bytes.Buffer
	err := engine.RunHooks(cfg, engine.HookRun{Event: engine.HookPostDeploy, Status: "success", Root: root, Stdout: &stdout, Stderr: &stderr})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"compose", "--project-directory", root, "-p", "demo",
		"-f", engine.ComposeFilePathWithProfile(root, "demo", "upgrade"),
		"exec", "-T", "-u", "1001:1002",
		"-e", "GOVARD_PROJECT_ROOT=" + root,
		"-e", "GOVARD_PROJECT_NAME=demo",
		"-e", "GOVARD_DOMAIN=demo.test",
		"-e", "GOVARD_FRAMEWORK=magento2",
		"-e", "GOVARD_PROFILE=upgrade",
		"-e", "GOVARD_HOOK_EVENT=post_deploy",
		"-e", "GOVARD_HOOK_STATUS=success",
		"php", "sh", "-c", "bin/x --all",
	}
	if got := strings.Split(strings.TrimSuffix(args(), "\n"), "\n"); !slices.Equal(got, want) {
		t.Fatalf("docker args:\n got %q\nwant %q", got, want)
	}
	if stdout.String() != "from-container\n" || stderr.String() != "to-err\n" {
		t.Fatalf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
	}
}

func TestContainerHookUserChoice(t *testing.T) {
	args, _ := fakeDocker(t, "")
	cfg := containerHookConfig(engine.HookStep{Service: "php", User: "root", Run: "id"})
	run := engine.HookRun{Event: engine.HookPostDeploy, Stdout: io.Discard, Stderr: io.Discard}
	if err := engine.RunHooks(cfg, run); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(args(), "\n-u\nroot\n") {
		t.Fatalf("step user not passed:\n%s", args())
	}

	cfg = containerHookConfig(engine.HookStep{Service: "php", Run: "id"})
	cfg.Stack = engine.Stack{}
	if err := engine.RunHooks(cfg, run); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(args(), "\n-u\n") {
		t.Fatalf("-u passed without a user:\n%s", args())
	}
}

func TestContainerHookDoesNotReadCallerStdin(t *testing.T) {
	_, stdin := fakeDocker(t, "")
	dump := filepath.Join(t.TempDir(), "dump.sql")
	if err := os.WriteFile(dump, []byte("DROP TABLE x;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(dump)
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdin
	os.Stdin = file
	defer func() {
		os.Stdin = original
		_ = file.Close()
	}()

	cfg := containerHookConfig(engine.HookStep{Service: "php", Run: "cat"})
	if err := engine.RunHooks(cfg, engine.HookRun{Event: engine.HookPostDeploy, Stdout: io.Discard, Stderr: io.Discard}); err != nil {
		t.Fatal(err)
	}
	if got := stdin(); got != "" {
		t.Fatalf("the hook read the caller's stdin: %q", got)
	}
}

func TestStoppedServiceErrorNamesService(t *testing.T) {
	fakeDocker(t, `echo 'service "php" is not running' >&2; exit 1`)
	cfg := containerHookConfig(engine.HookStep{Name: "reindex", Service: "php", Run: "true"})
	err := engine.RunHooks(cfg, engine.HookRun{Event: engine.HookPostDeploy, Stdout: io.Discard, Stderr: io.Discard})
	if err == nil {
		t.Fatal("expected a step failure")
	}
	for _, want := range []string{"post_deploy", "reindex", "service php", "is not running"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

func TestOptionalHookFailureContinues(t *testing.T) {
	fakeDocker(t, "exit 3")
	t.Chdir(t.TempDir())
	cfg := engine.Config{Hooks: map[string][]engine.HookStep{engine.HookPostUp: {
		{Name: "host", Run: "exit 2", Optional: true},
		{Run: "true", Service: "php", Optional: true},
		{Run: "touch next-ran"},
	}}}
	var stderr bytes.Buffer
	if err := engine.RunHooks(cfg, engine.HookRun{Event: engine.HookPostUp, Stdout: io.Discard, Stderr: &stderr}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("next-ran"); err != nil {
		t.Fatal("the step after an optional failure did not run")
	}
	for _, want := range []string{"post_up (host)", "post_up (step #2)"} {
		if got := strings.Count(stderr.String(), want); got != 1 {
			t.Errorf("%q warned %d times:\n%s", want, got, stderr.String())
		}
	}
}
