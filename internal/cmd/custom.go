package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"govard/internal/engine"

	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
	"govard/internal/runtime"
)

var customCmd = &cobra.Command{
	Annotations: map[string]string{
		annotationHelpOnly:         "true",
		runtime.AnnotationRequires: string(runtime.CapNone),
	},
	Use:   "custom",
	Short: "Run custom commands from project and global plugin directories",
	Long:  `Run custom commands from the project directory (.govard/commands) and the global directory (~/.govard/commands). Command names must match ^[a-z0-9][a-z0-9_-]*$; a project command shadows a global one with the same name.`,
	Example: `  govard custom list
  govard custom my-command`,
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
		for _, item := range commands {
			pterm.Println(" - " + item.Name)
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
		projectCommand := item
		command := &cobra.Command{
			Use:                projectCommand.Name,
			Short:              fmt.Sprintf("Run %s", projectCommand.Path),
			DisableFlagParsing: true,
			RunE: func(cmd *cobra.Command, args []string) error {
				return runProjectCustomCommand(projectCommand, args)
			},
		}
		customCmd.AddCommand(command)
	}
}

func discoverCustomCommands() ([]engine.ProjectCommand, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return engine.DiscoverMergedCommands(wd)
}

func runProjectCustomCommand(projectCommand engine.ProjectCommand, args []string) error {
	wd, err := os.Getwd()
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

	command.Dir = wd
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.Env = append(append(os.Environ(), customCommandEnv(wd)...), "GOVARD_CUSTOM_COMMAND="+projectCommand.Name)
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
