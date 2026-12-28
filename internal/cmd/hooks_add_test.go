package cmd_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"govard/internal/cli"
)

func TestHooksAddWritesCanonicalFile(t *testing.T) {
	hookProject(t, "")
	out, err := runGovard(t, "hooks", "add", "pre_cfg_get")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(".govard", "hooks", "pre_config_get.sh")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, path) || !strings.Contains(string(data), "## Service:") {
		t.Errorf("output %q, file %q", out, data)
	}
	if regexp.MustCompile(`(?m)^## Service:`).Match(data) {
		t.Errorf("the template itself runs in a container: %q", data)
	}
	for _, event := range []string{"post_up", "post_db_query", "pre_sandbox_ssh", "post_env_redis_cli", "post_redis", "pre_test_unit"} {
		if _, err := runGovard(t, "hooks", "add", event); event != "post_env_redis_cli" && err != nil {
			t.Errorf("%s: %v", event, err)
		}
	}
	if _, err := os.Stat(filepath.Join(".govard", "hooks", "pre_test_phpunit.sh")); err != nil {
		t.Errorf("an alias must write the canonical name: %v", err)
	}
}

func TestHooksAddRefusesProcessReplacingCommand(t *testing.T) {
	hookProject(t, "")
	_, err := runGovard(t, "hooks", "add", "post_sandbox_ssh")
	if err == nil || cli.Code(err) != cli.CodeUsage {
		t.Fatalf("error = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(".govard", "hooks", "post_sandbox_ssh.sh")); statErr == nil {
		t.Fatal("the file was written")
	}
}

func TestHooksAddRefusesUnknownCommand(t *testing.T) {
	hookProject(t, "")
	for _, event := range []string{"post_upp", "pre-up", "up", "pre_version", "pre_config", "pre_env_exec"} {
		if _, err := runGovard(t, "hooks", "add", event); err == nil || cli.Code(err) != cli.CodeUsage {
			t.Errorf("%s: error = %v", event, err)
		}
	}
}

func TestHooksAddNeverOverwrites(t *testing.T) {
	hookProject(t, "")
	path := filepath.Join(".govard", "hooks", "post_up.sh")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := runGovard(t, "hooks", "add", "post_up")
	data, _ := os.ReadFile(path)
	if err == nil || string(data) != "mine\n" {
		t.Fatalf("error = %v, file %q", err, data)
	}
}

func TestHooksListShowsFiles(t *testing.T) {
	root := hookProject(t, "hooks:\n  pre_snapshot_restore:\n    - run: bash .govard/hooks/pre_snapshot_restore.sh\n")
	unsetSkipHooks(t)
	dir := filepath.Join(root, ".govard", "hooks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"post_up.sh": "## Service: php\n", "post_upp.sh": "", "pre_snapshot_restore.sh": ""} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := runGovard(t, "hooks", "list", "--json")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"step":"post_up.sh","target":"php","state":"active","optional":false,"source":".govard/hooks/post_up.sh"`,
		`"step":"post_upp.sh","target":"host","state":"unknown"`,
		`"step":"pre_snapshot_restore.sh","target":"host","state":"called from YAML"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("list lacks %s:\n%s", want, out)
		}
	}
}
