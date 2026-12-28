package cmd_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"govard/internal/cli"
	"govard/internal/cmd"
	"govard/internal/engine"
	"govard/internal/testutil"

	"github.com/spf13/cobra"
)

// commandTree builds commands with published names, so that their events load.
// Each path's RunE is body.
func commandTree(body func(*cobra.Command, []string) error, paths ...string) *cobra.Command {
	root := &cobra.Command{Use: "govard", SilenceErrors: true, SilenceUsage: true}
	for _, path := range paths {
		parent := root
		names := strings.Fields(path)
		for i, name := range names {
			var child *cobra.Command
			for _, existing := range parent.Commands() {
				if existing.Name() == name {
					child = existing
				}
			}
			if child == nil {
				child = &cobra.Command{Use: name}
				if name == "config" {
					child.Aliases = []string{"cfg"}
				}
				parent.AddCommand(child)
			}
			if i == len(names)-1 {
				child.RunE = body
			}
			parent = child
		}
	}
	cmd.InstallHookEventsForTest(root)
	return root
}

func runTree(root *cobra.Command, ctx context.Context, args ...string) (string, string, error) {
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs(args)
	if ctx == nil {
		ctx = context.Background()
	}
	err := root.ExecuteContext(ctx)
	return stdout.String(), stderr.String(), err
}

func hookLog(t *testing.T) string {
	t.Helper()
	data, _ := os.ReadFile("log")
	return string(data)
}

func logStep(event string) string {
	return "  " + event + ":\n    - run: echo \"" + event + " $GOVARD_HOOK_STATUS\" >> log\n"
}

func succeed(*cobra.Command, []string) error { return nil }

func TestEveryPublishedNameHasAnEvent(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "engine", "command-names.txt"))
	if err != nil {
		t.Fatal(err)
	}
	root := cmd.RootCommandForTest()
	for _, name := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		words := strings.Fields(name)
		command, rest, err := root.Find(words)
		if err != nil {
			t.Errorf("%q: %v", name, err)
			continue
		}
		events := cmd.HookEventsForTest(command, rest)
		if len(events) == 0 {
			if !cmd.HasNoHookEventsForTest(name, command, rest) {
				t.Errorf("%q has no hook event", name)
			}
			continue
		}
		want := engine.HookEventName(name)
		if !slices.Contains(events, want) {
			t.Errorf("%q fires %v, want %s among them", name, events, want)
		}
		for _, event := range events {
			for _, full := range []string{"pre_" + event, "post_" + event} {
				if !engine.ValidHookEvent(full) {
					t.Errorf("%q fires %s, which a config cannot name", name, full)
				}
			}
		}
	}
}

func TestExcludedCommandsHaveNoEvents(t *testing.T) {
	root := cmd.RootCommandForTest()
	for _, line := range []string{
		"version", "hooks", "hooks list", "custom", "config", "blueprint", "blueprint cache", "lock", "gateway", "tunnel", "domain",
		"env", "env exec php ls", "db", "svc", "svc ps", "varnish", "rabbitmq", "rabbitmq ps", "redis",
	} {
		command, rest, err := root.Find(strings.Fields(line))
		if err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		if events := cmd.HookEventsForTest(command, rest); len(events) > 0 {
			t.Errorf("%q fires %v", line, events)
		}
	}
	for line, want := range map[string]string{
		"custom list": "custom_list", "env ps": "ps", "ps": "ps", "debug": "debug", "env down": "down",
		"env redis cli": "redis_cli", "redis PING": "redis", "test unit": "test_phpunit", "db info": "db_info",
		"remote test staging": "remote_test", "svc sleep": "svc_sleep", "svc up": "svc_up", "db clone-volume x": "db_clone_volume",
		"test": "test", "elasticsearch": "elasticsearch", "opensearch": "opensearch", "valkey": "valkey",
	} {
		command, rest, err := root.Find(strings.Fields(line))
		if err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		if events := cmd.HookEventsForTest(command, rest); len(events) == 0 || events[0] != want {
			t.Errorf("%q fires %v, want %s first", line, events, want)
		}
	}
}

func TestInnerEventsDoNotFireTwice(t *testing.T) {
	for _, event := range engine.HookEventNames() {
		t.Run(event, func(t *testing.T) {
			hookProject(t, "hooks:\n"+logStep(event))
			_, name, _ := strings.Cut(event, "_")
			path := strings.ReplaceAll(name, "_", " ")
			root := commandTree(func(c *cobra.Command, _ []string) error {
				config, _, err := engine.LoadConfigFromDirWithProfile(".", true, "")
				if err != nil {
					return err
				}
				return engine.RunHooks(config, engine.HookRun{Event: event, Stdout: io.Discard, Stderr: io.Discard})
			}, path)
			if _, _, err := runTree(root, nil, strings.Fields(path)...); err != nil {
				t.Fatal(err)
			}
			if got := hookLog(t); got != event+" \n" {
				t.Errorf("log = %q, want one run of %s", got, event)
			}
		})
	}
}

func TestWrapperRunsPreAndPostAroundCommand(t *testing.T) {
	hookProject(t, "hooks:\n"+logStep("pre_config_get")+logStep("post_config_get"))
	root := commandTree(func(*cobra.Command, []string) error {
		return os.WriteFile("log", []byte(hookLog(t)+"body\n"), 0o600)
	}, "config get")
	stdout, _, err := runTree(root, nil, "cfg", "get")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := hookLog(t), "pre_config_get \nbody\npost_config_get success\n"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	if stdout != "" {
		t.Errorf("stdout = %q", stdout)
	}
}

func TestWrapperHookOutputGoesToStderr(t *testing.T) {
	hookProject(t, "hooks:\n  pre_doctor:\n    - run: echo from-hook\n")
	stdout, stderr, err := runTree(commandTree(succeed, "doctor"), nil, "doctor")
	if err != nil || stdout != "" || !strings.Contains(stderr, "from-hook") {
		t.Fatalf("err %v, stdout %q, stderr %q", err, stdout, stderr)
	}
}

func TestPreHookFailureStopsCommand(t *testing.T) {
	hookProject(t, "hooks:\n  pre_doctor:\n    - run: exit 7\n"+logStep("post_doctor"))
	ran := false
	_, _, err := runTree(commandTree(func(*cobra.Command, []string) error { ran = true; return nil }, "doctor"), nil, "doctor")
	if err == nil || ran || hookLog(t) != "" {
		t.Fatalf("err %v, ran %v, log %q", err, ran, hookLog(t))
	}
}

func TestPostHookRunsOnFailure(t *testing.T) {
	hookProject(t, "hooks:\n"+logStep("post_doctor"))
	boom := &cli.UsageError{Err: errors.New("boom")}
	_, _, err := runTree(commandTree(func(*cobra.Command, []string) error { return boom }, "doctor"), nil, "doctor")
	if err != boom || hookLog(t) != "post_doctor failure\n" {
		t.Fatalf("err %v, log %q", err, hookLog(t))
	}
}

func TestCommandErrorWinsOverHookError(t *testing.T) {
	hookProject(t, "hooks:\n  post_doctor:\n    - run: false\n")
	boom := errors.New("boom")
	_, stderr, err := runTree(commandTree(func(*cobra.Command, []string) error { return boom }, "doctor"), nil, "doctor")
	if err != boom || !strings.Contains(stderr, "post_doctor") {
		t.Fatalf("err %v, stderr %q", err, stderr)
	}
	_, _, err = runTree(commandTree(succeed, "doctor"), nil, "doctor")
	if err == nil || !strings.Contains(err.Error(), "post_doctor") {
		t.Fatalf("a failing post hook after success: err %v", err)
	}
}

func TestPostHookRunsAfterInterrupt(t *testing.T) {
	hookProject(t, "hooks:\n"+logStep("post_doctor"))
	ctx, cancel := context.WithCancel(context.Background())
	root := commandTree(func(c *cobra.Command, _ []string) error {
		cancel()
		return c.Context().Err()
	}, "doctor")
	_, _, err := runTree(root, ctx, "doctor")
	if !errors.Is(err, context.Canceled) || hookLog(t) != "post_doctor failure\n" {
		t.Fatalf("err %v, log %q", err, hookLog(t))
	}
}

func TestHookDoesNotRetriggerItsCommand(t *testing.T) {
	for _, active := range []string{"pre_doctor", "post_doctor"} {
		hookProject(t, "hooks:\n"+logStep("pre_doctor")+logStep("post_doctor"))
		t.Setenv("GOVARD_ACTIVE_HOOKS", active)
		if _, _, err := runTree(commandTree(succeed, "doctor"), nil, "doctor"); err != nil {
			t.Fatal(err)
		}
		if got := hookLog(t); got != "" {
			t.Errorf("inside %s: log = %q", active, got)
		}
	}
}

func TestBareTestCanBeHookedByName(t *testing.T) {
	hookProject(t, "")
	if _, err := runGovard(t, "hooks", "add", "pre_test"); err != nil {
		t.Fatal(err)
	}
}

func TestVSCodeFromSubdirectoryRunsProjectHooks(t *testing.T) {
	root := hookProject(t, "hooks:\n  pre_vscode_php:\n    - run: pwd -P > log; exit 1\n")
	unsetSkipHooks(t)
	sub := filepath.Join(root, "app", "code")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.Chdir(t, sub)
	t.Cleanup(cmd.WrapRootForTest())
	_, err := runGovard(t, "vscode", "php", "-v")
	if err == nil || !strings.Contains(err.Error(), "pre_vscode_php hooks failed") {
		t.Fatalf("err = %v, want the hook to stop the command", err)
	}
	want, _ := filepath.EvalSymlinks(root)
	got, _ := os.ReadFile(filepath.Join(root, "log"))
	if strings.TrimSpace(string(got)) != want {
		t.Errorf("hook ran in %q, want %q", got, want)
	}
}

func TestOnlyTheTypedCommandFiresItsEvents(t *testing.T) {
	hookProject(t, "hooks:\n"+logStep("pre_doctor")+logStep("pre_trust"))
	root := commandTree(succeed, "doctor", "trust")
	inner, _, _ := root.Find([]string{"trust"})
	outer, _, _ := root.Find([]string{"doctor"})
	outer.RunE = func(c *cobra.Command, args []string) error { return inner.RunE(c, args) }
	cmd.UnmarkHookEventsForTest(outer)
	cmd.InstallHookEventsForTest(root)
	cmd.InstallHookEventsForTest(root)
	if _, _, err := runTree(root, nil, "doctor"); err != nil {
		t.Fatal(err)
	}
	if got := hookLog(t); got != "pre_doctor \n" {
		t.Errorf("log = %q", got)
	}
}

func TestRenamedCommandStillRunsOldHook(t *testing.T) {
	hookProject(t, "hooks:\n"+logStep("pre_cfg_get"))
	if _, _, err := runTree(commandTree(succeed, "config get"), nil, "config", "get"); err != nil {
		t.Fatal(err)
	}
	if got := hookLog(t); got != "pre_cfg_get \n" {
		t.Errorf("log = %q", got)
	}
}

func TestHelpRunsNoHooks(t *testing.T) {
	hookProject(t, "hooks:\n"+logStep("pre_down")+logStep("pre_ps")+logStep("pre_shell"))
	unsetSkipHooks(t)
	stubComposeForHooks(t, nil)
	t.Cleanup(cmd.WrapRootForTest())
	for _, args := range [][]string{{"down", "--help"}, {"down", "-h"}, {"down", "help"}, {"ps", "--help"}, {"sh", "--help"}} {
		if _, err := runGovard(t, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if got := hookLog(t); got != "" {
		t.Errorf("help ran hooks: %q", got)
	}
	if _, err := runGovard(t, "down"); err != nil {
		t.Fatal(err)
	}
	if got := hookLog(t); got != "pre_down \n" {
		t.Errorf("down: log = %q", got)
	}
}

func TestInvalidConfigDoesNotBlockCommands(t *testing.T) {
	root := hookProject(t, "hooks:\n  nope:\n    - run: true\n")
	ran := 0
	tree := commandTree(func(*cobra.Command, []string) error { ran++; return nil }, "doctor")
	_, stderr, err := runTree(tree, nil, "doctor")
	if err != nil || ran != 1 || stderr != "" {
		t.Fatalf("no hook file: err %v, ran %d, stderr %q", err, ran, stderr)
	}
	dir := filepath.Join(root, ".govard", "hooks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pre_doctor.sh"), []byte("echo ran >> log\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, err = runTree(tree, nil, "doctor")
	if err != nil || ran != 2 || !strings.Contains(stderr, "hooks") || hookLog(t) != "" {
		t.Fatalf("with a hook file: err %v, ran %d, stderr %q, log %q", err, ran, stderr, hookLog(t))
	}
}

func TestSkipHooksSkipsWrapperEvents(t *testing.T) {
	hookProject(t, "hooks:\n"+logStep("pre_doctor"))
	t.Setenv("GOVARD_SKIP_HOOKS", "1")
	if _, _, err := runTree(commandTree(succeed, "doctor"), nil, "doctor"); err != nil {
		t.Fatal(err)
	}
	if got := hookLog(t); got != "" {
		t.Errorf("log = %q", got)
	}
}

func TestVSCodeToolExitKeepsCodeAndPrintsNothing(t *testing.T) {
	err := cmd.ToolResultErrorForTest(exec.Command("sh", "-c", "exit 3").Run())
	var reported interface{ AlreadyReported() bool }
	if cli.Code(err) != 3 || !errors.As(err, &reported) || !reported.AlreadyReported() {
		t.Fatalf("err %v: code %d", err, cli.Code(err))
	}
	plain := errors.New("docker not found")
	if cmd.ToolResultErrorForTest(plain) != plain || cmd.ToolResultErrorForTest(nil) != nil {
		t.Fatal("other errors must pass through")
	}
}

func TestFailingPostHookAddsNoSecondDocument(t *testing.T) {
	hookProject(t, "hooks:\n  post_doctor:\n    - run: false\n")
	root := commandTree(func(c *cobra.Command, _ []string) error {
		_, err := c.OutOrStdout().Write([]byte("{}\n"))
		return err
	}, "doctor")
	doctor, _, _ := root.Find([]string{"doctor"})
	doctor.Flags().Bool("json", false, "")
	stdout, stderr, err := runTree(root, nil, "doctor", "--json")
	var reported interface{ AlreadyReported() bool }
	if !errors.As(err, &reported) || !reported.AlreadyReported() || cli.Code(err) != cli.CodeError {
		t.Fatalf("err %v: the error envelope would follow the document", err)
	}
	if stdout != "{}\n" || !strings.Contains(stderr, "post_doctor") {
		t.Errorf("stdout %q, stderr %q", stdout, stderr)
	}
}
