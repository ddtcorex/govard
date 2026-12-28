package engine

import (
	_ "embed"
	"os"
	"slices"
	"strings"
	"sync"
)

// ActiveHooksEnv holds the events now running, comma separated, so that a
// govard started by a hook does not fire the events of those commands again.
const ActiveHooksEnv = "GOVARD_ACTIVE_HOOKS"

// commandNames is every published command name. It lives here, not beside the
// commands, because the desktop binary loads configs without the CLI.
//
//go:embed command-names.txt
var commandNames string

// commandsWithoutHooks are command groups that fire no events.
var commandsWithoutHooks = []string{"completion", "help", "hooks", "version"}

// HookEventName is the event of a command name. The root shortcuts and their
// env form are one event.
func HookEventName(name string) string {
	return strings.NewReplacer(" ", "_", "-", "_").Replace(strings.TrimPrefix(name, "env "))
}

var commandHookEvents = sync.OnceValue(func() map[string]struct{} {
	events := map[string]struct{}{}
	for _, name := range strings.Split(commandNames, "\n") {
		words := strings.Fields(name)
		if len(words) == 0 || slices.Contains(commandsWithoutHooks, words[0]) {
			continue
		}
		event := HookEventName(strings.Join(words, " "))
		events["pre_"+event] = struct{}{}
		events["post_"+event] = struct{}{}
	}
	return events
})

// ValidHookEvent reports whether a `hooks` key may name the event: a built-in
// event, or pre_/post_ plus a command name.
func ValidHookEvent(name string) bool {
	if _, ok := allowedHookEvents[name]; ok {
		return true
	}
	_, ok := commandHookEvents()[name]
	return ok
}

func activeHookEvents() []string {
	return strings.FieldsFunc(os.Getenv(ActiveHooksEnv), func(r rune) bool { return r == ',' })
}

// HookCommandActive reports whether a hook up the process chain, pre_ or post_,
// belongs to the same command as event.
func HookCommandActive(event string) bool {
	_, command, _ := strings.Cut(event, "_")
	return slices.ContainsFunc(activeHookEvents(), func(active string) bool {
		_, name, _ := strings.Cut(active, "_")
		return name == command
	})
}
