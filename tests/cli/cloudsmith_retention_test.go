package clitests

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"govard/internal/testutil"
)

// fakeCloudsmith answers the SDK calls the script makes from $VERSIONS and
// records each delete in $DELETED.
const fakeCloudsmith = `import os
from types import SimpleNamespace as NS

class Configuration:
    def __init__(self): self.api_key = {}

def ApiClient(config): return config

class PackagesApi:
    def __init__(self, client): pass
    def packages_list(self, owner, repo, page_size):
        return [NS(name="govard", version=v, slug_perm=v) for v in os.environ["VERSIONS"].split() for _ in range(2)]
    def packages_delete(self, owner, repo, slug):
        open(os.environ["DELETED"], "a").write(slug + "\n")
`

func runRetention(t *testing.T, live string, versions ...string) []string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cloudsmith_api.py"), []byte(fakeCloudsmith), 0o600); err != nil {
		t.Fatal(err)
	}
	deleted := filepath.Join(dir, "deleted")
	command := exec.Command("python3", "-B", filepath.Join("..", "..", "scripts", "cloudsmith-retention.py"))
	command.Env = append(os.Environ(), "PYTHONPATH="+dir, "DELETED="+deleted, "VERSIONS="+strings.Join(versions, " "),
		"OWNER=o", "REPOS=r", "CLOUDSMITH_API_KEY=k", "KEEP_LAST=5", "LIVE="+live)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	data, _ := os.ReadFile(deleted)
	return slices.Compact(strings.Fields(string(data)))
}

func TestCloudsmithRetentionKeepsNewestStable(t *testing.T) {
	for format, versions := range map[string][]string{
		"deb": {"1.83.0", "1.84.0~beta.3", "1.84.0", "1.85.0~beta.1", "1.85.0~beta.2", "1.85.0~beta.3", "1.85.0~beta.4", "1.85.0~beta.5", "1.85.0~beta.10"},
		"rpm": {"1.83.0-1", "1.84.0~beta.3-1", "1.84.0-1", "1.85.0~beta.1-1", "1.85.0~beta.2-1", "1.85.0~beta.3-1", "1.85.0~beta.4-1", "1.85.0~beta.5-1", "1.85.0~beta.10-1"},
		"apk": {"1.83.0", "1.84.0_beta.3", "1.84.0", "1.85.0_beta.1", "1.85.0_beta.2", "1.85.0_beta.3", "1.85.0_beta.4", "1.85.0_beta.5", "1.85.0_beta.10"},
	} {
		want := []string{versions[0], versions[1], versions[3]}
		if got := runRetention(t, "true", versions...); !slices.Equal(got, want) {
			t.Errorf("%s: deleted %v, want %v", format, got, want)
		}
		if got := runRetention(t, "false", versions...); len(got) != 0 {
			t.Errorf("%s: a dry run deleted %v", format, got)
		}
	}
}

func TestCloudsmithRetentionAddsNothingWhenStableIsRecent(t *testing.T) {
	got := runRetention(t, "true", "1.80.0", "1.81.0", "1.82.0", "1.83.0", "1.84.0", "1.85.0", "1.86.0~beta.1")
	if want := []string{"1.80.0", "1.81.0"}; !slices.Equal(got, want) {
		t.Errorf("deleted %v, want %v", got, want)
	}
}

// A monthly prune alone let eight releases pile up to 99% of the storage quota.
func TestReleasePrunesCloudsmith(t *testing.T) {
	release := testutil.ReadRepoFile(t, ".github/workflows/release.yml")
	_, job, found := strings.Cut(release, "\n  cloudsmith-retention:\n")
	if !found {
		t.Fatal("release.yml does not run the Cloudsmith retention")
	}
	for _, want := range []string{"needs: release\n", "uses: ./.github/workflows/cloudsmith-retention.yml\n", "live: true\n", "CLOUDSMITH_API_KEY: ${{ secrets.CLOUDSMITH_API_KEY }}"} {
		if !strings.Contains(job, want) {
			t.Errorf("the retention job lacks %q", want)
		}
	}
}
