package clitests

import (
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
