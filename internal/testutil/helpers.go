package testutil

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"syscall"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"govard/internal/blueprints"
	"govard/internal/deploy"
	"govard/internal/engine"
)

// ANSIEscape matches ANSI SGR escape sequences stripped from captured output.
var ANSIEscape = regexp.MustCompile("\x1b\\[[0-9;]*m")

// ContainsAdjacent reports whether fragment appears as a contiguous slice of
// values.
func ContainsAdjacent(values, fragment []string) bool {
	for index := 0; index+len(fragment) <= len(values); index++ {
		if reflect.DeepEqual(values[index:index+len(fragment)], fragment) {
			return true
		}
	}
	return false
}

// ContainsString reports whether expected appears in items.
func ContainsString(items []string, expected string) bool {
	for _, item := range items {
		if item == expected {
			return true
		}
	}
	return false
}

// ContainsSubstring reports whether substr appears in s.
func ContainsSubstring(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 || containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// SetTestGovardHome gives the test its own GOVARD_HOME_DIR inside root.
func SetTestGovardHome(t testing.TB, root string) string {
	t.Helper()

	homeDir := filepath.Join(root, ".govard-home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatalf("create test govard home: %v", err)
	}
	t.Setenv("GOVARD_HOME_DIR", homeDir)
	return homeDir
}

// RenderComposeWithConfig renders the compose file for config in a temporary
// project with its own GOVARD_HOME_DIR.
func RenderComposeWithConfig(t testing.TB, config engine.Config) string {
	t.Helper()

	tempDir := t.TempDir()
	SetTestGovardHome(t, tempDir)

	destBlueprintsDir := filepath.Join(tempDir, "blueprints")
	if err := os.CopyFS(destBlueprintsDir, blueprints.FS); err != nil {
		t.Fatalf("Failed to copy blueprints: %v", err)
	}

	if err := engine.RenderBlueprint(tempDir, config); err != nil {
		t.Fatalf("Failed to render blueprint: %v", err)
	}

	content, err := os.ReadFile(engine.ComposeFilePathWithProfile(tempDir, config.ProjectName, config.Profile))
	if err != nil {
		t.Fatalf("Failed to read generated compose file: %v", err)
	}

	return string(content)
}

// AssertMode0600 fails the test unless path has mode 0600.
func AssertMode0600(t testing.TB, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("%s mode = %o, want 600", path, got)
	}
}

// SetPermissiveUmask sets the process umask to 022 for the test and restores
// the previous one on cleanup.
func SetPermissiveUmask(t testing.TB) {
	t.Helper()
	previous := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(previous) })
}

// InstallDBCommandRuntimeDockerShim writes a fake `docker` into shimDir that
// answers the DB runtime inspect/exec probes.
func InstallDBCommandRuntimeDockerShim(t testing.TB, shimDir string) {
	t.Helper()
	script := `#!/bin/sh
set -eu
log="${DB_COMMAND_RUNTIME_LOG:-}"
if [ -n "$log" ]; then
  printf 'docker|%s\n' "$*" >> "$log"
fi
if [ "${1:-}" = "inspect" ] && [ "${2:-}" = "-f" ]; then
  case "${3:-}" in
    "{{.State.Running}}")
      echo "true"
      exit 0
      ;;
    "{{range .Config.Env}}{{println .}}{{end}}")
      cat <<'EOF'
MYSQL_USER=dbuser
MYSQL_PASSWORD=dbpass
MYSQL_DATABASE=dbname
EOF
      exit 0
      ;;
  esac
fi
if [ "${1:-}" = "exec" ]; then
  case "$*" in
    *mysqldump*)
      printf 'CREATE TABLE demo (id INT);\n'
      exit 0
      ;;
    *)
      exit 0
      ;;
  esac
fi
exit 0
`
	path := filepath.Join(shimDir, "docker")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write docker shim: %v", err)
	}
}

// HermeticGitEnv layers the per-test core.excludesFile pin on top of the
// suite-wide gitHousekeepingBase guards. os/exec takes the LAST
// GIT_CONFIG_COUNT in the environment, so base and pin travel as one entry
// whose count derives from the base length — never a second literal.
func HermeticGitEnv() []string {
	pairs := append(append([][2]string{}, gitHousekeepingBase...), [2]string{"core.excludesFile", "/dev/null"})
	env := append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_COUNT="+strconv.Itoa(len(pairs)),
	)
	for i, pair := range pairs {
		env = append(env,
			"GIT_CONFIG_KEY_"+strconv.Itoa(i)+"="+pair[0],
			"GIT_CONFIG_VALUE_"+strconv.Itoa(i)+"="+pair[1],
		)
	}
	return env
}

// SnapshotCommandTreeFlags returns a func that puts every flag of the whole
// command tree back the way it was, and calling it is not optional.
//
// cmd.RootCommandForTest hands out ONE process-wide object, and cobra parses
// flags onto the live command, not onto a copy. Two leaks in this package were
// pre-existing and only became visible when #469 added tests that actually run
// `tunnel stop`:
//
//   - renderDeployHelp executes `tunnel stop --help`, and cobra registers
//     --help at execute time (command.go:1219) and leaves it set on the
//     command, so every later Execute of that command printed help and skipped
//     RunE entirely.
//   - the tunnel tests execute `tunnel start --plan` and `tunnel start <url>
//     --url <flag>`, leaving --plan and --url set, so a later `tunnel start`
//     silently became a dry run and a later one reported a bogus "not both".
//
// The tree is walked rather than one command, because the leak can sit on a
// parent (persistent flags) as easily as on the command under test. Values are
// captured and restored rather than reset to DefValue, because `audit run
// --checks` declares a non-empty default ([]string{"lint"}) that
// Replace([]string{}) would silently delete.
func SnapshotCommandTreeFlags(t testing.TB, root *cobra.Command) func() {
	t.Helper()
	type savedFlag struct {
		flag    *pflag.Flag
		isSlice bool
		value   string
		slice   []string
	}
	var saved []savedFlag
	seen := map[*pflag.Flag]bool{}
	visit := func(set *pflag.FlagSet) {
		if set == nil {
			return
		}
		set.VisitAll(func(flag *pflag.Flag) {
			if seen[flag] {
				return
			}
			seen[flag] = true
			entry := savedFlag{flag: flag, value: flag.Value.String()}
			if slice, ok := flag.Value.(pflag.SliceValue); ok {
				entry.isSlice = true
				entry.slice = append([]string(nil), slice.GetSlice()...)
			}
			saved = append(saved, entry)
		})
	}
	var walk func(command *cobra.Command)
	walk = func(command *cobra.Command) {
		visit(command.Flags())
		visit(command.PersistentFlags())
		for _, child := range command.Commands() {
			walk(child)
		}
	}
	walk(root)

	return func() {
		t.Helper()
		for _, entry := range saved {
			var err error
			if entry.isSlice {
				err = entry.flag.Value.(pflag.SliceValue).Replace(entry.slice)
			} else {
				err = entry.flag.Value.Set(entry.value)
			}
			if err != nil {
				t.Errorf("restore --%s to %q: %v", entry.flag.Name, entry.value, err)
			}
			entry.flag.Changed = false
		}
		// Flags cobra registers lazily at execute time -- --help above all,
		// command.go:1219 -- do not exist yet when the snapshot is taken, so
		// they cannot be captured. Reset anything that appeared meanwhile to its
		// default; leaving --help set makes every later Execute of that command
		// print help and skip RunE.
		var resetLate func(command *cobra.Command)
		resetLate = func(command *cobra.Command) {
			reset := func(set *pflag.FlagSet) {
				if set == nil {
					return
				}
				set.VisitAll(func(flag *pflag.Flag) {
					if seen[flag] {
						return
					}
					seen[flag] = true
					if slice, ok := flag.Value.(pflag.SliceValue); ok {
						_ = slice.Replace(nil)
					} else {
						_ = flag.Value.Set(flag.DefValue)
					}
					flag.Changed = false
				})
			}
			reset(command.Flags())
			reset(command.PersistentFlags())
			for _, child := range command.Commands() {
				resetLate(child)
			}
		}
		resetLate(root)
	}
}

// WriteRuntimeConfig writes a .govard.yml into dir.
func WriteRuntimeConfig(t testing.TB, dir string, content string) {
	t.Helper()
	path := filepath.Join(dir, ".govard.yml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config %s: %v", path, err)
	}
}

// ReadRuntimeLog reads a log file, treating a missing file as empty.
func ReadRuntimeLog(t testing.TB, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(bytes.TrimSpace(data))
}

// OverlayBase mirrors what deploy.SandboxRemoteConfig produces for a running
// PHP sandbox: the container-derived identity, plus the four settings that
// describe the container itself.
func OverlayBase() engine.RemoteConfig {
	return engine.RemoteConfig{
		Host: "127.0.0.1", Port: 32998, User: deploy.SandboxUser, Path: "/home/deployer/public_html",
		Sandbox: true, Protected: engine.BoolPtr(false),
		Auth: engine.RemoteAuth{Method: "keyfile", KeyPath: ".govard/sandbox/id_ed25519"},
		Deploy: &engine.DeployConfig{Repository: deploy.SandboxRepoPath, DeployPath: "/home/deployer/.deployer",
			Settings: map[string]any{"owner": "1000:1000", "writable_mode": "chmod_chown", "php_bin": "php", "php_version": "8.4"}},
	}
}

// Itoa formats a non-negative int as decimal.
func Itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := ""
	for value > 0 {
		digits = string(rune('0'+value%10)) + digits
		value /= 10
	}
	return digits
}

// OsWriteFile writes data to path, creating parent directories.
func OsWriteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := OsMkdirAll(dir); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// OsMkdirAll creates path and parents.
func OsMkdirAll(path string) error {
	return os.MkdirAll(path, 0o755)
}

// ResetCommandFlags resets every local flag on command to its default.
func ResetCommandFlags(command *cobra.Command) {
	command.Flags().VisitAll(func(flag *pflag.Flag) {
		if err := flag.Value.Set(flag.DefValue); err != nil {
			panic(err)
		}
		flag.Changed = false
	})
}
