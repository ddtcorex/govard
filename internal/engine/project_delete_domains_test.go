package engine_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
  *curl*) printf 'HTTP/1.1 200 OK\r\nEtag: e\r\n\r\n{"apps":{"http":{"servers":{"srv0":{"routes":[{"match":[{"host":["gone.test"]}]},{"match":[{"host":["b.gone.test"]}]},{"match":[{"host":["store.gone.test"]}]}]},"srv_search":{"routes":[{"match":[{"host":["gone.test"]}]}]},"srv_rabbitmq":{"routes":[{"match":[{"host":["gone.test"]}]}]}}}}}' ;;
  inspect*) echo true ;;
esac
`
	if err := os.WriteFile(filepath.Join(shim, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))

	hostsPath := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(hostsPath, []byte("127.0.0.1 gone.test b.gone.test store.gone.test keep.test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.SetHostsFilePathForTest(hostsPath))

	root := filepath.Join(t.TempDir(), "gone")
	entry := engine.ProjectRegistryEntry{Path: root, ProjectName: "gone", Domain: "gone.test", ExtraDomains: []string{"b.gone.test"}, StoreDomains: []string{"store.gone.test"}}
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
	// One write per route: the three domains, and the search and RabbitMQ routes.
	if n := len(strings.Split(strings.TrimSpace(posts), "\n")); n != 5 {
		t.Fatalf("proxy written %d times, want 5:\n%s", n, posts)
	}
}

func TestDeleteProjectKeepsADomainAnotherProjectUses(t *testing.T) {
	output, hosts, posts := deleteProjectWithoutDirectory(t, engine.ProjectRegistryEntry{
		Path: t.TempDir(), ProjectName: "other", Domain: "other.test", ExtraDomains: []string{"b.gone.test"}, StoreDomains: []string{"store.gone.test"},
	})
	if hosts != "127.0.0.1 b.gone.test store.gone.test keep.test\n" {
		t.Fatalf("hosts = %q", hosts)
	}
	if n := len(strings.Split(strings.TrimSpace(posts), "\n")); n != 3 {
		t.Fatalf("only gone.test may be unregistered, proxy written %d times:\n%s", n, posts)
	}
	if !strings.Contains(output, "b.gone.test") {
		t.Fatalf("the kept domain is not named:\n%s", output)
	}
}

// A second entry with the same name is this project under another path.
func TestDeleteProjectIgnoresAnotherEntryOfTheSameProject(t *testing.T) {
	_, hosts, _ := deleteProjectWithoutDirectory(t, engine.ProjectRegistryEntry{
		Path: filepath.Join(t.TempDir(), "old"), ProjectName: "gone", Domain: "gone.test",
	})
	if hosts != "127.0.0.1 keep.test\n" {
		t.Fatalf("hosts = %q", hosts)
	}
}

// registerGoneProject registers a project without a directory, with script as
// the docker command.
func registerGoneProject(t *testing.T, script string) (root string) {
	t.Helper()
	home, shim := t.TempDir(), t.TempDir()
	t.Setenv("GOVARD_HOME_DIR", home)
	t.Setenv("GOVARD_PROJECT_REGISTRY_PATH", filepath.Join(home, "projects.json"))
	if err := os.WriteFile(filepath.Join(shim, "docker"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	root = filepath.Join(t.TempDir(), "gone")
	if err := engine.UpsertProjectRegistryEntry(engine.ProjectRegistryEntry{Path: root, ProjectName: "gone", Domain: "gone.test"}); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestDeleteProjectKeepsTheEntryWhenItCannotTellWhatIsLeft(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for name, tc := range map[string]struct {
		ctx    context.Context
		script string
	}{
		"interrupted":    {canceled, "exit 0\n"},
		"listing failed": {context.Background(), "[ \"$1 $2\" = 'volume ls' ] && exit 1\nexit 0\n"},
	} {
		t.Run(name, func(t *testing.T) {
			root := registerGoneProject(t, tc.script)
			t.Cleanup(engine.SetHostsFilePathForTest(filepath.Join(t.TempDir(), "none")))
			out := &bytes.Buffer{}
			if err := engine.DeleteProject(tc.ctx, root, out, out); err == nil {
				t.Fatalf("delete reported success:\n%s", out)
			}
			if _, ok := engine.GetProjectRegistryEntry(root); !ok {
				t.Fatal("the registry entry must stay so the delete can be retried")
			}
		})
	}
}

// Govard cannot write /etc/hosts as a normal user, and the user may have added
// the line by hand, as `govard try` suggests.
func TestDeleteProjectOnlyWarnsAboutAHostsFileItMayNotWrite(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes any file")
	}
	root := registerGoneProject(t, "exit 0\n")
	etc := t.TempDir()
	hosts := filepath.Join(etc, "hosts")
	if err := os.WriteFile(hosts, []byte("127.0.0.1 gone.test\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(etc, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(etc, 0o755) })
	t.Cleanup(engine.SetHostsFilePathForTest(hosts))
	out := &bytes.Buffer{}
	if err := engine.DeleteProject(context.Background(), root, out, out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "hosts entry for gone.test") {
		t.Fatalf("the hosts line that stays is not named:\n%s", out)
	}
}

// Compose resources are shared by name, so deleting the old path of a moved
// project would take the database of the one that lives on.
func TestDeleteProjectKeepsResourcesAnotherLiveEntryShares(t *testing.T) {
	log := filepath.Join(t.TempDir(), "docker.log")
	root := registerGoneProject(t, "echo \"$*\" >> '"+log+"'\n")
	moved := t.TempDir()
	if err := engine.UpsertProjectRegistryEntry(engine.ProjectRegistryEntry{Path: moved, ProjectName: "gone", Domain: "gone.test"}); err != nil {
		t.Fatal(err)
	}
	hosts := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(hosts, []byte("127.0.0.1 gone.test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.SetHostsFilePathForTest(hosts))
	oldCompose := engine.ComposeFilePathWithProfile(root, "gone", "")
	newCompose := engine.ComposeFilePathWithProfile(moved, "gone", "")
	for _, path := range []string{oldCompose, oldCompose + ".hash", newCompose} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := &bytes.Buffer{}
	if err := engine.DeleteProject(context.Background(), root, out, out); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{oldCompose: false, oldCompose + ".hash": false, newCompose: true} {
		if _, err := os.Stat(path); (err == nil) != want {
			t.Fatalf("%s exists = %v, want %v", path, err == nil, want)
		}
	}
	if calls, _ := os.ReadFile(log); len(calls) > 0 {
		t.Fatalf("docker was called:\n%s", calls)
	}
	if data, _ := os.ReadFile(hosts); string(data) != "127.0.0.1 gone.test\n" {
		t.Fatalf("hosts = %q", data)
	}
	if !strings.Contains(out.String(), moved) {
		t.Fatalf("the project that keeps the resources is not named:\n%s", out)
	}
	if _, ok := engine.GetProjectRegistryEntry(root); ok {
		t.Fatal("the old entry is still registered")
	}
	if _, ok := engine.GetProjectRegistryEntry(moved); !ok {
		t.Fatal("the moved project lost its entry")
	}
}

func TestDeleteProjectInterruptedWhileRemovingRoutesKeepsTheEntry(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "routes")
	root := registerGoneProject(t, "case \"$*\" in *curl*) touch '"+marker+"'; sleep 0.5; exit 1 ;; inspect*) echo true ;; esac\n")
	hosts := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(hosts, []byte("127.0.0.1 gone.test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.SetHostsFilePathForTest(hosts))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(marker); err == nil {
				cancel()
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	out := &bytes.Buffer{}
	if err := engine.DeleteProject(ctx, root, out, out); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
	if _, ok := engine.GetProjectRegistryEntry(root); !ok {
		t.Fatal("the registry entry must stay so the delete can be retried")
	}
}

func TestDeleteProjectWithAReservedNameSaysDockerWasNotTouched(t *testing.T) {
	root := registerGoneProject(t, "exit 0\n")
	if err := engine.UpsertProjectRegistryEntry(engine.ProjectRegistryEntry{Path: root, ProjectName: "warden"}); err != nil {
		t.Fatal(err)
	}
	out := &bytes.Buffer{}
	err := engine.DeleteProject(context.Background(), root, out, out)
	if err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("error = %v", err)
	}
	if _, ok := engine.GetProjectRegistryEntry(root); ok {
		t.Fatal("a retry cannot help, so the entry must go")
	}
}
