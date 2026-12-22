package clitests

import (
	"fmt"
	"path/filepath"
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
// GOVARD_CI is full, which is how stale bindings reached master once.
func TestBuildBinariesChecksTheDesktopBindingsOnEveryRun(t *testing.T) {
	pipeline := loadCIPipeline(t)
	build := pipelineJob(t, pipeline, "build_binaries")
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

func loadWorkflowYAML(t testing.TB, name string) map[string]any {
	t.Helper()
	var workflow map[string]any
	if err := yaml.Unmarshal([]byte(testutil.ReadRepoFile(t, ".github/workflows/"+name)), &workflow); err != nil {
		t.Fatalf("decode .github/workflows/%s: %v", name, err)
	}
	return workflow
}

// TestGOVARDCIJobCondition pins one shared job condition on the four fast jobs
// and the docs build, and evaluates that condition for the variable and event
// cases the policy names.
func TestGOVARDCIJobCondition(t *testing.T) {
	pipeline := loadCIPipeline(t)
	docs := loadWorkflowYAML(t, "docs-check.yml")
	jobs := []struct {
		name string
		job  map[string]any
	}{
		{"quality_checks", pipelineJob(t, pipeline, "quality_checks")},
		{"fast_tests", pipelineJob(t, pipeline, "fast_tests")},
		{"build_binaries", pipelineJob(t, pipeline, "build_binaries")},
		{"core_sans_docker", pipelineJob(t, pipeline, "core_sans_docker")},
		{"docs-check build", pipelineJob(t, docs, "build")},
	}
	var condition string
	for i, entry := range jobs {
		raw, ok := entry.job["if"].(string)
		if !ok || strings.TrimSpace(raw) == "" {
			t.Fatalf("jobs.%s has no job-level if condition", entry.name)
		}
		if i == 0 {
			condition = raw
			continue
		}
		if raw != condition {
			t.Errorf("jobs.%s if = %q, want the same condition as quality_checks %q", entry.name, raw, condition)
		}
	}
	for _, want := range []string{"!= 'off'", "pull_request.head.repo.fork", "dependabot[bot]"} {
		if !strings.Contains(condition, want) {
			t.Errorf("job condition must hold %q, got %q", want, condition)
		}
	}
	cases := []struct {
		name  string
		ci    string
		event string
		fork  bool
		login string
		want  bool
	}{
		{"off+PR", "off", "pull_request", false, "someone", false},
		{"off+push", "off", "push", false, "", false},
		{"off+fork", "off", "pull_request", true, "someone", true},
		{"off+Dependabot", "off", "pull_request", false, "dependabot[bot]", true},
		{"off+schedule", "off", "schedule", false, "", true},
		{"off+dispatch", "off", "workflow_dispatch", false, "", true},
		{"empty+PR", "", "pull_request", false, "someone", true},
		{"OFFF+PR", "OFFF", "pull_request", false, "someone", true},
		{"full+PR", "full", "pull_request", false, "someone", true},
	}
	for _, tc := range cases {
		got, err := evalActionIf(condition, map[string]any{
			"vars.GOVARD_CI":                           tc.ci,
			"github.event_name":                        tc.event,
			"github.event.pull_request.head.repo.fork": tc.fork,
			"github.event.pull_request.user.login":     tc.login,
		})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s: condition = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestIntegrationNightlyConditionUnchanged(t *testing.T) {
	pipeline := loadCIPipeline(t)
	job := pipelineJob(t, pipeline, "integration_tests")
	want := "${{ github.event_name == 'schedule' || github.event_name == 'workflow_dispatch' || vars.GOVARD_CI == 'full' }}"
	if got := job["if"]; got != want {
		t.Errorf("jobs.integration_tests if = %v, want %q", got, want)
	}
}

func TestGOVARD_CI_FULLAppearsInNoWorkflow(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(testutil.RepoRoot(), ".github", "workflows", "*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("list workflows: %v (%d files)", err, len(files))
	}
	for _, file := range files {
		rel, err := filepath.Rel(testutil.RepoRoot(), file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(testutil.ReadRepoFile(t, rel), "GOVARD_CI_FULL") {
			t.Errorf("%s still mentions GOVARD_CI_FULL", rel)
		}
	}
}

func TestVerifyWritesPausedSummaryWhenAllJobsSkipped(t *testing.T) {
	pipeline := loadCIPipeline(t)
	steps := pipelineSteps(t, pipelineJob(t, pipeline, "verify"))
	found := false
	for _, step := range steps {
		run, _ := step["run"].(string)
		if strings.Contains(run, "Checks paused: GOVARD_CI is off") && strings.Contains(run, "GITHUB_STEP_SUMMARY") {
			found = true
		}
	}
	if !found {
		t.Error("jobs.verify must write \"Checks paused: GOVARD_CI is off\" to GITHUB_STEP_SUMMARY when every job was skipped")
	}
}

// evalActionIf evaluates the small boolean subset used by the job condition:
// string/boolean literals, dotted names, !, ==, !=, &&, || and parentheses.
func evalActionIf(expr string, env map[string]any) (bool, error) {
	s := strings.TrimSpace(expr)
	s = strings.TrimPrefix(s, "${{")
	s = strings.TrimSuffix(s, "}}")
	tokens, err := tokenizeActionExpr(s)
	if err != nil {
		return false, err
	}
	p := &actionExprParser{tokens: tokens, env: env}
	v, err := p.parseOr()
	if err != nil {
		return false, err
	}
	if p.pos != len(p.tokens) {
		return false, fmt.Errorf("unexpected token %q", p.tokens[p.pos])
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("expression is not boolean: %v", v)
	}
	return b, nil
}

func tokenizeActionExpr(s string) ([]string, error) {
	var out []string
	for i := 0; i < len(s); {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' {
			i++
			continue
		}
		if strings.HasPrefix(s[i:], "&&") || strings.HasPrefix(s[i:], "||") || strings.HasPrefix(s[i:], "==") || strings.HasPrefix(s[i:], "!=") {
			out = append(out, s[i:i+2])
			i += 2
			continue
		}
		if c == '(' || c == ')' || c == '!' {
			out = append(out, string(c))
			i++
			continue
		}
		if c == '\'' {
			j := i + 1
			for j < len(s) && s[j] != '\'' {
				j++
			}
			if j >= len(s) {
				return nil, fmt.Errorf("unterminated string in %q", s)
			}
			out = append(out, s[i:j+1])
			i = j + 1
			continue
		}
		j := i
		for j < len(s) && (s[j] == '.' || s[j] == '_' || s[j] == '[' || s[j] == ']' || s[j] == '-' || (s[j] >= 'a' && s[j] <= 'z') || (s[j] >= 'A' && s[j] <= 'Z') || (s[j] >= '0' && s[j] <= '9')) {
			j++
		}
		if j == i {
			return nil, fmt.Errorf("unexpected character %q in %q", string(c), s)
		}
		out = append(out, s[i:j])
		i = j
	}
	return out, nil
}

type actionExprParser struct {
	tokens []string
	pos    int
	env    map[string]any
}

func (p *actionExprParser) next() string {
	if p.pos >= len(p.tokens) {
		return ""
	}
	t := p.tokens[p.pos]
	p.pos++
	return t
}

func (p *actionExprParser) parseOr() (any, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.pos < len(p.tokens) && p.tokens[p.pos] == "||" {
		p.next()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		lb, _ := left.(bool)
		rb, _ := right.(bool)
		left = lb || rb
	}
	return left, nil
}

func (p *actionExprParser) parseAnd() (any, error) {
	left, err := p.parseCmp()
	if err != nil {
		return nil, err
	}
	for p.pos < len(p.tokens) && p.tokens[p.pos] == "&&" {
		p.next()
		right, err := p.parseCmp()
		if err != nil {
			return nil, err
		}
		lb, _ := left.(bool)
		rb, _ := right.(bool)
		left = lb && rb
	}
	return left, nil
}

func (p *actionExprParser) parseCmp() (any, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	if p.pos < len(p.tokens) && (p.tokens[p.pos] == "==" || p.tokens[p.pos] == "!=") {
		op := p.next()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		eq := actionEqual(left, right)
		if op == "==" {
			return eq, nil
		}
		return !eq, nil
	}
	return left, nil
}

func (p *actionExprParser) parseUnary() (any, error) {
	if p.pos < len(p.tokens) && p.tokens[p.pos] == "!" {
		p.next()
		v, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		b, _ := v.(bool)
		return !b, nil
	}
	if p.pos < len(p.tokens) && p.tokens[p.pos] == "(" {
		p.next()
		v, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if p.next() != ")" {
			return nil, fmt.Errorf("missing closing parenthesis")
		}
		return v, nil
	}
	tok := p.next()
	if tok == "" {
		return nil, fmt.Errorf("unexpected end of expression")
	}
	if strings.HasPrefix(tok, "'") {
		return strings.Trim(tok, "'"), nil
	}
	if tok == "true" {
		return true, nil
	}
	if tok == "false" {
		return false, nil
	}
	if v, ok := p.env[tok]; ok {
		return v, nil
	}
	return "", nil
}

func actionEqual(a, b any) bool {
	switch left := a.(type) {
	case string:
		right, ok := b.(string)
		return ok && left == right
	case bool:
		right, ok := b.(bool)
		return ok && left == right
	default:
		return false
	}
}
