package testutil

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TempProject writes a temporary project tree from relative path to content.
func TempProject(t testing.TB, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	for rel, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("failed to create dir for %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("failed to write %s: %v", rel, err)
		}
	}
	return dir
}

// ComposerJSON builds a composer.json string with the given require map.
func ComposerJSON(t testing.TB, require map[string]string) string {
	t.Helper()
	payload := map[string]map[string]string{"require": require}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("failed to build composer.json: %v", err)
	}
	return string(data)
}

// PackageJSON builds a package.json string with the given dependencies map.
func PackageJSON(t testing.TB, deps map[string]string) string {
	t.Helper()
	payload := map[string]map[string]string{"dependencies": deps}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("failed to build package.json: %v", err)
	}
	return string(data)
}

// ExtractStageHostDir extracts the staged host directory from a command string.
func ExtractStageHostDir(t testing.TB, command string) string {
	t.Helper()
	match := regexp.MustCompile(`GOVARD_STAGE_HOST_DIR='([^']+)'`).FindStringSubmatch(command)
	if len(match) != 2 {
		t.Fatalf("could not extract GOVARD_STAGE_HOST_DIR from command: %s", command)
	}
	return match[1]
}
