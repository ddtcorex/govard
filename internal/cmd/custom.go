package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"govard/internal/engine"

	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
	"govard/internal/runtime"
)

// annotationCustomCommand marks a user's own script in the command tree.
const annotationCustomCommand = "govard.custom-command"

var customCmd = &cobra.Command{
	Annotations: map[string]string{
		annotationHelpOnly:         "true",
		runtime.AnnotationRequires: string(runtime.CapNone),
	},
	Use:   "custom",
	Short: "Run custom commands from project and global plugin directories",
	Long: `Run custom commands from the project directory (.govard/commands) and the global directory (~/.govard/commands). Command names must match ^[a-z0-9][a-z0-9_-]*$; a project command shadows a global one with the same name.

A custom command also runs as "govard <name>", unless a built-in command has that name. Scripts and CI should use "govard custom <name>", which a later built-in cannot take over.`,
	Example: `  govard custom list
  govard custom my-command
  govard my-command`,
	Run: func(cmd *cobra.Command, args []string) {
		_ = cmd.Help()
	},
}

var customListCmd = &cobra.Command{
	Use:   "list",
	Short: "List available custom commands",
	RunE: func(cmd *cobra.Command, args []string) error {
		commands, err := discoverCustomCommands()
		if err != nil {
			return err
		}
		if len(commands) == 0 {
			pterm.Info.Println("No custom commands found in project or global plugin directories")
			return nil
		}

		pterm.Success.Println("Available custom commands:")
		for _, line := range customCommandLines(cmd.Root(), commands) {
			pterm.Println(" - " + line)
		}
		return nil
	},
}

func registerProjectCustomCommands() {
	customCmd.AddCommand(customListCmd)

	commands, err := discoverCustomCommands()
	if err != nil {
		return
	}

	for _, item := range commands {
		customCmd.AddCommand(newCustomCommand(item))
	}
}

// addRootCustomCommands makes `govard <name>` work for every custom command
// whose name no built-in command has. Execute calls it, not init, so that the
// command tree in tests does not depend on the machine's own scripts.
func addRootCustomCommands(root *cobra.Command) {
	commands, err := discoverCustomCommands()
	if err != nil {
		return
	}
	for _, item := range commands {
		if !isBuiltInCommand(root, item.Name) {
			root.AddCommand(newCustomCommand(item))
		}
	}
}

func isBuiltInCommand(root *cobra.Command, name string) bool {
	// cobra adds these two on first execution.
	if name == "help" || name == "completion" {
		return true
	}
	return slices.ContainsFunc(root.Commands(), func(command *cobra.Command) bool {
		return command.Annotations[annotationCustomCommand] == "" && (command.Name() == name || command.HasAlias(name))
	})
}

func newCustomCommand(item engine.ProjectCommand) *cobra.Command {
	short := item.Description
	if short == "" {
		short = fmt.Sprintf("Run %s", item.Path)
	}
	// Cobra takes the command's name from the first word of Use.
	usage := item.Usage + " "
	for _, word := range []string{"govard ", "custom ", item.Name + " "} {
		usage = strings.TrimPrefix(usage, word)
	}
	return &cobra.Command{
		Annotations: map[string]string{
			annotationCustomCommand:    "true",
			runtime.AnnotationRequires: string(runtime.CapNone),
		},
		Use:                   strings.TrimSpace(item.Name + " " + usage),
		Short:                 short,
		DisableFlagParsing:    true,
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProjectCustomCommand(item, args)
		},
	}
}

// customCommandLines describes each command for `custom list`.
func customCommandLines(root *cobra.Command, commands []engine.ProjectCommand) []string {
	lines := make([]string, 0, len(commands))
	for _, item := range commands {
		line := item.Name
		if item.Description != "" {
			line += ": " + item.Description
		}
		if isBuiltInCommand(root, item.Name) {
			line += fmt.Sprintf(" (govard %[1]s is built in, run govard custom %[1]s)", item.Name)
		}
		lines = append(lines, line)
	}
	return lines
}

func discoverCustomCommands() ([]engine.ProjectCommand, error) {
	_, root, err := customCommandDirs()
	if err != nil {
		return nil, err
	}
	return engine.DiscoverMergedCommands(root)
}

// customCommandDirs is the working directory and the project around it, which
// is the working directory itself outside a project or when it has commands.
func customCommandDirs() (wd, root string, err error) {
	if wd, err = os.Getwd(); err != nil {
		return "", "", err
	}
	if _, err := os.Stat(filepath.Join(wd, engine.ProjectCommandsDir)); err == nil {
		return wd, wd, nil
	}
	if root, err = findProjectRootFrom(wd); err != nil {
		root = wd
	}
	return wd, root, nil
}

func runProjectCustomCommand(projectCommand engine.ProjectCommand, args []string) error {
	wd, root, err := customCommandDirs()
	if err != nil {
		return err
	}

	info, err := os.Stat(projectCommand.Path)
	if err != nil {
		return fmt.Errorf("cannot access custom command %s: %w", projectCommand.Name, err)
	}

	var command *exec.Cmd
	if info.Mode()&0111 != 0 {
		command = exec.Command(projectCommand.Path, args...)
	} else {
		withScript := append([]string{projectCommand.Path}, args...)
		command = exec.Command("bash", withScript...)
	}

	command.Dir = root
	if projectCommand.Global {
		// It belongs to no project, so relative arguments must keep working.
		command.Dir = wd
	}
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.Env = append(append(os.Environ(), customCommandEnv(root)...), "GOVARD_CUSTOM_COMMAND="+projectCommand.Name, "PWD="+command.Dir)
	if err := command.Run(); err != nil {
		wrapped := fmt.Errorf("custom command %s failed: %w", projectCommand.Name, err)
		var exit *exec.ExitError
		// A script killed by a signal has no exit code of its own.
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			return &scriptExitError{error: wrapped, code: exit.ExitCode()}
		}
		return wrapped
	}
	return nil
}

// scriptExitError hands a custom command's own exit code to the process.
type scriptExitError struct {
	error
	code int
}

func (e *scriptExitError) Unwrap() error { return e.error }
func (e *scriptExitError) ExitCode() int { return e.code }

// customCommandEnv describes the project at root. A global command also runs
// outside a project, so without a usable config only the root is set.
func customCommandEnv(root string) []string {
	rootOnly := []string{"GOVARD_PROJECT_ROOT=" + root}
	if _, err := os.Stat(filepath.Join(root, engine.BaseConfigFile)); errors.Is(err, os.ErrNotExist) {
		return rootOnly
	}
	config, _, err := engine.LoadConfigFromDirWithProfile(root, true, engine.ResolveEffectiveProfile(root, ""))
	if err != nil {
		pterm.Warning.WithWriter(os.Stderr).Printf("Running without project values: %v\n", err)
		return rootOnly
	}
	return engine.ProjectScriptEnv(config, root)
}
