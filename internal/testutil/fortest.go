package testutil

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

// OwnPackageForTest returns "<dir>:<Name>" for every exported function or
// method whose name ends in ForTest, declared in a non-test .go file under
// root, that no file outside its own directory and no non-test file
// references (other than the declaration itself). Sorted. Directories named
// testdata, node_modules and .git are skipped; build tags are ignored.
func OwnPackageForTest(root string) ([]string, error) {
	type parsedFile struct {
		path   string
		dir    string
		isTest bool
		refs   map[string]bool
	}
	type forTestDecl struct {
		path string
		dir  string
		name string
	}

	var files []parsedFile
	var decls []forTestDecl

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && skipScanDir(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		file, parseErr := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		rel, relErr := filepath.Rel(root, filepath.Dir(path))
		if relErr != nil {
			return relErr
		}
		declNames := map[*ast.Ident]bool{}
		for _, d := range file.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok {
				declNames[fn.Name] = true
			}
		}
		pf := parsedFile{
			path:   path,
			dir:    filepath.ToSlash(rel),
			isTest: strings.HasSuffix(d.Name(), "_test.go"),
			refs:   map[string]bool{},
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && !declNames[id] {
				pf.refs[id.Name] = true
			}
			return true
		})
		files = append(files, pf)

		if pf.isTest {
			return nil
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			name := fn.Name.Name
			if !strings.HasSuffix(name, "ForTest") || !ast.IsExported(name) {
				continue
			}
			decls = append(decls, forTestDecl{path: path, dir: pf.dir, name: name})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	var result []string
	for _, decl := range decls {
		crossPackage := false
		for _, pf := range files {
			if !pf.refs[decl.name] {
				continue
			}
			if pf.dir != decl.dir || !pf.isTest {
				crossPackage = true
				break
			}
		}
		if !crossPackage {
			result = append(result, decl.dir+":"+decl.name)
		}
	}
	sort.Strings(result)
	return result, nil
}

func skipScanDir(name string) bool {
	switch name {
	case "testdata", "node_modules", ".git":
		return true
	default:
		return false
	}
}
