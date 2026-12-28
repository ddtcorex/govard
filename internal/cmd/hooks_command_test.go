package cmd_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"govard/internal/cmd"
	"govard/internal/engine"
	"govard/internal/testutil"
)

const hooksProject = "project_name: hooks-demo\ndomain: hooks-demo.test\nframework: wordpress\n"

// stubComposeForHooks runs the real hook runner while nothing reaches Docker or
// the proxy. It returns the compose calls made.
func stubComposeForHooks(t *testing.T, onCompose func()) *[][]string {
	t.Helper()
	calls := &[][]string{}
	record := func(string) error { return nil }
	register := func([]string, string) error { return nil }
	t.Cleanup(cmd.SetEnvDependenciesForTest(cmd.EnvDependenciesForTest{
		RunCompose: func(_ context.Context, opts engine.ComposeOptions) error {
			*calls = append(*calls, opts.Args)
			if onCompose != nil {
				onCompose()
			}
			return nil
		},
		RegisterDomains:           register,
		UnregisterDomain:          record,
		RegisterSearchDomains:     register,
		UnregisterSearchDomain:    record,
		RegisterRabbitMQDomains:   register,
		UnregisterRabbitMQDomain:  record,
		AddHostsEntry:             record,
		RemoveHostsEntry:          record,
		IsDomainResolvableLocally: func(string) bool { return true },
		RunHooks:                  engine.RunHooks,
		RefreshPMAActiveProjects:  func() error { return nil },
	}))
	return calls
}

// runGovard runs one command in-process, with os.Args set as a shell would,
// because `env <command>` reads its arguments from there.
func runGovard(t *testing.T, args ...string) (string, error) {
	t.Helper()
	original := os.Args
	os.Args = append([]string{"govard"}, args...)
	defer func() { os.Args = original }()
	command := cmd.RootCommandForTest()
	command.SetArgs(args)
	out := &bytes.Buffer{}
	command.SetOut(out)
	command.SetErr(io.Discard)
	defer func() {
		command.SetOut(nil)
		command.SetErr(nil)
		command.SetArgs(nil)
	}()
	err := command.Execute()
	return out.String(), err
}

func hookProject(t *testing.T, extra string) string {
	t.Helper()
	root := t.TempDir()
	testutil.Chdir(t, root)
	t.Setenv("GOVARD_HOME_DIR", t.TempDir())
	t.Setenv("GOVARD_ENV", "")
	testutil.WriteRuntimeConfig(t, root, hooksProject+extra)
	return root
}

func unsetSkipHooks(t *testing.T) {
	t.Helper()
	t.Setenv("GOVARD_SKIP_HOOKS", "")
	_ = os.Unsetenv("GOVARD_SKIP_HOOKS")
}

func TestSkipHooksReachesSubcommands(t *testing.T) {
	hookProject(t, "hooks:\n  pre_stop:\n    - run: touch ran\n")
	unsetSkipHooks(t)
	var seen string
	stubComposeForHooks(t, func() { seen = os.Getenv("GOVARD_SKIP_HOOKS") })

	ran := func(args ...string) bool {
		_ = os.Remove("ran")
		seen = ""
		if _, err := runGovard(t, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		_, err := os.Stat("ran")
		return err == nil
	}

	for _, args := range [][]string{
		{"down", "--skip-hooks"},
		{"--skip-hooks", "down"},
		{"env", "stop", "--skip-hooks"},
	} {
		if ran(args...) {
			t.Errorf("%v ran the hook", args)
		}
		if seen != "true" {
			t.Errorf("%v: a child process would see GOVARD_SKIP_HOOKS=%q", args, seen)
		}
		if value, set := os.LookupEnv("GOVARD_SKIP_HOOKS"); set {
			t.Errorf("%v left GOVARD_SKIP_HOOKS=%q behind", args, value)
		}
		if !ran("down") {
			t.Errorf("after %v a plain down skipped the hook", args)
		}
		if !ran("env", "stop") {
			t.Errorf("after %v a plain env stop skipped the hook", args)
		}
	}

	t.Setenv("GOVARD_SKIP_HOOKS", "1")
	if ran("down") {
		t.Error("GOVARD_SKIP_HOOKS=1 did not skip")
	}
	for _, args := range [][]string{{"down", "--skip-hooks=false"}, {"env", "stop", "--skip-hooks=false"}} {
		if !ran(args...) {
			t.Errorf("%v must win over the variable", args)
		}
	}
	if got := os.Getenv("GOVARD_SKIP_HOOKS"); got != "1" {
		t.Errorf("the caller's variable is %q after the run, want 1", got)
	}
}

func TestSkipHooksFlagNotForwardedToCompose(t *testing.T) {
	hookProject(t, "")
	unsetSkipHooks(t)
	calls := stubComposeForHooks(t, nil)

	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"down", "--skip-hooks", "-v"}, []string{"down", "-v", "--remove-orphans"}},
		{[]string{"env", "--skip-hooks", "stop"}, []string{"stop"}},
		{[]string{"env", "stop", "--skip-hooks=true"}, []string{"stop"}},
		{[]string{"ps", "--skip-hooks"}, []string{"ps"}},
		{[]string{"ps", "--", "--skip-hooks"}, []string{"ps", "--", "--skip-hooks"}},
		{[]string{"env", "ps", "--", "--skip-hooks"}, []string{"ps", "--", "--skip-hooks"}},
	} {
		*calls = nil
		if _, err := runGovard(t, tc.args...); err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		if len(*calls) != 1 || !slices.Equal((*calls)[0], tc.want) {
			t.Errorf("%v sent compose %q, want %q", tc.args, *calls, tc.want)
		}
	}
}

func TestHooksListShowsSourceAndState(t *testing.T) {
	root := hookProject(t, `hooks:
  post_up:
    - {name: build, run: team-build, service: php}
    - {name: notify, run: team-notify, optional: true}
`)
	unsetSkipHooks(t)
	global := filepath.Join(os.Getenv("GOVARD_HOME_DIR"), "hooks.yml")
	if err := os.WriteFile(global, []byte("hooks:\n  post_up:\n    - {name: hello, run: hi}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	local := "hooks:\n  post_up:\n    - {name: build, run: my-build}\n    - {name: hello, disabled: true}\n"
	if err := os.WriteFile(filepath.Join(root, ".govard.local.yml"), []byte(local), 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := runGovard(t, "hooks", "list", "post_up", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Skipped bool `json:"skipped"`
		Hooks   []struct {
			Event, Step, Run, Target, State, Source string
			Optional                                bool
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(out), &document); err != nil {
		t.Fatalf("not one JSON document: %v\n%s", err, out)
	}
	var got []string
	for _, hook := range document.Hooks {
		optional := ""
		if hook.Optional {
			optional = " optional"
		}
		got = append(got, strings.Join([]string{hook.Event, hook.Step, hook.Target, hook.State, hook.Source}, " ")+optional)
	}
	want := []string{
		"post_up hello host replaced " + global,
		"post_up hello host disabled .govard.local.yml",
		"post_up build php replaced .govard.yml",
		"post_up build host active .govard.local.yml",
		"post_up notify host active .govard.yml optional",
	}
	if !slices.Equal(got, want) || document.Skipped {
		t.Fatalf("skipped=%v\n got %q\nwant %q", document.Skipped, got, want)
	}

	text, err := runGovard(t, "hooks", "list", "--skip-hooks", "--json=false")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"skipped", "EVENT", "post_up", "replaced", global} {
		if !strings.Contains(text, want) {
			t.Errorf("table lacks %q:\n%s", want, text)
		}
	}

	if _, err := runGovard(t, "hooks", "list", "post-up"); err == nil || !strings.Contains(err.Error(), "post_up") {
		t.Errorf("unknown event: error = %v, want the valid names", err)
	}
}

func TestConfigSetKeepsLocalHooksOut(t *testing.T) {
	root := hookProject(t, "")
	global := filepath.Join(os.Getenv("GOVARD_HOME_DIR"), "hooks.yml")
	if err := os.WriteFile(global, []byte("hooks:\n  post_up:\n    - run: global-only\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	local := "hooks:\n  post_up:\n    - run: local-only\n"
	if err := os.WriteFile(filepath.Join(root, ".govard.local.yml"), []byte(local), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runGovard(t, "config", "set", "domain", "other.test"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, ".govard.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "other.test") || strings.Contains(string(data), "-only") {
		t.Fatalf("rewritten .govard.yml:\n%s", data)
	}
}

func TestProfileTuneKeepsLocalHooksOut(t *testing.T) {
	root := hookProject(t, "hooks:\n  post_up:\n    - run: team-step\n")
	local := "hooks:\n  post_up:\n    - run: local-only\n"
	if err := os.WriteFile(filepath.Join(root, ".govard.local.yml"), []byte(local), 0o600); err != nil {
		t.Fatal(err)
	}
	if result := cmd.TuneProjectProfileForTest(); result.Status != cmd.DoctorFixStatusApplied {
		t.Fatalf("tune: %+v", result)
	}
	data, err := os.ReadFile(filepath.Join(root, ".govard.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "team-step") || strings.Contains(string(data), "local-only") {
		t.Fatalf("rewritten .govard.yml:\n%s", data)
	}
}
