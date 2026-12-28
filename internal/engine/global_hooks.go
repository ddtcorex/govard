package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// SkipHooksEnv turns lifecycle hooks off. deploy.hooks are not affected.
const SkipHooksEnv = "GOVARD_SKIP_HOOKS"

const (
	HookStateActive   = "active"
	HookStateReplaced = "replaced"
	HookStateDisabled = "disabled"
)

// ResolvedHook is a step with the file that declares it and what the other
// layers made of it.
type ResolvedHook struct {
	HookStep
	Source string
	State  string

	// Set for a hook file only.
	path   string
	shell  string
	global bool
}

// HooksSkipped reports whether the caller turned lifecycle hooks off.
func HooksSkipped() bool {
	skipped, err := strconv.ParseBool(os.Getenv(SkipHooksEnv))
	return err == nil && skipped
}

// GlobalHooksPath is the hook file that applies to every project.
func GlobalHooksPath() string {
	return filepath.Join(GovardHomeDir(), "hooks.yml")
}

// EffectiveHooks is the global steps for event followed by the project's, which
// were already combined across its files when config was loaded.
func EffectiveHooks(config Config, event string) ([]ResolvedHook, error) {
	path := GlobalHooksPath()
	global, err := readGlobalHooks(path)
	if err != nil {
		return nil, err
	}
	hooks := layerResolvedHooks(nil, global[event], path)
	return layerResolvedHooks(hooks, config.Hooks[event], "project"), nil
}

// LayeredHooks reads every layer again, so each step keeps its own source file.
func LayeredHooks(root, profile string) (map[string][]ResolvedHook, error) {
	path := GlobalHooksPath()
	global, err := readGlobalHooks(path)
	if err != nil {
		return nil, err
	}
	layered := map[string][]ResolvedHook{}
	add := func(layer map[string][]HookStep, source string) {
		for event, steps := range layer {
			layered[event] = layerResolvedHooks(layered[event], steps, source)
		}
	}
	add(global, path)

	merged := Config{Hooks: map[string][]HookStep{}}
	for _, path := range resolveConfigLayerPathsWithProfile(root, profile) {
		hooks, err := readHookFile(path)
		if err != nil {
			return nil, err
		}
		source, relErr := filepath.Rel(root, path)
		if relErr != nil {
			source = path
		}
		add(hooks, source)
		for event, steps := range hooks {
			merged.Hooks[event] = append(merged.Hooks[event], steps...)
		}
	}
	if err := validateHooks(merged.Hooks); err != nil {
		return nil, err
	}
	return layered, nil
}

func layerResolvedHooks(earlier []ResolvedHook, steps []HookStep, source string) []ResolvedHook {
	later := make([]ResolvedHook, 0, len(steps))
	for _, step := range steps {
		state := HookStateActive
		if step.Disabled {
			state = HookStateDisabled
		}
		later = append(later, ResolvedHook{HookStep: step, Source: source, State: state})
	}
	name := func(hook ResolvedHook) string {
		if hook.State == HookStateReplaced {
			return ""
		}
		return strings.TrimSpace(hook.Name)
	}
	return combineHookSteps(earlier, later, name, func(old ResolvedHook) (ResolvedHook, bool) {
		old.State = HookStateReplaced
		return old, true
	})
}

// BaseHooks is the hooks of .govard.yml alone. A command that rewrites that
// file from the layered config puts these back, so that no other layer's steps
// move into the team's file.
func BaseHooks(root string) (map[string][]HookStep, error) {
	return readHookFile(filepath.Join(root, BaseConfigFile))
}

// readHookFile reads the `hooks` key of one file; a missing file has none.
func readHookFile(path string) (map[string][]HookStep, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	var file struct {
		Hooks map[string][]HookStep `yaml:"hooks"`
	}
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	return file.Hooks, nil
}

func readGlobalHooks(path string) (map[string][]HookStep, error) {
	hooks, err := readHookFile(path)
	if err == nil {
		err = validateHooks(hooks)
	}
	if err != nil {
		return nil, fmt.Errorf("invalid global hooks file %s: %w", path, err)
	}
	return hooks, nil
}
