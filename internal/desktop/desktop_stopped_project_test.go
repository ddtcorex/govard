package desktop_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"govard/internal/deploy"
	"govard/internal/desktop"
	"govard/internal/engine"
)

// stoppedProject registers a project that has no containers and replaces the
// programs a quick action would start.
func stoppedProject(t *testing.T, name string) string {
	t.Helper()
	desktop.ResetStateForTest()
	t.Setenv("DOCKER_HOST", "unix:///nonexistent")
	t.Setenv(engine.ProjectRegistryPathEnvVar, filepath.Join(t.TempDir(), "projects.json"))

	bin := t.TempDir()
	for _, program := range []string{"xdg-open", "open", "explorer", "code"} {
		if err := os.WriteFile(filepath.Join(bin, program), []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)

	root := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	config := "project_name: " + name + "\nframework: laravel\ndomain: " + name + ".test\n"
	if err := os.WriteFile(filepath.Join(root, ".govard.yml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := engine.UpsertProjectRegistryEntry(engine.ProjectRegistryEntry{Path: root, ProjectName: name}); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestOpenFolderAndIDEWorkOnAStoppedProject(t *testing.T) {
	root := stoppedProject(t, "sample-project")
	service := desktop.NewApp().Environment

	for _, action := range []string{"open-folder", "open-ide"} {
		message, err := service.QuickActionForProject(action, "sample-project")
		if err != nil {
			t.Errorf("%s: %v", action, err)
		} else if !strings.Contains(message, filepath.Base(root)) {
			t.Errorf("%s message = %q, want the project folder", action, message)
		}
	}

	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"open-folder", "open-ide"} {
		_, err := service.QuickActionForProject(action, "sample-project")
		if err == nil || !strings.Contains(err.Error(), "project directory not found") {
			t.Errorf("%s without a directory: err = %v", action, err)
		}
	}
}

func TestDBInfoWithoutARunningDatabaseCarriesNoConnection(t *testing.T) {
	cases := map[string]func(string) (string, error){
		"no container":      func(string) (string, error) { return "", errors.New("no such container") },
		"stopped container": func(string) (string, error) { return "MYSQL_DATABASE=appdb\nGOVARD_CONTAINER_RUNNING=false\n", nil },
	}
	for name, inspect := range cases {
		t.Run(name, func(t *testing.T) {
			root := stoppedProject(t, "sample-project")
			t.Cleanup(desktop.SetInspectDBContainerEnvForDesktopForTest(inspect))
			app := desktop.NewApp()

			info, err := desktop.NewDBService().GetDBInfo("sample-project")
			if err != nil {
				t.Fatal(err)
			}
			want := desktop.DBInfo{Project: "sample-project", Engine: "mysql"}
			if info != want {
				t.Errorf("info = %+v, want %+v", info, want)
			}
			_, err = app.Environment.QuickActionForProject("open-db-client", "sample-project")
			if err == nil || err.Error() != "start the environment to see its connection" {
				t.Errorf("open-db-client err = %v", err)
			}

			config := "project_name: sample-project\nframework: django\nstack:\n  services:\n    db: postgres\n"
			if err := os.WriteFile(filepath.Join(root, ".govard.yml"), []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
			info, err = desktop.NewDBService().GetDBInfo("sample-project")
			if err != nil || info.Engine != "postgresql" {
				t.Errorf("engine without containers = %q, %v", info.Engine, err)
			}
		})
	}
}

func TestPreferencesFollowTheGovardHomeOverride(t *testing.T) {
	desktop.ResetStateForTest()
	t.Cleanup(desktop.ResetStateForTest)
	home := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GOVARD_HOME_DIR", home)

	if _, err := desktop.NewSettingsService().UpdateSettings(desktop.DesktopSettings{Theme: "dark"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, "desktop-preferences.json")); err != nil {
		t.Errorf("preferences were not written to the override: %v", err)
	}
}

// probeRunner answers the deploy layout probes: the first one succeeds when
// found is set, and block makes every probe wait for the deadline.
type probeRunner struct {
	found bool
	block bool
	calls int
}

func (r *probeRunner) Run(ctx context.Context, _ string, _ deploy.RunOptions) (deploy.Result, error) {
	r.calls++
	if r.block {
		<-ctx.Done()
		return deploy.Result{}, ctx.Err()
	}
	if r.found && r.calls == 1 {
		return deploy.Result{}, nil
	}
	return deploy.Result{}, errors.New("exit status 1")
}

func TestDeployReadsDiscoverAMissingDeployPath(t *testing.T) {
	desktop.ResetStateForTest()
	root, _, _ := writeDeployReadonlyFixture(t)
	runner := &probeRunner{}
	t.Cleanup(desktop.SetDeployHostResolverForTest(func(engine.Config, string, deploy.Options) (deploy.Host, error) {
		return deploy.Host{Name: "fixture"}.WithRunner(runner), nil
	}))
	var seen []string
	t.Cleanup(desktop.SetDeployLiveReleaseForTest(func(_ context.Context, host deploy.Host) (*deploy.Release, error) {
		seen = append(seen, host.DeployPath)
		return &deploy.Release{Release: "3"}, nil
	}))
	t.Cleanup(desktop.SetDeployListReleasesForTest(func(_ context.Context, host deploy.Host) ([]deploy.ReleaseEntry, error) {
		seen = append(seen, host.DeployPath)
		return nil, nil
	}))
	service := desktop.NewDeployService()

	*runner = probeRunner{found: true}
	status, err := service.DeployStatus(root, "fixture")
	if err != nil || status.Release != "3" {
		t.Fatalf("status = %+v, %v", status, err)
	}
	*runner = probeRunner{found: true}
	if _, err := service.ListReleases(root, "fixture"); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0] == "" || seen[1] != seen[0] {
		t.Fatalf("deploy paths read = %q, want the discovered one twice", seen)
	}

	*runner = probeRunner{}
	status, err = service.DeployStatus(root, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != "deploy path not configured" || status.Reachable ||
		!strings.Contains(status.Error, "set remotes.<name>.deploy.deploy_path") {
		t.Errorf("status = %+v", status)
	}

	*runner = probeRunner{block: true}
	t.Cleanup(desktop.SetDeployTimeoutsForTest(time.Second, 50*time.Millisecond))
	_, err = service.DeployStatus(root, "fixture")
	var typed *desktop.DeployRemoteError
	if !errors.As(err, &typed) || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("hung discovery: err = %v, want a timeout", err)
	}
}
