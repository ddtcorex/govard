package laravel_test

import (
	"os"
	"path/filepath"
	"testing"

	"govard/internal/engine"
)

func TestLaravelMediaIsThePublicStorageDisk(t *testing.T) {
	if got := engine.ResolveFrameworkLocalMediaSubpath("laravel"); got != "storage/app/public" {
		t.Errorf("local media = %q, want storage/app/public", got)
	}
	if got := engine.ResolveFrameworkRemoteMediaSubpath("laravel"); got != "storage/app/public" {
		t.Errorf("remote media = %q, want storage/app/public", got)
	}
	if got := engine.ResolveFrameworkLocalMediaSubpath("symfony"); got != "public/media" {
		t.Errorf("symfony local media = %q, want public/media", got)
	}
}

func TestLaravelSnapshotRestoreKeepsMediaWhereItWasTaken(t *testing.T) {
	config := engine.Config{ProjectName: "sample-project", Framework: "laravel"}

	t.Run("snapshot without a recorded path", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, ".govard/snapshots/old/metadata.yml", "name: old\nframework: laravel\nmedia: true\n")
		writeFile(t, root, ".govard/snapshots/old/media/a.txt", "old")
		writeFile(t, root, "storage/app/public/keep.txt", "keep")

		if err := engine.RestoreSnapshot(root, config, "old", false, true); err != nil {
			t.Fatal(err)
		}
		assertFile(t, root, "public/media/a.txt", "old")
		assertFile(t, root, "storage/app/public/keep.txt", "keep")
	})

	t.Run("new snapshot", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "storage/app/public/a.txt", "new")
		stubDocker(t)
		if _, err := engine.CreateSnapshot(root, config, "new"); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(root, "storage")); err != nil {
			t.Fatal(err)
		}

		if err := engine.RestoreSnapshot(root, config, "new", false, true); err != nil {
			t.Fatal(err)
		}
		assertFile(t, root, "storage/app/public/a.txt", "new")
	})

	t.Run("recorded path outside the project", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, ".govard/snapshots/bad/metadata.yml", "name: bad\nmedia_path: ../outside\n")
		writeFile(t, root, ".govard/snapshots/bad/media/a.txt", "x")

		if err := engine.RestoreSnapshot(root, config, "bad", false, true); err == nil {
			t.Fatal("restore accepted a media path outside the project")
		}
	})
}

// stubDocker keeps the snapshot's database dump away from the host's docker.
func stubDocker(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func writeFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertFile(t *testing.T, root, name, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(root, name))
	if err != nil || string(got) != want {
		t.Errorf("%s = %q (%v), want %q", name, got, err, want)
	}
}
