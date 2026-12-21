package deploy

import (
	"context"
	"io"
	"time"

	"govard/internal/engine"
)

// ArtifactUploadCommandForContextForTest exposes the seam above to this package's external tests.
func ArtifactUploadCommandForContextForTest(sc *StepContext, artifactDir, releasePath string) string {
	return artifactUploadCommand(sc, artifactDir, releasePath)
}

// ArtifactUploadCommandForTest exposes ArtifactUploadCommand to this package's external tests.
func ArtifactUploadCommandForTest(host Host, source, destination string, progress bool, exclude []string) string {
	return ArtifactUploadCommand(host, source, destination, progress, exclude)
}

// AssetsFingerprintForTest exposes AssetsFingerprint to this package's external tests.
func AssetsFingerprintForTest(manifestDigest, command string) string {
	return AssetsFingerprint(manifestDigest, command)
}

// CheckDBBackupForTest exposes checkDBBackup to this package's external tests.
func CheckDBBackupForTest(ctx context.Context, sc *StepContext) error {
	return checkDBBackup(ctx, sc)
}

// CheckRepositoryReachableForTest exposes checkRepositoryReachable to
// this package's external tests.
func CheckRepositoryReachableForTest(ctx context.Context, sc *StepContext) error {
	return checkRepositoryReachable(ctx, sc)
}

// CheckWritableModeForTest exposes the writable-mode preflight to this package's external tests.
func CheckWritableModeForTest(ctx context.Context, sc *StepContext) error {
	return checkWritableMode(ctx, sc)
}

// ComposerAuthCommandForTest exposes ComposerAuthCommand to this package's external tests.
func ComposerAuthCommandForTest(command string) string {
	return ComposerAuthCommand(command)
}

// ComposerPHPFloorForTest exposes composerPHPFloor to this package's external tests, which
// cannot reach it through CoreCheck without a preflight per constraint shape.
func ComposerPHPFloorForTest(constraint string) (string, bool) {
	return composerPHPFloor(constraint)
}

// ComposerPlatformRequirementForTest exposes composerPlatformRequirement to
// this package's external tests.
func ComposerPlatformRequirementForTest(workDir string) (string, string) {
	return composerPlatformRequirement(workDir)
}

// DescribeLockOwnerForTest pins the clock so a test can assert the held-for
// duration.
func DescribeLockOwnerForTest(ctx context.Context, host Host, now time.Time) (string, time.Duration) {
	return describeLockOwner(ctx, host, now)
}

// DiscoverDeployPathForTest exposes the candidate list so a test can point the
// probe at a temporary directory instead of the real home directory.
func DiscoverDeployPathForTest(ctx context.Context, host Host, candidates []string) (string, error) {
	return discoverDeployPath(ctx, host, candidates)
}

// ListReleasesForTest exposes ListReleases to this package's external tests.
func ListReleasesForTest(ctx context.Context, host Host) ([]ReleaseEntry, error) {
	return ListReleases(ctx, host)
}

// LiveReleaseForTest exposes LiveRelease to this package's external tests.
func LiveReleaseForTest(ctx context.Context, host Host) (*Release, error) {
	return LiveRelease(ctx, host)
}

// LiveReleaseNameForTest exposes liveReleaseName to this package's external tests.
func LiveReleaseNameForTest(ctx context.Context, host Host) string {
	return liveReleaseName(ctx, host)
}

// NewSandboxCommandRunnerForTest exposes the production runner for another
// binary, so a test can drive its stream plumbing without Docker.
func NewSandboxCommandRunnerForTest(binary string) SandboxCommandRunner {
	return execSandboxCommand(binary)
}

// NextReleaseNumberForTest exposes NextReleaseNumber to this package's external tests.
func NextReleaseNumberForTest(ctx context.Context, host Host) (string, error) {
	return NextReleaseNumber(ctx, host)
}

// NoteComposerCredentialsForTest exposes noteComposerCredentials to this package's external tests, which cannot reach the artifact-mode branch through CoreCheck without
// a real manifest and a PHP on the target.
func NoteComposerCredentialsForTest(ctx context.Context, sc *StepContext) error {
	return noteComposerCredentials(ctx, sc)
}

// NoteInPlaceSyncPathsForTest exposes the in-place warning to this package's external tests.
func NoteInPlaceSyncPathsForTest(ctx context.Context, sc *StepContext) error {
	return noteInPlaceSyncPaths(ctx, sc)
}

// RecipeForTest builds a recipe from an explicit task list. Tests use it to
// exercise the executor without a framework recipe.
func RecipeForTest(id string, tasks []Task) Recipe {
	resolved := make([]Task, 0, len(tasks))
	for _, task := range tasks {
		if task.Stage == "" {
			task.Stage = taskStages[task.ID]
		}
		if task.RunOn == "" {
			task.RunOn = RunRemote
		}
		resolved = append(resolved, task)
	}
	return Recipe{ID: id, Tasks: resolved}
}

// RecipeStepForTest builds one step the way a plan does, so a test can run a single
// step through RunStep without a plan.
func RecipeStepForTest(id, command string) Step {
	stage, _ := StageForTask(id)
	title := defaultTaskTitles[id]
	if title == "" {
		title = id
	}
	return Step{ID: id, Kind: StepTask, Stage: stage, Title: title, Command: command, Source: "recipe"}
}

// RefreshSandboxMirrorForTest exposes RefreshSandboxMirror to this package's external tests.
func RefreshSandboxMirrorForTest(ctx context.Context, git Runner, repository, mirror string) error {
	return RefreshSandboxMirror(ctx, git, repository, mirror)
}

// RenderSettingArgsForTest exposes RenderSettingArgs to this package's external tests.
func RenderSettingArgsForTest(spec ArgsSpec, value any) string {
	return RenderSettingArgs(spec, value)
}

// ResolveDumpBinaryForTest exposes resolveDumpBinary to this package's external tests.
func ResolveDumpBinaryForTest(ctx context.Context, runtime SandboxRuntime, container string) (string, error) {
	return resolveDumpBinary(ctx, runtime, container, []string{"mariadb-dump", "mysqldump"})
}

// ResolveSyntheticSandboxRemoteForTest exposes the injectable core to
// this package's external tests, so a unit test never shells out to a real docker/git binary.
func ResolveSyntheticSandboxRemoteForTest(ctx context.Context, runtime SandboxRuntime, git Runner, projectRoot, projectName string) (engine.RemoteConfig, SandboxLiveness, error) {
	return resolveSyntheticSandboxRemote(ctx, runtime, git, projectRoot, projectName)
}

// SelectRollbackTargetForTest exposes SelectRollbackTarget to this package's external tests.
func SelectRollbackTargetForTest(ctx context.Context, host Host, to string) (*Release, error) {
	return SelectRollbackTarget(ctx, host, to)
}

// SetHeartbeatForTest shortens the heartbeat for the duration of a test and returns
// the function that restores it. Passing 0 turns the heartbeat off, as it always
// could.
func SetHeartbeatForTest(interval time.Duration) func() {
	previous := heartbeatOverride.Swap(&interval)
	return func() { heartbeatOverride.Store(previous) }
}

// StreamDatabaseDumpForTest runs the streaming seed with a small line cap, so the
// cap's refusal is exercised through the wiring that runs rather than only
// through the stripper helper it is easy to test in isolation.
func StreamDatabaseDumpForTest(ctx context.Context, runtime SandboxRuntime, from, to string, env, dumpArgs, importArgs []string, lineLimit int) error {
	return streamDatabaseDumpWithLimit(ctx, runtime, from, to, env, dumpArgs, importArgs, lineLimit)
}

// StripDefinerStreamForTest runs the streaming stripper with a small line limit,
// so the refusal is exercised without a 64 MiB fixture.
func StripDefinerStreamForTest(source io.Reader, target io.Writer, lineLimit int) error {
	return stripDefinerStream(source, target, lineLimit)
}

// WithRecipeDefaultsForTest exposes WithRecipeDefaults to this package's external tests.
func WithRecipeDefaultsForTest(recipe Recipe, opts Options) Options {
	return WithRecipeDefaults(recipe, opts)
}
