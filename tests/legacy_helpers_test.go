package tests

import (
	"testing"

	"github.com/spf13/cobra"
	"govard/internal/engine"
	"govard/internal/engine/tunnel"
	"govard/internal/testutil"
)

// Thin wrappers keep the old unexported names for the files that still live in
// package tests. Moved domain tests call testutil.* directly.

type testCA = testutil.TestCA
type fakeSandboxRuntime = testutil.FakeSandboxRuntime
type fakeTunnelProvider = testutil.FakeTunnelProvider

const remoteAddExistingYAML = testutil.RemoteAddExistingYAML
const remoteAddFreshYAML = testutil.RemoteAddFreshYAML

func chdirForTest(t *testing.T, dir string)               { testutil.Chdir(t, dir) }
func hermeticPHP(t *testing.T)                            { testutil.HermeticPHP(t) }
func stubBuilderToolchain(t *testing.T)                   { testutil.StubBuilderToolchain(t) }
func writeFile(t *testing.T, path, content string)        { testutil.WriteFile(t, path, content) }
func run(t *testing.T, dir string, args ...string) string { return testutil.Git(t, dir, args...) }
func readRepoFile(t *testing.T, rel string) string        { return testutil.ReadRepoFile(t, rel) }
func readRuntimeLog(t *testing.T, path string) string     { return testutil.ReadRuntimeLog(t, path) }
func writeRuntimeConfig(t *testing.T, dir, content string) {
	testutil.WriteRuntimeConfig(t, dir, content)
}
func containsAdjacent(values, fragment []string) bool {
	return testutil.ContainsAdjacent(values, fragment)
}
func containsString(items []string, expected string) bool {
	return testutil.ContainsString(items, expected)
}
func containsSubstring(s, substr string) bool            { return testutil.ContainsSubstring(s, substr) }
func setTestGovardHome(t *testing.T, root string) string { return testutil.SetTestGovardHome(t, root) }
func renderComposeWithConfig(t *testing.T, c engine.Config) string {
	return testutil.RenderComposeWithConfig(t, c)
}
func assertMode0600(t *testing.T, path string) { testutil.AssertMode0600(t, path) }
func setPermissiveUmask(t *testing.T)          { testutil.SetPermissiveUmask(t) }
func installDBCommandRuntimeDockerShim(t *testing.T, dir string) {
	testutil.InstallDBCommandRuntimeDockerShim(t, dir)
}
func hermeticGitEnv() []string { return testutil.HermeticGitEnv() }
func snapshotCommandTreeFlags(t *testing.T, root *cobra.Command) func() {
	return testutil.SnapshotCommandTreeFlags(t, root)
}
func overlayBase() engine.RemoteConfig  { return testutil.OverlayBase() }
func tunnelProjectForTest(t *testing.T) { testutil.TunnelProjectForTest(t) }
func newTunnelRunner(t *testing.T) func(args ...string) (string, error) {
	return testutil.NewTunnelRunner(t)
}
func runTunnel(t *testing.T, args ...string) (string, error) { return testutil.RunTunnel(t, args...) }
func itoa(value int) string                                  { return testutil.Itoa(value) }
func osWriteFile(path string, data []byte) error             { return testutil.OsWriteFile(path, data) }
func osMkdirAll(path string) error                           { return testutil.OsMkdirAll(path) }
func resetCommandFlags(command *cobra.Command)               { testutil.ResetCommandFlags(command) }
func newTestCA(t *testing.T) testCA                          { return testutil.NewTestCA(t) }
func newFakeSandboxRuntime() *fakeSandboxRuntime             { return testutil.NewFakeSandboxRuntime() }
func sandboxFake() *fakeSandboxRuntime                       { return testutil.SandboxFake() }
func absentContainerFake() *fakeSandboxRuntime               { return testutil.AbsentContainerFake() }
func sandboxProject(t *testing.T) string                     { return testutil.SandboxProject(t) }
func newRemoteAddEnv(t *testing.T, configYAML string) *testutil.RemoteAddEnv {
	return testutil.NewRemoteAddEnv(t, configYAML)
}
func fakePlanProvider(plan tunnel.StartPlan) func(engine.ProviderRef) (tunnel.Provider, error) {
	return testutil.FakePlanProvider(plan)
}
