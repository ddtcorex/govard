package clitests

import (
	"testing"

	"gopkg.in/yaml.v3"

	"govard/internal/testutil"
)

// A step without this guard ships a beta to everyone who installed the stable
// version from that channel.
func assertReleaseStepIsStableOnly(t *testing.T, name string) {
	t.Helper()
	var workflow struct {
		Jobs map[string]struct {
			Steps []struct {
				Name string `yaml:"name"`
				If   string `yaml:"if"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(testutil.ReadRepoFile(t, ".github/workflows/release.yml")), &workflow); err != nil {
		t.Fatal(err)
	}
	for _, step := range workflow.Jobs["release"].Steps {
		if step.Name != name {
			continue
		}
		if want := "${{ !contains(github.ref_name, '-') }}"; step.If != want {
			t.Fatalf("step %q must run for stable tags only: if = %q, want %q", name, step.If, want)
		}
		return
	}
	t.Fatalf("release.yml has no step %q", name)
}

func TestReleasePublishesHomebrewForStableTagsOnly(t *testing.T) {
	assertReleaseStepIsStableOnly(t, "Publish Homebrew formula")
}

func TestReleasePublishesCloudsmithForStableTagsOnly(t *testing.T) {
	assertReleaseStepIsStableOnly(t, "Push packages to Cloudsmith")
}
