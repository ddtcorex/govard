package cmd_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/cli"
	"govard/internal/cmd"
	"govard/internal/engine"
	"govard/internal/testutil"
)

const dumpEnvScript = `#!/usr/bin/env bash
for name in PROJECT_ROOT PROJECT_NAME DOMAIN FRAMEWORK PROFILE CUSTOM_COMMAND; do
  var="GOVARD_$name"
  echo "$name=${!var-unset}"
done > env.txt
`

// runScript runs body as a custom command from a fresh directory holding the
// given .govard.yml (none when empty), and returns that directory and stderr.
func runScript(t *testing.T, config string, body string) (string, string, error) {
	t.Helper()
	for _, name := range []string{"PROJECT_ROOT", "PROJECT_NAME", "DOMAIN", "FRAMEWORK", "PROFILE"} {
		t.Setenv("GOVARD_"+name, "")
		if err := os.Unsetenv("GOVARD_" + name); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	testutil.Chdir(t, root)
	if config != "" {
		testutil.WriteRuntimeConfig(t, root, config)
	}
	script := filepath.Join(t.TempDir(), "hello")
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = writer
	defer func() { os.Stderr = previous }()
	captured := &bytes.Buffer{}
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(captured, reader)
		close(done)
	}()

	runErr := cmd.RunProjectCustomCommandForTest(engine.ProjectCommand{Name: "hello", Path: script}, nil)
	_ = writer.Close()
	<-done
	return root, captured.String(), runErr
}

func readDumpedEnv(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "env.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCustomCommandReceivesProjectEnv(t *testing.T) {
	root, _, err := runScript(t, "project_name: env-demo\ndomain: env-demo.test\nframework: wordpress\n", dumpEnvScript)
	if err != nil {
		t.Fatal(err)
	}
	got := readDumpedEnv(t, root)
	for _, want := range []string{"PROJECT_ROOT=" + root, "PROJECT_NAME=env-demo", "DOMAIN=env-demo.test", "FRAMEWORK=wordpress", "PROFILE=\n", "CUSTOM_COMMAND=hello"} {
		if !strings.Contains(got, want) {
			t.Errorf("script environment lacks %q:\n%s", want, got)
		}
	}
}

func TestCustomCommandKeepsExitCode(t *testing.T) {
	_, _, err := runScript(t, "", "#!/usr/bin/env bash\nexit 7\n")
	if err == nil || cli.Code(err) != 7 {
		t.Fatalf("exit code = %d (err %v), want 7", cli.Code(err), err)
	}
}

func TestCustomCommandRunsOutsideProject(t *testing.T) {
	root, stderr, err := runScript(t, "", dumpEnvScript)
	if err != nil {
		t.Fatal(err)
	}
	got := readDumpedEnv(t, root)
	for _, want := range []string{"PROJECT_ROOT=" + root, "PROJECT_NAME=unset", "DOMAIN=unset", "FRAMEWORK=unset", "PROFILE=unset"} {
		if !strings.Contains(got, want) {
			t.Errorf("script environment lacks %q:\n%s", want, got)
		}
	}
	if stderr != "" {
		t.Errorf("stderr outside a project = %q, want nothing", stderr)
	}
}

func TestCustomCommandWarnsOnInvalidConfig(t *testing.T) {
	root, stderr, err := runScript(t, "project_name: broken\nhooks:\n  nope:\n    - run: true\n", dumpEnvScript)
	if err != nil {
		t.Fatal(err)
	}
	if got := readDumpedEnv(t, root); !strings.Contains(got, "PROJECT_NAME=unset") {
		t.Errorf("an invalid config must give no project values:\n%s", got)
	}
	if !strings.Contains(stderr, "nope") {
		t.Errorf("stderr does not warn about the invalid config: %q", stderr)
	}
}
