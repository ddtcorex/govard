package engine_test

import (
	"bytes"
	"govard/internal/testutil"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/engine"
)

func TestRunHooksExecutesCommands(t *testing.T) {
	tempDir := t.TempDir()
	cwd, _ := os.Getwd()
	defer func() { _ = os.Chdir(cwd) }()
	if err := os.Chdir(tempDir); err != nil {
		t.Fatal(err)
	}

	cfg := engine.Config{
		ProjectName: "demo",
		Domain:      "demo.test",
		Hooks: map[string][]engine.HookStep{
			engine.HookPreUp: {
				{Run: "printf 'ok' > .hook-check"},
			},
		},
	}
	engine.NormalizeConfig(&cfg, "")

	if err := engine.RunHooks(cfg, engine.HookRun{Event: engine.HookPreUp, Stdout: nil, Stderr: nil}); err != nil {
		t.Fatalf("run hooks: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(tempDir, ".hook-check"))
	if err != nil {
		t.Fatalf("expected hook artifact: %v", err)
	}
	if string(data) != "ok" {
		t.Fatalf("expected hook output ok, got %s", string(data))
	}
}

func TestValidateConfigRejectsUnknownHookEvent(t *testing.T) {
	cfg := engine.Config{
		ProjectName: "demo",
		Domain:      "demo.test",
		Hooks: map[string][]engine.HookStep{
			"before_up": {
				{Run: "echo hi"},
			},
		},
	}
	engine.NormalizeConfig(&cfg, "")

	if err := engine.ValidateConfig(cfg); err == nil {
		t.Fatal("expected validation error for unknown hook event")
	}
}

func TestValidateConfigRejectsEmptyHookCommand(t *testing.T) {
	cfg := engine.Config{
		ProjectName: "demo",
		Domain:      "demo.test",
		Hooks: map[string][]engine.HookStep{
			engine.HookPreUp: {
				{Run: ""},
			},
		},
	}
	engine.NormalizeConfig(&cfg, "")

	if err := engine.ValidateConfig(cfg); err == nil {
		t.Fatal("expected validation error for empty hook command")
	}
}

func TestHookReceivesProjectRootAndProfile(t *testing.T) {
	root := t.TempDir()
	testutil.Chdir(t, root)
	cfg := engine.Config{
		Profile: "upgrade",
		Hooks: map[string][]engine.HookStep{
			engine.HookPreUp: {{Run: `printf '%s %s' "$GOVARD_PROJECT_ROOT" "$GOVARD_PROFILE"`}},
		},
	}
	out := &bytes.Buffer{}
	if err := engine.RunHooks(cfg, engine.HookRun{Event: engine.HookPreUp, Stdout: out, Stderr: io.Discard}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), root+" upgrade") {
		t.Fatalf("hook saw %q, want %q", out.String(), root+" upgrade")
	}
}

func TestHookStatusIsUnsetUnlessTheRunHasOne(t *testing.T) {
	t.Setenv("GOVARD_HOOK_STATUS", "inherited")
	cfg := engine.Config{Hooks: map[string][]engine.HookStep{
		engine.HookPreUp: {{Run: `printf '%s' "${GOVARD_HOOK_STATUS-unset}"`}},
	}}
	for status, want := range map[string]string{"": "unset", "failure": "failure"} {
		out := &bytes.Buffer{}
		if err := engine.RunHooks(cfg, engine.HookRun{Event: engine.HookPreUp, Status: status, Stdout: out, Stderr: io.Discard}); err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(out.String(), want) {
			t.Errorf("status %q: hook saw %q, want %q", status, out.String(), want)
		}
	}
}

// `project delete` can name a project other than the working directory.
func TestHookRootNamesTheProjectNotTheWorkingDirectory(t *testing.T) {
	cfg := engine.Config{Hooks: map[string][]engine.HookStep{
		engine.HookPreDelete: {{Run: `printf '%s' "$GOVARD_PROJECT_ROOT"`}},
	}}
	out := &bytes.Buffer{}
	if err := engine.RunHooks(cfg, engine.HookRun{Event: engine.HookPreDelete, Root: "/srv/other-project", Stdout: out, Stderr: io.Discard}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), "/srv/other-project") {
		t.Fatalf("hook saw root %q", out.String())
	}
}

func TestUnknownHookEventListsValidNames(t *testing.T) {
	cfg := engine.Config{
		ProjectName: "sample-project",
		Framework:   "custom",
		Domain:      "sample.test",
		Hooks:       map[string][]engine.HookStep{"pre-up": {{Run: "true"}}},
	}
	engine.NormalizeConfig(&cfg, "")
	err := engine.ValidateConfig(cfg)
	want := "unsupported hook event: pre-up (valid: post_db_connect, post_db_dump, post_db_import, post_delete, post_deploy, post_stop, post_sync, post_up, pre_db_connect, pre_db_dump, pre_db_import, pre_delete, pre_deploy, pre_stop, pre_sync, pre_up, or pre_/post_ plus a command name, for example pre_snapshot_restore)"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}
