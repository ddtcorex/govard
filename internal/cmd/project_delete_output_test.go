package cmd_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pterm/pterm"

	"govard/internal/cmd"
	"govard/internal/engine"
)

// Compose reports its progress on stderr, so the stream alone does not make a
// line an error.
func TestProjectDeleteLabelsComposeOutputByMeaning(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GOVARD_HOME_DIR", home)
	t.Setenv("GOVARD_PROJECT_REGISTRY_PATH", filepath.Join(home, "projects.json"))
	bin := t.TempDir()
	script := `#!/bin/sh
case "$*" in
*" down "*)
	echo ' Container labels-php-1  Stopping' >&2
	echo ' Volume labels_db-data  Removed' >&2
	echo ' Network labels_govard-net  Resource is still in use' >&2
	echo 'Error response from daemon: volume is in use' >&2
	exit 1 ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := engine.UpsertProjectRegistryEntry(engine.ProjectRegistryEntry{Path: t.TempDir(), ProjectName: "labels"}); err != nil {
		t.Fatal(err)
	}

	stderr := &bytes.Buffer{}
	c := cmd.RootCommandForTest()
	c.SetOut(io.Discard)
	c.SetErr(stderr)
	c.SetArgs([]string{"project", "delete", "labels", "-f"})
	if err := c.Execute(); err != nil {
		t.Fatal(err)
	}

	labels := map[string]string{}
	for _, line := range strings.Split(pterm.RemoveColorFromString(stderr.String()), "\n") {
		label, message, _ := strings.Cut(strings.TrimSpace(line), " ")
		labels[strings.TrimSpace(message)] = label
	}
	for message, want := range map[string]string{
		"Container labels-php-1  Stopping":                    "INFO",
		"Volume labels_db-data  Removed":                      "INFO",
		"docker compose -p labels down -v: exit status 1":     "WARNING",
		"Network labels_govard-net  Resource is still in use": "ERROR",
		"Error response from daemon: volume is in use":        "ERROR",
	} {
		if got := labels[message]; got != want {
			t.Errorf("%q: want label %q, got %q in:\n%s", message, want, got, stderr.String())
		}
	}
}
