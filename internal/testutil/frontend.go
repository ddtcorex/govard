package testutil

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func WriteFrontendSyncTheme(t testing.TB, root, vendor, theme, packageLock string) {
	t.Helper()
	WriteFrontendSyncThemeAt(t, root, "app/design/frontend/"+vendor+"/"+theme, packageLock)
}

func WriteFrontendSyncThemeAt(t testing.TB, root, relThemeDir, packageLock string) {
	t.Helper()
	tailwindDir := filepath.Join(root, filepath.FromSlash(relThemeDir), "web", "tailwind")
	if err := os.MkdirAll(tailwindDir, 0o755); err != nil {
		t.Fatalf("create Tailwind directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tailwindDir, "package.json"), []byte(`{"scripts":{"watch":"tailwindcss --watch","browser-sync":"browser-sync start --config browser-sync.config.js"}}`), 0o644); err != nil {
		t.Fatalf("write package.json: %v", err)
	}
	lockContent := []byte(packageLock)
	if !json.Valid(lockContent) {
		lockContent = []byte(fmt.Sprintf(`{"lockfileVersion":3,"fixture":%q}`, packageLock))
	}
	if err := os.WriteFile(filepath.Join(tailwindDir, "package-lock.json"), lockContent, 0o644); err != nil {
		t.Fatalf("write package-lock.json: %v", err)
	}
}

func WriteFrontendSyncThemeWithoutBrowserSync(t testing.TB, root, vendor, theme, packageLock string) {
	t.Helper()
	WriteFrontendSyncTheme(t, root, vendor, theme, packageLock)
	packagePath := filepath.Join(root, "app", "design", "frontend", vendor, theme, "web", "tailwind", "package.json")
	if err := os.WriteFile(packagePath, []byte(`{"scripts":{"watch":"tailwindcss --watch"}}`), 0o644); err != nil {
		t.Fatalf("write package.json without BrowserSync: %v", err)
	}
}

func WriteFrontendSyncLumaRoot(t testing.TB, root string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "Gruntfile.js"), []byte("module.exports = function (grunt) {};\n"), 0o644); err != nil {
		t.Fatalf("write Luma Gruntfile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"scripts":{"watch":"grunt watch"},"devDependencies":{"grunt":"1.6.1"}}`), 0o644); err != nil {
		t.Fatalf("write Luma package manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "package-lock.json"), []byte(`{"lockfileVersion":3,"packages":{}}`), 0o644); err != nil {
		t.Fatalf("write Luma package lock: %v", err)
	}
}
