package desktop_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"govard/internal/desktop"
)

// installToolDockerShim puts a docker on PATH that logs each call. With block,
// the tool itself never ends by its own.
func installToolDockerShim(t *testing.T, running string, block bool) (calls func() string) {
	t.Helper()
	desktop.ResetOperationRegistryForTest()
	t.Cleanup(desktop.ResetOperationRegistryForTest)
	dir := t.TempDir()
	log := filepath.Join(dir, "docker.log")
	work := "echo tool-output"
	if block {
		work = "exec sleep 30"
	}
	script := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$*" >> '%s'
case "$1 $*" in
inspect*) echo %s ;;
exec*kill*|rm*) ;;
*) %s ;;
esac
`, log, running, work)
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() string {
		content, _ := os.ReadFile(log)
		return string(content)
	}
}

func waitForDockerCall(t *testing.T, calls func() string, want string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if strings.Contains(calls(), want) {
			return
		}
	}
	t.Fatalf("docker was never called with %q:\n%s", want, calls())
}

func TestToolRunsInsideTheProjectContainer(t *testing.T) {
	project := seedToolRunnerProject(t, "laravel")
	calls := installToolDockerShim(t, "true", false)
	p := &desktop.FakePlatform{}

	if _, err := desktop.RunTool(context.Background(), p, project, "laravel-migrate", map[string]string{"force": "true"}); err != nil {
		t.Fatal(err)
	}
	waitForToolEvents(t, p, desktop.EventToolCompleted, 1, 5*time.Second)
	waitForToolLockFree(t, 5*time.Second)

	want := fmt.Sprintf("exec -u %d:%d -w /var/www/html sample-project-php-1 sh -c", os.Getuid(), os.Getgid())
	if got := calls(); !strings.Contains(got, want) || !strings.Contains(got, "'php' 'artisan' 'migrate' '--force'") {
		t.Errorf("artisan did not run in the project container, want %q:\n%s", want, got)
	}
	if output := waitForToolEvents(t, p, desktop.EventToolOutput, 1, time.Second); output[0].(desktop.ToolOutputPayload).Text != "tool-output" {
		t.Errorf("streamed output = %+v", output)
	}
}

func TestToolRunNeedsARunningEnvironment(t *testing.T) {
	project := seedToolRunnerProject(t, "laravel")
	calls := installToolDockerShim(t, "false", false)

	_, err := desktop.RunTool(context.Background(), &desktop.FakePlatform{}, project, "composer-install", nil)
	if err == nil || !strings.Contains(err.Error(), "start the environment") {
		t.Errorf("RunTool() on a stopped environment = %v", err)
	}
	if got := calls(); strings.Contains(got, "exec") {
		t.Errorf("the tool was started anyway:\n%s", got)
	}
	waitForToolLockFree(t, time.Second)
}

func TestToolRunUsesTheProjectNodeVersionForNPM(t *testing.T) {
	project := seedToolRunnerProject(t, "magento2")
	calls := installToolDockerShim(t, "false", false)
	p := &desktop.FakePlatform{}

	if _, err := desktop.RunTool(context.Background(), p, project, "npm-install", nil); err != nil {
		t.Fatal(err)
	}
	waitForToolEvents(t, p, desktop.EventToolCompleted, 1, 5*time.Second)
	waitForToolLockFree(t, 5*time.Second)
	if got := calls(); !strings.HasPrefix(got, "run --rm --name ") || !strings.Contains(got, "-v "+project+":/var/www/html") || !strings.Contains(got, "-alpine npm install") {
		t.Errorf("npm did not run in the Node container:\n%s", got)
	}
}

func TestToolCancelStopsTheWorkInTheContainer(t *testing.T) {
	for preset, want := range map[string]string{"composer-install": "kill -TERM", "npm-install": "rm -f govard-tool-"} {
		t.Run(preset, func(t *testing.T) {
			project := seedToolRunnerProject(t, "laravel")
			calls := installToolDockerShim(t, "true", true)
			p := &desktop.FakePlatform{}
			opID, err := desktop.RunTool(context.Background(), p, project, preset, nil)
			if err != nil {
				t.Fatal(err)
			}
			waitForDockerCall(t, calls, "install")
			if !desktop.CancelToolRun(opID) {
				t.Fatal("nothing was cancelled")
			}
			waitForDockerCall(t, calls, want)
			waitForToolEvents(t, p, desktop.EventToolFailed, 1, 5*time.Second)
		})
	}
}
