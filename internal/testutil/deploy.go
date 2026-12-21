package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/deploy"
	"govard/internal/engine"
)

// ArtifactFixture writes a ready artifact and release directory for deploy tests.
func ArtifactFixture(t testing.TB, revision string) (string, string) {
	t.Helper()
	root := t.TempDir()
	artifactDir := filepath.Join(root, "artifact")
	releaseDir := filepath.Join(root, "releases", "1")
	WriteFile(t, filepath.Join(artifactDir, "app.txt"), "deployed\n")
	WriteFile(t, filepath.Join(artifactDir, "vendor", "autoload.php"), "<?php\n")

	manifest, err := deploy.BuildManifest(artifactDir, revision, "8.2.11")
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}
	if err := deploy.WriteManifest(artifactDir, manifest); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.MkdirAll(releaseDir, 0o755); err != nil {
		t.Fatalf("mkdir release: %v", err)
	}
	return artifactDir, releaseDir
}

// SeedBuildRepo creates a git repo with a committed PHP project and returns its
// path and HEAD revision.
func SeedBuildRepo(t testing.TB) (string, string) {
	t.Helper()
	// BuildArtifactDir probes the local PHP for a Composer project. The host
	// php can be a container shim, so an unstubbed probe pays a container
	// start and can blow the unit test budget under load.
	HermeticPHP(t)
	work := filepath.Join(t.TempDir(), "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatalf("mkdir work: %v", err)
	}
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = work
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}

	runGit("init", "-q", "-b", "main")
	WriteFile(t, filepath.Join(work, "app.php"), "<?php echo 'v1';\n")
	WriteFile(t, filepath.Join(work, "composer.lock"), `{"packages":[]}`)
	runGit("add", ".")
	runGit("commit", "-q", "-m", "v1")
	return work, runGit("rev-parse", "HEAD")
}

// SeedGitRepo creates a bare origin and a pushed working repository, returning
// the origin path and HEAD revision.
func SeedGitRepo(t testing.TB) (string, string) {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	work := filepath.Join(root, "work")

	runGit := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}

	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatalf("mkdir work: %v", err)
	}
	runGit(root, "init", "--bare", "-q", origin)
	runGit(work, "init", "-q", "-b", "main")
	WriteFile(t, filepath.Join(work, "app.txt"), "v1\n")
	runGit(work, "add", ".")
	runGit(work, "commit", "-q", "-m", "v1")
	WriteFile(t, filepath.Join(work, "app.txt"), "v2\n")
	runGit(work, "add", ".")
	runGit(work, "commit", "-q", "-m", "v2")
	revision := runGit(work, "rev-parse", "HEAD")
	runGit(work, "remote", "add", "origin", origin)
	runGit(work, "push", "-q", "origin", "main")
	return origin, revision
}

// DeployOptionsForTest resolves local deploy options for cfg at revision.
func DeployOptionsForTest(t testing.TB, cfg engine.Config, revision string) deploy.Options {
	t.Helper()
	options, err := deploy.ResolveOptionsForTest(cfg, "local", deploy.Overrides{Revision: revision, Yes: true})
	if err != nil {
		t.Fatalf("resolve options: %v", err)
	}
	return options
}

// DeployRemoteConfig writes a generic project config with a local remote.
func DeployRemoteConfig(t testing.TB, root, repository string) engine.Config {
	t.Helper()
	WriteFile(t, filepath.Join(root, ".govard.yml"), `
project_name: sample
framework: generic
domain: sample.test
deploy:
  keep_releases: 2
  settings:
    shared_files: [app/etc/env.php]
    writable_dirs: [var]
remotes:
  local:
    host: 127.0.0.1
    user: deployer
    path: `+filepath.Join(root, "public_html")+`
    local: true
    deploy:
      deploy_path: `+filepath.Join(root, ".deployer")+`
      branch: main
      repository: `+repository+`
`)
	cfg, _, err := engine.LoadConfigFromDir(root, true)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	return cfg
}

// ConditionalMigratePlanProject writes a Magento2 project with a local remote,
// changes into it, and calls resetPlanFlags on cleanup.
func ConditionalMigratePlanProject(t testing.TB, resetPlanFlags func()) {
	t.Helper()
	origin, _ := SeedGitRepo(t)
	root := t.TempDir()
	WriteFile(t, filepath.Join(root, ".govard.yml"), `
project_name: sample
framework: magento2
domain: sample.test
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
	previous, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	t.Cleanup(resetPlanFlags)
}

// SameTestFile reports whether left and right refer to the same file.
func SameTestFile(t testing.TB, left string, right string) bool {
	t.Helper()

	leftInfo, err := os.Stat(left)
	if err != nil {
		t.Fatalf("stat %s: %v", left, err)
	}
	rightInfo, err := os.Stat(right)
	if err != nil {
		t.Fatalf("stat %s: %v", right, err)
	}
	return os.SameFile(leftInfo, rightInfo)
}
