package audit

import (
	"time"
)

// ApplyLintRuleIDPrefixForTest exposes applyLintRuleIDPrefix for external tests.
func ApplyLintRuleIDPrefixForTest(report *LintReport, prefix string) {
	applyLintRuleIDPrefix(report, prefix)
}

// ApplyToolingLimitationPartitionForTest exposes partitionToolingLimitations for external tests.
func ApplyToolingLimitationPartitionForTest(report *LintReport) int {
	return partitionToolingLimitations(*report)
}

// CanAllocateResourcesForTest exposes scheduler admission for external tests.
func CanAllocateResourcesForTest(budget, allocated, request Resources) bool {
	return canAllocateResources(budget, allocated, request)
}

// ComposerContentHashForTest exposes composerContentHash to this package's external tests.
func ComposerContentHashForTest(manifest []byte) (string, error) {
	return composerContentHash(manifest)
}

// LintInfrastructureReasonForTest exposes lintInfrastructureReason.
func LintInfrastructureReasonForTest(report LintReport) string {
	return lintInfrastructureReason(report)
}

// PartitionToolingLimitationsForTest exposes partitionToolingLimitationFindings for external tests.
func PartitionToolingLimitationsForTest(findings []LintFinding) (actionable, limited []LintFinding) {
	return partitionToolingLimitationFindings(findings)
}

// ReclassifyEmptyFailedPhasesForTest exposes reclassifyEmptyFailedPhases.
func ReclassifyEmptyFailedPhasesForTest(report LintReport) LintReport {
	return reclassifyEmptyFailedPhases(report)
}

// SetExternalLintCleanupTimeoutForTest temporarily adjusts the cancellation
// cleanup bound and returns a restoration function.
func SetExternalLintCleanupTimeoutForTest(timeout time.Duration) func() {
	externalLintCleanupTimeoutMu.Lock()
	previous := externalLintCleanupTimeout
	externalLintCleanupTimeout = timeout
	externalLintCleanupTimeoutMu.Unlock()
	return func() {
		externalLintCleanupTimeoutMu.Lock()
		externalLintCleanupTimeout = previous
		externalLintCleanupTimeoutMu.Unlock()
	}
}

// SetExternalLintLifecycleHooksForTest temporarily sets synchronization hooks
// for this provider only around the pre-run and completion boundaries.
func (provider *ExternalLintProvider) SetExternalLintLifecycleHooksForTest(beforeRun, afterRun, afterCancellationCheck func()) func() {
	if provider == nil {
		return func() {}
	}
	provider.hooks.mu.Lock()
	previousBeforeRun := provider.hooks.beforeRun
	previousAfterRun := provider.hooks.afterRun
	previousAfterCancellationCheck := provider.hooks.afterCancellationCheck
	provider.hooks.beforeRun = beforeRun
	provider.hooks.afterRun = afterRun
	provider.hooks.afterCancellationCheck = afterCancellationCheck
	provider.hooks.mu.Unlock()
	return func() {
		provider.hooks.mu.Lock()
		provider.hooks.beforeRun = previousBeforeRun
		provider.hooks.afterRun = previousAfterRun
		provider.hooks.afterCancellationCheck = previousAfterCancellationCheck
		provider.hooks.mu.Unlock()
	}
}
