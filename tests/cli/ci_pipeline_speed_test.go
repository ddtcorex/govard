package clitests

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"govard/internal/testutil"
)

func loadCIPipeline(t testing.TB) map[string]any {
	t.Helper()
	var pipeline map[string]any
	if err := yaml.Unmarshal([]byte(testutil.ReadRepoFile(t, ".github/workflows/ci-pipeline.yml")), &pipeline); err != nil {
		t.Fatalf("decode .github/workflows/ci-pipeline.yml: %v", err)
	}
	return pipeline
}

func pipelineJobs(t testing.TB, pipeline map[string]any) map[string]any {
	t.Helper()
	jobs, ok := pipeline["jobs"].(map[string]any)
	if !ok {
		t.Fatal("ci-pipeline.yml has no jobs mapping")
	}
	return jobs
}

func pipelineJob(t testing.TB, pipeline map[string]any, name string) map[string]any {
	t.Helper()
	job, ok := pipelineJobs(t, pipeline)[name].(map[string]any)
	if !ok {
		t.Fatalf("ci-pipeline.yml has no jobs.%s mapping", name)
	}
	return job
}

func needsContains(needs any, want string) bool {
	list, ok := needs.([]any)
	if !ok {
		return false
	}
	for _, item := range list {
		if s, ok := item.(string); ok && s == want {
			return true
		}
	}
	return false
}

// Build Binaries runs alongside Fast Tests, not after them: Verify already
// lists it in needs, so the gate is unchanged while the build leaves the PR
// critical path.
func TestBuildBinariesDoesNotWaitForTests(t *testing.T) {
	pipeline := loadCIPipeline(t)
	build := pipelineJob(t, pipeline, "build_binaries")
	if _, ok := build["needs"]; ok {
		t.Fatalf("jobs.build_binaries must not have needs, got %v", build["needs"])
	}
	verify := pipelineJob(t, pipeline, "verify")
	for _, want := range []string{"build_binaries", "fast_tests", "quality_checks"} {
		if !needsContains(verify["needs"], want) {
			t.Errorf("jobs.verify.needs must contain %q, got %v", want, verify["needs"])
		}
	}
}

func pipelineSteps(t testing.TB, job map[string]any) []map[string]any {
	t.Helper()
	raw, ok := job["steps"].([]any)
	if !ok {
		t.Fatal("job has no steps list")
	}
	steps := make([]map[string]any, len(raw))
	for i, item := range raw {
		step, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("step %d is not a mapping", i)
		}
		steps[i] = step
	}
	return steps
}

func stepIndexByID(t testing.TB, steps []map[string]any, id string) int {
	t.Helper()
	for i, step := range steps {
		if step["id"] == id {
			return i
		}
	}
	t.Fatalf("no step with id %q", id)
	return -1
}

func stepWith(t testing.TB, step map[string]any, id string) map[string]any {
	t.Helper()
	with, ok := step["with"].(map[string]any)
	if !ok {
		t.Fatalf("step %q has no with mapping", id)
	}
	return with
}

func stepRunIndex(t testing.TB, steps []map[string]any, command string) int {
	t.Helper()
	for i, step := range steps {
		if run, ok := step["run"].(string); ok && strings.Contains(run, command) {
			return i
		}
	}
	t.Fatalf("no step runs %q", command)
	return -1
}

// The race build is the slow part of a cold unit run, and setup-go's cache key
// only sees go.sum, so a race build written once is never refreshed. Restore
// the per-commit entry each master run saves, and save only from master so
// pull requests do not crowd the repository cache quota.
func TestFastTestsRestoresTheRaceBuildCache(t *testing.T) {
	const (
		key        = "go-race-${{ runner.os }}-${{ steps.setup-go.outputs.go-version }}-${{ hashFiles('go.sum') }}-${{ github.sha }}"
		restoreKey = "go-race-${{ runner.os }}-${{ steps.setup-go.outputs.go-version }}-${{ hashFiles('go.sum') }}-"
		saveIf     = "github.ref == 'refs/heads/master' && github.event_name != 'pull_request'"
	)
	pipeline := loadCIPipeline(t)
	steps := pipelineSteps(t, pipelineJob(t, pipeline, "fast_tests"))
	testIdx := stepRunIndex(t, steps, "make test-unit test-frontend")
	paths := []string{"~/.cache/go-build", "~/go/pkg/mod"}

	setupGo := steps[stepIndexByID(t, steps, "setup-go")]
	if got := setupGo["uses"]; got != "actions/setup-go@v7" {
		t.Errorf("step setup-go uses %v, want actions/setup-go@v7", got)
	}
	setupGoWith := stepWith(t, setupGo, "setup-go")
	if cache, ok := setupGoWith["cache"].(bool); !ok || cache {
		t.Errorf("step setup-go must set cache: false, got %v", setupGoWith["cache"])
	}

	restoreIdx := stepIndexByID(t, steps, "race-cache-restore")
	restore := steps[restoreIdx]
	restoreWith := stepWith(t, restore, "race-cache-restore")
	if got := restore["uses"]; got != "actions/cache/restore@v6" {
		t.Errorf("step race-cache-restore uses %v, want actions/cache/restore@v6", got)
	}
	if restoreIdx >= testIdx {
		t.Errorf("step race-cache-restore (%d) must come before the unit test step (%d)", restoreIdx, testIdx)
	}
	restorePath, _ := restoreWith["path"].(string)
	for _, want := range paths {
		if !strings.Contains(restorePath, want) {
			t.Errorf("step race-cache-restore path must contain %q, got %q", want, restorePath)
		}
	}
	if got := restoreWith["key"]; got != key {
		t.Errorf("step race-cache-restore key = %v, want %q", got, key)
	}
	if got := restoreWith["restore-keys"]; got != restoreKey {
		t.Errorf("step race-cache-restore restore-keys = %v, want %q", got, restoreKey)
	}

	saveIdx := stepIndexByID(t, steps, "race-cache-save")
	save := steps[saveIdx]
	saveWith := stepWith(t, save, "race-cache-save")
	if got := save["uses"]; got != "actions/cache/save@v6" {
		t.Errorf("step race-cache-save uses %v, want actions/cache/save@v6", got)
	}
	if saveIdx <= testIdx {
		t.Errorf("step race-cache-save (%d) must come after the unit test step (%d)", saveIdx, testIdx)
	}
	savePath, _ := saveWith["path"].(string)
	for _, want := range paths {
		if !strings.Contains(savePath, want) {
			t.Errorf("step race-cache-save path must contain %q, got %q", want, savePath)
		}
	}
	if got := saveWith["key"]; got != key {
		t.Errorf("step race-cache-save key = %v, want %q", got, key)
	}
	if got := save["if"]; got != saveIf {
		t.Errorf("step race-cache-save if = %v, want %q", got, saveIf)
	}
}

// The bindings embed the Go doc comments, so a comment-only edit in
// internal/desktop makes them stale. Release Snapshot only runs when
// GOVARD_CI_FULL is on, which is how stale bindings reached master once.
func TestBuildBinariesChecksTheDesktopBindingsOnEveryRun(t *testing.T) {
	pipeline := loadCIPipeline(t)
	build := pipelineJob(t, pipeline, "build_binaries")
	if _, gated := build["if"]; gated {
		t.Fatalf("jobs.build_binaries must run on every pull request, got if: %v", build["if"])
	}
	steps := pipelineSteps(t, build)
	check := stepRunIndex(t, steps, "make bindings-check")
	if env, _ := steps[check]["env"].(map[string]any); env["CGO_ENABLED"] != "0" {
		t.Errorf("the bindings-check step must set CGO_ENABLED=0 (the runner has no GTK headers), got env %v", steps[check]["env"])
	}
	node := -1
	for i, step := range steps {
		if uses, _ := step["uses"].(string); strings.HasPrefix(uses, "actions/setup-node@") {
			node = i
		}
	}
	if node < 0 || node > check {
		t.Errorf("build_binaries must set up Node before make bindings-check (setup-node at %d, check at %d)", node, check)
	}
}
