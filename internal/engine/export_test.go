package engine

import (
	"context"
	"io"
	"os"

	"github.com/moby/moby/api/types/container"
)

// AbsolutizeGatewayMountForTest exposes absolutizeGatewayMount to this package's external tests.
func AbsolutizeGatewayMountForTest(content []byte) []byte {
	return absolutizeGatewayMount(content)
}

func ActiveProjectNamesFromContainersForTest(containers []container.Summary) []string {
	return activeProjectNamesFromContainers(containers)
}

// BuildComposerEnsureScriptForTest exposes buildComposerEnsureScript for tests.
func BuildComposerEnsureScriptForTest(version, downloadUrl string) string {
	return buildComposerEnsureScript(version, downloadUrl)
}

func BuildPMAConfigContentForTest() string {
	return buildPMAConfigContent()
}

func BuildSnapshotDumpCommandForTest(containerName string, username string, password string, database string) []string {
	command := buildSnapshotDumpCommand(containerName, snapshotDBCredentials{
		Username: username,
		Password: password,
		Database: database,
	})
	return command.Args
}

func BuildSnapshotImportCommandForTest(containerName string, username string, password string, database string) []string {
	command := buildSnapshotImportCommand(containerName, snapshotDBCredentials{
		Username: username,
		Password: password,
		Database: database,
	})
	return command.Args
}

// BuildXdebugSessionPatternForTest exposes the session pattern builder for tests.
func BuildXdebugSessionPatternForTest(raw string) string {
	return buildXdebugSessionPattern(raw)
}

// CanUseExistingLocalImageOnPullFailureForTest exposes the local reuse decision for tests.
func CanUseExistingLocalImageOnPullFailureForTest(exists bool, imageArchitecture string, goos string, goarch string) bool {
	return canUseExistingLocalImageOnPullFailureWithRuntime(exists, imageArchitecture, goos, goarch)
}

// CollectConfigDriftWarningsForTest loads the raw config from dir and reports drift vs detected metadata.
func CollectConfigDriftWarningsForTest(dir string) []string {
	cfg, err := LoadRawConfigFromDir(dir, false)
	if err != nil {
		return nil
	}
	meta := DetectFramework(dir)
	return CollectConfigDrift(cfg, meta)
}

// ComposerHomeOwnershipScriptForTest exposes composerHomeOwnershipScript for
// this package's external tests.
func ComposerHomeOwnershipScriptForTest() string {
	return composerHomeOwnershipScript()
}

// EnsureGatewayMountDirForTest exposes ensureGatewayMountDir to this package's external tests.
func EnsureGatewayMountDirForTest() error {
	return ensureGatewayMountDir()
}

// ForeignOwnedGovardPathsForTest injects the ownership lookup, since tests
// cannot chown files to another user.
func ForeignOwnedGovardPathsForTest(projectRoot string, uid int, owner func(string) (int, int, error)) ([]OwnedPath, error) {
	return foreignOwnedGovardPaths(projectRoot, uid, owner)
}

func GetRunningProjectNamesFromContainersForTest(containers []container.Summary) []string {
	return runningProjectNamesFromContainers(containers)
}

// ParseGovardImageReferenceForTest exposes Govard image parsing for tests.
func ParseGovardImageReferenceForTest(image string) (string, string, string, bool) {
	return parseGovardImageReference(image)
}

// ResolveBlueprintRegistryForTest exposes registry cache resolution for tests.
func ResolveBlueprintRegistryForTest(cfg BlueprintRegistryConfig) (string, error) {
	return resolveBlueprintRegistryBlueprintsDir(cfg)
}

// ResolveElasticsearchBuildVersionForTest exposes Elasticsearch build version
// resolution for tests.
func ResolveElasticsearchBuildVersionForTest(tag string) string {
	return resolveElasticsearchBuildVersion(tag)
}

// ResolveLocalBuildSpecForTest exposes local build spec resolution for tests.
func ResolveLocalBuildSpecForTest(service string, tag string, repositoryPrefix string) (LocalBuildSpecForTest, error) {
	spec, err := localBuildSpecForGovardService(service, tag, repositoryPrefix)
	if err != nil {
		return LocalBuildSpecForTest{}, err
	}
	buildArgs := make(map[string]string, len(spec.BuildArgs))
	for _, buildArg := range spec.BuildArgs {
		buildArgs[buildArg.Name] = buildArg.Value
	}
	return LocalBuildSpecForTest{
		ContextRel:    spec.ContextRel,
		DockerfileRel: spec.DockerfileRel,
		BuildArgs:     buildArgs,
		Dependencies:  spec.Dependencies,
	}, nil
}

// RunResilientImagePullsForTest exposes the resilient pull core for tests.
func RunResilientImagePullsForTest(
	images []string,
	pull func(context.Context, string) error,
	build func(string) error,
	inspect func(string) (string, error),
	out io.Writer,
	errOut io.Writer,
) ResilientPullResult {
	return runResilientImagePulls(context.Background(), images, pull, build, inspect, out, errOut)
}

func SetHostsFilePathForTest(path string) func() {
	previous := hostsFilePath
	hostsFilePath = path
	return func() {
		hostsFilePath = previous
	}
}

// SetPrivateDumpHooksForTest swaps the chmod call and the warning sink of
// CreatePrivateDumpFile and returns a restore function.
func SetPrivateDumpHooksForTest(chmod func(*os.File, os.FileMode) error, warnings io.Writer) func() {
	previousChmod, previousWarnings := privateDumpChmod, privateDumpWarnings
	privateDumpChmod, privateDumpWarnings = chmod, warnings
	return func() { privateDumpChmod, privateDumpWarnings = previousChmod, previousWarnings }
}

// SetRootCAExporterForTest overrides how LocalRootCAPool extracts the CA from
// the proxy when the exported copy is unusable. It returns a restore func.
func SetRootCAExporterForTest(fn func() (string, error)) func() {
	previous := rootCAExporter
	rootCAExporter = fn
	return func() { rootCAExporter = previous }
}

// ShouldRebuildGovardImageForHostForTest exposes host/image architecture policy for tests.
func ShouldRebuildGovardImageForHostForTest(imageArchitecture string, goos string, goarch string) bool {
	return shouldRebuildGovardImageForHostWithRuntime(imageArchitecture, goos, goarch)
}
