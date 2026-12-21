package testutil

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
)

// ParallelViolations reports every top-level Test function in dir's *_test.go
// files that neither calls t.Parallel() nor carries a // serial: line in its
// doc comment, as "<file>:<TestName>", sorted.
func ParallelViolations(dir string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		return nil, err
	}
	var violations []string
	for _, path := range paths {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isTopLevelTest(fn) || declaresSerial(fn) || callsParallel(fn) {
				continue
			}
			violations = append(violations, filepath.Base(path)+":"+fn.Name.Name)
		}
	}
	sort.Strings(violations)
	return violations, nil
}

func isTopLevelTest(fn *ast.FuncDecl) bool {
	if fn.Recv != nil || fn.Name.Name == "TestMain" || !strings.HasPrefix(fn.Name.Name, "Test") {
		return false
	}
	params := fn.Type.Params.List
	if len(params) != 1 || len(params[0].Names) == 0 {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "T"
}

func declaresSerial(fn *ast.FuncDecl) bool {
	if fn.Doc == nil {
		return false
	}
	for _, line := range strings.Split(fn.Doc.Text(), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "serial:") {
			return true
		}
	}
	return false
}

func callsParallel(fn *ast.FuncDecl) bool {
	param := fn.Type.Params.List[0].Names[0].Name
	found := false
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		if found {
			return false
		}
		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if ok && ident.Name == param && sel.Sel.Name == "Parallel" {
			found = true
		}
		return true
	})
	return found
}
