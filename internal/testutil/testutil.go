// Package testutil holds test-only helpers shared by the unit and integration
// suites. Only _test.go files may import it, so nothing in a production build
// depends on it.
package testutil

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/pterm/pterm"
)

// Main is the TestMain harness for a test package: it disables pterm colour,
// stops child git processes from doing background housekeeping, fails DNS
// queries at once, puts a php
// stand-in first on PATH, gives the package its own temporary GOVARD_HOME_DIR,
// and restores the environment on exit.
func Main(m *testing.M) {
	pterm.DisableColor()
	disableGitHousekeeping()
	disableHostDNS()
	// A developer's own setting must not decide whether the hook tests pass.
	_ = os.Unsetenv("GOVARD_SKIP_HOOKS")
	originalPath := os.Getenv("PATH")
	phpDir := installPHPStandIn()
	originalGovardHome, hadGovardHome := os.LookupEnv("GOVARD_HOME_DIR")

	tempGovardHome, err := os.MkdirTemp("", "govard-tests-home-*")
	if err != nil {
		panic(err)
	}

	if err := os.Setenv("GOVARD_HOME_DIR", tempGovardHome); err != nil {
		panic(err)
	}

	code := m.Run()

	_ = os.RemoveAll(tempGovardHome)
	_ = os.RemoveAll(phpDir)
	_ = os.Setenv("PATH", originalPath)
	if hadGovardHome {
		_ = os.Setenv("GOVARD_HOME_DIR", originalGovardHome)
	} else {
		_ = os.Unsetenv("GOVARD_HOME_DIR")
	}

	os.Exit(code)
}

// disableHostDNS answers names from the hosts file only. A host that sends
// *.test to Govard's own DNS waits out a timeout on every lookup while the
// proxy is down, which made these tests as slow as the host's network.
func disableHostDNS() {
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New("DNS is disabled in tests")
		},
	}
}

// disableGitHousekeeping stops the git processes these tests start from doing
// background maintenance of their own.
//
// `git fetch` and `git commit` may run `gc --auto`, which detaches a `git gc`
// that keeps writing into the repository after the command that started it has
// returned. `t.TempDir` cleanup then fails with "directory not empty" while that
// process is still creating pack files — seen in CI on
// TestCoreCheckRefreshesTheSandboxMirror, which refreshes a bare mirror inside a
// temp directory. GIT_CONFIG_* injects the setting into every git process this
// binary starts, including the ones govard runs through its own runner, and it
// applies to repositories created later, which a per-repo `git config` would not.
func disableGitHousekeeping() {
	setGitConfig := func(key, value string) {
		if err := os.Setenv(key, value); err != nil {
			panic(err)
		}
	}
	setGitConfig("GIT_CONFIG_COUNT", strconv.Itoa(len(gitHousekeepingBase)))
	for i, pair := range gitHousekeepingBase {
		setGitConfig("GIT_CONFIG_KEY_"+strconv.Itoa(i), pair[0])
		setGitConfig("GIT_CONFIG_VALUE_"+strconv.Itoa(i), pair[1])
	}
}

// gitHousekeepingBase is the single source for suite-wide git guards: Main
// exports them process-wide, HermeticGitEnv layers per-test pins on top of the
// same list. Add new guards here, never as a second literal.
var gitHousekeepingBase = [][2]string{
	{"gc.auto", "0"},
	{"maintenance.auto", "false"},
}

// GitHousekeepingBase returns the process-wide git guards Main exports.
func GitHousekeepingBase() [][2]string {
	return append([][2]string(nil), gitHousekeepingBase...)
}

var repoRoot = sync.OnceValue(func() string {
	_, file, _, ok := runtime.Caller(0)
	start := ""
	if ok {
		start = filepath.Dir(file)
	}
	if start == "" {
		wd, err := os.Getwd()
		if err != nil {
			panic("testutil: cannot locate repository root: " + err.Error())
		}
		start = wd
	}
	dir := start
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return filepath.Clean(filepath.Join(start, "..", ".."))
		}
		dir = parent
	}
})

// RepoRoot returns the module root located from this package's source path, so
// it does not depend on the caller's working directory.
func RepoRoot() string {
	return repoRoot()
}

// Chdir changes the working directory to dir for the duration of the test.
// It panics when the test is parallel, matching t.Chdir.
func Chdir(t testing.TB, dir string) {
	t.Helper()
	t.Chdir(dir)
}

// ChdirRepo changes the working directory to the repository root for the
// duration of the test.
func ChdirRepo(t testing.TB) {
	t.Helper()
	Chdir(t, RepoRoot())
}

// WriteFile writes content to path as 0644, creating parent directories.
func WriteFile(t testing.TB, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// ReadRepoFile reads a file relative to the repository root.
func ReadRepoFile(t testing.TB, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(RepoRoot(), rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

// Run executes git with args in dir using an isolated author identity and
// returns the trimmed combined output.
func Run(t testing.TB, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = dir
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// Git is the explicit name for Run: it executes git in dir and returns the
// trimmed combined output.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	return Run(t, dir, args...)
}

// phpStandIn answers the two probes the deploy preflight makes and succeeds
// silently for anything else.
const phpStandIn = "#!/bin/sh\n" +
	"case \"$*\" in\n" +
	"  *PHP_VERSION*) printf '8.3.6' ;;\n" +
	"  *extension_loaded*) printf '0' ;;\n" +
	"esac\n"

// installPHPStandIn puts phpStandIn first on PATH for the whole test binary and
// returns its directory.
func installPHPStandIn() string {
	dir, err := os.MkdirTemp("", "govard-tests-php-*")
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(dir+"/php", []byte(phpStandIn), 0o755); err != nil {
		panic(err)
	}
	if err := os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
		panic(err)
	}
	return dir
}

// HermeticPHP puts phpStandIn first on PATH again, over any php the test itself
// installed. It does not run PHP code, so a test that needs real PHP semantics
// must not use it.
func HermeticPHP(t testing.TB) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/php", []byte(phpStandIn), 0o755); err != nil {
		t.Fatalf("write php stand-in: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// StubBuilderToolchain puts fixed php/composer/node stand-ins first on PATH so
// a build records a stable toolchain digest without starting containers or
// runtimes. The versions are arbitrary but fixed: the digest only has to be
// stable within the run for cache hits to hit and misses to miss. A test that
// asserts how versions shape the digest (TestBuilderToolVersionsDecideTheirDigest)
// must not use it.
func StubBuilderToolchain(t testing.TB) {
	t.Helper()
	HermeticPHP(t)
	dir := t.TempDir()
	shims := map[string]string{
		"composer": "#!/bin/sh\nprintf 'Composer version 2.9.9 2025-01-01\n'\n",
		"node":     "#!/bin/sh\nprintf 'v20.99.0\n'\n",
	}
	for name, script := range shims {
		if err := os.WriteFile(dir+"/"+name, []byte(script), 0o755); err != nil {
			t.Fatalf("write %s stand-in: %v", name, err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
