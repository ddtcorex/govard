package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"govard/internal/cli"
	"govard/internal/conventions"
	"govard/internal/engine"
	"govard/internal/runtime"

	"github.com/spf13/cobra"
)

var hooksCmd = &cobra.Command{
	Annotations: map[string]string{
		annotationHelpOnly:         "true",
		runtime.AnnotationRequires: string(runtime.CapNone),
	},
	Use:   "hooks",
	Short: "Inspect lifecycle hooks",
	Long:  "Inspect the hooks that run for this project: the hook files, the global file, the project's config layers, and what each layer replaced or disabled.",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

type listedHook struct {
	Event    string `json:"event"`
	Step     string `json:"step"`
	Target   string `json:"target"`
	State    string `json:"state"`
	Optional bool   `json:"optional"`
	Source   string `json:"source"`
}

var hooksListCmd = &cobra.Command{
	Annotations: map[string]string{
		runtime.AnnotationRequires: string(runtime.CapNone),
	},
	Use:     "list [event]",
	Short:   "List hook steps with their source file and state",
	Long:    "List hook steps per event in the order they are combined, with where each runs, whether a later layer replaced or disabled it, and the file that declares it.",
	Example: "  govard hooks list\n  govard hooks list post_up --json",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 && !engine.ValidHookEvent(args[0]) {
			return &cli.UsageError{Err: fmt.Errorf("unsupported hook event: %s (valid: %s, or pre_/post_ plus a command name)", args[0], strings.Join(engine.HookEventNames(), ", "))}
		}
		root, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("resolve working directory: %w", err)
		}
		layered, err := engine.LayeredHooks(root, engine.ResolveEffectiveProfile(root, ""))
		if err != nil {
			return err
		}

		events := args
		if len(events) == 0 {
			events = listedHookEvents(root, layered)
		}
		hooks := []listedHook{}
		for _, event := range events {
			files, err := engine.DiscoverHookFiles(root, event)
			if err != nil {
				return err
			}
			// The same order as they run: global file, YAML, project file.
			steps := layered[event]
			for _, file := range files {
				if filepath.IsAbs(file.Source) {
					steps = append([]engine.ResolvedHook{file}, steps...)
				} else {
					steps = append(slices.Clip(steps), file)
				}
			}
			for idx, hook := range steps {
				step := strings.TrimSpace(hook.Name)
				if step == "" {
					step = fmt.Sprintf("step #%d", idx+1)
				}
				target := strings.TrimSpace(hook.Service)
				if target == "" {
					target = "host"
				}
				hooks = append(hooks, listedHook{Event: event, Step: step, Target: target, State: hook.State, Optional: hook.Optional, Source: hook.Source})
			}
		}

		if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(struct {
				Skipped bool         `json:"skipped"`
				Hooks   []listedHook `json:"hooks"`
			}{engine.HooksSkipped(), hooks})
		}

		out := cmd.OutOrStdout()
		if engine.HooksSkipped() {
			_, _ = fmt.Fprintf(out, "Hooks are skipped (--skip-hooks or %s).\n", engine.SkipHooksEnv)
		}
		if len(hooks) == 0 {
			_, _ = fmt.Fprintln(out, "No hooks are declared.")
			return nil
		}
		table := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(table, "EVENT\tSTEP\tTARGET\tSTATE\tOPTIONAL\tSOURCE")
		for _, hook := range hooks {
			optional := "no"
			if hook.Optional {
				optional = "yes"
			}
			_, _ = fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\n", hook.Event, hook.Step, hook.Target, hook.State, optional, hook.Source)
		}
		return table.Flush()
	},
}

// listedHookEvents is the built-in events followed by every other event that a
// YAML layer or a hook file names.
func listedHookEvents(root string, layered map[string][]engine.ResolvedHook) []string {
	builtIn := engine.HookEventNames()
	others := engine.HookFileEvents(root)
	for event := range layered {
		others = append(others, event)
	}
	slices.Sort(others)
	others = slices.DeleteFunc(slices.Compact(others), func(event string) bool {
		return slices.Contains(builtIn, event)
	})
	return append(builtIn, others...)
}

// hookAddTemplate must not have a line that starts like the service header.
const hookAddTemplate = `#!/usr/bin/env bash
set -euo pipefail

# Govard runs this file by itself on %s.
# It runs on the host. To run it in a container instead, put a line that reads
# "## Service: php" (or another service name) at the start of a line up here.
`

// processReplacingCommands never return, so their post event cannot fire.
var processReplacingCommands = []string{"sandbox_ssh"}

var hooksAddCmd = &cobra.Command{
	Annotations: map[string]string{
		runtime.AnnotationRequires: string(runtime.CapNone),
	},
	Use:     "add <event>",
	Short:   "Create a hook file that runs by itself",
	Long:    "Create .govard/hooks/<event>.sh, which govard runs by itself on that event. The event is pre_ or post_ plus a command name; an alias writes the file of the command's own name. An existing file is never overwritten.",
	Example: "  govard hooks add post_up\n  govard hooks add pre_snapshot_restore",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		event, err := canonicalHookEvent(cmd.Root(), args[0])
		if err != nil {
			return &cli.UsageError{Err: err}
		}
		if _, err := os.Stat(engine.BaseConfigFile); err != nil {
			return fmt.Errorf("hook files run only in a project: %w", err)
		}
		path := filepath.Join(engine.ProjectHooksDir, event+".sh")
		if err := os.MkdirAll(filepath.Dir(path), conventions.DefaultDirPerm); err != nil {
			return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, conventions.DefaultDirPerm)
		if err != nil {
			return fmt.Errorf("create hook file: %w", err)
		}
		_, err = fmt.Fprintf(file, hookAddTemplate, event)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Created %s\n", path)
		return nil
	},
}

// canonicalHookEvent is the event under its command's own name, refusing one
// that no command fires.
func canonicalHookEvent(root *cobra.Command, event string) (string, error) {
	if slices.Contains(engine.HookEventNames(), event) {
		return event, nil
	}
	phase, name, _ := strings.Cut(event, "_")
	canonical, known := commandEvents(root)[name]
	if !known || (phase != "pre" && phase != "post") {
		return "", fmt.Errorf("no command fires %q: use pre_ or post_ plus a command name, for example pre_snapshot_restore", event)
	}
	if phase == "post" && slices.Contains(processReplacingCommands, canonical) {
		return "", fmt.Errorf("%s never runs: the command replaces the govard process; use pre_%s", event, canonical)
	}
	return phase + "_" + canonical, nil
}

func init() {
	hooksCmd.AddCommand(hooksAddCmd)
	hooksListCmd.Flags().Bool("json", false, "Print the list as JSON")
	hooksCmd.AddCommand(hooksListCmd)
}
