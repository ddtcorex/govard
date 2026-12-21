package desktop_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"govard/internal/desktop"

	"gopkg.in/yaml.v3"
	"govard/internal/testutil"
)

type releaseNFPMConfig struct {
	NFPMS []releaseNFPM `yaml:"nfpms"`
}

type releaseNFPM struct {
	ID               string   `yaml:"id"`
	PackageName      string   `yaml:"package_name"`
	IDs              []string `yaml:"ids"`
	FileNameTemplate string   `yaml:"file_name_template"`
	Dependencies     []string `yaml:"dependencies"`
	Contents         []struct {
		Source      string `yaml:"src"`
		Destination string `yaml:"dst"`
	} `yaml:"contents"`
}

func TestLinuxPackageLayout(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(testutil.RepoRoot(), ".goreleaser.yml"))
	if err != nil {
		t.Fatalf("read GoReleaser config: %v", err)
	}

	var config releaseNFPMConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		t.Fatalf("parse GoReleaser config: %v", err)
	}

	cli := findReleaseNFPM(t, config.NFPMS, "govard-cli")
	if cli.PackageName != "govard" {
		t.Errorf("CLI package name = %q, want govard", cli.PackageName)
	}
	if !slices.Equal(cli.IDs, []string{"govard"}) {
		t.Errorf("CLI build IDs = %v, want [govard]", cli.IDs)
	}
	if !strings.HasPrefix(cli.FileNameTemplate, "{{ .ProjectName }}_") {
		t.Errorf("CLI file name template = %q, want govard artifact prefix", cli.FileNameTemplate)
	}
	if slices.Contains(cli.Dependencies, "libwebkitgtk-6.0-4") {
		t.Errorf("CLI dependencies unexpectedly include WebKitGTK: %v", cli.Dependencies)
	}
	// The CLI package carries shell completions only — no Desktop assets.
	completionContents := [][2]string{
		{"./completion/govard.bash", "/etc/bash_completion.d/govard"},
		{"./completion/govard.fish", "/usr/share/fish/vendor_completions.d/govard.fish"},
		{"./completion/govard.zsh", "/usr/local/share/zsh/site-functions/_govard"},
	}
	if len(cli.Contents) != len(completionContents) {
		t.Errorf("CLI package contents = %v, want exactly the shell completion files", cli.Contents)
	}
	for _, want := range completionContents {
		if !releaseNFPMHasContent(cli, want[0], want[1]) {
			t.Errorf("CLI package is missing completion file %q -> %q", want[0], want[1])
		}
	}
	for _, content := range cli.Contents {
		if strings.HasPrefix(content.Source, "./packaging/") {
			t.Errorf("CLI package unexpectedly contains Desktop asset: %v", content)
		}
	}

	desktopPkg := findReleaseNFPM(t, config.NFPMS, "govard-desktop")
	if desktopPkg.PackageName != "govard-desktop" {
		t.Errorf("Desktop package name = %q, want govard-desktop", desktopPkg.PackageName)
	}
	if !slices.Equal(desktopPkg.IDs, []string{"govard-desktop"}) {
		t.Errorf("Desktop build IDs = %v, want [govard-desktop]", desktopPkg.IDs)
	}
	if !strings.HasPrefix(desktopPkg.FileNameTemplate, "govard-desktop_") {
		t.Errorf("Desktop file name template = %q, want govard-desktop artifact prefix", desktopPkg.FileNameTemplate)
	}
	for _, dependency := range []string{"govard", "libwebkitgtk-6.0-4", "libgtk-4-1", "libnss3-tools"} {
		if !slices.Contains(desktopPkg.Dependencies, dependency) {
			t.Errorf("Desktop dependencies = %v, want %q", desktopPkg.Dependencies, dependency)
		}
	}
	// The launcher name is the application id plus ".desktop", because that is
	// the id GNOME Shell looks up for a Wayland window (see
	// internal/desktop/linux_desktop_entry_test.go); derive both ends from the constant so
	// the two cannot drift apart again.
	launcher := desktop.DesktopApplicationID + ".desktop"
	if !releaseNFPMHasContent(desktopPkg, "./packaging/linux/"+launcher, "/usr/share/applications/"+launcher) {
		t.Errorf("Desktop package is missing the application launcher %q", launcher)
	}
	if !releaseNFPMHasContent(desktopPkg, "./packaging/icons/govard.svg", "/usr/share/icons/hicolor/scalable/apps/govard.svg") {
		t.Error("Desktop package is missing the scalable application icon")
	}
}

func findReleaseNFPM(t *testing.T, packages []releaseNFPM, id string) releaseNFPM {
	t.Helper()
	for _, pkg := range packages {
		if pkg.ID == id {
			return pkg
		}
	}
	t.Fatalf("GoReleaser package %q not found", id)
	return releaseNFPM{}
}

func releaseNFPMHasContent(pkg releaseNFPM, source, destination string) bool {
	for _, content := range pkg.Contents {
		if content.Source == source && content.Destination == destination {
			return true
		}
	}
	return false
}
