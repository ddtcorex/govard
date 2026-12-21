package deploy_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"govard/internal/deploy"
	"govard/internal/engine"
	"govard/internal/testutil"
)

func TestLockIsAtomicAndRefusesASecondHolder(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	ctx := context.Background()
	sc := deploy.StepContextForTest(host, deploy.Options{})

	if err := deploy.CoreLock(ctx, sc); err != nil {
		t.Fatalf("first lock: %v", err)
	}
	if err := deploy.CoreLock(ctx, sc); !errors.Is(err, deploy.ErrLockHeld) {
		t.Fatalf("second lock err = %v, want ErrLockHeld", err)
	}
	if err := deploy.CoreUnlock(ctx, sc); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	if err := deploy.CoreLock(ctx, sc); err != nil {
		t.Fatalf("re-lock after unlock: %v", err)
	}
}

func TestLockRefusesWhileDeployerHoldsItsOwnLock(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	ctx := context.Background()
	if _, err := host.Runner().Run(ctx, "mkdir -p "+host.DepPath()+" && touch "+host.DeployerLockPath(), deploy.RunOptions{}); err != nil {
		t.Fatalf("seed deployer lock: %v", err)
	}
	err := deploy.CoreLock(ctx, deploy.StepContextForTest(host, deploy.Options{}))
	if !errors.Is(err, deploy.ErrDeployerLockHeld) {
		t.Fatalf("err = %v, want ErrDeployerLockHeld", err)
	}
}

func TestCoreReleaseRefusesToReuseAnExistingNumber(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	ctx := context.Background()
	sc := deploy.StepContextForTest(host, deploy.Options{})

	if _, err := host.Runner().Run(ctx, "mkdir -p "+host.ReleasePath("1"), deploy.RunOptions{}); err != nil {
		t.Fatalf("seed release dir: %v", err)
	}
	next, err := deploy.NextReleaseNumberForTest(ctx, host)
	if err != nil {
		t.Fatalf("next release number: %v", err)
	}
	if next != "2" {
		t.Fatalf("next release = %q, want 2", next)
	}

	// A release whose number is already fixed (a resume, or a retry) must not
	// be created twice.
	sc.Release = deploy.NewReleaseForTest("2", "abc", "local")
	if _, err := host.Runner().Run(ctx, "mkdir -p "+host.ReleasePath("2"), deploy.RunOptions{}); err != nil {
		t.Fatalf("seed release dir 2: %v", err)
	}
	if err := deploy.CoreRelease(ctx, sc); !errors.Is(err, deploy.ErrReleaseExists) {
		t.Fatalf("err = %v, want ErrReleaseExists", err)
	}

	sc.Release = deploy.NewReleaseForTest("3", "abc", "local")
	if err := deploy.CoreRelease(ctx, sc); err != nil {
		t.Fatalf("create release 3: %v", err)
	}
	if _, err := host.Runner().Run(ctx, "test -d "+host.ReleasePath("3"), deploy.RunOptions{}); err != nil {
		t.Fatalf("release 3 missing: %v", err)
	}
}

// A release directory that carries govard's own record for that same release is
// govard's own half-made release, not a stranger's.
//
// The refusal exists to protect a release the other deploy tool created. A
// directory with govard's record inside belongs to this deploy: a run that died
// between creating the directory and finishing, or a record a previous version
// left inconsistent, must still be continuable. Refusing it turned every later
// `--resume` into the same error with no way forward.
func TestCoreReleaseContinuesAReleaseThatCarriesItsOwnRecord(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	ctx := context.Background()
	sc := deploy.StepContextForTest(host, deploy.Options{})

	if _, err := host.Runner().Run(ctx, "mkdir -p "+host.ReleasePath("1"), deploy.RunOptions{}); err != nil {
		t.Fatalf("seed release dir: %v", err)
	}
	record := deploy.NewReleaseForTest("1", "abc", "main")
	record.Status = deploy.StatusFailed
	record.Tasks = []deploy.StepRecord{{ID: deploy.TaskRelease, Status: deploy.StepFailed}}
	if err := deploy.WriteRelease(ctx, host, record); err != nil {
		t.Fatalf("seed release record: %v", err)
	}

	sc.Release = deploy.NewReleaseForTest("1", "abc", "main")
	if err := deploy.CoreRelease(ctx, sc); err != nil {
		t.Fatalf("a release carrying govard's own record must be continuable: %v", err)
	}
	if _, err := host.Runner().Run(ctx, "test -f "+host.ReleaseRecordPath("1"), deploy.RunOptions{}); err != nil {
		t.Fatalf("the release record must survive the step: %v", err)
	}
}

func TestCoreCheckRefusesSubmodules(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	if err := os.WriteFile(filepath.Join(root, ".gitmodules"), []byte("[submodule \"x\"]\n"), 0o644); err != nil {
		t.Fatalf("seed .gitmodules: %v", err)
	}
	sc := deploy.StepContextForTest(host, deploy.Options{})
	sc.WorkDir = root
	if err := deploy.CoreCheck(context.Background(), sc); !errors.Is(err, deploy.ErrSubmodulesUnsupported) {
		t.Fatalf("err = %v, want ErrSubmodulesUnsupported", err)
	}
}

func TestCoreCodeFetchesIntoTheMirrorAndExtractsExactlyTheRevision(t *testing.T) {
	t.Parallel()
	origin, revision := testutil.SeedGitRepo(t)
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	ctx := context.Background()

	sc := deploy.StepContextForTest(host, deploy.Options{Repository: origin, Revision: revision, Branch: "main"})
	sc.Release = deploy.NewReleaseForTest("1", revision, "main")
	if err := deploy.CoreRelease(ctx, sc); err != nil {
		t.Fatalf("release: %v", err)
	}
	if err := deploy.CoreCode(ctx, sc); err != nil {
		t.Fatalf("code: %v", err)
	}

	content, err := host.Runner().Run(ctx, "cat "+host.ReleasePath("1")+"/app.txt", deploy.RunOptions{})
	if err != nil {
		t.Fatalf("read extracted file: %v", err)
	}
	if strings.TrimSpace(content.Stdout) != "v2" {
		t.Fatalf("extracted content = %q, want v2 (the requested revision)", content.Stdout)
	}
	if _, err := host.Runner().Run(ctx, "test -d "+host.RepoPath(), deploy.RunOptions{}); err != nil {
		t.Fatalf("bare mirror missing: %v", err)
	}
}

func TestCoreCodeFailsLoudlyForAnUnknownRevision(t *testing.T) {
	t.Parallel()
	origin, _ := testutil.SeedGitRepo(t)
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	sc := deploy.StepContextForTest(host, deploy.Options{Repository: origin, Revision: "0000000000000000000000000000000000000000", Branch: "main"})
	sc.Release = deploy.NewReleaseForTest("1", "deadbeef", "main")
	sc.Release.Path = host.ReleasePath("1")
	if err := deploy.CoreCode(context.Background(), sc); !errors.Is(err, deploy.ErrRevisionMissing) {
		t.Fatalf("err = %v, want ErrRevisionMissing", err)
	}
}

// seedGitRepo creates a bare origin with two commits and returns its path and
// the second commit's SHA.
func TestCoreSharedLinksExistingSharedEntries(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	ctx := context.Background()

	testutil.WriteFile(t, filepath.Join(host.SharedPath(), "app/etc/env.php"), "<?php return [];\n")
	if _, err := host.Runner().Run(ctx, "mkdir -p "+host.ReleasePath("1"), deploy.RunOptions{}); err != nil {
		t.Fatalf("seed release: %v", err)
	}

	sc := deploy.StepContextForTest(host, deploy.Options{
		Settings: map[string]any{"shared_files": []string{"app/etc/env.php"}},
	})
	sc.Release = deploy.NewReleaseForTest("1", "abc", "local")
	sc.Release.Path = host.ReleasePath("1")
	if err := deploy.CoreShared(ctx, sc); err != nil {
		t.Fatalf("shared: %v", err)
	}

	link, err := host.Runner().Run(ctx, "readlink -f "+host.ReleasePath("1")+"/app/etc/env.php", deploy.RunOptions{})
	if err != nil {
		t.Fatalf("read shared link: %v", err)
	}
	if strings.TrimSpace(link.Stdout) != host.SharedPath()+"/app/etc/env.php" {
		t.Fatalf("shared link -> %q, want the shared entry", strings.TrimSpace(link.Stdout))
	}
}

// A shared directory the checkout tracks is materialised as a real directory by
// `deploy:code` — Magento keeps `pub/media/*/.htaccess` under version control, so
// every fresh release has one. `ln -sfn SOURCE TARGET` does not replace an
// existing directory: it exits 0 and creates the link *inside* it
// (`pub/media/media`), so the release kept reading its own media tree while the
// step reported success. Measured on three live targets on 2026-09-25: a real
// `releases/<n>/pub/media` holding a stray `media -> …/shared/pub/media`.
func TestCoreSharedReplacesARealDirectoryWithTheSharedLink(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	ctx := context.Background()

	sharedMedia := filepath.Join(host.SharedPath(), "pub", "media")
	testutil.WriteFile(t, filepath.Join(sharedMedia, "catalog/logo.png"), "shared image\n")
	// The placeholder the checkout carries, one level inside the directory that
	// has to become the link.
	testutil.WriteFile(t, filepath.Join(host.ReleasePath("1"), "pub/media/.htaccess"), "# placeholder\n")

	sc := deploy.StepContextForTest(host, deploy.Options{
		Settings: map[string]any{"shared_dirs": []string{"pub/media"}},
	})
	sc.Release = deploy.NewReleaseForTest("1", "abc", "local")
	sc.Release.Path = host.ReleasePath("1")
	if err := deploy.CoreShared(ctx, sc); err != nil {
		t.Fatalf("shared: %v", err)
	}

	target := filepath.Join(host.ReleasePath("1"), "pub", "media")
	info, err := os.Lstat(target)
	if err != nil {
		t.Fatalf("stat the release's shared directory: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the release's pub/media is a %s, want a symlink to the shared tree", info.Mode().Type())
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatalf("resolve the release's shared directory: %v", err)
	}
	want, err := filepath.EvalSymlinks(sharedMedia)
	if err != nil {
		t.Fatalf("resolve the shared directory: %v", err)
	}
	if resolved != want {
		t.Fatalf("pub/media -> %q, want %q", resolved, want)
	}
	// The stray link `ln` leaves behind is the shape of the bug, so its absence
	// is asserted by name rather than implied by the checks above.
	if _, err := os.Lstat(filepath.Join(target, "media")); !os.IsNotExist(err) {
		t.Fatalf("a link landed inside the directory instead of replacing it: %v", err)
	}
}

// A shared directory nested inside another one is reachable through the outer
// link, and linking it again reaches *into the shared tree*: once `pub/media` is
// the link, `<release>/pub/media/catalog` is `shared/pub/media/catalog` itself, a
// real directory that is not a symlink. Replacing it would delete the shared data
// the whole step exists to preserve, so the nested entry is left to the outer one.
func TestCoreSharedLeavesANestedSharedDirectoryToItsParent(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	ctx := context.Background()

	image := filepath.Join(host.SharedPath(), "pub/media/catalog/product.png")
	testutil.WriteFile(t, image, "shared image\n")
	testutil.WriteFile(t, filepath.Join(host.ReleasePath("1"), "pub/media/.htaccess"), "# placeholder\n")

	sc := deploy.StepContextForTest(host, deploy.Options{
		Settings: map[string]any{"shared_dirs": []string{"pub/media", "pub/media/catalog"}},
	})
	sc.Release = deploy.NewReleaseForTest("1", "abc", "local")
	sc.Release.Path = host.ReleasePath("1")
	if err := deploy.CoreShared(ctx, sc); err != nil {
		t.Fatalf("shared: %v", err)
	}

	if got, err := os.ReadFile(image); err != nil || string(got) != "shared image\n" {
		t.Fatalf("the shared data under the nested entry must survive, got %q, %v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(host.SharedPath(), "pub/media/catalog/catalog")); !os.IsNotExist(err) {
		t.Fatalf("a link landed inside the shared tree: %v", err)
	}
	info, err := os.Lstat(filepath.Join(host.ReleasePath("1"), "pub", "media"))
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the outer entry must still be linked: %v", err)
	}
}

// A release directory that resolves outside the release (a checkout tracking a
// symlinked parent, a hand-made link) is not a placeholder, and deleting it would
// delete whatever it points at. The step refuses instead of guessing.
func TestCoreSharedRefusesToReplaceADirectoryOutsideTheRelease(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	ctx := context.Background()

	testutil.WriteFile(t, filepath.Join(host.SharedPath(), "pub/media/logo.png"), "shared\n")
	outside := filepath.Join(t.TempDir(), "elsewhere")
	precious := filepath.Join(outside, "media/keep.txt")
	testutil.WriteFile(t, precious, "keep\n")
	if err := os.MkdirAll(host.ReleasePath("1"), 0o755); err != nil {
		t.Fatalf("mkdir release: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(host.ReleasePath("1"), "pub")); err != nil {
		t.Fatalf("link the release's pub outside it: %v", err)
	}

	sc := deploy.StepContextForTest(host, deploy.Options{
		Settings: map[string]any{"shared_dirs": []string{"pub/media"}},
	})
	sc.Release = deploy.NewReleaseForTest("1", "abc", "local")
	sc.Release.Path = host.ReleasePath("1")
	if err := deploy.CoreShared(ctx, sc); err == nil {
		t.Fatal("a shared directory that resolves outside the release must fail the step")
	}
	if _, err := os.Stat(precious); err != nil {
		t.Fatalf("data outside the release was deleted: %v", err)
	}
}

func TestCoreWritableAppliesTheMode(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	ctx := context.Background()

	if _, err := host.Runner().Run(ctx, "mkdir -p "+host.ReleasePath("1")+"/var && chmod 0700 "+host.ReleasePath("1")+"/var", deploy.RunOptions{}); err != nil {
		t.Fatalf("seed release: %v", err)
	}

	sc := deploy.StepContextForTest(host, deploy.Options{
		Settings: map[string]any{"writable_dirs": []string{"var"}},
	})
	sc.Release = deploy.NewReleaseForTest("1", "abc", "local")
	sc.Release.Path = host.ReleasePath("1")
	if err := deploy.CoreWritable(ctx, sc); err != nil {
		t.Fatalf("writable: %v", err)
	}

	mode, err := host.Runner().Run(ctx, "stat -c %a "+host.ReleasePath("1")+"/var", deploy.RunOptions{})
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if strings.TrimSpace(mode.Stdout) != "775" {
		t.Fatalf("mode = %q, want 775", strings.TrimSpace(mode.Stdout))
	}
}

func TestDefaultRecipeWiresTheImplementedCoreTasks(t *testing.T) {
	t.Parallel()
	recipe := deploy.DefaultRecipe()
	for _, id := range []string{
		deploy.TaskCheck, deploy.TaskLock, deploy.TaskUnlock, deploy.TaskRelease,
		deploy.TaskCode, deploy.TaskShared, deploy.TaskWritable,
	} {
		if recipe.Task(id).Core == nil {
			t.Errorf("%s has no core implementation", id)
		}
	}
	for _, id := range []string{deploy.TaskCompile, deploy.TaskAssets, deploy.TaskDBMigrate, deploy.TaskAppConfigure, deploy.TaskVendors} {
		if !recipe.Task(id).IsEmpty() {
			t.Errorf("%s must stay empty so a framework recipe can fill it", id)
		}
	}
}

// scriptedRunner fails any command containing a marker, so a probe's failure
// path can be tested without a broken server.
type scriptedRunner struct {
	base            deploy.Runner
	failSubstring   string
	answerSubstring string
	answerStdout    string
	// answers scripts several probes at once; checked after failSubstring,
	// before the legacy single answer. Keys iterate sorted so overlapping
	// substrings resolve deterministically — overlapping keys are a test bug,
	// keep them disjoint.
	answers map[string]string
}

func (r scriptedRunner) Run(ctx context.Context, command string, opts deploy.RunOptions) (deploy.Result, error) {
	if r.failSubstring != "" && strings.Contains(command, r.failSubstring) {
		result := deploy.Result{ExitCode: 1, Stderr: "scripted failure"}
		return result, &deploy.CommandError{Command: command, ExitCode: 1, Stderr: "scripted failure"}
	}
	for _, substring := range sortedKeys(r.answers) {
		if strings.Contains(command, substring) {
			return deploy.Result{Stdout: r.answers[substring]}, nil
		}
	}
	if r.answerSubstring != "" && strings.Contains(command, r.answerSubstring) {
		return deploy.Result{Stdout: r.answerStdout}, nil
	}
	return r.base.Run(ctx, command, opts)
}

func TestCoreCheckRefusesATargetWithoutAtomicRename(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), scriptedRunner{base: deploy.LocalRunner{}, failSubstring: "mv -T"})
	sc := deploy.StepContextForTest(host, deploy.Options{Publish: deploy.PublishSymlink})
	if err := deploy.CoreCheck(context.Background(), sc); !errors.Is(err, deploy.ErrMoveAtomicUnsupported) {
		t.Fatalf("err = %v, want ErrMoveAtomicUnsupported", err)
	}
}

func TestCoreCheckReportsAnUnreachableRepository(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), scriptedRunner{base: deploy.LocalRunner{}, failSubstring: "ls-remote"})
	sc := deploy.StepContextForTest(host, deploy.Options{
		Repository: "git@example.invalid:nope.git",
		Branch:     "main",
	})
	err := deploy.CoreCheck(context.Background(), sc)
	if err == nil || !strings.Contains(err.Error(), "cannot reach") {
		t.Fatalf("err = %v, want a repository-reachability failure", err)
	}
}

func TestCoreCheckCollectsNotesOnAHealthyTarget(t *testing.T) {
	t.Parallel()
	origin, _ := testutil.SeedGitRepo(t)
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	sc := deploy.StepContextForTest(host, deploy.Options{
		Repository: origin,
		Branch:     "main",
		Publish:    deploy.PublishSymlink,
	})
	out := captureStepOut(sc)
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	joined := out.String()
	for _, want := range []string{"publish strategy", "atomic symlink rename", "repository reachable", "free space"} {
		if !strings.Contains(joined, want) {
			t.Errorf("notes %q missing %q", joined, want)
		}
	}
}

func TestCoreCheckComparesTheDeclaredPHPVersion(t *testing.T) {
	t.Parallel()
	// The target's PHP is stubbed so the comparison is exercised on any host,
	// including one without php installed.
	runner := scriptedRunner{base: deploy.LocalRunner{}, answerSubstring: "PHP_VERSION", answerStdout: "8.3.6\n"}

	match := deploy.StepContextForTest(deploy.HostForTest(t.TempDir(), runner), deploy.Options{
		Publish:  deploy.PublishSymlink,
		Settings: map[string]any{"php_bin": "php", "php_version": "8.3"},
	})
	if err := deploy.CoreCheck(context.Background(), match); err != nil {
		t.Fatalf("a matching php version must pass: %v", err)
	}

	mismatch := deploy.StepContextForTest(deploy.HostForTest(t.TempDir(), runner), deploy.Options{
		Publish:  deploy.PublishSymlink,
		Settings: map[string]any{"php_bin": "php", "php_version": "9.9"},
	})
	err := deploy.CoreCheck(context.Background(), mismatch)
	if err == nil || !strings.Contains(err.Error(), "declares 9.9") {
		t.Fatalf("err = %v, want a php version mismatch", err)
	}
}

// artifactGateFixture writes an artifact whose manifest records a PHP version,
// so the parity gate has something to compare.
func artifactGateFixture(t *testing.T, revision, phpVersion string) string {
	t.Helper()
	artifactDir := t.TempDir()
	testutil.WriteFile(t, filepath.Join(artifactDir, "composer.json"), `{"name":"sample/project"}`)
	manifest, err := deploy.BuildManifest(artifactDir, revision, phpVersion)
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}
	if err := deploy.WriteManifest(artifactDir, manifest); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return artifactDir
}

func TestCoreCheckGatesAnArtifactOnTheTargetsPHPVersion(t *testing.T) {
	t.Parallel()
	runner := scriptedRunner{base: deploy.LocalRunner{}, answerSubstring: "PHP_VERSION", answerStdout: "8.2.11\n"}

	matching := deploy.StepContextForTest(deploy.HostForTest(t.TempDir(), runner), deploy.Options{
		Publish:     deploy.PublishSymlink,
		Build:       deploy.BuildArtifact,
		ArtifactDir: artifactGateFixture(t, "abc123", "8.2.11"),
		Revision:    "abc123",
	})
	matchingOut := captureStepOut(matching)
	if err := deploy.CoreCheck(context.Background(), matching); err != nil {
		t.Fatalf("an artifact built for the target's php must pass: %v", err)
	}
	if joined := matchingOut.String(); !strings.Contains(joined, "artifact php 8.2.11") {
		t.Errorf("the notes must record the comparison, got %q", joined)
	}

	mismatched := deploy.StepContextForTest(deploy.HostForTest(t.TempDir(), runner), deploy.Options{
		Publish:     deploy.PublishSymlink,
		Build:       deploy.BuildArtifact,
		ArtifactDir: artifactGateFixture(t, "abc123", "8.3.6"),
		Revision:    "abc123",
	})
	err := deploy.CoreCheck(context.Background(), mismatched)
	if err == nil {
		t.Fatal("want a refusal when the artifact was built for a different php")
	}
	for _, want := range []string{"8.3.6", "8.2.11", "deploy build"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal must name %q, got %q", want, err.Error())
		}
	}
}

func TestCoreCheckRefusesAnArtifactBuiltForAnotherRevision(t *testing.T) {
	t.Parallel()
	runner := scriptedRunner{base: deploy.LocalRunner{}, answerSubstring: "PHP_VERSION", answerStdout: "8.2.11\n"}
	sc := deploy.StepContextForTest(deploy.HostForTest(t.TempDir(), runner), deploy.Options{
		Publish:     deploy.PublishSymlink,
		Build:       deploy.BuildArtifact,
		ArtifactDir: artifactGateFixture(t, "abc123", ""),
		Revision:    "def456",
	})
	err := deploy.CoreCheck(context.Background(), sc)
	if err == nil {
		t.Fatal("want a refusal when the artifact was built for another revision")
	}
	if !strings.Contains(err.Error(), "abc123") || !strings.Contains(err.Error(), "def456") {
		t.Fatalf("the refusal must name both revisions, got %q", err.Error())
	}
}

func TestCoreCheckDoesNotGateAnArtifactWithoutAPHPVersion(t *testing.T) {
	t.Parallel()
	// A project that is not a PHP project records no version, and the gate must
	// not invent one: a probe that cannot compare is not a failure.
	runner := scriptedRunner{base: deploy.LocalRunner{}, failSubstring: "PHP_VERSION"}
	sc := deploy.StepContextForTest(deploy.HostForTest(t.TempDir(), runner), deploy.Options{
		Publish:     deploy.PublishSymlink,
		Build:       deploy.BuildArtifact,
		ArtifactDir: artifactGateFixture(t, "abc123", ""),
		Revision:    "abc123",
	})
	out := captureStepOut(sc)
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("an artifact without a php version must not be gated: %v", err)
	}
	if joined := out.String(); !strings.Contains(joined, "no PHP version") {
		t.Errorf("the operator must be told the comparison did not happen, got %q", joined)
	}
}

func TestCoreCheckLeavesAServerBuildAlone(t *testing.T) {
	t.Parallel()
	runner := scriptedRunner{base: deploy.LocalRunner{}, failSubstring: "PHP_VERSION"}
	sc := deploy.StepContextForTest(deploy.HostForTest(t.TempDir(), runner), deploy.Options{
		Publish:     deploy.PublishSymlink,
		Build:       deploy.BuildServer,
		ArtifactDir: artifactGateFixture(t, "abc123", "8.3.6"),
	})
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("a server build must not read an artifact: %v", err)
	}
}

// sandboxHost builds a local host marked as a govard sandbox, rooted at a real
// checkout so the mirror refresh has something to fetch from.
func sandboxHost(t *testing.T, work string, runner deploy.Runner) deploy.Host {
	t.Helper()
	host := deploy.HostForTest(t.TempDir(), runner)
	host.Name = "sandbox"
	host.Remote = engine.RemoteConfig{Sandbox: true, Host: "127.0.0.1", User: "deployer", Port: 49153}
	_ = work
	return host
}

// serial: uses testutil.SeedBuildRepo (calls testutil.HermeticPHP, which calls t.Setenv)
func TestCoreCheckRefreshesTheSandboxMirror(t *testing.T) {
	work, _ := testutil.SeedBuildRepo(t)
	mirror := filepath.Join(work, ".govard", "sandbox", "repo.git")
	// The mirror exists because `sandbox up` created it; the commit that
	// follows is one the mirror has never seen.
	if err := deploy.RefreshSandboxMirrorForTest(context.Background(), deploy.LocalRunner{}, work, mirror); err != nil {
		t.Fatalf("seed the mirror: %v", err)
	}
	testutil.WriteFile(t, filepath.Join(work, "app.php"), "<?php echo 'v2';\n")
	runGitInDir(t, work, "add", ".")
	runGitInDir(t, work, "commit", "-q", "-m", "v2")
	revision := strings.TrimSpace(runGitInDir(t, work, "rev-parse", "HEAD"))

	host := sandboxHost(t, work, deploy.LocalRunner{})
	sc := deploy.StepContextForTest(host, deploy.Options{Publish: deploy.PublishSymlink})
	sc.WorkDir = work

	out := captureStepOut(sc)
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	mirrored := strings.TrimSpace(runGitInDir(t, mirror, "rev-parse", "refs/heads/main"))
	if mirrored != revision {
		t.Fatalf("the mirror holds %q, want the commit just made %q", mirrored, revision)
	}
	if joined := out.String(); !strings.Contains(joined, "mirror refreshed") {
		t.Errorf("the notes must say the mirror was refreshed, got %q", joined)
	}
}

// serial: uses testutil.SeedBuildRepo (calls testutil.HermeticPHP, which calls t.Setenv)
func TestCoreCheckRefusesASandboxWithoutAMirror(t *testing.T) {
	work, _ := testutil.SeedBuildRepo(t)
	host := sandboxHost(t, work, deploy.LocalRunner{})
	sc := deploy.StepContextForTest(host, deploy.Options{Publish: deploy.PublishSymlink})
	sc.WorkDir = work

	err := deploy.CoreCheck(context.Background(), sc)
	if err == nil {
		t.Fatal("want a refusal when the sandbox mirror is missing")
	}
	if !strings.Contains(err.Error(), "sandbox up") {
		t.Fatalf("the refusal must name the command that creates it, got %q", err.Error())
	}
}

// serial: uses testutil.SeedBuildRepo (calls testutil.HermeticPHP, which calls t.Setenv)
func TestCoreCheckNamesTheSandboxWhenTheContainerIsGone(t *testing.T) {
	work, _ := testutil.SeedBuildRepo(t)
	host := sandboxHost(t, work, scriptedRunner{base: deploy.LocalRunner{}, failSubstring: "true"})
	sc := deploy.StepContextForTest(host, deploy.Options{Publish: deploy.PublishSymlink})
	sc.WorkDir = work

	err := deploy.CoreCheck(context.Background(), sc)
	if err == nil {
		t.Fatal("want a failure when the sandbox container is gone")
	}
	// A generic "unreachable" sends the operator looking at a network; the
	// actual remedy is to bring the container back.
	if !strings.Contains(err.Error(), "sandbox") || !strings.Contains(err.Error(), "sandbox up") {
		t.Fatalf("the failure must name the sandbox and the remedy, got %q", err.Error())
	}
}

// serial: uses testutil.SeedBuildRepo (calls testutil.HermeticPHP, which calls t.Setenv)
func TestCoreCheckLeavesANonSandboxRemoteAlone(t *testing.T) {
	work, _ := testutil.SeedBuildRepo(t)
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	sc := deploy.StepContextForTest(host, deploy.Options{Publish: deploy.PublishSymlink})
	sc.WorkDir = work

	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	if _, err := os.Stat(filepath.Join(work, ".govard", "sandbox", "repo.git")); !os.IsNotExist(err) {
		t.Fatalf("a normal remote must not create a sandbox mirror (%v)", err)
	}
}

func runGitInDir(t *testing.T, dir string, args ...string) string {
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
	return string(out)
}

// seedOriginWithDevBranch builds a bare origin whose only branch is `dev`, plus
// a tag named `main`. The tag name is the trap: an unqualified `ls-remote main`
// matches it, so a branch check that is not fully qualified passes on a
// repository that has no such branch at all.
func seedOriginWithDevBranch(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	work := filepath.Join(root, "work")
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
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatalf("mkdir work: %v", err)
	}
	if _, err := exec.Command("git", "init", "--bare", "-q", origin).CombinedOutput(); err != nil {
		t.Fatalf("init bare: %v", err)
	}
	runGit("init", "-q", "-b", "dev")
	testutil.WriteFile(t, filepath.Join(work, "app.txt"), "v1\n")
	runGit("add", ".")
	runGit("commit", "-q", "-m", "v1")
	runGit("tag", "main")
	runGit("remote", "add", "origin", origin)
	runGit("push", "-q", "origin", "dev", "refs/tags/main")
	return origin
}

func TestRepositoryCheckFullyQualifiesTheBranchRef(t *testing.T) {
	t.Parallel()
	origin := seedOriginWithDevBranch(t)
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})

	reachable := func(branch string) error {
		sc := deploy.StepContextForTest(host, deploy.Options{
			Repository: origin, Branch: branch, Revision: "abc",
		})
		return deploy.CheckRepositoryReachableForTest(context.Background(), sc)
	}

	// A tag named `main` must not satisfy a check for the branch `main`.
	if err := reachable("main"); err == nil {
		t.Fatal("a tag named main satisfied the branch check: the ref must be fully qualified")
	}
	if err := reachable("dev"); err != nil {
		t.Fatalf("the origin's real branch must pass: %v", err)
	}
}

func TestRepositoryCheckVerifiesATagExists(t *testing.T) {
	t.Parallel()
	origin := seedOriginWithDevBranch(t)
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})

	withTag := func(tag string) error {
		sc := deploy.StepContextForTest(host, deploy.Options{
			Repository: origin, Tag: tag,
		})
		return deploy.CheckRepositoryReachableForTest(context.Background(), sc)
	}
	if err := withTag("main"); err != nil {
		t.Fatalf("a tag deploy must verify the tag it fetches, and it exists: %v", err)
	}
	if err := withTag("v9.9.9"); err == nil {
		t.Fatal("a tag that was never pushed must fail the preflight, not the deploy")
	}
	// A branch named `dev` must not satisfy a check for the tag `dev`.
	if err := withTag("dev"); err == nil {
		t.Fatal("a branch named dev satisfied the tag check: the ref must be fully qualified")
	}
}

func TestRepositoryCheckStillProvesReachabilityForARevisionOnlyDeploy(t *testing.T) {
	t.Parallel()
	origin := seedOriginWithDevBranch(t)
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})

	sc := deploy.StepContextForTest(host, deploy.Options{
		Repository: origin, Revision: "0123456789abcdef0123456789abcdef01234567",
	})
	if err := deploy.CheckRepositoryReachableForTest(context.Background(), sc); err != nil {
		t.Fatalf("a revision-only deploy still has to reach the repository: %v", err)
	}

	broken := deploy.StepContextForTest(host, deploy.Options{
		Repository: filepath.Join(t.TempDir(), "nope.git"), Revision: "abc",
	})
	if err := deploy.CheckRepositoryReachableForTest(context.Background(), broken); err == nil {
		t.Fatal("an unreachable repository must fail even without a branch")
	}
}

// Spec 5.1: `deploy_path` has no default, but the layout the server already has
// is discoverable. Exactly one candidate must match — adopting one of several is
// the guess the no-default rule exists to prevent.
// discoveryHostForTest is a host with no deploy path configured, which is the
// only state discovery applies to.
func discoveryHostForTest() deploy.Host {
	return deploy.Host{Name: "local", Local: true}.WithRunner(deploy.LocalRunner{})
}

func TestDeployPathDiscoveryReadsTheLayoutFromTheServer(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	deployerDir := filepath.Join(home, ".deployer")
	for _, dir := range []string{deployerDir, filepath.Join(deployerDir, "releases"), filepath.Join(deployerDir, "shared")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	host := discoveryHostForTest()
	candidates := []string{home, deployerDir}

	found, err := deploy.DiscoverDeployPathForTest(context.Background(), host, candidates)
	if err != nil {
		t.Fatalf("discovery: %v", err)
	}
	if found != deployerDir {
		t.Fatalf("discovered %q, want %q", found, deployerDir)
	}

	// A configured deploy_path is never overridden by a probe.
	configured := host
	configured.DeployPath = filepath.Join(root, "chosen")
	got, err := deploy.DiscoverDeployPathForTest(context.Background(), configured, candidates)
	if err != nil || got != configured.DeployPath {
		t.Fatalf("a configured deploy_path must win: got %q (err %v)", got, err)
	}
}

func TestDeployPathDiscoveryRefusesToGuess(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	bare := filepath.Join(root, "empty")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	host := discoveryHostForTest()

	// Nothing there: the error has to name what was probed, because the operator
	// has to write deploy_path.
	if _, err := deploy.DiscoverDeployPathForTest(context.Background(), host, []string{bare}); !errors.Is(err, deploy.ErrDeployPathMissing) {
		t.Fatalf("err = %v, want ErrDeployPathMissing", err)
	} else if !strings.Contains(err.Error(), bare) {
		t.Fatalf("the refusal must name the candidates, got %q", err.Error())
	}

	// Two layouts: choosing either would point the pipeline at a directory
	// nobody picked.
	first, second := filepath.Join(root, "one"), filepath.Join(root, "two")
	for _, dir := range []string{first, second} {
		if err := os.MkdirAll(filepath.Join(dir, "releases"), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
	}
	_, err := deploy.DiscoverDeployPathForTest(context.Background(), host, []string{first, second})
	if !errors.Is(err, deploy.ErrDeployPathMissing) {
		t.Fatalf("two layouts must be a refusal, got %v", err)
	}
	if !strings.Contains(err.Error(), first) || !strings.Contains(err.Error(), second) {
		t.Fatalf("the refusal must name both candidates, got %q", err.Error())
	}
}

// A `current` symlink alone is a layout: an in-place target may have no
// releases directory at all.
func TestDeployPathDiscoveryAcceptsACurrentSymlink(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	target := filepath.Join(root, "public_html")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Symlink(target, filepath.Join(home, "current")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	host := discoveryHostForTest()
	found, err := deploy.DiscoverDeployPathForTest(context.Background(), host, []string{home})
	if err != nil {
		t.Fatalf("discovery: %v", err)
	}
	if found != home {
		t.Fatalf("discovered %q, want %q", found, home)
	}
}

// Spec 12.1: a held lock refuses a second deploy "with a message naming the
// holder". The refusal named only the path, so an operator had to run
// `deploy unlock` just to find out who was holding it.
func TestLockRefusalNamesTheHolder(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	ctx := context.Background()
	runner := host.Runner()

	// Another run holds the lock, with a known identity on disk.
	owner := `{"pid":4242,"actor":"ci-runner","revision":"0123456789abcdef","branch":"main","host":"production","started_at":"2026-01-01T00:00:00Z"}`
	seed := "mkdir -p " + host.LockPath() + " && printf '%s\n' '" + owner + "' > " + host.LockOwnerPath()
	if _, err := runner.Run(ctx, seed, deploy.RunOptions{}); err != nil {
		t.Fatalf("seed lock: %v", err)
	}

	err := deploy.CoreLock(ctx, deploy.StepContextForTest(host, deploy.Options{}))
	if !errors.Is(err, deploy.ErrLockHeld) {
		t.Fatalf("err = %v, want ErrLockHeld", err)
	}
	for _, want := range []string{"ci-runner", "01234567", host.LockPath()} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal must name %q, got %q", want, err.Error())
		}
	}
}

func TestDescribeLockOwnerReadsTheRecord(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	ctx := context.Background()
	if _, err := host.Runner().Run(ctx, "mkdir -p "+host.LockPath(), deploy.RunOptions{}); err != nil {
		t.Fatalf("seed lock: %v", err)
	}
	owner := `{"pid":4242,"actor":"ci","revision":"0123456789abcdef","branch":"main","host":"production","started_at":"2026-01-01T00:00:00Z"}`
	if _, err := host.Runner().Run(ctx, "cat > "+host.LockOwnerPath()+" <<'EOF'\n"+owner+"\nEOF", deploy.RunOptions{}); err != nil {
		t.Fatalf("seed owner: %v", err)
	}

	described, heldFor := deploy.DescribeLockOwnerForTest(ctx, host, time.Now())
	// Everything owner.json records has to reach the operator: which machine and
	// which process hold the lock is what decides whether it is their own CI run
	// (retry it) or a colleague's deploy (ask first).
	for _, want := range []string{"ci", "01234567", "production", "4242"} {
		if !strings.Contains(described, want) {
			t.Fatalf("described = %q, want it to name %q", described, want)
		}
	}
	if heldFor <= 0 {
		t.Fatalf("heldFor = %s, want a positive duration for a lock from 2026-01-01", heldFor)
	}

	// A lock whose metadata is unreadable is still describable, because
	// refusing to unlock it would be worse than naming it "unknown".
	if _, err := host.Runner().Run(ctx, "rm -f "+host.LockOwnerPath(), deploy.RunOptions{}); err != nil {
		t.Fatalf("remove owner: %v", err)
	}
	described, heldFor = deploy.DescribeLockOwnerForTest(ctx, host, time.Now())
	if described != "unknown" || heldFor != -1 {
		t.Fatalf("missing owner.json -> (%q, %s), want (unknown, -1)", described, heldFor)
	}
}

// Spec 10.4 asks `deploy check` to verify Composer can authenticate before the
// deploy starts. What is checkable without running Composer on the target is
// whether credentials are *available* at all — and that is the failure that
// actually happens ("the first project to migrate an environment that pulls from a
// private repository has build:vendors fail with no preflight warning").
// serial: uses t.Setenv
func TestCoreCheckWarnsWhenPrivateRepositoriesHaveNoCredentials(t *testing.T) {
	t.Setenv("COMPOSER_AUTH", "")

	private := `{"require":{"vendor/pkg":"^1.0"},"repositories":[{"type":"composer","url":"https://repo.example.com"},{"type":"composer","url":"https://repo.packagist.org"}]}`
	// The warning is read from the step's output: it is a line the operator is
	// meant to see.
	const warning = "no credentials are available"
	check := func(t *testing.T, composerJSON string, seedSharedAuth bool, options deploy.Options) string {
		t.Helper()
		work := t.TempDir()
		testutil.WriteFile(t, filepath.Join(work, "composer.json"), composerJSON)

		host := deploy.HostForTest(t.TempDir(), scriptedRunner{
			base:    deploy.LocalRunner{},
			answers: map[string]string{"Zend OPcache": "0"},
		})
		if seedSharedAuth {
			if _, err := host.Runner().Run(context.Background(),
				"mkdir -p "+host.SharedPath()+" && echo '{}' > "+host.SharedPath()+"/auth.json", deploy.RunOptions{}); err != nil {
				t.Fatalf("seed shared auth.json: %v", err)
			}
		}
		out := &bytes.Buffer{}
		sc := deploy.StepContextForTest(host, options)
		sc.WorkDir = work
		sc.Out = out
		if err := deploy.CoreCheck(context.Background(), sc); err != nil {
			t.Fatalf("check: %v", err)
		}
		return out.String()
	}

	notes := check(t, private, false, deploy.Options{Build: deploy.BuildServer})
	if !strings.Contains(notes, "COMPOSER_AUTH") || !strings.Contains(notes, "auth.json") {
		t.Fatalf("the warning must name both remedies, got %q", notes)
	}
	if !strings.Contains(notes, "repo.example.com") {
		t.Fatalf("the warning must name the repository, got %q", notes)
	}
	if !strings.Contains(notes, warning) {
		t.Fatalf("the warning itself must be printed, got %q", notes)
	}

	// A credential source silences it: the environment…
	t.Setenv("COMPOSER_AUTH", `{"http-basic":{}}`)
	notes = check(t, private, false, deploy.Options{Build: deploy.BuildServer})
	if strings.Contains(notes, warning) {
		t.Fatalf("a set COMPOSER_AUTH must silence the warning, got %q", notes)
	}

	// …or the shared file the other deploy tool leaves behind.
	t.Setenv("COMPOSER_AUTH", "")
	notes = check(t, private, true, deploy.Options{Build: deploy.BuildServer})
	if strings.Contains(notes, warning) {
		t.Fatalf("a shared auth.json must silence the warning, got %q", notes)
	}
	if !strings.Contains(notes, "shared/auth.json exists on the target") {
		t.Fatalf("the note must say which source answered, got %q", notes)
	}

	// …or a credential the project keeps in its own checkout. Composer reads an
	// `auth.json` from the project directory as well as from its home, and
	// `deploy:code` materialises the checkout into the release — so a committed one
	// authenticates the build with nothing else in play. This is the route a real
	// Magento Cloud project used, and warning "no credentials are available" at it
	// sends the operator hunting for a problem that is not there.
	t.Setenv("COMPOSER_AUTH", "")
	workWithAuth := t.TempDir()
	testutil.WriteFile(t, filepath.Join(workWithAuth, "composer.json"), private)
	testutil.WriteFile(t, filepath.Join(workWithAuth, "auth.json"),
		`{"http-basic":{"repo.example.com":{"username":"u","password":"p"}}}`)
	hostWithAuth := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	withAuthOut := &bytes.Buffer{}
	scWithAuth := deploy.StepContextForTest(hostWithAuth, deploy.Options{Build: deploy.BuildServer})
	scWithAuth.WorkDir = workWithAuth
	scWithAuth.Out = withAuthOut
	if err := deploy.CoreCheck(context.Background(), scWithAuth); err != nil {
		t.Fatalf("check: %v", err)
	}
	projectNotes := withAuthOut.String()
	if strings.Contains(projectNotes, warning) {
		t.Fatalf("a project-committed auth.json must silence the warning, got %q", projectNotes)
	}
	if !strings.Contains(projectNotes, "the project itself carries auth.json") {
		t.Fatalf("the note must say which source answered, got %q", projectNotes)
	}

	// A packagist-only project needs nothing.
	public := `{"repositories":[{"type":"composer","url":"https://repo.packagist.org"}]}`
	notes = check(t, public, false, deploy.Options{Build: deploy.BuildServer})
	if strings.Contains(notes, warning) {
		t.Fatalf("a public-only manifest must not warn, got %q", notes)
	}

}

// An artifact deploy installs nothing on the target: the build job already had
// whatever credentials it needed, and warning about the target would be noise.
//
// It is asserted at the check's own boundary rather than through CoreCheck,
// because the rest of the artifact preflight needs a real manifest and a PHP on
// the target, neither of which this case is about.
// serial: uses t.Setenv
func TestComposerCredentialNoteIsSilentForAnArtifactDeploy(t *testing.T) {
	t.Setenv("COMPOSER_AUTH", "")

	work := t.TempDir()
	testutil.WriteFile(t, filepath.Join(work, "composer.json"),
		`{"repositories":[{"type":"composer","url":"https://repo.example.com"}]}`)

	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	// The warning goes to the step's output, the stream the operator reads.
	artifactOut := &bytes.Buffer{}
	sc := deploy.StepContextForTest(host, deploy.Options{Build: deploy.BuildArtifact, ArtifactDir: t.TempDir()})
	sc.WorkDir = work
	sc.Out = artifactOut
	if err := deploy.NoteComposerCredentialsForTest(context.Background(), sc); err != nil {
		t.Fatalf("note: %v", err)
	}
	if artifactOut.String() != "" {
		t.Fatalf("an artifact deploy must not warn about target-side credentials, got %q", artifactOut.String())
	}

	// The same checkout in server mode warns, which is what makes the silence
	// above a decision rather than an accident.
	serverOut := &bytes.Buffer{}
	server := deploy.StepContextForTest(host, deploy.Options{Build: deploy.BuildServer})
	server.WorkDir = work
	server.Out = serverOut
	if err := deploy.NoteComposerCredentialsForTest(context.Background(), server); err != nil {
		t.Fatalf("note: %v", err)
	}
	printed := serverOut.String()
	if !strings.Contains(printed, "no credentials are available") || !strings.Contains(printed, "repo.example.com") {
		t.Fatalf("a server build with no credentials must warn, got %q", printed)
	}
}

// platformFloorFixture runs the preflight against a checkout whose composer.lock
// asks for `constraint`, with a target that reports `targetPHP`, and returns what
// the preflight printed.
//
// The target's PHP is stubbed so the comparison runs on any host, including one
// with no PHP at all: the answer under test is a decision about two version
// strings, not about this machine's toolchain.
func platformFloorFixture(t *testing.T, constraint, targetPHP string) string {
	t.Helper()
	return platformFloorFixtureWithOptions(t, constraint, targetPHP, deploy.Options{Publish: deploy.PublishSymlink})
}

// platformFloorFixtureWithOptions is platformFloorFixture with the deploy options
// under the caller's control. The preflight's own verdict is not asserted: an
// artifact build can legitimately fail the parity check that runs after the note,
// and the note is what these callers read.
// floorFixtureAnswers scripts the probes a composer-note assertion does not
// read: the target PHP version (varies per caller) and the OPcache probe
// (silent either way for these tests). Everything else falls through to real
// cheap shell builtins; nothing reaches a container or a toolchain.
func floorFixtureAnswers(targetPHP string) map[string]string {
	return map[string]string{
		"PHP_VERSION":  targetPHP + "\n",
		"Zend OPcache": "0",
	}
}

func platformFloorFixtureWithOptions(t *testing.T, constraint, targetPHP string, opts deploy.Options) string {
	t.Helper()
	work := t.TempDir()
	testutil.WriteFile(t, filepath.Join(work, "composer.lock"), `{"platform":{"php":`+strconv.Quote(constraint)+`}}`)

	host := deploy.HostForTest(t.TempDir(), scriptedRunner{
		base:    deploy.LocalRunner{},
		answers: floorFixtureAnswers(targetPHP),
	})
	sc := deploy.StepContextForTest(host, opts)
	sc.WorkDir = work
	out := &bytes.Buffer{}
	sc.Out = out
	if err := deploy.CoreCheck(context.Background(), sc); err != nil && opts.Build != deploy.BuildArtifact {
		t.Fatalf("check: %v", err)
	}
	return out.String()
}

// The floor fixture exists to read one note, not to prove the target has a
// toolchain: every command below that reaches a real runner is wall clock the
// note does not need (docker starts, php/composer/node startups), and on a
// host without them it is behavior that varies by machine.
var floorFixtureHeavyProbePattern = regexp.MustCompile(`docker|\bphp\b|composer|\bnode\b|\bssh\b`)

func TestCoreCheckFixturePerformsNoHeavyProbes(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	testutil.WriteFile(t, filepath.Join(work, "composer.lock"), `{"platform":{"php":">=8.4"}}`)

	fallthroughRec := &recordingRunner{inner: deploy.LocalRunner{}}
	host := deploy.HostForTest(t.TempDir(), scriptedRunner{
		base:    fallthroughRec,
		answers: floorFixtureAnswers("8.3.35"),
	})
	sc := deploy.StepContextForTest(host, deploy.Options{Publish: deploy.PublishSymlink})
	sc.WorkDir = work
	sc.Out = &bytes.Buffer{}
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	for _, command := range fallthroughRec.commands {
		if floorFixtureHeavyProbePattern.MatchString(command) {
			t.Errorf("heavy probe reached a real runner: %q", command)
		}
	}
}

// An artifact build never runs build:vendors on the target, and checkArtifactParity
// already fails on a series mismatch, so the "wrong series" note would be noise
// there. A server build still needs it.
func TestCoreCheckSkipsTheComposerPlatformNoteForArtifactBuilds(t *testing.T) {
	t.Parallel()
	artifact := platformFloorFixtureWithOptions(t, ">=8.4", "8.3.35",
		deploy.Options{Publish: deploy.PublishSymlink, Build: deploy.BuildArtifact})
	if strings.Contains(artifact, "composer requires") {
		t.Fatalf("an artifact build must not print the composer platform note, got %q", artifact)
	}
	server := platformFloorFixtureWithOptions(t, ">=8.4", "8.3.35",
		deploy.Options{Publish: deploy.PublishSymlink, Build: deploy.BuildServer})
	if !strings.Contains(server, "composer requires") {
		t.Fatalf("a server build must still print the composer platform note, got %q", server)
	}
}

// The rehearsal of 2026-09-28: the lock was resolved for PHP >=8.4, the target
// ran 8.3.35, `deploy check` called the deploy deployable, and the run died
// minutes later at build:vendors. It has to be a warning and not a refusal — the
// target may be a container the operator is one command away from rebuilding, and
// a preflight that blocks on it would be wrong as often as it was right.
func TestCoreCheckWarnsWhenTheTargetIsBelowTheLockedPHPFloor(t *testing.T) {
	t.Parallel()
	printed := platformFloorFixture(t, ">=8.4", "8.3.35")
	// The opening clause is pinned verbatim because the deployment docs quote it:
	// a warning whose two halves cannot be read apart is one nobody acts on. The
	// advice that follows it is free to be reworded without touching this.
	const finding = "composer requires PHP >=8.4 (composer.lock platform.php) but the target runs php 8.3.35"
	if !strings.Contains(printed, finding) {
		t.Fatalf("the warning must read %q, got %q", finding, printed)
	}
}

// A floor the target meets, and a floor it clears, are both quiet. Without this
// the check would be unreadable: a lock that asks for >=8.4 is the normal state of
// a project on 8.4, and a preflight that speaks up every time is one people learn
// to scroll past.
func TestCoreCheckIsSilentWhenTheTargetMeetsTheLockedPHPFloor(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"8.4.0", "8.5.1"} {
		t.Run(target, func(t *testing.T) {
			printed := platformFloorFixture(t, ">=8.4", target)
			if strings.Contains(printed, "composer requires") {
				t.Fatalf("a target at or above the floor must not warn, got %q", printed)
			}
		})
	}
}

// A constraint this check cannot read a floor out of is silent, in every shape —
// and the shapes it *can* read still warn, which is the half that matters. A
// comparison that drifts quiet on `^8.4` would pass every other case here while
// missing the same-series upgrade the issue was filed about.
func TestCoreCheckIsSilentForConstraintsWithoutAFloor(t *testing.T) {
	t.Parallel()
	for _, constraint := range []string{"<8.4", "<=8.4", "^8.4 || ^9.0", ">=8.1,<8.4"} {
		t.Run(constraint, func(t *testing.T) {
			printed := platformFloorFixture(t, constraint, "8.3.35")
			if strings.Contains(printed, "composer requires") {
				t.Fatalf("a constraint with no floor must stay silent, got %q", printed)
			}
		})
	}

	t.Run("judged shapes still warn", func(t *testing.T) {
		for _, constraint := range []string{"^8.4", "~8.4", "8.4.*", "8.4"} {
			t.Run(constraint, func(t *testing.T) {
				printed := platformFloorFixture(t, constraint, "8.3.35")
				if !strings.Contains(printed, "composer requires") {
					t.Fatalf("a shape this check judges must warn, got %q", printed)
				}
			})
		}
	})
}

// The judging rule itself, one shape per row: only >=, >, ^, ~, X.Y.* and a bare
// X.Y name a floor, and the floor is the version's first two components. Every
// other shape is silent, and the two rejections worth pinning are the ones a
// future reader would call a bug — a space after the operator, and a version with
// no minor. Both are misses, which is the only direction this check is allowed to
// err; neither is a guess dressed as a finding.
func TestComposerPHPFloorJudgesOnlyTheShapesWithAFloor(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		constraint string
		floor      string
		judged     bool
	}{
		{constraint: ">=8.4", floor: "8.4", judged: true},
		{constraint: ">8.4", floor: "8.4", judged: true},
		{constraint: "^8.4", floor: "8.4", judged: true},
		{constraint: "~8.4", floor: "8.4", judged: true},
		{constraint: "8.4.*", floor: "8.4", judged: true},
		{constraint: "8.4", floor: "8.4", judged: true},
		// A third component is truncated, which can only lower the floor and so
		// makes the check quieter — the safe direction for a floor.
		{constraint: ">=8.4.1", floor: "8.4", judged: true},
		{constraint: "8.4.0", floor: "8.4", judged: true},

		// An upper bound names no floor.
		{constraint: "<8.4"},
		{constraint: "<=8.4"},
		{constraint: "=8.4"},
		{constraint: "!=8.4"},
		// A compound constraint is two requirements, not one.
		{constraint: "^8.4 || ^9.0"},
		{constraint: ">=8.1,<8.4"},
		// A space after the operator is a shape this check does not read, so
		// ">= 8.4" is declined the same way a range is.
		{constraint: ">= 8.4"},
		{constraint: ">=8.4 <8.5"},
		// Whitespace that is not a space counts the same: ">=8.4\n<8.5" is a
		// range, and judging it would read the floor 8.4 off the *first* half
		// of a two-part constraint — a wrong answer, which is the one this
		// check is not allowed to give.
		{constraint: ">=8.4\n<8.5"},
		{constraint: ">=8.4\t<8.5"},
		// No minor means no floor worth pinning.
		{constraint: ">=8"},
		{constraint: "8.*"},
		{constraint: "*"},
		{constraint: "dev-master"},
		{constraint: ""},
	} {
		t.Run(tc.constraint, func(t *testing.T) {
			floor, judged := deploy.ComposerPHPFloorForTest(tc.constraint)
			if judged != tc.judged || floor != tc.floor {
				t.Fatalf("composerPHPFloor(%q) = (%q, %v), want (%q, %v)", tc.constraint, floor, judged, tc.floor, tc.judged)
			}
		})
	}
}

// The floor the preflight compares against is the one the lock records, and a
// project that keeps no lock still gets an answer from its own manifest. The
// source label rides along because a finding that cannot be traced back to the
// file it came from is one nobody acts on.
func TestComposerPlatformRequirementNamesTheFileItRead(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		files      map[string]string
		constraint string
		source     string
	}{
		{
			name:       "lock platform",
			files:      map[string]string{"composer.lock": `{"platform":{"php":">=8.4"}}`},
			constraint: ">=8.4",
			source:     "composer.lock platform.php",
		},
		{
			name: "lock platform wins over the manifest",
			files: map[string]string{
				"composer.lock": `{"platform":{"php":">=8.4"}}`,
				"composer.json": `{"require":{"php":">=8.1"}}`,
			},
			constraint: ">=8.4",
			source:     "composer.lock platform.php",
		},
		{
			name:       "lock platform-dev",
			files:      map[string]string{"composer.lock": `{"platform-dev":{"php":">=8.2"}}`},
			constraint: ">=8.2",
			source:     "composer.lock platform-dev.php",
		},
		{
			name:       "manifest require",
			files:      map[string]string{"composer.json": `{"require":{"php":">=8.1"}}`},
			constraint: ">=8.1",
			source:     "composer.json require.php",
		},
		{
			name: "a lock that names no platform falls back to the manifest",
			files: map[string]string{
				"composer.lock": `{"platform":{}}`,
				"composer.json": `{"require":{"php":">=8.1"}}`,
			},
			constraint: ">=8.1",
			source:     "composer.json require.php",
		},
		{name: "no composer files", files: map[string]string{}},
		{name: "a malformed lock and no manifest", files: map[string]string{"composer.lock": `{`}},
		{
			name: "a malformed lock still lets the manifest answer",
			files: map[string]string{
				"composer.lock": `{`,
				"composer.json": `{"require":{"php":">=8.1"}}`,
			},
			constraint: ">=8.1",
			source:     "composer.json require.php",
		},
		{
			name:       "a manifest that asks for no php",
			files:      map[string]string{"composer.json": `{"require":{"vendor/pkg":"^1.0"}}`},
			constraint: "",
			source:     "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work := t.TempDir()
			for name, content := range tc.files {
				testutil.WriteFile(t, filepath.Join(work, name), content)
			}
			constraint, source := deploy.ComposerPlatformRequirementForTest(work)
			if constraint != tc.constraint || source != tc.source {
				t.Fatalf("composerPlatformRequirement = (%q, %q), want (%q, %q)", constraint, source, tc.constraint, tc.source)
			}
		})
	}
}

// The production discovery path reads the layouts a target actually has, and its
// candidate list is the whole point: `~` is the reference tool's classic layout
// (the deploy root *is* the home directory) and `~/.deployer` is the other. The
// tests that existed passed the candidates in by hand, so this — the list, and the
// ambiguity rule that depends on it — had never run.
// serial: uses t.Setenv
func TestDiscoverDeployPathReadsTheLayoutsARealTargetHas(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ctx := context.Background()
	host := deploy.HostForTest("", deploy.LocalRunner{})

	// The home directory itself is a deploy root.
	testutil.WriteFile(t, filepath.Join(home, "releases", ".keep"), "")
	found, err := deploy.DiscoverDeployPath(ctx, host)
	if err != nil {
		t.Fatalf("discover a home-directory layout: %v", err)
	}
	if found != "~" {
		t.Fatalf("found = %q, want ~ (the layout that exists)", found)
	}

	// Both shapes present is the ambiguous answer this exists to refuse: adopting
	// either would be the guess the function is written to avoid.
	if err := os.MkdirAll(filepath.Join(home, ".deployer", "releases"), 0o755); err != nil {
		t.Fatalf("mkdir the second layout: %v", err)
	}
	if _, err := deploy.DiscoverDeployPath(ctx, host); !errors.Is(err, deploy.ErrDeployPathMissing) {
		t.Fatalf("err = %v, want a refusal naming both layouts", err)
	}
}

// A verify URL that errors must be reported while the old release is still
// serving: the check itself runs after activation, where a failure leaves a live
// site, a failed deploy and a held lock. An error is a warning, never a failure —
// the site may be down right now and a deploy that repairs it must not be blocked.
func TestCheckWarnsWhenTheVerifyURLDoesNotAnswer2xx(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	sc := deploy.StepContextForTest(host, deploy.Options{
		Verify:        true,
		VerifyURL:     server.URL,
		VerifyTimeout: 5 * time.Second,
	})
	out := captureStepOut(sc)
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("the preflight must warn, never fail: %v", err)
	}
	joined := out.String()
	for _, want := range []string{"500", "verify URL"} {
		if !strings.Contains(joined, want) {
			t.Errorf("notes %q missing %q", joined, want)
		}
	}
}

// A redirecting verify URL is a configuration fault, not an outage: it answers
// the same way every time, so the preflight refuses it before the deploy touches
// anything rather than discovering it after activation — where the site is live,
// the deploy has failed and the lock is held. The refusal names the opt-in.
func TestCheckFailsOnARedirectingVerifyURL(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/en/", http.StatusFound)
	}))
	defer server.Close()

	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	sc := deploy.StepContextForTest(host, deploy.Options{
		Verify:        true,
		VerifyURL:     server.URL,
		VerifyTimeout: 5 * time.Second,
	})
	err := deploy.CoreCheck(context.Background(), sc)
	if err == nil {
		t.Fatal("a redirecting verify URL must be refused before the deploy starts")
	}
	for _, want := range []string{"302", "follow_redirects"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal must mention %q, got %v", want, err)
		}
	}
}

// Following same-host redirects is the opt-in, and the preflight must not turn it
// into a failure: the operator asked for that policy, and the site answering 200
// after the redirect is exactly what the opt-in is for.
func TestCheckAcceptsARedirectingVerifyURLWhenFollowingIsOptedIn(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/en/", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	sc := deploy.StepContextForTest(host, deploy.Options{
		Verify:                true,
		VerifyURL:             server.URL,
		VerifyFollowRedirects: true,
		VerifyTimeout:         5 * time.Second,
	})
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("a followed redirect that ends 2xx must not fail the preflight: %v", err)
	}
}

// A symlink swap is atomic on disk and invisible to the application the target
// serves: measured on a real sandbox target, the previous release kept answering
// for at least 153 seconds after the swap, through killing every `php-fpm: pool
// www` worker, because PHP caches both the resolved served path and the compiled
// scripts. `deploy:verify` is an HTTP check, so in that state it can pass against
// the release *before* the one the run published — a green deploy that published
// nothing an operator can see. The preflight must say so, because the fix
// (`settings.runtime_reload_command`, an FPM reload or an opcache reset) is the
// project's to make.
func TestCheckWarnsWhenASymlinkTargetCachesCompiledScripts(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	sc := deploy.StepContextForTest(host, deploy.Options{Publish: deploy.PublishSymlink})
	sc.Runner = scriptedRunner{base: deploy.LocalRunner{}, answerSubstring: "Zend OPcache", answerStdout: "1"}
	var out bytes.Buffer
	sc.Out = &out

	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("the warning must never fail the preflight: %v", err)
	}
	warning := out.String()
	for _, want := range []string{"bytecode cache", "runtime_reload_command", "deploy:verify"} {
		if !strings.Contains(warning, want) {
			t.Errorf("the warning must mention %q, got %q", want, warning)
		}
	}
}

// The warning is about a gap the project can close, so a project that closed it
// must not be told about it — and the target must not be probed at all, which is
// what keeps the check cheap for every project that configures a reload.
func TestCheckDoesNotWarnWhenTheProjectReloadsTheRuntime(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	runner := &recordingRunner{inner: scriptedRunner{base: deploy.LocalRunner{}, answerSubstring: "Zend OPcache", answerStdout: "1"}}
	sc := deploy.StepContextForTest(host, deploy.Options{
		Publish:  deploy.PublishSymlink,
		Settings: map[string]any{"runtime_reload_command": "cachetool opcache:reset"},
	})
	sc.Runner = runner
	var out bytes.Buffer
	sc.Out = &out

	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	if strings.Contains(out.String(), "bytecode cache") {
		t.Errorf("a project that reloads the runtime must not be warned, got %q", out.String())
	}
	for _, command := range runner.commands {
		if strings.Contains(command, "Zend OPcache") {
			t.Errorf("the opcache probe must not run when a reload is configured: %q", command)
		}
	}
}

// A target whose PHP loads no bytecode cache serves the swap the moment the
// symlink moves, so there is nothing to warn about.
func TestCheckDoesNotWarnWhenTheTargetHasNoBytecodeCache(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	sc := deploy.StepContextForTest(host, deploy.Options{Publish: deploy.PublishSymlink})
	sc.Runner = scriptedRunner{base: deploy.LocalRunner{}, answerSubstring: "Zend OPcache", answerStdout: "0"}
	var out bytes.Buffer
	sc.Out = &out

	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	if strings.Contains(out.String(), "bytecode cache") {
		t.Errorf("a target with no bytecode cache must not be warned, got %q", out.String())
	}
}

// The hazard belongs to the symlink swap. An in-place target rewrites the docroot
// the application already serves, so there is no stale path to warn about — and
// the probe must not run for it either.
func TestCheckDoesNotProbeBytecodeCachingForAnInPlaceTarget(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	runner := &recordingRunner{inner: scriptedRunner{base: deploy.LocalRunner{}, answerSubstring: "Zend OPcache", answerStdout: "1"}}
	sc := deploy.StepContextForTest(host, deploy.Options{Publish: deploy.PublishInPlace})
	sc.Runner = runner
	var out bytes.Buffer
	sc.Out = &out

	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	if strings.Contains(out.String(), "bytecode cache") {
		t.Errorf("an in-place target swaps nothing, so it must not be warned, got %q", out.String())
	}
	for _, command := range runner.commands {
		if strings.Contains(command, "Zend OPcache") {
			t.Errorf("the opcache probe belongs to the symlink shape only: %q", command)
		}
	}
}

// A lock whose owner cannot be recorded must not stay behind: mkdir is the atomic
// acquisition, so that directory is ours, and a caller that returns an error
// without releasing it leaves the next deploy refused for a run that never began.
func TestLockIsReleasedWhenTheOwnerCannotBeRecorded(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(t.TempDir(), deploy.LocalRunner{})
	failing := ownerWriteFailsRunner{base: host.Runner()}
	host = host.WithRunner(failing)

	sc := deploy.StepContextForTest(host, deploy.Options{})
	err := deploy.CoreLock(context.Background(), sc)
	if err == nil {
		t.Fatal("a lock whose owner cannot be recorded must fail the step")
	}
	if !strings.Contains(err.Error(), "released") {
		t.Errorf("the error must say the lock was released, got: %v", err)
	}
	if _, statErr := os.Stat(host.LockPath()); !os.IsNotExist(statErr) {
		t.Fatalf("the lock directory survived a failed acquisition: %v", statErr)
	}
}

// A fresh host has no deploy path, and that is the normal state a first deploy
// meets: the preflight has to answer from the nearest existing parent rather
// than make the path so it can find it writable.
func TestCoreCheckDoesNotCreateAnAbsentDeployPath(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	absent := filepath.Join(root, "public_html") // a fresh host's normal state
	sc := deploy.StepContextForTest(deploy.HostForTest(absent, deploy.LocalRunner{}), deploy.Options{})
	out := &bytes.Buffer{}
	sc.Out = out
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("a fresh deploy path must not fail the check: %v", err)
	}
	if _, err := os.Stat(absent); !os.IsNotExist(err) {
		t.Fatalf("deploy check created %s (stat err = %v)", absent, err)
	}
	if !strings.Contains(out.String(), "does not exist") || !strings.Contains(out.String(), root) {
		t.Fatalf("the note must name the parent that answered, out = %q", out.String())
	}
}

// probeTail is the whole traversal the writability probe issues. Its only
// variable is the start point, the quoted deploy path, so a present and an
// absent path get the same probe: the process running govard never decides
// whether the path exists — the shell on the target does.
const probeTail = `; while [ -n "$p" ] && [ ! -e "$p" ] && [ "$p" != "/" ]; do p=$(dirname "$p"); done; test -w "$p"`

// The command is the fix: it has to find the path's nearest existing parent on
// the target with the shell, so the probe is read-only on the branch that has a
// remote at all. Asserting the string is hermetic — no runner is invoked.
func TestWritabilityProbeCommandIsOneReadOnlyShellProbe(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	absent := filepath.Join(root, "srv", "www", "app", "public_html") // three levels missing

	command, note := deploy.WritabilityProbeCommand(absent, true)
	if strings.Contains(command, "mkdir") || strings.Contains(command, "rm ") || strings.Contains(command, "touch") {
		t.Fatalf("the probe must create nothing: %q", command)
	}
	for _, want := range []string{"[ ! -e ", "dirname", `[ "$p" != "/" ]`, "test -w "} {
		if !strings.Contains(command, want) {
			t.Fatalf("probe %q must traverse to an existing parent and test it (missing %q)", command, want)
		}
	}
	if want := "p=" + deploy.Shell(absent) + probeTail; command != want {
		t.Fatalf("command = %q, want the read-only traversal %q", command, want)
	}
	if !strings.Contains(note, root) || !strings.Contains(note, "does not exist") {
		t.Fatalf("note = %q, want it to name %q", note, root)
	}

	// A path that exists is reported with no note either, and — the load-bearing
	// part — the command does not change: the traversal would reach the same
	// directory, so nothing about the host kind may alter the probe itself.
	present := filepath.Join(root, "here")
	if err := os.MkdirAll(present, 0o755); err != nil {
		t.Fatalf("seed: %v", err)
	}
	presentCommand, presentNote := deploy.WritabilityProbeCommand(present, true)
	if want := "p=" + deploy.Shell(present) + probeTail; presentCommand != want {
		t.Fatalf("an existing path must get the same probe, command = %q, want %q", presentCommand, want)
	}
	if presentNote != "" {
		t.Fatalf("an existing path must need no note, got %q", presentNote)
	}
	remoteCommand, remoteNote := deploy.WritabilityProbeCommand(absent, false)
	if remoteCommand != command {
		t.Fatalf("the probe must not depend on whose filesystem it describes: %q vs %q", remoteCommand, command)
	}
	if remoteNote != "" {
		t.Fatalf("a remote probe cannot know whether the path is absent or merely unwritable; note = %q, want empty", remoteNote)
	}
}

// A remote host gets the same command: it runs through the runner, so the
// traversal happens on the target and nothing is created there either — and
// because this process cannot see that target, no note may claim the path is
// absent. The runner is a capture wrapper over LocalRunner, so no SSH client is
// involved.
func TestWritabilityProbeCommandIsReadOnlyForARemoteHost(t *testing.T) {
	t.Parallel()
	remotePath := "/var/www/app/public_html"
	commands := new([]string)
	host := deploy.HostForTest(remotePath, deploy.LocalRunner{}).WithRunner(captureRunner{base: deploy.LocalRunner{}, seen: commands})
	host.Local = false

	sc := deploy.StepContextForTest(host, deploy.Options{})
	out := captureStepOut(sc)
	// The probe is deliberately left to fail ("not writable" locally): the next
	// check would dial a repository, and the probe is what this test is about.
	err := deploy.CoreCheck(context.Background(), sc)
	if err == nil || !strings.Contains(err.Error(), "is not writable") {
		t.Fatalf("err = %v, want the writability refusal", err)
	}
	probe := ""
	for _, command := range *commands {
		if strings.Contains(command, "dirname") {
			probe = command
			break
		}
	}
	if probe == "" {
		t.Fatalf("the writability probe must go through the host's runner, saw %q", *commands)
	}
	if strings.Contains(probe, "mkdir") {
		t.Fatalf("the remote branch must not create the deploy path: %q", probe)
	}
	for _, want := range []string{"[ ! -e ", "test -w "} {
		if !strings.Contains(probe, want) {
			t.Fatalf("remote probe %q must traverse on the target (missing %q)", probe, want)
		}
	}
	if strings.Contains(out.String(), "does not exist yet") {
		t.Fatalf("nothing may be reported about a remote path's absence, output = %q", out.String())
	}
}

// The shell walk stops at the first ancestor that exists, whatever it is, so the
// note has to name that one: it is the path `test -w` was actually run against.
// A regular file as an intermediate component is the case that used to break
// that — os.Stat answers ENOTDIR for every level below it, so a walk that
// insists on a directory skips the file the shell stops at and names the
// directory one level above it, which was never tested.
func TestWritabilityProbeNoteNamesTheAncestorTheShellWalkStopsAt(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	file := filepath.Join(root, "srv")
	if err := os.WriteFile(file, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	deployPath := filepath.Join(file, "www", "app")

	_, note := deploy.WritabilityProbeCommand(deployPath, true)
	if !strings.Contains(note, "writability was probed at "+file) {
		t.Fatalf("note = %q, want it to name %q — the ancestor `[ -e ]` stops at", note, file)
	}
}

func TestCoreCheckCleansUpTheAtomicRenameProbe(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	deployPath := filepath.Join(root, "public_html")
	if err := os.MkdirAll(deployPath, 0o755); err != nil {
		t.Fatalf("seed deploy path: %v", err)
	}
	sc := deploy.StepContextForTest(deploy.HostForTest(deployPath, deploy.LocalRunner{}), deploy.Options{Publish: deploy.PublishSymlink})
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	if _, err := os.Stat(filepath.Join(deployPath, ".dep")); !os.IsNotExist(err) {
		t.Fatalf("the mv -T probe left %s/.dep behind (stat err = %v)", deployPath, err)
	}
}

// ...but a .dep that was already there and is not empty is the target's state,
// not the probe's litter: the probe must leave it exactly as it found it.
func TestCoreCheckLeavesAPreExistingDepDirectoryAlone(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	deployPath := filepath.Join(root, "public_html")
	keep := filepath.Join(deployPath, ".dep", "keepme")
	if err := os.MkdirAll(filepath.Dir(keep), 0o755); err != nil {
		t.Fatalf("seed .dep: %v", err)
	}
	if err := os.WriteFile(keep, []byte("state"), 0o644); err != nil {
		t.Fatalf("seed .dep content: %v", err)
	}
	sc := deploy.StepContextForTest(deploy.HostForTest(deployPath, deploy.LocalRunner{}), deploy.Options{Publish: deploy.PublishSymlink})
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	content, err := os.ReadFile(keep)
	if err != nil || string(content) != "state" {
		t.Fatalf("a non-empty .dep must survive the probe untouched: content = %q, err = %v", content, err)
	}
	for _, leftover := range []string{".govard-mvprobe.link", ".govard-mvprobe.target"} {
		if _, err := os.Stat(filepath.Join(deployPath, ".dep", leftover)); !os.IsNotExist(err) {
			t.Fatalf("%s must be cleaned up (stat err = %v)", leftover, err)
		}
	}
}

// An existing but *empty* deploy path is the case the `fresh` guard exists for:
// an empty directory says nothing about who made it, so the probe may only
// remove one it found missing itself. Dropping the guard would delete a path the
// operator created, and nothing else in the check notices.
func TestCoreCheckLeavesAnExistingEmptyDeployPathAlone(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	deployPath := filepath.Join(root, "public_html")
	if err := os.MkdirAll(deployPath, 0o755); err != nil {
		t.Fatalf("seed deploy path: %v", err)
	}
	sc := deploy.StepContextForTest(deploy.HostForTest(deployPath, deploy.LocalRunner{}), deploy.Options{Publish: deploy.PublishSymlink})
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	info, err := os.Stat(deployPath)
	if err != nil {
		t.Fatalf("an existing empty deploy path must survive the probe: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("the deploy path must still be a directory")
	}
	if _, err := os.Stat(filepath.Join(deployPath, ".dep")); !os.IsNotExist(err) {
		t.Fatalf("the probe's own .dep must still be cleaned up (stat err = %v)", err)
	}
}

// The disk-space preflight is for the deploy, and a fresh host is exactly when
// nobody has looked at its disk. `df` on a path that does not exist fails, so
// the probe has to ask the nearest existing parent — otherwise the preflight is
// a silent no-op on the first deploy, which is the case it was written for.
func TestCoreCheckReportsFreeSpaceOnAFreshHost(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	absent := filepath.Join(root, "public_html")
	sc := deploy.StepContextForTest(deploy.HostForTest(absent, deploy.LocalRunner{}), deploy.Options{})
	out := captureStepOut(sc)
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	joined := out.String()
	if !strings.Contains(joined, "free space") {
		t.Fatalf("a fresh host has no deploy path for `df`, so it must be probed at the nearest existing parent; notes = %q", joined)
	}
}

// A target whose `mv` is not GNU is the one host shape where the probe fails —
// and it is the shape the documentation promises still leaves nothing behind. The
// `rm -f` used to ride at the end of the `&&` chain, so a refusal short-circuited
// it, and the surviving link kept `.dep` non-empty, which in turn kept the whole
// deploy path alive for every later run.
// serial: uses t.Setenv
func TestCoreCheckLeavesNothingBehindWhenTheAtomicSwapFails(t *testing.T) {
	root := t.TempDir()
	deployPath := filepath.Join(root, "public_html")
	shimNonGNUMv(t)

	sc := deploy.StepContextForTest(deploy.HostForTest(deployPath, deploy.LocalRunner{}), deploy.Options{Publish: deploy.PublishSymlink})
	if err := deploy.CoreCheck(context.Background(), sc); !errors.Is(err, deploy.ErrMoveAtomicUnsupported) {
		t.Fatalf("err = %v, want ErrMoveAtomicUnsupported", err)
	}
	if _, err := os.Stat(deployPath); !os.IsNotExist(err) {
		t.Fatalf("a failed mv -T probe left %s behind (stat err = %v)", deployPath, err)
	}
}

// A deploy_path that is a file is a mistyped configuration, not a broken target:
// with the old self-satisfying probe it failed as "deploy path … is not writable",
// which named a permission problem for what is a path-shape fault. The new probe
// tests the file itself and probeAtomicRename reports the shape, so a remote
// target gets the true reason too.
func TestCoreCheckRefusesADeployPathThatIsAFile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	deployPath := filepath.Join(root, "public_html")
	if err := os.WriteFile(deployPath, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	out := &bytes.Buffer{}
	sc := deploy.StepContextForTest(deploy.HostForTest(deployPath, deploy.LocalRunner{}), deploy.Options{})
	sc.Out = out
	err := deploy.CoreCheck(context.Background(), sc)
	if !errors.Is(err, deploy.ErrDeployPathNotADirectory) {
		t.Fatalf("err = %v, want ErrDeployPathNotADirectory: a file at deploy_path is a path-shape fault, not an mv fault", err)
	}
	if !strings.Contains(out.String(), "not a directory") {
		t.Fatalf("the note must say the path is not a directory, out = %q", out.String())
	}
	if content, readErr := os.ReadFile(deployPath); readErr != nil || string(content) != "not a directory" {
		t.Fatalf("refusing must leave the file alone: content = %q, err = %v", content, readErr)
	}
}

// shimNonGNUMv puts a `mv` that refuses -T at the front of PATH for this test,
// so the atomic-rename probe fails on a real shell exactly as it would on a
// target whose mv is not GNU. The refusal uses 64, a code no command in the
// probe chain produces, so it cannot be mistaken for the shape check.
func shimNonGNUMv(t *testing.T) {
	t.Helper()
	shim := t.TempDir()
	script := "#!/bin/sh\nfor arg in \"$@\"; do\n  [ \"$arg\" = \"-T\" ] && exit 64\ndone\nexec mv \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shim, "mv"), []byte(script), 0o755); err != nil {
		t.Fatalf("write the mv shim: %v", err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// ownerWriteFailsRunner fails the command that records the lock owner and runs
// everything else for real.
type ownerWriteFailsRunner struct {
	base deploy.Runner
}

func (r ownerWriteFailsRunner) Run(ctx context.Context, command string, opts deploy.RunOptions) (deploy.Result, error) {
	if strings.HasPrefix(command, "cat > ") && strings.Contains(command, "owner.json") {
		return deploy.Result{ExitCode: 1, Stderr: "scripted owner write failure"},
			&deploy.CommandError{Command: command, ExitCode: 1, Stderr: "scripted owner write failure"}
	}
	return r.base.Run(ctx, command, opts)
}

// Without dirname, `p=$(dirname "$p")` yields "" and, unguarded, `[ ! -e "" ]`
// and `[ "" != "/" ]` both stay true forever. The runner timeout is the bound
// here: a regression shows up as "timed out" and fails the test in five seconds
// instead of hanging it for the two-minute production timeout.
// serial: uses t.Setenv
func TestTraversalTerminatesWithoutDirname(t *testing.T) {
	shimDir := t.TempDir()
	shPath, err := exec.LookPath("sh")
	if err != nil {
		t.Skipf("no sh: %v", err)
	}
	if err := os.Symlink(shPath, filepath.Join(shimDir, "sh")); err != nil {
		t.Fatalf("link sh into the shim dir: %v", err)
	}
	// The shim dir holds sh and nothing else, so dirname cannot be found.
	t.Setenv("PATH", shimDir)
	absent := filepath.Join(t.TempDir(), "srv", "www", "app", "public_html")
	command, _ := deploy.WritabilityProbeCommand(absent, false)

	done := make(chan error, 1)
	go func() {
		_, runErr := deploy.LocalRunner{}.Run(context.Background(), command, deploy.RunOptions{Timeout: 5 * time.Second})
		done <- runErr
	}()
	select {
	case runErr := <-done:
		if runErr != nil && strings.Contains(runErr.Error(), "timed out") {
			t.Fatalf("the traversal spun until the timeout killed it: %v", runErr)
		}
		// Reaching here means it terminated; the probe itself may exit nonzero
		// because nothing could be tested.
	case <-time.After(15 * time.Second):
		t.Fatalf("the traversal did not terminate even with the runner timeout")
	}
}

// The guard is the whole change to the command: for a normal absolute path the
// text is the old traversal with `[ -n "$p" ] &&` in front of its first test.
func TestTraversalCommandUnchangedForNormalPaths(t *testing.T) {
	t.Parallel()
	deployPath := "/var/www/app/public_html"
	command, _ := deploy.WritabilityProbeCommand(deployPath, false)
	want := `p='/var/www/app/public_html'; while [ -n "$p" ] && [ ! -e "$p" ] && [ "$p" != "/" ]; do p=$(dirname "$p"); done; test -w "$p"`
	if command != want {
		t.Fatalf("command = %q, want %q", command, want)
	}
}

// Only an existing lock directory means "held". An unwritable .dep makes the
// lock mkdir fail with EACCES, and telling the operator to `deploy unlock`
// cannot fix that.
func TestCoreLockPermissionErrorIsNotLockHeld(t *testing.T) {
	t.Parallel()
	// A mkdir that fails without leaving a lock directory behind is not a held
	// lock, whatever the reason. A read-only .dep makes it EACCES, but root
	// ignores directory modes, so for root a dangling symlink at the lock path makes
	// the same mkdir fail ("File exists" or "Already exists", by coreutils build)
	// with no directory to count as a held lock.
	for _, tc := range []struct {
		name    string
		prepare func(t *testing.T, dep string)
		message string
	}{
		{
			name: "read-only .dep",
			prepare: func(t *testing.T, dep string) {
				if os.Geteuid() == 0 {
					t.Skip("root ignores directory permissions; the dangling-symlink case covers root")
				}
				if err := os.MkdirAll(dep, 0o755); err != nil {
					t.Fatalf("seed .dep: %v", err)
				}
				if err := os.Chmod(dep, 0o555); err != nil {
					t.Fatalf("chmod .dep: %v", err)
				}
				t.Cleanup(func() { _ = os.Chmod(dep, 0o755) })
			},
			message: "Permission denied",
		},
		{
			name: "lock path is a dangling symlink",
			prepare: func(t *testing.T, dep string) {
				if err := os.MkdirAll(dep, 0o755); err != nil {
					t.Fatalf("seed .dep: %v", err)
				}
				if err := os.Symlink(filepath.Join(dep, "nowhere"), filepath.Join(dep, "govard.lock")); err != nil {
					t.Fatalf("seed lock symlink: %v", err)
				}
			},
			message: "mkdir: ", // wording after the colon differs between coreutils builds
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deployPath := filepath.Join(t.TempDir(), "public_html")
			tc.prepare(t, filepath.Join(deployPath, ".dep"))

			err := deploy.CoreLock(context.Background(), deploy.StepContextForTest(deploy.HostForTest(deployPath, deploy.LocalRunner{}), deploy.Options{}))
			if err == nil {
				t.Fatalf("an unusable .dep must fail the lock")
			}
			if errors.Is(err, deploy.ErrLockHeld) {
				t.Fatalf("a mkdir failure must not be reported as a held lock: %v", err)
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("the error must carry the command's own message %q, got %q", tc.message, err.Error())
			}
		})
	}
}

// A lock path that exists as a plain file is not a held lock either: the lock
// is a directory, and only a directory is the other deploy's lock.
func TestCoreLockOnlyADirectoryCountsAsHeld(t *testing.T) {
	t.Parallel()
	host := deploy.HostForTest(filepath.Join(t.TempDir(), "public_html"), deploy.LocalRunner{})
	if err := os.MkdirAll(host.DepPath(), 0o755); err != nil {
		t.Fatalf("seed .dep: %v", err)
	}
	if err := os.WriteFile(host.LockPath(), []byte("not a lock"), 0o644); err != nil {
		t.Fatalf("seed file at the lock path: %v", err)
	}
	err := deploy.CoreLock(context.Background(), deploy.StepContextForTest(host, deploy.Options{}))
	if err == nil || errors.Is(err, deploy.ErrLockHeld) {
		t.Fatalf("err = %v, want a plain failure that is not ErrLockHeld", err)
	}
}

// `mkdir -p` creates every missing level, so cleaning up only .dep and the leaf
// left the levels between the nearest existing parent and the deploy path.
func TestCoreCheckLeavesNoAncestorOnTwoLevelAbsentPath(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	first := filepath.Join(root, "sites")
	absent := filepath.Join(first, "shop", "app")
	sc := deploy.StepContextForTest(deploy.HostForTest(absent, deploy.LocalRunner{}), deploy.Options{Publish: deploy.PublishSymlink})
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("deploy check left %s behind (stat err = %v)", first, err)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("the nearest existing parent must survive: %v", err)
	}
}

// The upward rmdir stops at the nearest parent that existed and never touches
// an ancestor that holds anything of its own.
func TestCoreCheckKeepsAnExistingAncestorAndItsContents(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	parent := filepath.Join(root, "sites")
	keep := filepath.Join(parent, "keepme")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatalf("seed parent: %v", err)
	}
	if err := os.WriteFile(keep, []byte("state"), 0o644); err != nil {
		t.Fatalf("seed sibling: %v", err)
	}
	absent := filepath.Join(parent, "shop", "app", "public_html")
	sc := deploy.StepContextForTest(deploy.HostForTest(absent, deploy.LocalRunner{}), deploy.Options{Publish: deploy.PublishSymlink})
	if err := deploy.CoreCheck(context.Background(), sc); err != nil {
		t.Fatalf("check: %v", err)
	}
	if content, err := os.ReadFile(keep); err != nil || string(content) != "state" {
		t.Fatalf("the existing parent and its contents must survive: %q, %v", content, err)
	}
	if _, err := os.Stat(filepath.Join(parent, "shop")); !os.IsNotExist(err) {
		t.Fatalf("the created levels must be removed (stat err = %v)", err)
	}
}

// captureStepOut redirects a step context's output into a buffer. The preflight
// reports what it found on that stream, which is the only place a real deploy
// shows it, so the tests read the same place the operator does.
func captureStepOut(sc *deploy.StepContext) *bytes.Buffer {
	out := &bytes.Buffer{}
	sc.Out = out
	return out
}
