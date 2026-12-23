package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"govard/internal/engine"
)

func TestMediaSyncWarnsWhenLaravelStillKeepsPublicMedia(t *testing.T) {
	root := t.TempDir()
	endpoints := ResolvedSyncEndpoints{
		Source:      SyncEndpoint{Name: "staging"},
		Destination: SyncEndpoint{Name: "local", IsLocal: true, RootPath: root},
	}
	media := SyncExecutionOptions{Media: "optimized"}
	config := engine.Config{Framework: "laravel"}

	if got := movedMediaWarning(config, endpoints, media); got != "" {
		t.Errorf("without public/media: %q", got)
	}
	if err := os.MkdirAll(filepath.Join(root, "public", "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := movedMediaWarning(config, endpoints, media)
	if !strings.Contains(got, "storage/app/public") || !strings.Contains(got, "media_path: public/media") {
		t.Errorf("warning = %q", got)
	}
	if got := movedMediaWarning(config, endpoints, SyncExecutionOptions{DB: true}); got != "" {
		t.Errorf("a database sync warned: %q", got)
	}
	config.MediaPath = "public/media"
	if got := movedMediaWarning(config, endpoints, media); got != "" {
		t.Errorf("with media_path set: %q", got)
	}
}

func TestCloneLeavesTheConfiguredMediaPathToTheMediaSync(t *testing.T) {
	got := bootstrapFrameworkCloneExcludes(engine.Config{Framework: "laravel", MediaPath: "public/media"})
	if !slices.Contains(got, "public/media") || slices.Contains(got, "storage/app/public") {
		t.Errorf("clone excludes = %q", got)
	}
}

func TestConfigGetAndSetMediaPath(t *testing.T) {
	var config engine.Config
	if _, err := setConfigValue(&config, "media_path", "public/media"); err != nil {
		t.Fatal(err)
	}
	if got, ok := getConfigValue(config, "media_path"); !ok || got != "public/media" {
		t.Errorf("media_path = %q, %v", got, ok)
	}
}

func TestMediaPullCreatesTheMissingParentDirectories(t *testing.T) {
	media := filepath.Join(t.TempDir(), "storage", "app", "public")
	endpoints := ResolvedSyncEndpoints{Destination: SyncEndpoint{IsLocal: true, MediaPath: media}}

	if err := createLocalMediaParent(endpoints, SyncExecutionOptions{DB: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(media)); err == nil {
		t.Error("a database sync created the media parent")
	}
	if err := createLocalMediaParent(endpoints, SyncExecutionOptions{Media: "optimized"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(media)); err != nil {
		t.Errorf("rsync cannot create %s: %v", media, err)
	}
}
