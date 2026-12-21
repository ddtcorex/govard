package clitests

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"govard/internal/testutil"
)

func TestRepositoryShipsNoRelabelOnlyImages(t *testing.T) {
	bake := testutil.ReadRepoFile(t, "docker/docker-bake.hcl")
	root := testutil.RepoRoot()

	for _, service := range []string{"mariadb", "mysql", "redis", "valkey", "rabbitmq", "varnish"} {
		dir := filepath.Join(root, "docker", service)
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("relabel-only image directory docker/%s still exists (stat err: %v)", service, err)
		}
		targetRe := regexp.MustCompile(`(?m)^target\s+"` + regexp.QuoteMeta(service) + `"\s*\{`)
		if targetRe.MatchString(bake) {
			t.Errorf("docker-bake.hcl still defines target %q", service)
		}
	}
}
