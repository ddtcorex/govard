package cmd_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"govard/internal/cli"
	"govard/internal/cmd"
	"govard/internal/testutil"
)

// queryShim records argv, MYSQL_PWD and the stdin of each `docker exec`.
const queryShim = `#!/bin/sh
printf 'docker %s\n' "$*" >> "$SHIM_LOG"
if [ "${1:-}" = "inspect" ]; then
  case "${3:-}" in
    "{{.State.Running}}") echo "true" ;;
    *) [ -n "${SHIM_ENV:-}" ] && { printf "$SHIM_ENV"; exit 0; }
      printf 'MYSQL_USER=devuser\nMYSQL_PASSWORD=devpass\nMYSQL_DATABASE=devdb\n' ;;
  esac
  exit 0
fi
if [ "${1:-}" = "exec" ]; then
  printf '%s' "${MYSQL_PWD:-}" > "$SHIM_LOG.pwd"
  if [ -n "${SHIM_EXIT_EARLY:-}" ]; then
    echo "ERROR 1064 (42000): You have an error in your SQL syntax" >&2
    exit "$SHIM_EXIT_EARLY"
  fi
  cat > "$SHIM_LOG.stdin"
  if [ -n "${SHIM_REFUSE_ROOT:-}" ]; then
    echo "ERROR 1045 (28000): Access denied for user 'root'@'localhost' (using password: YES)" >&2
    exit 1
  fi
fi
exit 0
`

type queryRun struct {
	log    string
	stderr string
	err    error
}

// run executes `db <args>` in a Laravel project against queryShim. A nil stdin
// means stdin is a terminal.
func runQueryWithStdin(t *testing.T, stdin io.Reader, args ...string) (queryRun, string) {
	t.Helper()
	dir := t.TempDir()
	testutil.Chdir(t, dir)
	writeProtectedRemoteProject(t, dir)
	if service := os.Getenv("QUERY_DB_SERVICE"); service != "" {
		testutil.WriteRuntimeConfig(t, dir, "project_name: sample-project\ndomain: sample.test\nframework: laravel\nstack:\n  services:\n    db: "+service+"\n")
	}
	logPath := filepath.Join(t.TempDir(), "docker.log")
	installLoggingShim(t, "docker", queryShim, logPath)
	prepareDBCommandForTest(t)
	terminal := stdin == nil
	t.Cleanup(cmd.SetStdinIsTerminalForTest(func() bool { return terminal }))

	root := cmd.RootCommandForTest()
	stderr := &bytes.Buffer{}
	root.SetIn(stdin)
	t.Cleanup(func() { root.SetIn(nil) })
	root.SetOut(io.Discard)
	root.SetErr(stderr)
	root.SetArgs(append([]string{"db"}, args...))
	err := root.Execute()
	return queryRun{log: testutil.ReadRuntimeLog(t, logPath), stderr: stderr.String(), err: err}, logPath
}

func readShimFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestDBQueryStreamsStdinWhenPiped(t *testing.T) {
	run, logPath := runQueryWithStdin(t, strings.NewReader("select 1;"), "query")
	if run.err != nil {
		t.Fatalf("db query: %v", run.err)
	}
	if got := readShimFile(t, logPath+".stdin"); got != "select 1;" {
		t.Fatalf("stdin = %q", got)
	}
	if strings.Contains(run.log, " -e '") || strings.Contains(run.log, "select 1") {
		t.Fatalf("SQL leaked into the arguments:\n%s", run.log)
	}
}

func TestDBQueryArgumentWinsOverStdin(t *testing.T) {
	stdin := strings.NewReader("select 2;")
	run, _ := runQueryWithStdin(t, stdin, "query", "select 1")
	if run.err != nil {
		t.Fatalf("db query: %v", run.err)
	}
	if !strings.Contains(run.log, "-e 'select 1'") {
		t.Fatalf("argument did not run:\n%s", run.log)
	}
	if stdin.Len() != len("select 2;") {
		t.Fatal("stdin was read although an argument was given")
	}
}

func TestDBQueryWithoutInputFails(t *testing.T) {
	for name, stdin := range map[string]io.Reader{"terminal": nil, "empty pipe": strings.NewReader("")} {
		t.Run(name, func(t *testing.T) {
			run, _ := runQueryWithStdin(t, stdin, "query")
			if run.err == nil || run.err.Error() != "query subcommand requires a SQL query argument" {
				t.Fatalf("error = %v", run.err)
			}
			if got := cli.Code(run.err); got != cli.CodeError {
				t.Fatalf("exit code = %d, want %d", got, cli.CodeError)
			}
			if run.log != "" {
				t.Fatalf("docker was called:\n%s", run.log)
			}
		})
	}
}

func TestDBQueryStreamsMoreThanOneArgumentCanHold(t *testing.T) {
	sql := strings.Repeat("select 1;\n", 20*1024)
	run, logPath := runQueryWithStdin(t, strings.NewReader(sql), "query")
	if run.err != nil {
		t.Fatalf("db query: %v", run.err)
	}
	if got := readShimFile(t, logPath+".stdin"); got != sql {
		t.Fatalf("got %d bytes, want %d", len(got), len(sql))
	}
}

func TestDBQueryStdinIsRefusedAgainstAProtectedRemote(t *testing.T) {
	sshLog := filepath.Join(t.TempDir(), "ssh.log")
	installLoggingShim(t, "ssh", sshRefusalShim, sshLog)
	run, _ := runQueryWithStdin(t, strings.NewReader("select 1;"), "query", "--environment", "prod")
	assertProtectedRemoteRefusal(t, run.err)
}

func TestDBQueryRootUsesRootLocally(t *testing.T) {
	run, logPath := runQueryWithStdin(t, nil, "query", "--root", "show grants")
	if run.err != nil {
		t.Fatalf("db query --root: %v", run.err)
	}
	if !strings.Contains(run.log, "-u 'root'") {
		t.Fatalf("not run as root:\n%s", run.log)
	}
	if got := readShimFile(t, logPath+".pwd"); got != "root" {
		t.Fatalf("MYSQL_PWD = %q", got)
	}
	if strings.Contains(run.log, "-proot") || strings.Contains(run.log, "MYSQL_PWD=") {
		t.Fatalf("password in the arguments:\n%s", run.log)
	}
}

func TestDBRootIsRefusedWithARemote(t *testing.T) {
	sshLog := filepath.Join(t.TempDir(), "ssh.log")
	installLoggingShim(t, "ssh", sshRefusalShim, sshLog)
	run, _ := runQueryWithStdin(t, nil, "query", "--root", "-e", "staging", "select 1")
	if run.err == nil || run.err.Error() != "--root is only supported for the local database" {
		t.Fatalf("error = %v", run.err)
	}
	if run.log != "" {
		t.Fatalf("docker was called:\n%s", run.log)
	}
	if _, err := os.Stat(sshLog); err == nil {
		t.Fatalf("ssh was called:\n%s", readShimFile(t, sshLog))
	}
}

func TestDBRootIsOnlyForQuery(t *testing.T) {
	run, _ := runQueryWithStdin(t, nil, "dump", "--root")
	if run.err == nil || run.err.Error() != "--root is only supported by db query" {
		t.Fatalf("error = %v", run.err)
	}
	if run.log != "" {
		t.Fatalf("docker was called:\n%s", run.log)
	}
}

func TestDBQueryRootRefusedExplainsTheVolume(t *testing.T) {
	t.Setenv("SHIM_REFUSE_ROOT", "1")
	run, _ := runQueryWithStdin(t, nil, "query", "--root", "select 1")
	if run.err == nil {
		t.Fatal("expected a failure")
	}
	if !strings.Contains(run.stderr, "ERROR 1045") || !strings.Contains(run.stderr, "created with another root password") {
		t.Fatalf("stderr = %q", run.stderr)
	}
	if n := strings.Count(run.log, "docker exec"); n != 1 {
		t.Fatalf("docker exec ran %d times, want 1:\n%s", n, run.log)
	}
}

// psql exits 0 after a failed stdin statement unless it is told to stop.
func TestDBQueryStdinStopsPsqlOnError(t *testing.T) {
	dir := t.TempDir()
	testutil.Chdir(t, dir)
	testutil.WriteRuntimeConfig(t, dir, "project_name: sample-project\ndomain: sample.test\nframework: django\n")
	logPath := filepath.Join(t.TempDir(), "docker.log")
	installLoggingShim(t, "docker", queryShim, logPath)
	prepareDBCommandForTest(t)
	t.Cleanup(cmd.SetStdinIsTerminalForTest(func() bool { return false }))

	root := cmd.RootCommandForTest()
	root.SetIn(strings.NewReader("select 1;"))
	t.Cleanup(func() { root.SetIn(nil) })
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"db", "query"})
	if err := root.Execute(); err != nil {
		t.Fatalf("db query: %v", err)
	}
	if log := testutil.ReadRuntimeLog(t, logPath); !strings.Contains(log, "-v ON_ERROR_STOP=1") {
		t.Fatalf("psql does not stop on the first error:\n%s", log)
	}
}

// A writer that stays open (a script feeding statements) must not keep the
// command waiting once the client has exited.
func TestDBQueryReturnsWhenTheClientExitsBeforeTheWriter(t *testing.T) {
	for _, code := range []string{"1", "0"} {
		t.Run("exit "+code, func(t *testing.T) {
			t.Setenv("SHIM_EXIT_EARLY", code)
			reader, writer := io.Pipe()
			go func() { _, _ = io.WriteString(writer, "selec 1;\n") }()
			release := time.AfterFunc(6*time.Second, func() { _ = writer.Close() })
			defer func() { release.Stop(); _ = writer.Close() }()
			started := time.Now()
			run, _ := runQueryWithStdin(t, reader, "query")
			if waited := time.Since(started); waited > 5*time.Second {
				t.Fatalf("returned after %s, only when the writer closed", waited)
			}
			if (run.err != nil) != (code == "1") {
				t.Fatalf("exit %s gave error %v", code, run.err)
			}
		})
	}
}

func TestDBQueryUsesTheConfiguredPostgresService(t *testing.T) {
	t.Setenv("SHIM_ENV", "POSTGRES_USER=pguser\\nPOSTGRES_PASSWORD=pgpass\\nPOSTGRES_DB=pgdb\\n")
	for _, service := range []string{"postgres", "postgresql"} {
		t.Run(service, func(t *testing.T) {
			t.Setenv("QUERY_DB_SERVICE", service)
			run, _ := runQueryWithStdin(t, nil, "query", "select 1")
			if run.err != nil {
				t.Fatal(run.err)
			}
			for _, want := range []string{"psql", "pguser", "pgdb"} {
				if !strings.Contains(run.log, want) {
					t.Fatalf("%q missing from:\n%s", want, run.log)
				}
			}
		})
	}
}
