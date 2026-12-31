package engine_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/engine"
)

// deleteProjectWithoutDirectory deletes a registered project whose directory is
// gone, against a fake proxy and hosts file. It returns the output, the hosts
// file and the configs written to the proxy, one per line.
func deleteProjectWithoutDirectory(t *testing.T, others ...engine.ProjectRegistryEntry) (output, hosts, posts string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("GOVARD_HOME_DIR", home)
	t.Setenv("GOVARD_PROJECT_REGISTRY_PATH", filepath.Join(home, "projects.json"))

	shim := t.TempDir()
	postLog := filepath.Join(shim, "posts.log")
	script := `#!/bin/sh
case "$*" in
  *"-X POST"*) cat >> "` + postLog + `"; echo >> "` + postLog + `"; printf 200 ;;
  *curl*) printf 'HTTP/1.1 200 OK\r\nEtag: e\r\n\r\n{"apps":{"http":{"servers":{"srv0":{"routes":[{"match":[{"host":["gone.test"]}]},{"match":[{"host":["b.gone.test"]}]}]}}}}}' ;;
  inspect*) echo true ;;
esac
`
	if err := os.WriteFile(filepath.Join(shim, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))

	hostsPath := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(hostsPath, []byte("127.0.0.1 gone.test b.gone.test keep.test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.SetHostsFilePathForTest(hostsPath))

	root := filepath.Join(t.TempDir(), "gone")
	entry := engine.ProjectRegistryEntry{Path: root, ProjectName: "gone", Domain: "gone.test", ExtraDomains: []string{"b.gone.test"}}
	for _, e := range append([]engine.ProjectRegistryEntry{entry}, others...) {
		if err := engine.UpsertProjectRegistryEntry(e); err != nil {
			t.Fatal(err)
		}
	}

	out := &bytes.Buffer{}
	if err := engine.DeleteProject(context.Background(), root, out, out); err != nil {
		t.Fatalf("delete: %v\n%s", err, out)
	}
	hostsData, err := os.ReadFile(hostsPath)
	if err != nil {
		t.Fatal(err)
	}
	postData, _ := os.ReadFile(postLog)
	return out.String(), string(hostsData), string(postData)
}

func TestDeleteProjectWithoutDirectoryRemovesStoredDomains(t *testing.T) {
	output, hosts, posts := deleteProjectWithoutDirectory(t)
	if strings.Contains(output, "chdir") {
		t.Fatalf("output blames the missing directory:\n%s", output)
	}
	if hosts != "127.0.0.1 keep.test\n" {
		t.Fatalf("hosts = %q", hosts)
	}
	lines := strings.Split(strings.TrimSpace(posts), "\n")
	if len(lines) != 2 || strings.Contains(lines[0], `"gone.test"`) || strings.Contains(lines[1], `"b.gone.test"`) {
		t.Fatalf("both routes must be unregistered, proxy writes:\n%s", posts)
	}
}

func TestDeleteProjectKeepsADomainAnotherProjectUses(t *testing.T) {
	_, hosts, posts := deleteProjectWithoutDirectory(t, engine.ProjectRegistryEntry{
		Path: t.TempDir(), ProjectName: "other", Domain: "other.test", ExtraDomains: []string{"b.gone.test"},
	})
	if hosts != "127.0.0.1 b.gone.test keep.test\n" {
		t.Fatalf("hosts = %q", hosts)
	}
	if n := strings.Count(strings.TrimSpace(posts), "\n") + 1; n != 1 || strings.Contains(posts, `"gone.test"`) {
		t.Fatalf("only gone.test may be unregistered, proxy writes:\n%s", posts)
	}
}
