package engine_test

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"govard/internal/engine"
)

func writeMediaArchive(t *testing.T, root string, headers ...tar.Header) {
	t.Helper()
	dir := filepath.Join(root, ".govard", "snapshots", "pulled")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "metadata.yml"), []byte("name: pulled\nmedia_path: 'pub/media'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(dir, "media.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	archive := tar.NewWriter(gz)
	for _, header := range headers {
		body := []byte("remote")
		if header.Typeflag == tar.TypeReg {
			header.Size = int64(len(body))
		}
		if err := archive.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}
		if header.Typeflag == tar.TypeReg {
			if _, err := archive.Write(body); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, closer := range []interface{ Close() error }{archive, gz, file} {
		if err := closer.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRestoreOfAPulledSnapshotReplacesTheMedia(t *testing.T) {
	root := t.TempDir()
	media := filepath.Join(root, "pub", "media")
	if err := os.MkdirAll(media, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(media, "old.txt"), []byte("local"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeMediaArchive(t, root,
		tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o755},
		tar.Header{Name: "./catalog/", Typeflag: tar.TypeDir, Mode: 0o755},
		tar.Header{Name: "./catalog/a.txt", Typeflag: tar.TypeReg, Mode: 0o644},
		tar.Header{Name: "./latest.txt", Typeflag: tar.TypeSymlink, Linkname: "catalog/a.txt"},
	)

	if err := engine.RestoreSnapshot(root, engine.Config{Framework: "magento2"}, "pulled", false, true); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"catalog/a.txt", "latest.txt"} {
		if got, err := os.ReadFile(filepath.Join(media, name)); err != nil || string(got) != "remote" {
			t.Errorf("%s = %q, %v", name, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(media, "old.txt")); !os.IsNotExist(err) {
		t.Errorf("old media was kept: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(root, "pub")); len(entries) != 1 {
		t.Errorf("restore left %v beside the media directory", entries)
	}
}

func TestRestoreRefusesAnArchiveThatWritesOutsideTheMedia(t *testing.T) {
	root := t.TempDir()
	kept := filepath.Join(root, "pub", "media", "kept.txt")
	if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kept, []byte("local"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeMediaArchive(t, root,
		tar.Header{Name: "out", Typeflag: tar.TypeSymlink, Linkname: ".."},
		tar.Header{Name: "out/evil.txt", Typeflag: tar.TypeReg, Mode: 0o644},
	)

	if err := engine.RestoreSnapshot(root, engine.Config{Framework: "magento2"}, "pulled", false, true); err == nil {
		t.Error("the archive was accepted")
	}
	if _, err := os.Stat(filepath.Join(root, "pub", "evil.txt")); err == nil {
		t.Error("a file was written outside the media directory")
	}
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("a failed restore removed the existing media: %v", err)
	}
}
