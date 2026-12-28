package cmd

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"govard/internal/engine"

	"github.com/spf13/cobra"
)

// Command names are a public contract: hook events and users' scripts are
// written against them. See "Command names are a contract" in AGENTS.md.

const (
	commandNamesFile      = "../engine/command-names.txt"
	updateCommandNamesEnv = "GOVARD_UPDATE_COMMAND_NAMES"
)

var validCommandName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// commandNames maps every callable name, aliases of every level included, to
// the canonical name of the command it reaches.
func commandNames(root *cobra.Command) map[string]string {
	names := map[string]string{}
	var visit func(parent *cobra.Command, prefixes []string, canonical string)
	visit = func(parent *cobra.Command, prefixes []string, canonical string) {
		for _, child := range parent.Commands() {
			// cobra adds help and completion on first execution, and the
			// children of custom are the user's own scripts.
			if canonical == "" && (child.Name() == "help" || child.Name() == "completion") {
				continue
			}
			if canonical == "custom " && child != customListCmd {
				continue
			}
			next := []string{}
			for _, prefix := range prefixes {
				for _, name := range append([]string{child.Name()}, child.Aliases...) {
					names[prefix+name] = canonical + child.Name()
					next = append(next, prefix+name+" ")
				}
			}
			visit(child, next, canonical+child.Name()+" ")
		}
	}
	visit(root, []string{""}, "")
	return names
}

// diffCommandNames compares the published names with the callable ones.
func diffCommandNames(published []string, current map[string]string) (broken, unrecorded []string) {
	for _, name := range published {
		if _, ok := current[name]; !ok {
			broken = append(broken, name)
		}
	}
	for name := range current {
		if !slices.Contains(published, name) {
			unrecorded = append(unrecorded, name)
		}
	}
	slices.Sort(broken)
	slices.Sort(unrecorded)
	return broken, unrecorded
}

// eventCollisions returns names that would share an event without being the
// same command.
func eventCollisions(current map[string]string) []string {
	owner := map[string]string{}
	collisions := []string{}
	names := []string{}
	for name := range current {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		event := engine.HookEventName(name)
		command := strings.TrimPrefix(current[name], "env ")
		if previous, taken := owner[event]; taken && previous != command {
			collisions = append(collisions, previous+" / "+command+" -> "+event)
			continue
		}
		owner[event] = command
	}
	return collisions
}

// dispatchedCases reads the string cases of every subcommand switch in file,
// one group per case clause.
func dispatchedCases(t *testing.T, file string) [][]string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", file, err)
	}
	cases := [][]string{}
	ast.Inspect(parsed, func(node ast.Node) bool {
		statement, ok := node.(*ast.SwitchStmt)
		if !ok || !isSubcommandTag(statement.Tag) {
			return true
		}
		for _, clause := range statement.Body.List {
			names := []string{}
			for _, expression := range clause.(*ast.CaseClause).List {
				if literal, ok := expression.(*ast.BasicLit); ok && literal.Kind == token.STRING {
					if value, err := strconv.Unquote(literal.Value); err == nil {
						names = append(names, value)
					}
				}
			}
			if len(names) > 0 {
				cases = append(cases, names)
			}
		}
		return true
	})
	if len(cases) == 0 {
		t.Fatalf("%s has no subcommand switch; update dispatchGroups", file)
	}
	return cases
}

// TestDispatchTableMatchesTheSwitches keeps the production table and the code
// that reads subcommands from arguments the same.
func TestDispatchTableMatchesTheSwitches(t *testing.T) {
	sources := map[string]string{
		"db": "db.go", "env": "env.go", "rabbitmq": "rabbitmq.go",
		"svc": "svc.go", "test": "test_project.go", "varnish": "varnish.go",
	}
	if len(sources) != len(dispatchGroups) {
		t.Fatalf("dispatchGroups has %d groups, the test knows %d", len(dispatchGroups), len(sources))
	}
	for group, file := range sources {
		want := map[string]bool{}
		for _, names := range dispatchedCases(t, file) {
			// Only the test group gives two names to one action. Elsewhere a
			// shared clause holds separate commands.
			if group == "test" {
				want[strings.Join(names, " ")] = true
				continue
			}
			for _, name := range names {
				want[name] = true
			}
		}
		got := map[string]bool{}
		for _, names := range dispatchGroups[group] {
			got[strings.Join(names, " ")] = true
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: table %v, switch %v", group, got, want)
		}
	}
}

func isSubcommandTag(tag ast.Expr) bool {
	switch expression := tag.(type) {
	case *ast.Ident:
		return expression.Name == "subcommand"
	case *ast.IndexExpr:
		list, ok := expression.X.(*ast.Ident)
		return ok && list.Name == "args"
	}
	return false
}

func liveCommandNames(t *testing.T) map[string]string {
	t.Helper()
	names := commandNames(rootCmd)
	for group, cases := range dispatchGroups {
		for _, aliases := range cases {
			for _, sub := range aliases {
				if _, registered := names[group+" "+sub]; !registered {
					names[group+" "+sub] = group + " " + aliases[0]
				}
			}
		}
	}
	return names
}

func publishedCommandNames(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(commandNamesFile)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	names := []string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			names = append(names, line)
		}
	}
	return names
}

// TestPublishedCommandNamesKeepWorking fails when a rename or a removal breaks
// a published name. Keep the old name as a cobra alias instead.
func TestPublishedCommandNamesKeepWorking(t *testing.T) {
	broken, _ := diffCommandNames(publishedCommandNames(t), liveCommandNames(t))
	if len(broken) > 0 {
		t.Fatalf("published command names no longer work; keep each as an alias of the new name:\n  %s",
			strings.Join(broken, "\n  "))
	}
}

// TestNewCommandNamesAreRecorded makes publishing a name a visible decision.
// The update mode only adds names, so it can never hide a broken one.
func TestNewCommandNamesAreRecorded(t *testing.T) {
	published := publishedCommandNames(t)
	_, unrecorded := diffCommandNames(published, liveCommandNames(t))
	if len(unrecorded) == 0 {
		return
	}
	if os.Getenv(updateCommandNamesEnv) == "" {
		t.Fatalf("new command names are permanent once merged; check them, then run\n"+
			"  %s=1 go test ./internal/cmd -run TestNewCommandNamesAreRecorded\n  %s",
			updateCommandNamesEnv, strings.Join(unrecorded, "\n  "))
	}
	names := append(published, unrecorded...)
	slices.Sort(names)
	if err := os.MkdirAll(filepath.Dir(commandNamesFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(commandNamesFile, []byte(strings.Join(names, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCommandNamesAreLowercaseKebab(t *testing.T) {
	for name := range liveCommandNames(t) {
		for _, segment := range strings.Fields(name) {
			if !validCommandName.MatchString(segment) {
				t.Errorf("command name %q: %q is not lowercase kebab-case", name, segment)
			}
		}
	}
}

func TestEveryCommandHasItsOwnHookEvent(t *testing.T) {
	if collisions := eventCollisions(liveCommandNames(t)); len(collisions) > 0 {
		t.Fatalf("commands share a hook event:\n  %s", strings.Join(collisions, "\n  "))
	}
}

// TestCommandNameRules proves the rules themselves on a small command tree.
func TestCommandNameRules(t *testing.T) {
	tree := func(children ...*cobra.Command) map[string]string {
		root := &cobra.Command{Use: "govard"}
		root.AddCommand(children...)
		return commandNames(root)
	}
	published := []string{"cache flush", "cache"}
	cacheWith := func(child *cobra.Command) *cobra.Command {
		parent := &cobra.Command{Use: "cache"}
		parent.AddCommand(child)
		return parent
	}
	cases := []struct {
		name       string
		current    map[string]string
		broken     []string
		unrecorded []string
	}{
		{"unchanged", tree(cacheWith(&cobra.Command{Use: "flush [type]"})), nil, nil},
		{"renamed without alias", tree(cacheWith(&cobra.Command{Use: "clear"})), []string{"cache flush"}, []string{"cache clear"}},
		{"renamed with alias", tree(cacheWith(&cobra.Command{Use: "clear", Aliases: []string{"flush"}})), nil, []string{"cache clear"}},
		{"removed", tree(&cobra.Command{Use: "cache"}), []string{"cache flush"}, nil},
		{"moved to another group", tree(&cobra.Command{Use: "cache"}, &cobra.Command{Use: "flush"}), []string{"cache flush"}, []string{"flush"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			broken, unrecorded := diffCommandNames(published, tc.current)
			if !slices.Equal(broken, tc.broken) || !slices.Equal(unrecorded, tc.unrecorded) {
				t.Fatalf("broken=%v unrecorded=%v, want %v and %v", broken, unrecorded, tc.broken, tc.unrecorded)
			}
		})
	}

	if got := eventCollisions(map[string]string{"env up": "env up", "up": "up"}); len(got) != 0 {
		t.Errorf("env up and up are one event, got %v", got)
	}
	if got := eventCollisions(map[string]string{"db clone-volume": "db clone-volume", "db-clone volume": "db-clone volume"}); len(got) != 1 {
		t.Errorf("a space and a hyphen must not hide a collision, got %v", got)
	}
}
