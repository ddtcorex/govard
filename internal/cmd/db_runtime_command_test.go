package cmd_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/cmd"
	"govard/internal/testutil"
)

func TestDBCommandRuntimeInfoAndQueryUseDockerShim(t *testing.T) {
	tempDir := t.TempDir()
	testutil.Chdir(t, tempDir)
	testutil.WriteRuntimeConfig(t, tempDir, `project_name: sample-project
domain: sample.test
framework: laravel
`)

	shimDir := t.TempDir()
	logPath := filepath.Join(shimDir, "docker.log")
	testutil.InstallDBCommandRuntimeDockerShim(t, shimDir)
	t.Setenv("DB_COMMAND_RUNTIME_LOG", logPath)
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	root := cmd.RootCommandForTest()
	infoOut := &bytes.Buffer{}
	root.SetOut(infoOut)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"db", "info"})
	if err := root.Execute(); err != nil {
		t.Fatalf("db info failed: %v", err)
	}

	output := infoOut.String()
	if !strings.Contains(output, "Database Connection Info") {
		t.Fatalf("db info output missing header:\n%s", output)
	}
	if !strings.Contains(output, "Environment:  local") {
		t.Fatalf("db info output missing local environment:\n%s", output)
	}

	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"db", "query", "SELECT 1"})
	if err := root.Execute(); err != nil {
		t.Fatalf("db query failed: %v", err)
	}

	logs := testutil.ReadRuntimeLog(t, logPath)
	if !strings.Contains(logs, "docker|inspect -f {{.State.Running}} sample-project-db-1") {
		t.Fatalf("missing running inspect in docker log:\n%s", logs)
	}
	if !strings.Contains(logs, "docker|exec -i -e MYSQL_PWD sample-project-db-1 sh -lc") {
		t.Fatalf("missing query exec invocation in docker log:\n%s", logs)
	}
}

func TestDBCommandRuntimeDumpWritesFileWithDockerShim(t *testing.T) {
	tempDir := t.TempDir()
	testutil.Chdir(t, tempDir)
	testutil.WriteRuntimeConfig(t, tempDir, `project_name: sample-project
domain: sample.test
framework: laravel
`)

	shimDir := t.TempDir()
	logPath := filepath.Join(shimDir, "docker.log")
	testutil.InstallDBCommandRuntimeDockerShim(t, shimDir)
	t.Setenv("DB_COMMAND_RUNTIME_LOG", logPath)
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	dumpPath := filepath.Join(tempDir, "dump.sql")
	root := cmd.RootCommandForTest()
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"db", "dump", "--file", dumpPath})
	if err := root.Execute(); err != nil {
		t.Fatalf("db dump failed: %v", err)
	}

	dumpContent, err := os.ReadFile(dumpPath)
	if err != nil {
		t.Fatalf("read dump file: %v", err)
	}
	if !strings.Contains(string(dumpContent), "CREATE TABLE demo") {
		t.Fatalf("unexpected dump file content:\n%s", string(dumpContent))
	}

	logs := testutil.ReadRuntimeLog(t, logPath)
	if !strings.Contains(logs, "docker|exec -i -e MYSQL_PWD sample-project-db-1 sh -lc if command -v mariadb-dump") {
		t.Fatalf("missing dump exec invocation in docker log:\n%s", logs)
	}
}
