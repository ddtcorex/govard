package clitests

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"govard/internal/testutil"
)

// frozenMagento2PHPImages are profile PHP versions whose php-magento2 image is
// published but can no longer be rebuilt, so the bake file must not list them
// (a failing target aborts the whole `make push`). 7.1: n98/magerun2 installs
// through Composer 1, whose Packagist metadata was shut down in September
// 2025, and Composer 2 needs PHP 7.2; the published tag stays as it is.
var frozenMagento2PHPImages = map[string]bool{"7.1": true}

func TestEveryMagento2ProfilePHPVersionHasABuiltImage(t *testing.T) {
	profilesJSON := testutil.ReadRepoFile(t, "internal/frameworks/magento2/profiles.json")
	var profiles struct {
		Versions []struct {
			Patches []struct {
				PHPVersion string `json:"php_version"`
			} `json:"patches"`
		} `json:"versions"`
	}
	if err := json.Unmarshal([]byte(profilesJSON), &profiles); err != nil {
		t.Fatalf("parse magento2 profiles.json: %v", err)
	}

	var profileVersions []string
	seen := map[string]bool{}
	for _, v := range profiles.Versions {
		for _, p := range v.Patches {
			if p.PHPVersion == "" || seen[p.PHPVersion] {
				continue
			}
			seen[p.PHPVersion] = true
			profileVersions = append(profileVersions, p.PHPVersion)
		}
	}
	if len(profileVersions) == 0 {
		t.Fatal("expected at least one php_version in magento2 profiles.json")
	}

	bake := testutil.ReadRepoFile(t, "docker/docker-bake.hcl")
	for _, target := range []string{"php-magento2", "php-magento2-debug"} {
		block := phpImageTargetBlock(t, bake, target)
		built := phpImageTargetMatrix(t, block)
		for _, version := range profileVersions {
			if frozenMagento2PHPImages[version] {
				if built[version] {
					t.Errorf("target %s builds frozen php_version %q; it cannot be rebuilt, drop it from the matrix", target, version)
				}
				continue
			}
			if !built[version] {
				t.Errorf("target %s has no image for profile php_version %q (matrix: %v)", target, version, sortedKeys(built))
			}
		}
	}
}

func TestMagento2LegacyImageIsBuiltOnThePinnedBase(t *testing.T) {
	bake := testutil.ReadRepoFile(t, "docker/docker-bake.hcl")

	baseBlock := phpImageTargetBlock(t, bake, "php-magento2-base")
	if got := phpImageSortedT(t, phpImageTargetMatrix(t, baseBlock)); strings.Join(got, ",") != "8.1,8.2,8.3" {
		t.Fatalf("php-magento2-base matrix = %v, want [8.1 8.2 8.3]", got)
	}

	legacyBlock := phpImageTargetBlock(t, bake, "php-magento2-legacy")
	if got := phpImageSortedT(t, phpImageTargetMatrix(t, legacyBlock)); strings.Join(got, ",") != "8.3" {
		t.Fatalf("php-magento2-legacy matrix = %v, want [8.3]", got)
	}
	if got, want := phpImageTargetTag(t, legacyBlock, "8.3"), "${DOCKER_ORG}php-magento2:8.3-legacy"; got != want {
		t.Fatalf("php-magento2-legacy tag = %q, want %q", got, want)
	}
	if got, want := phpImageArgFor(t, legacyBlock, "BASE_IMAGE", "8.3"), "${DOCKER_ORG}php-magento2-base:8.3"; got != want {
		t.Fatalf("php-magento2-legacy BASE_IMAGE = %q, want %q", got, want)
	}
	if !strings.Contains(legacyBlock, `"${DOCKER_ORG}php-magento2-base:${version}" = "target:php-magento2-base-${replace(version, ".", "-")}"`) {
		t.Fatalf("php-magento2-legacy must map its pinned base to the local php-magento2-base bake target:\n%s", legacyBlock)
	}

	legacyDebugBlock := phpImageTargetBlock(t, bake, "php-magento2-legacy-debug")
	if got := phpImageSortedT(t, phpImageTargetMatrix(t, legacyDebugBlock)); strings.Join(got, ",") != "8.3" {
		t.Fatalf("php-magento2-legacy-debug matrix = %v, want [8.3]", got)
	}
	if got, want := phpImageTargetTag(t, legacyDebugBlock, "8.3"), "${DOCKER_ORG}php-magento2:8.3-legacy-debug"; got != want {
		t.Fatalf("php-magento2-legacy-debug tag = %q, want %q", got, want)
	}
	if got, want := phpImageArgFor(t, legacyDebugBlock, "BASE_IMAGE", "8.3"), "${DOCKER_ORG}php-magento2:8.3-legacy"; got != want {
		t.Fatalf("php-magento2-legacy-debug BASE_IMAGE = %q, want %q", got, want)
	}

	magento2Block := phpImageTargetBlock(t, bake, "php-magento2")
	for _, version := range []string{"8.4", "8.3"} {
		if got, want := phpImageArgFor(t, magento2Block, "BASE_IMAGE", version), "${DOCKER_ORG}php:"+version; got != want {
			t.Errorf("php-magento2 BASE_IMAGE for %s = %q, want %q", version, got, want)
		}
	}

	group := phpImageBakeGroup(t, bake, "default")
	for _, target := range []string{"php-magento2-legacy", "php-magento2-legacy-debug"} {
		if !group[target] {
			t.Errorf("bake group default does not include %s", target)
		}
	}
}

func phpImageTargetBlock(t *testing.T, bake, target string) string {
	t.Helper()
	re := regexp.MustCompile(`(?m)^target\s+"` + regexp.QuoteMeta(target) + `"\s*\{`)
	loc := re.FindStringIndex(bake)
	if loc == nil {
		t.Fatalf("docker-bake.hcl has no target %q", target)
	}
	start := loc[1] - 1
	depth := 0
	inString := false
	for i := start; i < len(bake); i++ {
		c := bake[i]
		if c == '"' && (i == 0 || bake[i-1] != '\\') {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		switch c {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return bake[start : i+1]
			}
		}
	}
	t.Fatalf("unterminated target block %q", target)
	return ""
}

func phpImageTargetMatrix(t *testing.T, block string) map[string]bool {
	t.Helper()
	re := regexp.MustCompile(`(?s)matrix\s*=\s*\{.*?version\s*=\s*\[(.*?)\]`)
	m := re.FindStringSubmatch(block)
	if m == nil {
		t.Fatalf("target block has no matrix version list:\n%s", block)
	}
	out := map[string]bool{}
	for _, q := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(m[1], -1) {
		out[q[1]] = true
	}
	if len(out) == 0 {
		t.Fatalf("matrix version list is empty:\n%s", block)
	}
	return out
}

func phpImageSortedT(t *testing.T, set map[string]bool) []string {
	t.Helper()
	var out []string
	for v := range set {
		out = append(out, v)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func sortedKeys(set map[string]bool) []string {
	var out []string
	for v := range set {
		out = append(out, v)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func phpImageTargetTag(t *testing.T, block, version string) string {
	t.Helper()
	re := regexp.MustCompile(`(?m)^\s*tags\s*=\s*\[([^\]]*)\]`)
	m := re.FindStringSubmatch(block)
	if m == nil {
		t.Fatalf("target block has no tags:\n%s", block)
	}
	quoted := regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(m[1], -1)
	if len(quoted) == 0 {
		t.Fatalf("target block has no tag string:\n%s", block)
	}
	return phpImageExpand(quoted[0][1], version)
}

func phpImageArgFor(t *testing.T, block, key, version string) string {
	t.Helper()
	expr := phpImageArgExpr(t, block, key)
	return phpImageEvalExpr(t, expr, version)
}

func phpImageArgExpr(t *testing.T, block, key string) string {
	t.Helper()
	re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(key) + `\s*=\s*(.*)$`)
	loc := re.FindStringSubmatchIndex(block)
	if loc == nil {
		t.Fatalf("target block has no arg %q:\n%s", key, block)
	}
	start := loc[2]
	end := loc[3]
	expr := block[start:end]
	if !strings.HasPrefix(strings.TrimSpace(expr), "(") {
		return strings.TrimSpace(expr)
	}
	// Extend line by line until the opening parenthesis closes.
	for phpImageParenDepth(expr) > 0 && end < len(block) {
		nl := strings.IndexByte(block[end:], '\n')
		if nl < 0 {
			end = len(block)
		} else {
			end += nl + 1
		}
		if end > len(block) {
			end = len(block)
		}
		expr = block[start:end]
	}
	return strings.TrimSpace(expr)
}

func phpImageParenDepth(s string) int {
	depth := 0
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' && (i == 0 || s[i-1] != '\\') {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		}
	}
	return depth
}

func phpImageEvalExpr(t *testing.T, expr, version string) string {
	t.Helper()
	expr = strings.TrimSpace(expr)
	for strings.HasPrefix(expr, "(") && strings.HasSuffix(expr, ")") && phpImageParenDepth(expr) == 0 {
		expr = strings.TrimSpace(expr[1 : len(expr)-1])
	}
	q := phpImageFindTop(expr, '?')
	if q < 0 {
		return phpImageExpand(phpImageUnquote(t, expr), version)
	}
	cond := strings.TrimSpace(expr[:q])
	rest := expr[q+1:]
	c := phpImageFindTop(rest, ':')
	if c < 0 {
		t.Fatalf("malformed ternary %q", expr)
	}
	thenPart := strings.TrimSpace(rest[:c])
	elsePart := strings.TrimSpace(rest[c+1:])
	if phpImageEvalCond(t, cond, version) {
		return phpImageEvalExpr(t, thenPart, version)
	}
	return phpImageEvalExpr(t, elsePart, version)
}

func phpImageFindTop(s string, want byte) int {
	depth := 0
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' && (i == 0 || s[i-1] != '\\') {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		switch c {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case want:
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func phpImageEvalCond(t *testing.T, cond, version string) bool {
	t.Helper()
	for _, part := range strings.Split(cond, "||") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "version == ") {
			quoted := phpImageUnquote(t, strings.TrimPrefix(part, "version == "))
			if quoted == version {
				return true
			}
			continue
		}
		if strings.HasPrefix(part, "version != ") {
			quoted := phpImageUnquote(t, strings.TrimPrefix(part, "version != "))
			if quoted != version {
				return true
			}
			continue
		}
		t.Fatalf("unsupported ternary condition %q", part)
	}
	return false
}

func phpImageUnquote(t *testing.T, s string) string {
	t.Helper()
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		t.Fatalf("expected quoted string, got %q", s)
	}
	return s[1 : len(s)-1]
}

func phpImageExpand(s, version string) string {
	return strings.ReplaceAll(s, "${version}", version)
}

func phpImageBakeGroup(t *testing.T, bake, group string) map[string]bool {
	t.Helper()
	re := regexp.MustCompile(`(?s)group\s+"` + regexp.QuoteMeta(group) + `"\s*\{.*?targets\s*=\s*\[(.*?)\]`)
	m := re.FindStringSubmatch(bake)
	if m == nil {
		t.Fatalf("docker-bake.hcl has no group %q", group)
	}
	out := map[string]bool{}
	for _, q := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(m[1], -1) {
		out[q[1]] = true
	}
	return out
}

// A profile that names a PHP version without a php image leaves the project
// unable to start: 8.0 was never built, yet three profiles pointed at it.
func TestEveryFrameworkProfilePHPVersionHasABuiltImage(t *testing.T) {
	var profiles struct {
		Frameworks map[string][]struct {
			Major      int    `json:"major"`
			PHPVersion string `json:"php_version"`
		} `json:"frameworks"`
	}
	if err := json.Unmarshal([]byte(testutil.ReadRepoFile(t, "internal/engine/profiles.json")), &profiles); err != nil {
		t.Fatalf("parse profiles.json: %v", err)
	}
	if len(profiles.Frameworks) == 0 {
		t.Fatal("expected at least one framework in profiles.json")
	}

	bake := testutil.ReadRepoFile(t, "docker/docker-bake.hcl")
	for _, target := range []string{"php", "php-debug"} {
		built := phpImageTargetMatrix(t, phpImageTargetBlock(t, bake, target))
		for framework, rules := range profiles.Frameworks {
			for _, rule := range rules {
				if !built[rule.PHPVersion] {
					t.Errorf("target %s has no image for %s %d php_version %q (matrix: %v)", target, framework, rule.Major, rule.PHPVersion, sortedKeys(built))
				}
			}
		}
	}
}
