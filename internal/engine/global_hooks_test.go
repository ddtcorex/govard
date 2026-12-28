package engine_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/engine"
)

// writeGlobalHooks points the Govard home at a new directory holding hooks.yml.
func writeGlobalHooks(t *testing.T, content string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("GOVARD_HOME_DIR", home)
	path := filepath.Join(home, "hooks.yml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func postUp(steps ...engine.HookStep) engine.Config {
	return engine.Config{Hooks: map[string][]engine.HookStep{engine.HookPostUp: steps}}
}

func runPostUp(cfg engine.Config) error {
	return engine.RunHooks(cfg, engine.HookRun{Event: engine.HookPostUp, Stdout: io.Discard, Stderr: io.Discard})
}

func TestGlobalHooksRunBeforeProjectHooks(t *testing.T) {
	writeGlobalHooks(t, `hooks:
  post_up:
    - {name: first, run: echo global >> order}
    - {name: shared, run: echo replaced >> order}
    - {name: unwanted, run: echo unwanted >> order}
`)
	t.Chdir(t.TempDir())
	cfg := postUp(
		engine.HookStep{Run: "echo project >> order"},
		engine.HookStep{Name: "shared", Run: "echo override >> order"},
		engine.HookStep{Name: "unwanted", Disabled: true},
	)
	if err := runPostUp(cfg); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile("order")
	if want := "global\noverride\nproject\n"; string(got) != want {
		t.Fatalf("ran %q, want %q", got, want)
	}

	// An event with no project step still runs the global one.
	_ = os.Remove("order")
	if err := runPostUp(engine.Config{}); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile("order")
	if want := "global\nreplaced\nunwanted\n"; string(got) != want {
		t.Fatalf("ran %q, want %q", got, want)
	}
}

func TestInvalidGlobalHooksNamesFile(t *testing.T) {
	for name, content := range map[string]string{
		"syntax":  "hooks: [",
		"event":   "hooks:\n  before_up:\n    - run: 'true'\n",
		"run":     "hooks:\n  post_up:\n    - name: empty\n",
		"service": "hooks:\n  pre_up:\n    - {run: 'true', service: php}\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeGlobalHooks(t, content)
			err := runPostUp(postUp(engine.HookStep{Run: "true"}))
			if err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("error = %v, want it to name %s", err, path)
			}
		})
	}
}

func TestSkipHooksVariable(t *testing.T) {
	path := writeGlobalHooks(t, "hooks: [")
	t.Chdir(t.TempDir())
	cfg := postUp(engine.HookStep{Run: "touch ran"})
	for _, value := range []string{"1", "true"} {
		t.Setenv("GOVARD_SKIP_HOOKS", value)
		if err := runPostUp(cfg); err != nil {
			t.Fatalf("%q: %v (the global file must not be read)", value, err)
		}
		if _, err := os.Stat("ran"); err == nil {
			t.Fatalf("%q did not skip", value)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"", "0", "yes please"} {
		_ = os.Remove("ran")
		t.Setenv("GOVARD_SKIP_HOOKS", value)
		if err := runPostUp(cfg); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat("ran"); err != nil {
			t.Fatalf("%q skipped the hooks", value)
		}
	}
}
