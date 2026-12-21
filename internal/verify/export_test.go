package verify

import (
	"context"

	"govard/internal/engine"
)

// ExcerptForTest exposes excerptOf to the tests package.
func ExcerptForTest(out string, exitCode int) string { return excerptOf(out, exitCode) }

// ExecGovardForTest exposes execGovard for this package's external tests.
func ExecGovardForTest(ctx context.Context, cfg engine.Config, opts VerifyOpts, args ...string) Evidence {
	return execGovard(ctx, cfg, opts, args...)
}

// FlagDefaultsForTest returns the two defaults the audit items read, so a test
// can pin them to the values the `verify` command actually registers
// (internal/cmd/verify.go) instead of repeating the literals. A drift between the
// two would silently stop an untouched flag from meaning "no preference": the
// item would forward a value the operator never asked for.
func FlagDefaultsForTest() (lintJobs int, timeout string) {
	return verifyLintJobsDefault, verifyTimeoutDefault
}

// GovardBinaryForTest exposes govardBinary for this package's external tests.
func GovardBinaryForTest() string { return govardBinary() }

// IsTestBinaryForTest exposes isTestBinary for this package's external tests.
func IsTestBinaryForTest(bin string) bool { return isTestBinary(bin) }

// LatestSnapshotNameForTest exposes LatestSnapshotName for this package's external tests.
func LatestSnapshotNameForTest(projectRoot string) (string, bool) {
	return LatestSnapshotName(projectRoot)
}

// ProbeSearchHealthURLForTest exposes probeSearchHealthURL to the tests under
// tests/, which cannot reach an unexported helper (repo convention: production
// buildThing, test wrapper BuildThingForTest). The route's port is fixed, so the
// payload rule can only be driven against a loopback server this way.
func ProbeSearchHealthURLForTest(ctx context.Context, url string) (int, string, error) {
	return probeSearchHealthURL(ctx, url)
}

// ResolveProjectSHAForTest exposes ResolveProjectSHA for this package's external tests.
func ResolveProjectSHAForTest(projectRoot string) string { return ResolveProjectSHA(projectRoot) }

// SetExecGovardFakeForTest installs a fake for hermetic tests.
func SetExecGovardFakeForTest(fn func(ctx context.Context, cfg engine.Config, opts VerifyOpts, args ...string) (Evidence, bool)) {
	execGovardFake = fn
}

// SetProbeHTTPFakeForTest installs a hermetic probe for tests. Pass nil to
// clear it.
func SetProbeHTTPFakeForTest(fn func(ctx context.Context, url string) (int, []byte, error)) {
	probeHTTPFake = fn
}

// SetSudoProbeForTest replaces the sudo probe; nil restores the real one.
func SetSudoProbeForTest(fn func(ctx context.Context) bool) { sudoProbe = fn }
