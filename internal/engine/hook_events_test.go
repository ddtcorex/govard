package engine_test

import (
	"bytes"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"govard/internal/engine"
	"govard/internal/testutil"
)

func TestConfigWithCommandEventLoadsWithoutCLI(t *testing.T) {
	t.Setenv("GOVARD_HOME_DIR", t.TempDir())
	root := t.TempDir()
	testutil.WriteRuntimeConfig(t, root, "project_name: demo\ndomain: demo.test\nframework: wordpress\nhooks:\n  pre_snapshot_restore:\n    - run: true\n  post_cfg_get:\n    - run: true\n")
	if _, _, err := engine.LoadConfigFromDirWithProfile(root, true, ""); err != nil {
		t.Fatalf("command events must load without the CLI: %v", err)
	}
	for _, name := range []string{"pre_up", "post_delete", "pre_down", "post_env_nope"} {
		want := name != "post_env_nope"
		if engine.ValidHookEvent(name) != want {
			t.Errorf("ValidHookEvent(%q) = %v, want %v", name, !want, want)
		}
	}
	for _, name := range []string{"pre-up", "pre_snapshot-restore", "pre_help", "pre_version", "post_hooks_list", "pre_completion", "snapshot_restore"} {
		if engine.ValidHookEvent(name) {
			t.Errorf("ValidHookEvent(%q) = true, want false", name)
		}
	}
	testutil.WriteRuntimeConfig(t, root, "project_name: demo\ndomain: demo.test\nframework: wordpress\nhooks:\n  pre-up:\n    - run: true\n")
	_, _, err := engine.LoadConfigFromDirWithProfile(root, true, "")
	if err == nil || !strings.Contains(err.Error(), "pre_snapshot_restore") || !strings.Contains(err.Error(), "post_db_import") {
		t.Fatalf("error = %v, want the built-in names and the command form", err)
	}
}

func TestActiveHookEventsAreNotFiredAgain(t *testing.T) {
	t.Setenv("GOVARD_HOME_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	t.Setenv("GOVARD_ACTIVE_HOOKS", "post_up")
	cfg := engine.Config{Hooks: map[string][]engine.HookStep{
		"pre_up":         {{Run: "echo pre up >> log"}},
		"post_up":        {{Run: "echo up >> log"}},
		"post_db_import": {{Run: `echo "import $GOVARD_ACTIVE_HOOKS" >> log`}},
	}}
	for _, event := range []string{"pre_up", "post_up", "post_db_import"} {
		if err := engine.RunHooks(cfg, engine.HookRun{Event: event, Stdout: io.Discard, Stderr: io.Discard}); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := os.ReadFile("log")
	if string(got) != "import post_up,post_db_import\n" {
		t.Fatalf("log = %q", got)
	}
}

func TestHookAliasRunsAndWarns(t *testing.T) {
	t.Setenv("GOVARD_HOME_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	run := func(hooks map[string][]engine.HookStep) (string, string) {
		_ = os.Remove("log")
		stderr := &bytes.Buffer{}
		err := engine.RunHooks(engine.Config{Hooks: hooks}, engine.HookRun{Event: "pre_config_get", Aliases: []string{"pre_cfg_get"}, Stdout: io.Discard, Stderr: stderr})
		if err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile("log")
		return string(got), stderr.String()
	}
	step := []engine.HookStep{{Run: `echo "$GOVARD_HOOK_EVENT" >> log`}}
	if got, warned := run(map[string][]engine.HookStep{"pre_cfg_get": step}); got != "pre_config_get\n" || warned != "" {
		t.Errorf("alias only: log %q, stderr %q", got, warned)
	}
	both := map[string][]engine.HookStep{"pre_config_get": {{Run: "echo canonical >> log"}}, "pre_cfg_get": {{Run: "echo alias >> log"}}}
	got, warned := run(both)
	if got != "canonical\n" || !strings.Contains(warned, "pre_cfg_get") || strings.Count(warned, "\n") != 1 {
		t.Errorf("both: log %q, stderr %q", got, warned)
	}
}

func TestHookOutsideProject(t *testing.T) {
	writeGlobalHooks(t, "hooks:\n  post_up:\n    - run: env | grep ^GOVARD_ > env.log\n  pre_up:\n    - run: true\n  pre_stop:\n    - {run: true, service: php}\n")
	t.Chdir(t.TempDir())
	t.Setenv("GOVARD_PROJECT_NAME", "")
	_ = os.Unsetenv("GOVARD_PROJECT_NAME")
	run := func(event string) error {
		return engine.RunHooks(engine.Config{}, engine.HookRun{Event: event, OutsideProject: true, Stdout: io.Discard, Stderr: io.Discard})
	}
	if err := run("post_up"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile("env.log")
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		name, _, _ := strings.Cut(line, "=")
		if strings.HasPrefix(name, "GOVARD_PROJECT") || name == "GOVARD_DOMAIN" || name == "GOVARD_FRAMEWORK" {
			names = append(names, name)
		}
	}
	if !slices.Equal(names, []string{"GOVARD_PROJECT_ROOT"}) {
		t.Errorf("project variables outside a project = %v", names)
	}
	if err := run("pre_stop"); err == nil || !strings.Contains(err.Error(), "needs a project") {
		t.Errorf("service step outside a project: error = %v", err)
	}
}
