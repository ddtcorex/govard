package cmd

import (
	"context"
	"io"
	"time"

	"govard/internal/engine"
)

type UpReadinessCheckForTest struct {
	Service        string
	ContainerName  string
	RequireHealthy bool
}

// RemoteDBCredentialsForTest is the observable subset of resolved remote DB
// credentials. It avoids exposing the command package's internal credential
// type while preserving the table-prefix contract in external tests.
type RemoteDBCredentialsForTest struct {
	Host        string
	Port        int
	Username    string
	Database    string
	TablePrefix string
}

type UpCrossProjectRefreshDependenciesForTest struct {
	GetRunningProjectNames     func(context.Context) ([]string, error)
	ReadProjectRegistryEntries func() ([]engine.ProjectRegistryEntry, error)
	LoadConfigFromDir          func(string, bool) (engine.Config, []string, error)
	RenderBlueprint            func(string, engine.Config) error
	RunCompose                 func(context.Context, engine.ComposeOptions) error
}

// BuildUpReadinessChecksForTest exposes startup readiness planning for tests.
func BuildUpReadinessChecksForTest(projectRoot string, config engine.Config) ([]UpReadinessCheckForTest, error) {
	checks, err := buildUpReadinessChecks(projectRoot, config)
	if err != nil {
		return nil, err
	}
	result := make([]UpReadinessCheckForTest, 0, len(checks))
	for _, check := range checks {
		result = append(result, UpReadinessCheckForTest{
			Service:        check.Service,
			ContainerName:  check.ContainerName,
			RequireHealthy: check.RequireHealthy,
		})
	}
	return result, nil
}

// DBReadinessProbeArgsForTest exposes the db readiness probe construction.
func DBReadinessProbeArgsForTest(config engine.Config, containerName string) []string {
	return dbReadinessProbeArgs(config, containerName)
}

// BuildUpStartArgsForTest exposes Start-stage compose argument construction.
func BuildUpStartArgsForTest(removeOrphans, forceRecreate bool, services []string) []string {
	return buildUpStartArgs(removeOrphans, forceRecreate, services)
}

// FilterUpReadinessChecksForTest exposes readiness-check service scoping.
func FilterUpReadinessChecksForTest(checks []UpReadinessCheckForTest, services []string) []UpReadinessCheckForTest {
	internal := make([]upReadinessCheck, 0, len(checks))
	for _, check := range checks {
		internal = append(internal, upReadinessCheck{
			Service:        check.Service,
			ContainerName:  check.ContainerName,
			RequireHealthy: check.RequireHealthy,
		})
	}
	filtered := filterUpReadinessChecks(internal, services)
	result := make([]UpReadinessCheckForTest, 0, len(filtered))
	for _, check := range filtered {
		result = append(result, UpReadinessCheckForTest{
			Service:        check.Service,
			ContainerName:  check.ContainerName,
			RequireHealthy: check.RequireHealthy,
		})
	}
	return result
}

// WaitForUpRuntimeReadinessForTest exposes readiness waiting for tests.
func WaitForUpRuntimeReadinessForTest(projectRoot string, config engine.Config, services []string, timeout time.Duration) error {
	return waitForUpRuntimeReadiness(projectRoot, config, services, timeout)
}

// SetUpReadinessPollDelayForTest collapses the wait between readiness polls.
//
// The loop retries for a whole timeout window, and a test that exercises its
// failure path otherwise pays that window in real seconds to reach an answer it
// already knows. Only the sleep is removed: the probe interval stays put,
// because readinessProbeAttempts derives the attempt count from it, and a test
// asserting "this takes three polls" must still be allowed to make them.
func SetUpReadinessPollDelayForTest() func() {
	previous := upReadinessSleep
	upReadinessSleep = func(time.Duration) {}
	return func() {
		upReadinessSleep = previous
	}
}

// SetUpReadinessProbeRunnerForTest overrides the probe runner used by readiness checks.
func SetUpReadinessProbeRunnerForTest(fn func(containerName string, probeArgs []string) error) func() {
	previous := upReadinessProbeRunner
	if fn == nil {
		upReadinessProbeRunner = previous
		return func() {
			upReadinessProbeRunner = previous
		}
	}
	upReadinessProbeRunner = fn
	return func() {
		upReadinessProbeRunner = previous
	}
}

// SetUpContainerStateRunnerForTest overrides container state inspection during readiness checks.
func SetUpContainerStateRunnerForTest(fn func(containerName string) (string, error)) func() {
	previous := upContainerStateRunner
	if fn == nil {
		upContainerStateRunner = previous
		return func() {
			upContainerStateRunner = previous
		}
	}
	upContainerStateRunner = fn
	return func() {
		upContainerStateRunner = previous
	}
}

// SetUpReadinessProbeIntervalForTest overrides readiness retry intervals.
func SetUpReadinessProbeIntervalForTest(interval time.Duration) func() {
	previous := upReadinessProbeInterval
	upReadinessProbeInterval = interval
	return func() {
		upReadinessProbeInterval = previous
	}
}

// SetUpReadinessSleepForTest overrides readiness sleeping behavior.
func SetUpReadinessSleepForTest(fn func(time.Duration)) func() {
	previous := upReadinessSleep
	if fn == nil {
		upReadinessSleep = time.Sleep
		return func() {
			upReadinessSleep = previous
		}
	}
	upReadinessSleep = fn
	return func() {
		upReadinessSleep = previous
	}
}

// RefreshCrossProjectRuntimeHostsForTest exposes cross-project PHP runtime host refreshes for tests.
func RefreshCrossProjectRuntimeHostsForTest(ctx context.Context, currentProjectRoot string, currentConfig engine.Config) error {
	return refreshCrossProjectRuntimeHosts(ctx, currentProjectRoot, currentConfig, io.Discard, io.Discard)
}

// SetUpCrossProjectRefreshDependenciesForTest overrides cross-project runtime refresh dependencies.
func SetUpCrossProjectRefreshDependenciesForTest(deps UpCrossProjectRefreshDependenciesForTest) func() {
	previousGetRunningProjectNames := upRefreshRunningProjectNames
	previousReadProjectRegistryEntries := upRefreshReadProjectRegistryEntries
	previousLoadConfigFromDir := upRefreshLoadConfigFromDir
	previousRenderBlueprint := upRefreshRenderBlueprint
	previousRunCompose := upRefreshRunCompose

	if deps.GetRunningProjectNames != nil {
		upRefreshRunningProjectNames = deps.GetRunningProjectNames
	}
	if deps.ReadProjectRegistryEntries != nil {
		upRefreshReadProjectRegistryEntries = deps.ReadProjectRegistryEntries
	}
	if deps.LoadConfigFromDir != nil {
		upRefreshLoadConfigFromDir = deps.LoadConfigFromDir
	}
	if deps.RenderBlueprint != nil {
		upRefreshRenderBlueprint = deps.RenderBlueprint
	}
	if deps.RunCompose != nil {
		upRefreshRunCompose = deps.RunCompose
	}

	return func() {
		upRefreshRunningProjectNames = previousGetRunningProjectNames
		upRefreshReadProjectRegistryEntries = previousReadProjectRegistryEntries
		upRefreshLoadConfigFromDir = previousLoadConfigFromDir
		upRefreshRenderBlueprint = previousRenderBlueprint
		upRefreshRunCompose = previousRunCompose
	}
}

// ResolveUpRemoveOrphansForTest exposes the env up orphan-removal default.
func ResolveUpRemoveOrphansForTest(flagValue, flagChanged bool, services []string) bool {
	return resolveUpRemoveOrphans(flagValue, flagChanged, services)
}
