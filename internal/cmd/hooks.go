package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"text/tabwriter"

	"govard/internal/cli"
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
	Long:  "Inspect the lifecycle hooks that run for this project: the global file, the project's config layers, and what each layer replaced or disabled.",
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
		events := engine.HookEventNames()
		if len(args) == 1 {
			if !slices.Contains(events, args[0]) {
				return &cli.UsageError{Err: fmt.Errorf("unsupported hook event: %s (valid: %s)", args[0], strings.Join(events, ", "))}
			}
			events = args
		}
		root, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("resolve working directory: %w", err)
		}
		layered, err := engine.LayeredHooks(root, engine.ResolveEffectiveProfile(root, ""))
		if err != nil {
			return err
		}

		hooks := []listedHook{}
		for _, event := range events {
			for idx, hook := range layered[event] {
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

func init() {
	hooksListCmd.Flags().Bool("json", false, "Print the list as JSON")
	hooksCmd.AddCommand(hooksListCmd)
}
