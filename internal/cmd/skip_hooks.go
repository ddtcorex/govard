package cmd

import (
	"os"
	"strconv"

	"govard/internal/engine"

	"github.com/spf13/cobra"
)

const skipHooksFlag = "skip-hooks"

// restoreSkipHooks undoes what --skip-hooks changed for the command that ran.
var restoreSkipHooks func()

// setSkipHooks passes the flag on as the variable, so that the hooks of this
// command and of any govard it starts follow it.
func setSkipHooks(skip bool) {
	previous, wasSet := os.LookupEnv(engine.SkipHooksEnv)
	_ = os.Setenv(engine.SkipHooksEnv, strconv.FormatBool(skip))
	restoreSkipHooks = func() {
		if wasSet {
			_ = os.Setenv(engine.SkipHooksEnv, previous)
		} else {
			_ = os.Unsetenv(engine.SkipHooksEnv)
		}
	}
}

// withoutSkipHooks drops the flag from arguments bound for Compose. Cobra has
// already read it for `env`, which takes its arguments from os.Args.
func withoutSkipHooks(args []string) []string {
	var kept []string
	for i, arg := range args {
		if arg == "--" {
			return append(kept, args[i:]...)
		}
		if _, ok := flagValue(arg, "--"+skipHooksFlag); !ok {
			kept = append(kept, arg)
		}
	}
	return kept
}

func init() {
	rootCmd.PersistentFlags().Bool(skipHooksFlag, false, "Skip lifecycle hooks (deploy.hooks still run)")
	// Cobra keeps flag values and the process keeps its environment, so a later
	// command in the same process would inherit the choice.
	cobra.OnFinalize(func() {
		if flag := rootCmd.PersistentFlags().Lookup(skipHooksFlag); flag.Changed {
			_ = flag.Value.Set("false")
			flag.Changed = false
		}
		if restoreSkipHooks != nil {
			restoreSkipHooks()
			restoreSkipHooks = nil
		}
	})
}
