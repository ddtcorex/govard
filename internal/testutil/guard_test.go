package testutil_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/testutil"
)

func TestNoProductionFileImportsTestutil(t *testing.T) {
	root := testutil.RepoRoot()
	for _, dir := range []string{"internal", "cmd"} {
		base := filepath.Join(root, dir)
		err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			for _, imp := range file.Imports {
				if strings.Trim(imp.Path.Value, "\"") == "govard/internal/testutil" {
					rel, relErr := filepath.Rel(root, path)
					if relErr != nil {
						rel = path
					}
					t.Errorf("non-test file %s imports govard/internal/testutil", rel)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", base, err)
		}
	}
}

func TestRepoRootContainsGoMod(t *testing.T) {
	root := testutil.RepoRoot()
	if _, err := filepath.Abs(root); err != nil {
		t.Fatalf("abs %s: %v", root, err)
	}
	entries, err := filepath.Glob(filepath.Join(root, "go.mod"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("RepoRoot() = %q, want a directory containing go.mod (entries=%v, err=%v)", root, entries, err)
	}
}
