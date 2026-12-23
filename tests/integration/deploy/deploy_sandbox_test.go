//go:build integration
// +build integration

package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/deploy"

	"govard/tests/integration/harness"
)

// TestDeploySandboxEndToEnd is the deploy feature's regression suite: a real
// container, reached over real SSH and real rsync, running the same pipeline a
// production deploy runs. Nothing in the pipeline knows the target is a
// sandbox, so a green run here is evidence about the pipeline itself rather
// than about a test double.
//
// The container is the `basic` profile: the pipeline, the layout, publish,
// verify, rollback and the lock are all exercised without needing an
// application toolchain, which keeps the test fast enough to run on every push.
func TestDeploySandboxEndToEnd(t *testing.T) {
	env := harness.NewTestEnvironment(t)
	projectDir := env.CreateProjectFromFixture(t, "deploy/code-only", "deploy-sandbox")

	origin, revisions := seedDeployRevisions(t, 2)
	seedSandboxCheckout(t, projectDir, origin)

	up := env.RunGovard(t, projectDir, "sandbox", "up", "--profile", "basic", "--no-seed")
	if up.ExitCode != 0 {
		t.Fatalf("sandbox up failed (%d)\nstdout: %s\nstderr: %s", up.ExitCode, up.Stdout, up.Stderr)
	}
	t.Cleanup(func() {
		env.RunGovard(t, projectDir, "sandbox", "down")
	})

	// The sandbox remote is synthetic now: nothing is written into
	// .govard.local.yml, so `sandbox status` is what reports the live Docker
	// state the deploy pipeline resolves.
	sandboxState := env.RunGovard(t, projectDir, "sandbox", "status")
	sandboxState.AssertSuccess(t)
	sandboxState.AssertOutputContains(t, "running:    true")
	sandboxState.AssertOutputContains(t, "sandbox (configured)")
	if !strings.Contains(sandboxState.Stdout, "ssh -p ") {
		t.Fatalf("the sandbox status names no published SSH port:\n%s", sandboxState.Stdout)
	}

	first := env.RunGovard(t, projectDir, "deploy", "--remote", "sandbox", "--revision", revisions[0], "--yes")
	if first.ExitCode != 0 {
		t.Fatalf("deploy to the sandbox failed (%d)\nstdout: %s\nstderr: %s", first.ExitCode, first.Stdout, first.Stderr)
	}

	// Deploying an unpushed local commit is the whole reason the sandbox mounts
	// a mirror instead of pointing at the real repository.
	second := env.RunGovard(t, projectDir, "deploy", "--remote", "sandbox", "--revision", revisions[1], "--yes")
	if second.ExitCode != 0 {
		t.Fatalf("second deploy failed (%d)\nstdout: %s\nstderr: %s", second.ExitCode, second.Stdout, second.Stderr)
	}

	listed := env.RunGovard(t, projectDir, "deploy", "releases", "sandbox")
	listed.AssertSuccess(t)
	listed.AssertOutputContains(t, "(live)")

	status := env.RunGovard(t, projectDir, "deploy", "status", "sandbox")
	status.AssertSuccess(t)
	status.AssertOutputContains(t, revisions[1][:8])

	// Rollback re-points the symlink against the release that is already on the
	// target: no rebuild, no re-upload.
	rollback := env.RunGovard(t, projectDir, "deploy", "rollback", "sandbox", "--yes")
	if rollback.ExitCode != 0 {
		t.Fatalf("rollback failed (%d)\nstdout: %s\nstderr: %s", rollback.ExitCode, rollback.Stdout, rollback.Stderr)
	}
	rolled := env.RunGovard(t, projectDir, "deploy", "status", "sandbox")
	rolled.AssertSuccess(t)
	rolled.AssertOutputContains(t, revisions[0][:8])

	down := env.RunGovard(t, projectDir, "sandbox", "down")
	down.AssertSuccess(t)
	afterDown := env.RunGovard(t, projectDir, "sandbox", "status")
	afterDown.AssertSuccess(t)
	afterDown.AssertOutputContains(t, "sandbox (not configured)")
}

// TestIntegrationRemoteExecAgainstTheSandbox proves a non-deploy consumer
// reaches the sandbox: `remote exec sandbox` resolves the synthetic remote
// (nothing is written to .govard.local.yml) and runs the command in the
// container `sandbox up` created.
func TestIntegrationRemoteExecAgainstTheSandbox(t *testing.T) {
	env := harness.NewTestEnvironment(t)
	projectDir := env.CreateProjectFromFixture(t, "deploy/code-only", "remote-exec-sandbox")

	// `up` mirrors the working checkout into the container, so the project
	// has to be a checkout holding a revision first.
	origin, _ := seedDeployRevisions(t, 1)
	seedSandboxCheckout(t, projectDir, origin)

	// --docroot real: `remote exec` prefixes `cd` to the sandbox's served
	// path, and a fresh default sandbox holds only a dangling symlink there
	// until the first deploy. A real docroot is a directory from the start,
	// so the exec proves the connection rather than the deploy pipeline.
	// --no-seed: a fixture project has no running origin to derive the
	// snapshot from, so a seeding run would refuse instead of creating the
	// container this test needs.
	up := env.RunGovard(t, projectDir, "sandbox", "up", "--profile", "basic", "--docroot", "real", "--no-seed")
	if up.ExitCode != 0 {
		t.Fatalf("sandbox up failed (%d)\nstdout: %s\nstderr: %s", up.ExitCode, up.Stdout, up.Stderr)
	}
	t.Cleanup(func() {
		env.RunGovard(t, projectDir, "sandbox", "down")
	})

	executed := env.RunGovard(t, projectDir, "remote", "exec", "sandbox", "--", "echo", "hello-from-sandbox")
	if executed.ExitCode != 0 {
		t.Fatalf("remote exec failed (%d)\nstdout: %s\nstderr: %s", executed.ExitCode, executed.Stdout, executed.Stderr)
	}
	if !strings.Contains(executed.Stdout, "hello-from-sandbox") {
		t.Fatalf("remote exec output = %q, want it to reach the sandbox container", executed.Stdout)
	}
}

// `sandbox ssh -- <cmd>` runs the command without a tty and returns the remote
// command's own exit status (the process is replaced by ssh). A bare `--`-less
// word is refused instead of being run.
func TestIntegrationSandboxSSHRunsACommandAndReturnsItsStatus(t *testing.T) {
	env := harness.NewTestEnvironment(t)
	projectDir := env.CreateProjectFromFixture(t, "deploy/code-only", "sandbox-ssh-cmd")

	origin, _ := seedDeployRevisions(t, 1)
	seedSandboxCheckout(t, projectDir, origin)

	up := env.RunGovard(t, projectDir, "sandbox", "up", "--profile", "basic", "--docroot", "real", "--no-seed")
	if up.ExitCode != 0 {
		t.Fatalf("sandbox up failed (%d)\nstdout: %s\nstderr: %s", up.ExitCode, up.Stdout, up.Stderr)
	}
	t.Cleanup(func() {
		env.RunGovard(t, projectDir, "sandbox", "down")
	})

	ok := env.RunGovard(t, projectDir, "sandbox", "ssh", "--", "echo", "hello-from-ssh")
	if ok.ExitCode != 0 || !strings.Contains(ok.Stdout, "hello-from-ssh") {
		t.Fatalf("sandbox ssh -- echo = (%d) %q %q", ok.ExitCode, ok.Stdout, ok.Stderr)
	}
	failed := env.RunGovard(t, projectDir, "sandbox", "ssh", "--", "sh -c 'exit 7'")
	if failed.ExitCode != 7 {
		t.Fatalf("remote exit status must be returned, got %d\nstdout: %s\nstderr: %s", failed.ExitCode, failed.Stdout, failed.Stderr)
	}
	bare := env.RunGovard(t, projectDir, "sandbox", "ssh", "hostname")
	if bare.ExitCode != 2 {
		t.Fatalf("a command without -- must be a usage error (2), got %d", bare.ExitCode)
	}
}

// TestDeploySandboxInPlaceAndDeployerLayout covers the two levers the design
// needs from a sandbox: a real docroot selects in-place publishing, and a
// seeded target proves govard refuses to race the other deploy tool.
func TestDeploySandboxInPlaceAndDeployerLayout(t *testing.T) {
	env := harness.NewTestEnvironment(t)
	projectDir := env.CreateProjectFromFixture(t, "deploy/code-only", "deploy-sandbox-inplace")

	origin, revisions := seedDeployRevisions(t, 1)
	seedSandboxCheckout(t, projectDir, origin)

	up := env.RunGovard(t, projectDir, "sandbox", "up", "--profile", "basic", "--docroot", "real", "--no-seed")
	if up.ExitCode != 0 {
		t.Fatalf("sandbox up --docroot=real failed (%d)\nstdout: %s\nstderr: %s", up.ExitCode, up.Stdout, up.Stderr)
	}
	t.Cleanup(func() {
		env.RunGovard(t, projectDir, "sandbox", "down")
	})

	deployed := env.RunGovard(t, projectDir, "deploy", "--remote", "sandbox", "--revision", revisions[0], "--yes")
	if deployed.ExitCode != 0 {
		t.Fatalf("in-place deploy failed (%d)\nstdout: %s\nstderr: %s", deployed.ExitCode, deployed.Stdout, deployed.Stderr)
	}
	deployed.AssertOutputContains(t, "in_place")

	// The seeded target is owned by the other deploy tool, and govard must
	// refuse rather than race it on the same release directories.
	reset := env.RunGovard(t, projectDir, "sandbox", "reset", "--layout", "deployer", "--docroot", "absent")
	reset.AssertSuccess(t)

	blocked := env.RunGovard(t, projectDir, "deploy", "--remote", "sandbox", "--revision", revisions[0], "--yes")
	if blocked.ExitCode == 0 {
		t.Fatalf("govard deployed onto a target the other tool holds:\n%s", blocked.Stdout)
	}
	if !strings.Contains(blocked.Stderr+blocked.Stdout, "lock") {
		t.Fatalf("the refusal must name the other tool's lock, got:\n%s%s", blocked.Stdout, blocked.Stderr)
	}
}

// seedSandboxCheckout turns the fixture into a checkout that holds the seeded
// revisions, the way a developer's working directory does.
func seedSandboxCheckout(t *testing.T, projectDir, origin string) {
	t.Helper()
	runGitIn(t, projectDir, "init", "-q", "-b", "main")
	runGitIn(t, projectDir, "fetch", "-q", origin, "main")
	runGitIn(t, projectDir, "update-ref", "refs/heads/main", "FETCH_HEAD")
}

// seedOriginFromProject publishes the project directory itself as the origin, so
// the release the target materialises carries the fixture's files — the stub
// `bin/magento` included.
func seedOriginFromProject(t *testing.T, projectDir string) (string, string) {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	origin := filepath.Join(root, "origin.git")

	harness.CopyDir(t, projectDir, work)
	runGitIn(t, work, "init", "-q", "-b", "main")
	runGitIn(t, work, "add", "-A")
	runGitIn(t, work, "commit", "-q", "-m", "initial")
	revision := runGitIn(t, work, "rev-parse", "HEAD")
	runGitIn(t, root, "clone", "-q", "--bare", work, origin)
	return origin, revision
}

// TestDeploySandboxRunsTheMagentoRecipeOverRealSSH deploys a Magento 2 project to
// a real container over real SSH and real rsync, with a `bin/magento` stub that
// *asserts* the arguments the recipe builds: which static-content passes ran, in
// which order, with which `--area`, and that worker control actually moved cron
// and the consumers.
//
// The stub is the point. The static-content split, the worker-control guard and
// the Hyva frontend build all live inside one shell command each, and the recipe's
// guards and fragments were inert until they were executed: `[ "{{settings.mage_mode}}"
// != "developer" ]` expands to `[ "'developer'" != "developer" ]` (always true),
// and `{{settings.frontend_command}}` expands to one quoted word, so the default
// `npm ci && npm run build` was a command the shell could not find. A test that
// reads the template cannot see either; one that runs it against a target can.
//
// A real Magento cannot be installed here — every Magento package is behind
// repo.magento.com credentials, verified with Composer — so the application
// contract that remains unexecuted is Magento's own acceptance of `--area`, which
// is taken from Magento's option definition (Magento_Deploy\Console\
// DeployStaticOptions) and the reference deploy tool's recipe.
func TestDeploySandboxRunsTheMagentoRecipeOverRealSSH(t *testing.T) {
	t.Parallel()
	// One project, one image and one container serve all five layouts. Each
	// layout used to create its own project, and because the image tag carries
	// the project name (SandboxImageTag), that meant one Docker image build per
	// layout: 130s for the table, of which roughly 60s was the first base-image
	// pull and ~13s each was a rebuild. Reusing the sandbox turns the table into
	// what it is testing — five deploys against one target — and a later deploy
	// landing on a target that already holds a release is the more realistic
	// arrangement of the two.
	env := harness.NewTestEnvironment(t)
	projectDir := env.CreateProjectFromFixture(t, "deploy/magento-stub", "deploy-magento-stub")

	// Where the site is served from, so the stub can assert that the maintenance
	// window was opened there. It is the sandbox's own configured current path,
	// and it has to be committed before `up` because that is what seeds the
	// mirror the target deploys from. Unlike the per-layout files below it is the
	// same for every layout, so it is written once.
	if err := os.WriteFile(filepath.Join(projectDir, "served-path.txt"), []byte(deploy.SandboxDefaultPaths().Current+"\n"), 0o644); err != nil {
		t.Fatalf("write the served path: %v", err)
	}

	origin, _ := seedOriginFromProject(t, projectDir)
	seedSandboxCheckout(t, projectDir, origin)
	// The local settings layer is per layout and never part of a revision.
	if err := os.WriteFile(filepath.Join(projectDir, ".git", "info", "exclude"), []byte(".govard.local.yml\n"), 0o644); err != nil {
		t.Fatalf("exclude the local settings layer: %v", err)
	}

	// Every layout commits its own expectation files onto the same checkout, and
	// each commit is a revision the target can deploy. The origin has to carry
	// them too: `sandbox up` refreshes the container's mirror from it.
	commitLayout := func(t *testing.T, testCase struct {
		name     string
		static   string
		frontend string
		settings string
		docroot  string
		sync     string
	}) string {
		t.Helper()
		// The expectation files are the stub's instructions, so a layout that does
		// not want one must not inherit the previous layout's copy: `single` has no
		// frontend, and leaving `hyva`'s file behind would make the stub assert a
		// frontend build that was never requested.
		for _, name := range []string{"deploy-expectation.txt", "frontend-expectation.txt", "sync-expectation.txt"} {
			if err := os.Remove(filepath.Join(projectDir, name)); err != nil && !os.IsNotExist(err) {
				t.Fatalf("clear %s: %v", name, err)
			}
		}
		if err := os.WriteFile(filepath.Join(projectDir, "deploy-expectation.txt"), []byte(testCase.static+"\n"), 0o644); err != nil {
			t.Fatalf("write the expectation: %v", err)
		}
		if testCase.frontend != "" {
			if err := os.WriteFile(filepath.Join(projectDir, "frontend-expectation.txt"), []byte(testCase.frontend+"\n"), 0o644); err != nil {
				t.Fatalf("write the frontend expectation: %v", err)
			}
		}
		if testCase.sync != "" {
			if err := os.WriteFile(filepath.Join(projectDir, "sync-expectation.txt"), []byte(testCase.sync+"\n"), 0o644); err != nil {
				t.Fatalf("write the sync expectation: %v", err)
			}
		}
		// Where the stub keeps the records this test asserts on (the calls it saw,
		// the frontend builds it ran). They cannot live inside either tree: the
		// build runs in the release and the verification runs in the served path,
		// which on an in-place target is a different directory. One absolute path
		// both can reach, named once and committed before the deploy.
		if err := os.WriteFile(filepath.Join(projectDir, "stub-state-dir.txt"), []byte(stubStateDir(testCase.name)+"\n"), 0o644); err != nil {
			t.Fatalf("write the stub state directory: %v", err)
		}

		// The settings layer written for the previous layout sits untracked in the
		// same checkout, and sweeping it into this revision would make each
		// revision carry the previous layout's settings. The repository excludes it
		// (see the exclude file written next to the seed), so `git add -A` can
		// stage the whole tree without dragging it along.
		runGitIn(t, projectDir, "add", "-A")
		runGitIn(t, projectDir, "commit", "-q", "-m", "layout "+testCase.name)
		return runGitIn(t, projectDir, "rev-parse", "HEAD")
	}

	// The cleanup belongs to the parent: a t.Cleanup registered inside a subtest
	// runs when that subtest ends, which would drop the sandbox between layouts and
	// put the image build back on every one of them. It is registered before the
	// first `up` so a layout that leaves a half-created container is still torn
	// down, and it drops the container without --purge because the image is what
	// the next layout reuses.
	parent := t
	parent.Cleanup(func() { env.RunGovard(parent, projectDir, "sandbox", "down") })
	for _, testCase := range []struct {
		name     string
		static   string
		frontend string
		settings string
		// docroot is the layout `sandbox up` should create: empty means the
		// default dangling symlink, "real" means a docroot that is a git checkout
		// already holding the application (an in-place target).
		docroot string
		// sync names what the stub should verify the activation published into the
		// served docroot. Empty means the case does not deploy in place.
		sync string
	}{
		{
			name:   "single",
			static: "single",
		},
		{
			name:     "split",
			static:   "split",
			settings: "    split_static_deployment: true\n    worker_control: true\n",
		},
		{
			// A Hyva theme: frontend_dir points at the theme's Tailwind
			// directory and the default `frontend_command` builds it there, with
			// the Node toolchain on the build machine rather than in govard.
			name:     "hyva",
			static:   "single",
			frontend: "hyva",
			settings: "    frontend_dir: app/design/frontend/Acme/hyva/web/tailwind\n",
		},
		{
			// Two Node-built themes — two storefronts, or a Hyva theme plus a
			// custom one. Every configured directory must be built, each from its
			// own working directory, which is what the list form and the loop are
			// for.
			name:     "hyva-multi",
			static:   "single",
			frontend: "hyva-multi",
			settings: "    frontend_dir:\n" +
				"      - app/design/frontend/Acme/hyva/web/tailwind\n" +
				"      - app/design/frontend/Acme/other/web/tailwind\n",
		},
		{
			// The in-place layout: the docroot is a previous deployment that the
			// activation rewrites while it is being served, which is the case the
			// maintenance window exists for. It is also the case where the window
			// used to be opened on the release being built — where the flag
			// protected nothing — so the stub asserts that both maintenance steps
			// ran in the served directory.
			name:    "in-place",
			static:  "single",
			docroot: "real",
			sync:    "generated",
		},
	} {
		testCase := testCase
		if !t.Run(testCase.name, func(t *testing.T) {
			revision := commitLayout(t, testCase)

			// The settings land in a local layer the test owns outright, and it is
			// settled before `up`: a leftover key from the previous layout would
			// otherwise shape the sandbox the next one is testing.
			localLayer := filepath.Join(projectDir, ".govard.local.yml")
			if testCase.settings == "" {
				if err := os.Remove(localLayer); err != nil && !os.IsNotExist(err) {
					t.Fatalf("clear the local layer: %v", err)
				}
			} else {
				withSettings := "\ndeploy:\n  settings:\n" + testCase.settings
				if err := os.WriteFile(localLayer, []byte(withSettings), 0o644); err != nil {
					t.Fatalf("write the local layer: %v", err)
				}
			}

			// The `php` profile: the recipe runs `{{php_bin}} bin/magento`, and
			// the stub is a PHP script so the target can execute it the way a real
			// Magento would be executed. `up` reuses the container and only
			// refreshes the mirror, so this costs a git push rather than an image
			// build.
			upArgs := []string{"sandbox", "up", "--profile", "php", "--no-seed"}
			if testCase.docroot != "" {
				upArgs = append(upArgs, "--docroot", testCase.docroot)
			}
			up := env.RunGovard(t, projectDir, upArgs...)
			if up.ExitCode != 0 {
				t.Fatalf("sandbox up failed (%d)\nstdout: %s\nstderr: %s", up.ExitCode, up.Stdout, up.Stderr)
			}
			// The `php` profile ships the web tier, so `up` advertises the HTTP
			// half of `deploy:verify`. The verdict below is an exit code, so
			// without this the run would prove nothing about the check happening at
			// all — and the fixture serves `pub/index.php` precisely so that it can.
			// The sandbox remote is synthetic now, so the advertised URL is read
			// back from `sandbox status` rather than from .govard.local.yml.
			sandboxStatus := env.RunGovard(t, projectDir, "sandbox", "status")
			sandboxStatus.AssertSuccess(t)
			if !strings.Contains(sandboxStatus.Stdout, "web:        http://127.0.0.1:") {
				t.Fatalf("the sandbox advertises no web URL, so the HTTP check never runs:\n%s", sandboxStatus.Stdout)
			}

			deployRun := env.RunGovard(t, projectDir, "deploy", "--remote", "sandbox", "--revision", revision, "--yes")
			if deployRun.ExitCode != 0 {
				t.Fatalf("the sandbox deploy failed (%d) — the stub's assertion is the verdict\nstdout: %s\nstderr: %s",
					deployRun.ExitCode, deployRun.Stdout, deployRun.Stderr)
			}
			// The stub fails the deploy if a pass is missing or out of order, so a
			// green deploy is the assertion. Assert the deploy really published.
			status := env.RunGovard(t, projectDir, "deploy", "status", "sandbox")
			status.AssertSuccess(t)
			status.AssertOutputContains(t, revision[:8])
		}) {
			// The layouts share one target, so a failed one leaves the sandbox in
			// the state that broke it: the rest of the table would report a
			// consequence of the first failure instead of its own verdict.
			t.Fatalf("layout %s failed; the remaining layouts share its sandbox and would not be independent", testCase.name)
		}
	}
}

// `govard deploy rollback --with-db` restores the dump recorded by the release
// that ran *after* the one being restored: that deploy dumped the database
// before its own migrations, which is the state the target expects. The restore
// only works when the file reaches Magento under the name and in the directory
// `setup:rollback` demands, which the stub enforces — so a regression to "pass
// the absolute path" ends this deploy with Magento's own error.
func TestDeploySandboxRollsBackWithTheDatabaseDump(t *testing.T) {
	env := harness.NewTestEnvironment(t)
	projectDir := env.CreateProjectFromFixture(t, "deploy/magento-stub", "deploy-sandbox-db-restore")

	if err := os.WriteFile(filepath.Join(projectDir, "deploy-expectation.txt"), []byte("single\n"), 0o644); err != nil {
		t.Fatalf("write the expectation: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "served-path.txt"), []byte(deploy.SandboxDefaultPaths().Current+"\n"), 0o644); err != nil {
		t.Fatalf("write the served path: %v", err)
	}
	stateDir := stubStateDir("deploy-sandbox-db-restore")
	if err := os.WriteFile(filepath.Join(projectDir, "stub-state-dir.txt"), []byte(stateDir+"\n"), 0o644); err != nil {
		t.Fatalf("write the stub state directory: %v", err)
	}
	// Two revisions of the *fixture* project — the stub needs its own files, so
	// this seeds from the checkout rather than from a minimal repository.
	origin, revisions := seedFixtureRevisions(t, projectDir, 2)
	seedSandboxCheckout(t, projectDir, origin)

	// The `full` profile: `--db-backup` takes a real dump with the sandbox's own
	// MariaDB client, so the target needs a database that accepts env.php's
	// credentials. The `php` profile has the client and no server.
	up := env.RunGovard(t, projectDir, "sandbox", "up", "--profile", "full", "--no-seed")
	if up.ExitCode != 0 {
		t.Fatalf("sandbox up failed (%d)\nstdout: %s\nstderr: %s", up.ExitCode, up.Stdout, up.Stderr)
	}
	t.Cleanup(func() { env.RunGovard(t, projectDir, "sandbox", "down") })
	container := deploy.SandboxContainerName(stubProjectName, projectDir)
	provisionStubDatabase(t, container, 0)
	// A target that has run Magento before already has `shared/var/backups`, which
	// the release links in; the restore copies the dump into it under the name
	// `setup:rollback` demands. The old stub created the directory as a side effect
	// of `setup:backup`, so the state it relied on is now set up explicitly. A
	// target where it was never created is a gap in the restore command, reported
	// separately rather than hidden here.
	dockerExec(t, container, "sh", "-c",
		"mkdir -p "+deploy.SandboxDefaultPaths().DeployPath+"/shared/var/backups && chown -R deployer: "+deploy.SandboxDefaultPaths().DeployPath)

	// The stub's records are per deploy, not per sandbox: the state directory is
	// one absolute path both trees can reach, so the second deploy would
	// otherwise count the first one's static-content passes. It can only be
	// cleared after the first deploy has created the served path the remote
	// command starts in.
	resetStubState := func() {
		t.Helper()
		env.RunGovard(t, projectDir, "remote", "exec", "sandbox", "--", "rm", "-rf", stateDir).AssertSuccess(t)
	}

	// The first release records a dump …
	first := env.RunGovard(t, projectDir, "deploy", "--remote", "sandbox", "--revision", revisions[0], "--db-backup", "--yes")
	if first.ExitCode != 0 {
		t.Fatalf("the first deploy failed (%d)\nstdout: %s\nstderr: %s", first.ExitCode, first.Stdout, first.Stderr)
	}
	// … and the second records one too, because *its* dump is the one a rollback
	// to the first release restores: it was taken before the migrations the
	// rollback undoes.
	resetStubState()
	second := env.RunGovard(t, projectDir, "deploy", "--remote", "sandbox", "--revision", revisions[1], "--db-backup", "--yes")
	if second.ExitCode != 0 {
		t.Fatalf("the second deploy failed (%d)\nstdout: %s\nstderr: %s", second.ExitCode, second.Stdout, second.Stderr)
	}

	rollback := env.RunGovard(t, projectDir, "deploy", "rollback", "sandbox", "--with-db", "--yes")
	if rollback.ExitCode != 0 {
		t.Fatalf("rollback --with-db failed (%d) — the stub enforces Magento's own validation\nstdout: %s\nstderr: %s",
			rollback.ExitCode, rollback.Stdout, rollback.Stderr)
	}
	rollback.AssertOutputContains(t, revisions[0][:8])
	// The dump came from release 2, not from the release being restored.
	rollback.AssertOutputContains(t, "recorded by release 2")

	// The recorded dump is private, and Magento's own shared `var/backups` — the
	// directory nothing prunes, holds nothing: the dump is written straight to
	// govard's namespace, and the Magento-shaped copy `setup:rollback` demands is
	// removed again after the restore.
	deployPath := deploy.SandboxDefaultPaths().DeployPath
	recorded := deployPath + "/shared/backups/deploy/2/dump.sql"
	mode := env.RunGovard(t, projectDir, "remote", "exec", "sandbox", "--", "stat", "-c", "%a", recorded)
	mode.AssertSuccess(t)
	if got := strings.TrimSpace(mode.Stdout); got != "600" {
		t.Fatalf("the recorded dump %s has mode %s, want 600", recorded, got)
	}
	// No Magento-shaped dump survives anywhere under the deploy path except the
	// pruned namespace govard owns: the Magento-shaped copy the restore has to
	// place in `var/backups` is removed again. The search is layout
	// independent on purpose — whether `var/backups` is shared or, as in this
	// fixture, a directory the tool creates per release, a leftover shows up.
	leftovers := env.RunGovard(t, projectDir, "remote", "exec", "sandbox", "--",
		"find", deployPath, "-name", "*_db.sql*", "-not", "-path", "*/shared/backups/deploy/*")
	leftovers.AssertSuccess(t)
	if got := strings.TrimSpace(leftovers.Stdout); got != "" {
		t.Fatalf("a dump was left behind after two deploys and a rollback:\n%s", got)
	}
}

// stubProjectName is the project_name of the deploy/magento-stub fixture, which
// names its sandbox container.
const stubProjectName = "deploy-magento-stub"

// The database the fixture's app/etc/env.php points at. The values are committed
// in that file, so a test that provisions something else would dump nothing.
const (
	stubDBName     = "govard_deploy"
	stubDBUser     = "govard_deploy"
	stubDBPassword = "sandbox-dump-secret-7f3a"
)

// dockerExec runs a command inside the sandbox container as root.
func dockerExec(t *testing.T, container string, argv ...string) string {
	t.Helper()
	output, err := exec.Command("docker", append([]string{"exec", container}, argv...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker exec %s %v: %v\n%s", container, argv, err, output)
	}
	return string(output)
}

// provisionStubDatabase creates the database and user env.php names inside a
// `full` profile sandbox, the way a real target's database already exists before
// a deploy. rows > 0 also fills a table so the dump runs long enough for a
// process-list sampler to catch the client.
func provisionStubDatabase(t *testing.T, container string, rows int) {
	t.Helper()
	// `up --no-seed` starts the services without waiting for them.
	dockerExec(t, container, "sh", "-c",
		"for i in $(seq 1 120); do mariadb-admin ping >/dev/null 2>&1 && exit 0; sleep 1; done; echo 'MariaDB never answered' >&2; exit 1")
	statements := fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s`; "+
		"CREATE USER IF NOT EXISTS '%s'@'localhost' IDENTIFIED BY '%s'; "+
		"GRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'localhost'; FLUSH PRIVILEGES;",
		stubDBName, stubDBUser, stubDBPassword, stubDBName, stubDBUser)
	dockerExec(t, container, "sh", "-c", "mariadb -e \"$1\"", "sh", statements)
	if rows > 0 {
		// The sequence engine resolves `seq_1_to_N` against the default database.
		fill := fmt.Sprintf("CREATE TABLE ledger ENGINE=InnoDB SELECT seq AS id, REPEAT('x', 40) AS filler FROM seq_1_to_%d;", rows)
		dockerExec(t, container, "sh", "-c", "mariadb -D "+stubDBName+" -e \"$1\"", "sh", fill)
	}
}

// TestDeploySandboxDBBackupWritesAPrivatePlainDump runs `--db-backup` for real:
// the recipe reads app/etc/env.php, hands the credentials to mariadb-dump through
// an option file, and the dump lands in govard's backup namespace.
//
// The proof has four parts a template assertion cannot give: the file exists, is
// private and holds the database; Magento's own `var/backups` stays empty;
// `setup:backup` is never called (the stub fails the deploy if it is); and the
// password is in neither govard's output nor any process listing sampled while
// the dump ran.
func TestDeploySandboxDBBackupWritesAPrivatePlainDump(t *testing.T) {
	env := harness.NewTestEnvironment(t)
	projectDir := env.CreateProjectFromFixture(t, "deploy/magento-stub", "deploy-sandbox-db-dump")

	envPHP, err := os.ReadFile(filepath.Join(projectDir, "app", "etc", "env.php"))
	if err != nil {
		t.Fatalf("read the fixture env.php: %v", err)
	}
	for _, want := range []string{stubDBName, stubDBUser, stubDBPassword} {
		if !strings.Contains(string(envPHP), want) {
			t.Fatalf("the fixture env.php does not carry %q, so the provisioned database would not match it", want)
		}
	}
	if err := os.WriteFile(filepath.Join(projectDir, "deploy-expectation.txt"), []byte("single\n"), 0o644); err != nil {
		t.Fatalf("write the expectation: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "served-path.txt"), []byte(deploy.SandboxDefaultPaths().Current+"\n"), 0o644); err != nil {
		t.Fatalf("write the served path: %v", err)
	}
	stateDir := stubStateDir("deploy-sandbox-db-dump")
	if err := os.WriteFile(filepath.Join(projectDir, "stub-state-dir.txt"), []byte(stateDir+"\n"), 0o644); err != nil {
		t.Fatalf("write the stub state directory: %v", err)
	}
	origin, revision := seedOriginFromProject(t, projectDir)
	seedSandboxCheckout(t, projectDir, origin)

	up := env.RunGovard(t, projectDir, "sandbox", "up", "--profile", "full", "--no-seed")
	if up.ExitCode != 0 {
		t.Fatalf("sandbox up failed (%d)\nstdout: %s\nstderr: %s", up.ExitCode, up.Stdout, up.Stderr)
	}
	t.Cleanup(func() { env.RunGovard(t, projectDir, "sandbox", "down") })
	container := deploy.SandboxContainerName(stubProjectName, projectDir)
	provisionStubDatabase(t, container, 400000)

	// Sample the target's process list while the deploy runs. The sampler's own
	// command line carries no secret, and it is stopped again below.
	const samples = "/tmp/govard-ps-samples.txt"
	dockerExec(t, container, "sh", "-c", "rm -f "+samples)
	sampler := exec.Command("docker", "exec", container, "sh", "-c",
		"i=0; while [ $i -lt 6000 ]; do ps -eo args >> "+samples+"; i=$((i+1)); sleep 0.02; done # govard-sampler")
	if err := sampler.Start(); err != nil {
		t.Fatalf("start the process-list sampler: %v", err)
	}
	t.Cleanup(func() {
		_ = exec.Command("docker", "exec", container, "pkill", "-f", "govard-sampler").Run()
		_ = sampler.Wait()
	})

	deployed := env.RunGovard(t, projectDir, "deploy", "--remote", "sandbox", "--revision", revision, "--db-backup", "--yes")
	if deployed.ExitCode != 0 {
		t.Fatalf("the --db-backup deploy failed (%d)\nstdout: %s\nstderr: %s", deployed.ExitCode, deployed.Stdout, deployed.Stderr)
	}
	_ = exec.Command("docker", "exec", container, "pkill", "-f", "govard-sampler").Run()

	deployPath := deploy.SandboxDefaultPaths().DeployPath
	recorded := deployPath + "/shared/backups/deploy/1/dump.sql"

	mode := env.RunGovard(t, projectDir, "remote", "exec", "sandbox", "--", "stat", "-c", "%a", recorded)
	mode.AssertSuccess(t)
	if got := strings.TrimSpace(mode.Stdout); got != "600" {
		t.Fatalf("the dump %s has mode %s, want 600", recorded, got)
	}
	env.RunGovard(t, projectDir, "remote", "exec", "sandbox", "--", "test", "-s", recorded).AssertSuccess(t)
	// `remote exec` does not re-quote a shell script, so the content check runs in
	// the container directly.
	dockerExec(t, container, "sh", "-c", "grep -q 'CREATE TABLE `ledger`' "+recorded+" && grep -q 'INSERT INTO `ledger`' "+recorded)

	// Magento's own backup directory holds nothing, and no dump hides anywhere
	// else under the deploy path.
	leftovers := dockerExec(t, container, "find", deployPath, "(", "-name", "*_db.sql*", "-o", "-path", "*/var/backups/*", ")",
		"-type", "f", "-not", "-path", "*/shared/backups/deploy/*")
	if got := strings.TrimSpace(leftovers); got != "" {
		t.Fatalf("a dump or a file was left in Magento's backup directory:\n%s", got)
	}

	// The credential never reached argv: not in govard's output, and not in any
	// process listing sampled while the dump client ran. The sampler has to have
	// seen the client, or its silence proves nothing.
	if strings.Contains(deployed.Stdout+deployed.Stderr, stubDBPassword) {
		t.Fatalf("govard printed the database password:\nstdout: %s\nstderr: %s", deployed.Stdout, deployed.Stderr)
	}
	seen := dockerExec(t, container, "sh", "-c", "grep -c -e 'mariadb-dump' -e 'mysqldump' "+samples+" || true")
	if strings.TrimSpace(seen) == "0" {
		t.Fatalf("the sampler never saw the dump client, so the process-list check proved nothing")
	}
	leaked := dockerExec(t, container, "sh", "-c", "grep -c -F -e '"+stubDBPassword+"' "+samples+" || true")
	if strings.TrimSpace(leaked) != "0" {
		t.Fatalf("the database password appeared in the target's process list %s times", strings.TrimSpace(leaked))
	}
	// And the option file that carried it is gone.
	files := dockerExec(t, container, "sh", "-c", "grep -rl -F -e '"+stubDBPassword+"' /tmp /var/tmp 2>/dev/null | grep -v govard-ps-samples || true")
	if strings.TrimSpace(files) != "" {
		t.Fatalf("a file holding the password was left in a temporary directory:\n%s", files)
	}
}

// TestDeploySandboxDBBackupRefusesATargetWithoutADumpClient is the other half of
// the contract: with no mariadb-dump or mysqldump on the target the preflight
// refuses `--db-backup` as a configuration error (exit 4) before anything is
// changed. The recipe installs a MariaDB client in every sandbox profile, so the
// test removes the dump binaries from a `basic` target to build one that has none.
func TestDeploySandboxDBBackupRefusesATargetWithoutADumpClient(t *testing.T) {
	env := harness.NewTestEnvironment(t)
	projectDir := env.CreateProjectFromFixture(t, "deploy/magento-stub", "deploy-sandbox-db-refuse")

	if err := os.WriteFile(filepath.Join(projectDir, "deploy-expectation.txt"), []byte("single\n"), 0o644); err != nil {
		t.Fatalf("write the expectation: %v", err)
	}
	origin, revision := seedOriginFromProject(t, projectDir)
	seedSandboxCheckout(t, projectDir, origin)

	up := env.RunGovard(t, projectDir, "sandbox", "up", "--profile", "basic", "--no-seed")
	if up.ExitCode != 0 {
		t.Fatalf("sandbox up failed (%d)\nstdout: %s\nstderr: %s", up.ExitCode, up.Stdout, up.Stderr)
	}
	t.Cleanup(func() { env.RunGovard(t, projectDir, "sandbox", "down") })
	container := deploy.SandboxContainerName(stubProjectName, projectDir)
	dockerExec(t, container, "sh", "-c", "rm -f \"$(command -v mariadb-dump)\" \"$(command -v mysqldump)\"")
	if out := dockerExec(t, container, "sh", "-c", "command -v mariadb-dump || command -v mysqldump || echo none"); strings.TrimSpace(out) != "none" {
		t.Fatalf("the target still has a dump client: %s", out)
	}

	refused := env.RunGovard(t, projectDir, "deploy", "--remote", "sandbox", "--revision", revision, "--db-backup", "--yes")
	if refused.ExitCode != 4 {
		t.Fatalf("a target without a dump client must exit 4, got %d\nstdout: %s\nstderr: %s", refused.ExitCode, refused.Stdout, refused.Stderr)
	}
	if !strings.Contains(refused.Stdout+refused.Stderr, "mariadb-dump or mysqldump") {
		t.Fatalf("the refusal must name the missing tool:\nstdout: %s\nstderr: %s", refused.Stdout, refused.Stderr)
	}

	// Nothing was changed: no release was created on the target.
	releases := env.RunGovard(t, projectDir, "deploy", "releases", "sandbox")
	if strings.Contains(releases.Stdout, "(live)") {
		t.Fatalf("the refused deploy left a live release behind:\n%s", releases.Stdout)
	}
}

// stubStateDir is the absolute path the deploy fixture's stub keeps its records
// in: the deploy calls it saw and the frontend builds it ran. It lives inside
// the sandbox container, outside both the release and the docroot, because the
// verification that reads it runs in the served path while the build that wrote
// it ran in the release. Naming it per case keeps two sandboxes — or two deploys
// in one sandbox — from counting each other's work.
func stubStateDir(name string) string {
	return "/tmp/govard-deploy-stub-" + name
}

// seedFixtureRevisions seeds an origin whose revisions carry the project's own
// files, which the Magento recipe's steps need (composer.json, bin/magento, the
// storefront) — unlike seedDeployRevisions, which writes a one-file repository for
// the framework-neutral cases.
func seedFixtureRevisions(t *testing.T, projectDir string, count int) (string, []string) {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	origin := filepath.Join(root, "origin.git")

	harness.CopyDir(t, projectDir, work)
	runGitIn(t, work, "init", "-q", "-b", "main")

	revisions := make([]string, 0, count)
	for index := 0; index < count; index++ {
		if err := os.WriteFile(filepath.Join(work, "app.txt"), []byte(fmt.Sprintf("deployed revision %d\n", index)), 0o644); err != nil {
			t.Fatalf("write the fixture file: %v", err)
		}
		runGitIn(t, work, "add", "-A")
		runGitIn(t, work, "commit", "-q", "-m", fmt.Sprintf("revision %d", index))
		revisions = append(revisions, runGitIn(t, work, "rev-parse", "HEAD"))
	}
	runGitIn(t, root, "clone", "-q", "--bare", work, origin)
	return origin, revisions
}
