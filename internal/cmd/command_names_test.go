package cmd

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// Command names are a public contract: hook events and users' scripts are
// written against them. See "Command names are a contract" in AGENTS.md.

const (
	commandNamesFile      = "testdata/command-names.txt"
	updateCommandNamesEnv = "GOVARD_UPDATE_COMMAND_NAMES"
)

// argumentDispatched lists the groups that read their subcommand from the
// arguments, so cobra does not know those names. The value is the source file
// whose switch handles them.
var argumentDispatched = map[string]string{
	"db":       "db.go",
	"env":      "env.go",
	"rabbitmq": "rabbitmq.go",
	"svc":      "svc.go",
	"test":     "test_project.go",
	"varnish":  "varnish.go",
}

var validCommandName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// commandNames maps every callable name, aliases included, to the canonical
// name of the command it reaches.
func commandNames(root *cobra.Command) map[string]string {
	names := map[string]string{}
	var visit func(parent *cobra.Command, prefix string)
	visit = func(parent *cobra.Command, prefix string) {
		for _, child := range parent.Commands() {
			// cobra adds help and completion on first execution, and the
			// children of custom are the user's own scripts.
			if prefix == "" && (child.Name() == "help" || child.Name() == "completion") {
				continue
			}
			if prefix == "custom " && child != customListCmd {
				continue
			}
			for _, name := range append([]string{child.Name()}, child.Aliases...) {
				names[prefix+name] = prefix + child.Name()
			}
			visit(child, prefix+child.Name()+" ")
		}
	}
	visit(root, "")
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

// hookEventName is the hook event of a canonical command name. The root
// shortcuts and their env form are one event.
func hookEventName(name string) string {
	return strings.NewReplacer(" ", "_", "-", "_").Replace(strings.TrimPrefix(name, "env "))
}

// eventCollisions returns canonical names that would share an event without
// being the same command.
func eventCollisions(current map[string]string) []string {
	owner := map[string]string{}
	collisions := []string{}
	canonical := []string{}
	for _, name := range current {
		canonical = append(canonical, name)
	}
	slices.Sort(canonical)
	for _, name := range slices.Compact(canonical) {
		event := hookEventName(name)
		command := strings.TrimPrefix(name, "env ")
		if previous, taken := owner[event]; taken && previous != command {
			collisions = append(collisions, previous+" / "+command+" -> "+event)
			continue
		}
		owner[event] = command
	}
	return collisions
}

// dispatchedNames reads the string cases of every subcommand switch in file.
func dispatchedNames(t *testing.T, file string) []string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", file, err)
	}
	names := []string{}
	ast.Inspect(parsed, func(node ast.Node) bool {
		statement, ok := node.(*ast.SwitchStmt)
		if !ok || !isSubcommandTag(statement.Tag) {
			return true
		}
		for _, clause := range statement.Body.List {
			for _, expression := range clause.(*ast.CaseClause).List {
				if literal, ok := expression.(*ast.BasicLit); ok && literal.Kind == token.STRING {
					if value, err := strconv.Unquote(literal.Value); err == nil {
						names = append(names, value)
					}
				}
			}
		}
		return true
	})
	if len(names) == 0 {
		t.Fatalf("%s has no subcommand switch; update argumentDispatched", file)
	}
	return names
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
	for group, file := range argumentDispatched {
		for _, sub := range dispatchedNames(t, file) {
			if _, registered := names[group+" "+sub]; !registered {
				names[group+" "+sub] = group + " " + sub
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
