package cmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"govard/internal/cli"
	"govard/internal/engine"

	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

// Every command has the events pre_<name> and post_<name>. installHookEvents
// wraps the command tree to fire them, so that a new command needs no code.

const (
	// annotationHelpOnly marks a command that only prints help; it has no events.
	annotationHelpOnly   = "govard.help-only"
	annotationHooksFired = "govard.hooks-wrapped"
)

// dispatchGroups lists the groups that read their subcommand from the
// arguments, so cobra does not know those names. Each case has its canonical
// name first.
var dispatchGroups = map[string][][]string{
	"db":       {{"connect"}, {"dump"}, {"import"}, {"top"}, {"query"}, {"info"}, {"clone-volume"}},
	"env":      {{"start"}, {"restart"}, {"stop"}, {"down"}, {"logs"}, {"pull"}, {"cleanup"}},
	"rabbitmq": {{"status"}, {"queues"}, {"cli"}},
	"svc":      {{"up"}, {"down"}, {"restart"}},
	"test":     {{"phpunit", "unit"}, {"phpstan", "static"}, {"mftf"}, {"integration"}},
	"varnish":  {{"log"}, {"stats"}, {"ban"}},
}

// builtInEvents are the command names whose events already fire from inside the
// command, so the wrapper stays silent for them.
var builtInEvents = []string{"up", "stop", "sync", "deploy", "db_connect", "db_import", "db_dump", "delete"}

// hookEventsFor is the names, without pre_ or post_, of the events that running
// cmd with args fires: canonical first, then those spelled with aliases.
func hookEventsFor(cmd *cobra.Command, args []string) []string {
	if cmd == nil || cmd.Parent() == nil || cmd.Annotations[annotationHelpOnly] != "" || asksForHelp(cmd, args) {
		return nil
	}
	path := []*cobra.Command{}
	for current := cmd; current.Parent() != nil; current = current.Parent() {
		path = append([]*cobra.Command{current}, path...)
	}
	top := path[0].Name()
	if slices.Contains([]string{"completion", "help", "hooks", "version", "__complete", "__completeNoDesc"}, top) {
		return nil
	}
	if cmd.Annotations[annotationCustomCommand] != "" {
		return nil
	}

	names := []string{""}
	for _, command := range path {
		names = joinNames(names, append([]string{command.Name()}, command.Aliases...))
	}
	leaf := cmd.Name()
	if leaf == "redis" && len(args) == 0 { // prints help
		return nil
	}
	if cases := dispatchCases(cmd); cases != nil {
		sub := dispatchArgument(leaf, args)
		idx := slices.IndexFunc(cases, func(aliases []string) bool { return slices.Contains(aliases, sub) })
		switch {
		case idx >= 0:
			names = joinNames(names, cases[idx])
		case leaf == "env" && sub == "ps":
			names = []string{"ps"}
		case leaf == "test" && sub == "":
			// Runs the framework's default suite, under the command's own name.
		default:
			return nil
		}
	}

	events := []string{}
	for _, name := range names {
		if event := engine.HookEventName(name); !slices.Contains(events, event) {
			events = append(events, event)
		}
	}
	return events
}

// dispatchCases is the subcommands cmd reads from its arguments, nil when it
// reads none. The groups sit at the root or under env; `remote test` is not one.
func dispatchCases(cmd *cobra.Command) [][]string {
	if parent := cmd.Parent(); parent != cmd.Root() && parent.Name() != "env" {
		return nil
	}
	return dispatchGroups[cmd.Name()]
}

func joinNames(prefixes, names []string) []string {
	joined := []string{}
	for _, prefix := range prefixes {
		for _, name := range names {
			joined = append(joined, strings.TrimSpace(prefix+" "+name))
		}
	}
	return joined
}

func dispatchArgument(group string, args []string) string {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		if group == "db" || group == "test" {
			return strings.ToLower(strings.TrimSpace(arg))
		}
		return arg
	}
	return ""
}

// asksForHelp reports the help requests that a command which parses no flags
// answers itself.
func asksForHelp(cmd *cobra.Command, args []string) bool {
	if !cmd.DisableFlagParsing {
		return false
	}
	// The root shortcuts take a bare `help` anywhere, the rest only first.
	shortcut := cmd.Parent() == cmd.Root() && slices.Contains([]string{"down", "logs", "ps", "restart"}, cmd.Name())
	for i, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "-h" || arg == "--help" || (arg == "help" && (i == 0 || shortcut)) {
			return true
		}
	}
	return false
}

// commandEvents maps every event a command fires, without pre_ or post_, to the
// event under the command's own name.
func commandEvents(root *cobra.Command) map[string]string {
	events := map[string]string{}
	add := func(command *cobra.Command, args []string) {
		names := hookEventsFor(command, args)
		for _, event := range names {
			events[event] = names[0]
		}
	}
	var visit func(*cobra.Command)
	visit = func(command *cobra.Command) {
		for _, child := range command.Commands() {
			visit(child)
		}
		if !command.Runnable() {
			return
		}
		cases := dispatchCases(command)
		if cases == nil {
			// redis fires only with arguments.
			add(command, []string{"x"})
			return
		}
		for _, aliases := range cases {
			for _, alias := range aliases {
				add(command, []string{alias})
			}
		}
		if command.Name() == "env" {
			add(command, []string{"ps"})
		}
		add(command, nil)
	}
	visit(root)
	return events
}

// installHookEvents wraps every command once, before cobra runs.
func installHookEvents(root *cobra.Command) {
	for _, child := range root.Commands() {
		installHookEvents(child)
	}
	run, runE := root.Run, root.RunE
	if root.Annotations[annotationHooksFired] != "" || (run == nil && runE == nil) {
		return
	}
	if runE == nil {
		runE = func(cmd *cobra.Command, args []string) error {
			run(cmd, args)
			return nil
		}
		root.Run = nil
	}
	if root.Annotations == nil {
		root.Annotations = map[string]string{}
	}
	root.Annotations[annotationHooksFired] = "true"
	root.RunE = func(cmd *cobra.Command, args []string) error {
		return runWithHooks(cmd, args, runE)
	}
}

// insideWrappedCommand is set while a command runs, so that one it calls in
// process fires no events of its own.
var insideWrappedCommand bool

func runWithHooks(cmd *cobra.Command, args []string, run func(*cobra.Command, []string) error) error {
	if insideWrappedCommand {
		return run(cmd, args)
	}
	insideWrappedCommand = true
	defer func() { insideWrappedCommand = false }()

	events := hookEventsFor(cmd, args)
	if len(events) == 0 || slices.Contains(builtInEvents, events[0]) || engine.HooksSkipped() {
		return run(cmd, args)
	}
	if cmd.Parent().Name() == vscodeCmd.Name() {
		// Editors start these from any subdirectory, and they move to the project
		// root themselves; its hooks have to be found first.
		if project, err := findProjectRootUpward(); err == nil {
			_ = os.Chdir(project)
		}
	}
	root, err := os.Getwd()
	if err != nil {
		return run(cmd, args)
	}
	profile, _ := cmd.Flags().GetString("profile")

	if err := runCommandHooks(cmd.ErrOrStderr(), root, profile, "pre_", events, ""); err != nil {
		return err
	}
	runErr := run(cmd, args)
	status := "success"
	if runErr != nil {
		status = "failure"
	}
	hookErr := runCommandHooks(cmd.ErrOrStderr(), root, profile, "post_", events, status)
	if runErr == nil {
		if asJSON, _ := cmd.Flags().GetBool("json"); asJSON && hookErr != nil {
			return reportAfterDocument(cmd, hookErr)
		}
		return hookErr
	}
	if hookErr != nil {
		pterm.Warning.WithWriter(cmd.ErrOrStderr()).Printf("%v\n", hookErr)
	}
	return runErr
}

// reportAfterDocument prints err to stderr when a JSON document is already on
// stdout: an error envelope after it would make two.
func reportAfterDocument(cmd *cobra.Command, err error) error {
	pterm.Error.WithWriter(cmd.ErrOrStderr()).Println(err)
	return &reportedExitError{error: err, code: cli.Code(err)}
}

// runCommandHooks fires one phase of a command's events. All output goes to
// stderr, so that the command's stdout stays parseable.
func runCommandHooks(stderr io.Writer, root, profile, phase string, events []string, status string) error {
	names := make([]string, len(events))
	for i, event := range events {
		names[i] = phase + event
	}
	if engine.HookCommandActive(names[0]) {
		return nil
	}

	// Loaded on each phase: the command may have written the config.
	config, inProject, err := loadHookConfig(root, profile)
	if err != nil {
		// A broken config must not block doctor, which explains it.
		if engine.HookFileExists(root, names) {
			pterm.Warning.WithWriter(stderr).Printf("Skipping %s hooks, the project config does not load: %v\n", names[0], err)
		}
		return nil
	}
	err = engine.RunHooks(config, engine.HookRun{
		Event: names[0], Aliases: names[1:], Status: status, Root: root,
		OutsideProject: !inProject, Stdout: stderr, Stderr: stderr,
	})
	if err != nil {
		return fmt.Errorf("%s hooks failed: %w", names[0], err)
	}
	return nil
}

// loadHookConfig reads the config of the project at root; outside a project it
// is empty, and only global hooks apply.
func loadHookConfig(root, profile string) (engine.Config, bool, error) {
	if _, err := os.Stat(filepath.Join(root, engine.BaseConfigFile)); err != nil {
		return engine.Config{}, false, nil
	}
	config, _, err := engine.LoadConfigFromDirWithProfile(root, true, engine.ResolveEffectiveProfile(root, profile))
	return config, true, err
}
