package engine

import (
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
)

const (
	HookPreUp         = "pre_up"
	HookPostUp        = "post_up"
	HookPreStop       = "pre_stop"
	HookPostStop      = "post_stop"
	HookPreSync       = "pre_sync"
	HookPostSync      = "post_sync"
	HookPreDeploy     = "pre_deploy"
	HookPostDeploy    = "post_deploy"
	HookPreDBConnect  = "pre_db_connect"
	HookPostDBConnect = "post_db_connect"
	HookPreDBImport   = "pre_db_import"
	HookPostDBImport  = "post_db_import"
	HookPreDBDump     = "pre_db_dump"
	HookPostDBDump    = "post_db_dump"
	HookPreDelete     = "pre_delete"
	HookPostDelete    = "post_delete"
)

var allowedHookEvents = map[string]struct{}{
	HookPreUp:         {},
	HookPostUp:        {},
	HookPreStop:       {},
	HookPostStop:      {},
	HookPreSync:       {},
	HookPostSync:      {},
	HookPreDeploy:     {},
	HookPostDeploy:    {},
	HookPreDBConnect:  {},
	HookPostDBConnect: {},
	HookPreDBImport:   {},
	HookPostDBImport:  {},
	HookPreDBDump:     {},
	HookPostDBDump:    {},
	HookPreDelete:     {},
	HookPostDelete:    {},
}

// hookEventsWithoutContainers fire when the project has no containers.
var hookEventsWithoutContainers = []string{HookPreUp, HookPostStop, HookPostDelete}

// environWithout is the process environment minus one variable, so that a
// govard started by a hook does not pass the outer run's value on.
func environWithout(name string) []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, name+"=")
	})
}

// ProjectScriptEnv is the project description that hooks and custom commands
// receive.
func ProjectScriptEnv(config Config, root string) []string {
	return []string{
		"GOVARD_PROJECT_ROOT=" + root,
		"GOVARD_PROJECT_NAME=" + config.ProjectName,
		"GOVARD_DOMAIN=" + config.Domain,
		"GOVARD_FRAMEWORK=" + config.Framework,
		"GOVARD_PROFILE=" + config.Profile,
	}
}

// HookRun is one firing of a lifecycle event.
type HookRun struct {
	Event  string
	Status string
	// Root is the project the hooks describe; empty means the working directory.
	Root   string
	Stdout io.Writer
	Stderr io.Writer
}

func RunHooks(config Config, run HookRun) error {
	event, stdout, stderr := run.Event, run.Stdout, run.Stderr
	steps := config.Hooks[event]
	if len(steps) == 0 {
		return nil
	}

	wd, _ := os.Getwd()
	root := run.Root
	if root == "" {
		root = wd
	}
	for idx, step := range steps {
		command := strings.TrimSpace(step.Run)
		if command == "" || step.Disabled {
			continue
		}

		cmd := exec.Command("bash", "-lc", command)
		cmd.Dir = wd
		cmd.Env = append(append(environWithout("GOVARD_HOOK_STATUS"), ProjectScriptEnv(config, root)...), "GOVARD_HOOK_EVENT="+event)
		if run.Status != "" {
			cmd.Env = append(cmd.Env, "GOVARD_HOOK_STATUS="+run.Status)
		}
		if stdout != nil {
			cmd.Stdout = stdout
		}
		if stderr != nil {
			cmd.Stderr = stderr
		}

		if err := cmd.Run(); err != nil {
			label := step.Name
			if strings.TrimSpace(label) == "" {
				label = fmt.Sprintf("step #%d", idx+1)
			}
			return fmt.Errorf("hook %s (%s) failed: %w", event, label, err)
		}
	}

	return nil
}

// HookEventNames is every event a `hooks` key may name, sorted.
func HookEventNames() []string {
	return slices.Sorted(maps.Keys(allowedHookEvents))
}
