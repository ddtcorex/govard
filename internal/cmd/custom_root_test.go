package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"govard/internal/engine"
	"govard/internal/runtime"

	"github.com/spf13/cobra"
)

// customProject creates a project whose custom commands append their name, the
// directory they run in and their arguments to out.txt, and enters dir in it.
func customProject(t *testing.T, dir string, names ...string) string {
	t.Helper()
	t.Setenv("GOVARD_HOME_DIR", t.TempDir())
	t.Setenv("GOVARD_GLOBAL_COMMANDS_DIR", "")
	root := t.TempDir()
	config := "project_name: demo\ndomain: demo.test\nframework: laravel\n"
	if err := os.WriteFile(filepath.Join(root, ".govard.yml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		writeCustomScript(t, filepath.Join(root, ".govard", "commands"), name)
	}
	if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(root, dir))
	return root
}

func writeCustomScript(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/usr/bin/env bash\n## Description: Say " + name + "\n## Usage: [--loud] <who>\n" +
		"echo \"$GOVARD_CUSTOM_COMMAND in $PWD for $GOVARD_PROJECT_ROOT: $*\" >> \"$GOVARD_PROJECT_ROOT/out.txt\"\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// runAtRoot executes args on a small tree with the project's commands at root
// level, and returns what the scripts logged and the command output.
func runAtRoot(t *testing.T, project string, args ...string) (string, string) {
	t.Helper()
	root := &cobra.Command{Use: "govard", SilenceUsage: true}
	root.AddCommand(&cobra.Command{Use: "status", Aliases: []string{"st"}, Run: func(*cobra.Command, []string) {}})
	addRootCustomCommands(root)
	output := &bytes.Buffer{}
	root.SetOut(output)
	root.SetErr(output)
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		t.Fatalf("govard %v: %v", args, err)
	}
	logged, err := os.ReadFile(filepath.Join(project, "out.txt"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(logged), output.String()
}

func TestCustomCommandRunsAtRootLevel(t *testing.T) {
	project := customProject(t, ".", "hello")
	logged, _ := runAtRoot(t, project, "hello", "--loud", "kai")
	if want := "hello in " + project + " for " + project + ": --loud kai\n"; logged != want {
		t.Fatalf("logged %q, want %q", logged, want)
	}
}

func TestCustomCommandFoundFromSubdirectory(t *testing.T) {
	project := customProject(t, "app/code", "hello")
	logged, _ := runAtRoot(t, project, "hello")
	if want := "hello in " + project + " for " + project + ": \n"; logged != want {
		t.Fatalf("logged %q, want %q", logged, want)
	}
}

// A global command keeps the caller's directory, so relative arguments work.
func TestGlobalCustomCommandKeepsWorkingDirectory(t *testing.T) {
	project := customProject(t, "app/code")
	writeCustomScript(t, filepath.Join(os.Getenv("GOVARD_HOME_DIR"), "commands"), "tidy")
	logged, _ := runAtRoot(t, project, "tidy")
	if want := "tidy in " + filepath.Join(project, "app/code") + " for " + project + ": \n"; logged != want {
		t.Fatalf("logged %q, want %q", logged, want)
	}
}

func TestBuiltInNameWinsOverCustom(t *testing.T) {
	project := customProject(t, ".", "status", "help", "completion")
	for _, args := range [][]string{{"status"}, {"help"}, {"completion", "bash"}} {
		if logged, _ := runAtRoot(t, project, args...); logged != "" {
			t.Fatalf("govard %v ran the custom command: %q", args, logged)
		}
	}
}

func TestBuiltInAliasWinsOverCustom(t *testing.T) {
	customProject(t, ".", "st")
	root := &cobra.Command{Use: "govard"}
	root.AddCommand(&cobra.Command{Use: "status", Aliases: []string{"st"}})
	// Cobra resolves a tie by order, which sorting for help changes, so the
	// command must not be there at all.
	addRootCustomCommands(root)
	if commands := root.Commands(); len(commands) != 1 {
		t.Fatalf("the tree has %d commands, want status alone", len(commands))
	}
}

func TestCustomListMarksHiddenName(t *testing.T) {
	customProject(t, ".", "hello", "status")
	commands, err := discoverCustomCommands()
	if err != nil {
		t.Fatal(err)
	}
	lines := customCommandLines(rootCmd, commands)
	if len(lines) != 2 || lines[0] != "hello: Say hello" {
		t.Fatalf("lines = %q", lines)
	}
	if !strings.Contains(lines[1], "govard custom status") {
		t.Errorf("a hidden name must show how to reach it: %q", lines[1])
	}
}

func TestCustomHelpReadsHeader(t *testing.T) {
	project := customProject(t, ".", "hello")
	_, output := runAtRoot(t, project, "help", "hello")
	for _, want := range []string{"Say hello", "govard hello [--loud] <who>"} {
		if !strings.Contains(output, want) {
			t.Errorf("help lacks %q:\n%s", want, output)
		}
	}
}

func TestRootCustomCommandHasNoHooksOrRequirements(t *testing.T) {
	customProject(t, ".", "hello")
	root := &cobra.Command{Use: "govard"}
	addRootCustomCommands(root)
	command, _, err := root.Find([]string{"hello"})
	if err != nil {
		t.Fatal(err)
	}
	if events := hookEventsFor(command, nil); len(events) != 0 {
		t.Errorf("events = %v, want none", events)
	}
	if needs := runtime.Requires(command); !slices.Equal(needs, []runtime.Capability{runtime.CapNone}) {
		t.Errorf("requires %v, want nothing", needs)
	}
}

// A directory with its own commands but no config keeps them.
func TestNestedCommandDirectoryWins(t *testing.T) {
	project := customProject(t, "app", "hello")
	nested := filepath.Join(project, "app")
	writeCustomScript(t, filepath.Join(nested, ".govard", "commands"), "inner")
	if _, _ = runAtRoot(t, project, "inner"); !fileExists(filepath.Join(nested, "out.txt")) {
		t.Fatal("the nested command did not run in its own directory")
	}
}

// Only a shell repairs a stale PWD by itself.
func TestCustomCommandGetsItsDirectoryAsPWD(t *testing.T) {
	project := customProject(t, "app")
	dir := filepath.Join(project, ".govard", "commands")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/usr/bin/awk -f\nBEGIN { print ENVIRON[\"PWD\"] > (ENVIRON[\"GOVARD_PROJECT_ROOT\"] \"/out.txt\") }\n"
	if err := os.WriteFile(filepath.Join(dir, "where"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if logged, _ := runAtRoot(t, project, "where"); logged != project+"\n" {
		t.Fatalf("PWD = %q, want %q", logged, project)
	}
}

// With a .govard.yml in the home directory both command directories are one.
func TestGlobalCommandsStayGlobalInAHomeProject(t *testing.T) {
	home := customProject(t, "x")
	t.Setenv("GOVARD_HOME_DIR", filepath.Join(home, ".govard"))
	writeCustomScript(t, filepath.Join(home, ".govard", "commands"), "tidy")
	logged, _ := runAtRoot(t, home, "tidy")
	if !strings.HasPrefix(logged, "tidy in "+filepath.Join(home, "x")+" ") {
		t.Fatalf("logged %q, want a run in the current directory", logged)
	}
}

func TestCustomUsageDropsRepeatedCommandName(t *testing.T) {
	for _, usage := range []string{"<who>", "hello <who>", "govard hello <who>", "govard custom hello <who>"} {
		if got := newCustomCommand(engine.ProjectCommand{Name: "hello", Usage: usage}).Use; got != "hello <who>" {
			t.Errorf("usage %q gives %q", usage, got)
		}
	}
}
