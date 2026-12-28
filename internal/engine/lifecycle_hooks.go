package engine

import (
	"context"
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
	Event string
	// Aliases are older names of Event. The first name that has a step runs.
	Aliases []string
	Status  string
	// OutsideProject leaves out the project values and refuses service steps.
	OutsideProject bool
	// Root is the project the hooks describe; empty means the working directory.
	Root   string
	Stdout io.Writer
	Stderr io.Writer
}

func RunHooks(config Config, run HookRun) error {
	event, stderr := run.Event, run.Stderr
	active := ActiveHookEvents()
	if HooksSkipped() || slices.Contains(active, event) {
		return nil
	}
	wd, _ := os.Getwd()
	root := run.Root
	if root == "" {
		root = wd
	}
	steps, err := hookSteps(config, run, root)
	if err != nil {
		return err
	}
	if len(steps) == 0 {
		return nil
	}
	active = append(active, event)

	number := 0
	for _, step := range steps {
		if step.State == HookStateReplaced {
			continue
		}
		number++
		command := strings.TrimSpace(step.Run)
		if step.shell != "" {
			command = step.Run
		}
		if command == "" || step.State != HookStateActive {
			continue
		}

		vars := []string{"GOVARD_PROJECT_ROOT=" + root}
		if !run.OutsideProject {
			vars = ProjectScriptEnv(config, root)
		}
		vars = append(vars, "GOVARD_HOOK_EVENT="+event)
		if run.Status != "" {
			vars = append(vars, "GOVARD_HOOK_STATUS="+run.Status)
		}

		// A file's output never joins the command's own.
		stepRun := run
		if step.path != "" {
			stepRun.Stderr = hookWarnings(stderr)
			stepRun.Stdout = stepRun.Stderr
		}

		var err error
		service := strings.TrimSpace(step.Service)
		if service != "" {
			err = checkContainerHook(step, run)
			if err == nil {
				err = runContainerHook(config, step, service, command, root, vars, stepRun)
			}
		} else {
			cmd := exec.Command("bash", "-lc", command)
			cmd.Dir = wd
			cmd.Env = append(environWithout("GOVARD_HOOK_STATUS"), vars...)
			cmd.Env = append(cmd.Env, ActiveHooksEnv+"="+strings.Join(active, ","))
			if stepRun.Stdout != nil {
				cmd.Stdout = stepRun.Stdout
			}
			if stepRun.Stderr != nil {
				cmd.Stderr = stepRun.Stderr
			}
			err = cmd.Run()
		}
		if err == nil {
			continue
		}

		label := step.Name
		if strings.TrimSpace(label) == "" {
			label = fmt.Sprintf("step #%d", number)
		}
		where := ""
		if service != "" {
			where = " in service " + service
		}
		err = fmt.Errorf("hook %s (%s) failed%s: %w", event, label, where, err)
		if !step.Optional {
			return err
		}
		_, _ = fmt.Fprintf(hookWarnings(stderr), "Warning: optional %v\n", err)
	}

	return nil
}

// hookSteps is the steps of the first of the run's names that has a runnable
// one, with a warning for the other names that do too.
func hookSteps(config Config, run HookRun, root string) ([]ResolvedHook, error) {
	var chosen []ResolvedHook
	var name string
	var ignored []string
	for _, event := range append([]string{run.Event}, run.Aliases...) {
		steps, err := EffectiveHooks(config, event)
		if err != nil {
			return nil, err
		}
		// The global file runs before the YAML steps, the project file after.
		files, err := discoverHookFiles(root, config.Profile, event)
		if err != nil {
			return nil, err
		}
		before := 0
		for before < len(files) && files[before].global {
			before++
		}
		steps = slices.Concat(files[:before], steps, files[before:])
		if !slices.ContainsFunc(steps, func(step ResolvedHook) bool { return step.State == HookStateActive }) {
			continue
		}
		if name == "" {
			chosen, name = steps, event
		} else {
			ignored = append(ignored, event)
		}
	}
	if len(ignored) > 0 {
		_, _ = fmt.Fprintf(hookWarnings(run.Stderr), "Warning: hooks for %s run, those for %s do not\n", name, strings.Join(ignored, ", "))
	}
	return chosen, nil
}

func hookWarnings(stderr io.Writer) io.Writer {
	if stderr == nil {
		return os.Stderr
	}
	return stderr
}

// checkContainerHook reports why a container step cannot run, where the
// reason would otherwise be unclear or go unnoticed.
func checkContainerHook(step ResolvedHook, run HookRun) error {
	if run.OutsideProject {
		return fmt.Errorf("service %s needs a project (.govard.yml) in the working directory", step.Service)
	}
	if step.path == "" {
		return nil
	}
	if slices.Contains(hookEventsWithoutContainers, run.Event) {
		return fmt.Errorf("%s cannot use service: no container exists at that point", step.path)
	}
	if strings.Contains(step.Run, "\r\n") {
		return fmt.Errorf("%s has CRLF line endings; convert it to LF to run it in a container", step.path)
	}
	return nil
}

// runContainerHook runs one step through `docker compose exec`. Its stdin is
// empty: RunCompose would otherwise hand it the caller's, and a hook would
// swallow the dump of `govard db import < dump.sql`.
func runContainerHook(config Config, step ResolvedHook, service, command, root string, vars []string, run HookRun) error {
	args := []string{"exec", "-T"}
	user := strings.TrimSpace(step.User)
	if user == "" {
		user = config.ResolveProjectExecUser("")
	}
	if user != "" {
		args = append(args, "-u", user)
	}
	for _, entry := range vars {
		args = append(args, "-e", entry)
	}
	shell := step.shell
	if shell == "" {
		shell = "sh"
	}
	args = append(args, service, shell, "-c", command)

	return RunCompose(context.Background(), ComposeOptions{
		ProjectDir:  root,
		ProjectName: config.ProjectName,
		ComposeFile: ComposeFilePathWithProfile(root, config.ProjectName, config.Profile),
		Args:        args,
		Stdin:       strings.NewReader(""),
		Stdout:      run.Stdout,
		Stderr:      run.Stderr,
	})
}

// HookEventNames is every event a `hooks` key may name, sorted.
func HookEventNames() []string {
	return slices.Sorted(maps.Keys(allowedHookEvents))
}
