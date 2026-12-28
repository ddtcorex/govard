package cmd_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"govard/internal/cli"
	"govard/internal/cmd"
	"govard/internal/engine"
	"govard/internal/testutil"

	"github.com/spf13/cobra"
)

func TestRestartRunsStopAndUpHooks(t *testing.T) {
	root := t.TempDir()
	testutil.Chdir(t, root)
	testutil.WriteRuntimeConfig(t, root, "project_name: restart-demo\ndomain: restart-demo.test\nframework: wordpress\n")

	var events []string
	record := func(string) error { return nil }
	register := func([]string, string) error { return nil }
	restore := cmd.SetEnvDependenciesForTest(cmd.EnvDependenciesForTest{
		RunCompose:                func(context.Context, engine.ComposeOptions) error { return nil },
		RegisterDomains:           register,
		UnregisterDomain:          record,
		RegisterSearchDomains:     register,
		UnregisterSearchDomain:    record,
		RegisterRabbitMQDomains:   register,
		UnregisterRabbitMQDomain:  record,
		AddHostsEntry:             record,
		RemoveHostsEntry:          record,
		IsDomainResolvableLocally: func(string) bool { return true },
		RunHooks: func(_ engine.Config, run engine.HookRun) error {
			events = append(events, run.Event)
			return nil
		},
		RefreshPMAActiveProjects: func() error { return nil },
	})
	defer restore()

	command := &cobra.Command{}
	command.SetOut(io.Discard)
	command.SetErr(io.Discard)
	if err := cmd.ProxyEnvToComposeForTest(command, []string{"restart"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"pre_stop", "post_stop", "pre_up", "post_up"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("restart ran %v, want %v", events, want)
	}

	events = nil
	if err := cmd.ProxyEnvToComposeForTest(command, []string{"start"}); err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("env start ran %v, want no hooks", events)
	}
}

// deployWithHooks deploys to a local target and returns both streams. failing
// makes a release step fail, after the pre_deploy hook has run.
func deployWithHooks(t *testing.T, failing bool) (string, string, error) {
	t.Helper()
	origin, revision := testutil.SeedGitRepo(t)
	root := t.TempDir()
	testutil.Chdir(t, root)
	step := "true"
	if failing {
		step = "false"
	}
	testutil.WriteRuntimeConfig(t, root, `project_name: sample
framework: custom
domain: sample.test
hooks:
  pre_deploy:
    - run: echo pre-deploy-output
  post_deploy:
    - run: echo post-deploy-output; printf '%s' "$GOVARD_HOOK_STATUS" > status.txt; [ "$GOVARD_HOOK_STATUS" != failure ] && [ -z "$FAIL_POST_DEPLOY" ]
deploy:
  hooks:
    - name: probe
      on: "publish:activate"
      position: after
      run: "`+step+`"
      run_on: local
remotes:
  local:
    host: 127.0.0.1
    user: deployer
    path: `+filepath.Join(root, "public_html")+`
    local: true
    deploy:
      deploy_path: `+filepath.Join(root, ".deployer")+`
      branch: main
      repository: `+origin+`
`)
	t.Cleanup(func() {
		flags := cmd.DeployCommand().Flags()
		_ = flags.Set("json", "false")
		_ = flags.Set("yes", "false")
		_ = flags.Set("verify", "true")
	})
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	command := cmd.RootCommandForTest()
	command.SetArgs([]string{"deploy", "local", "--yes", "--json", "--verify=false", "--revision", revision})
	command.SetOut(stdout)
	command.SetErr(stderr)
	err := command.Execute()
	return stdout.String(), stderr.String(), err
}

func TestPostDeployHookSeesFailure(t *testing.T) {
	for want, failing := range map[string]bool{"success": false, "failure": true} {
		t.Run(want, func(t *testing.T) {
			stdout, stderr, err := deployWithHooks(t, failing)
			if (err != nil) != failing {
				t.Fatalf("deploy error = %v\n%s\n%s", err, stdout, stderr)
			}
			got, readErr := os.ReadFile("status.txt")
			if readErr != nil {
				t.Fatalf("post_deploy did not run: %v\n%s", readErr, stderr)
			}
			if string(got) != want {
				t.Fatalf("GOVARD_HOOK_STATUS = %q, want %q", got, want)
			}
		})
	}
}

func TestDeployJSONKeepsHookOutputOffStdout(t *testing.T) {
	stdout, stderr, err := deployWithHooks(t, false)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, stdout, stderr)
	}
	var document map[string]any
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, stdout)
	}
	for _, want := range []string{"pre-deploy-output", "post-deploy-output"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks hook output %q:\n%s", want, stderr)
		}
	}
}

func TestDeployErrorWinsOverHookError(t *testing.T) {
	t.Setenv("GOVARD_HOOK_STATUS", "inherited")
	stdout, stderr, err := deployWithHooks(t, true)
	if err == nil || strings.Contains(err.Error(), "post-deploy hooks failed") {
		t.Fatalf("error = %v, want the deploy's own\n%s\n%s", err, stdout, stderr)
	}
}

func TestDeployJSONSurvivesFailingPostDeployHook(t *testing.T) {
	t.Setenv("FAIL_POST_DEPLOY", "1")
	stdout, stderr, err := deployWithHooks(t, false)
	var reported interface{ AlreadyReported() bool }
	if !errors.As(err, &reported) || !reported.AlreadyReported() || cli.Code(err) != cli.CodeError {
		t.Fatalf("err %v: the error envelope would follow the document", err)
	}
	var document struct{ Result, Revision string }
	if jsonErr := json.Unmarshal([]byte(stdout), &document); jsonErr != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%q", jsonErr, stdout)
	}
	if document.Result != "ok" || document.Revision == "" {
		t.Errorf("document = %+v, want the release that is now live", document)
	}
	if !strings.Contains(stderr, "post-deploy hooks failed") {
		t.Errorf("stderr lacks the hook error:\n%s", stderr)
	}
}
