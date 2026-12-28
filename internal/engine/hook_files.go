package engine

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"govard/internal/conventions"
)

// Hook files run by themselves: hooks/<event>.sh in the Govard home for every
// project, and .govard/hooks/<event>.sh in one project.

const (
	HookStateCalledFromYAML = "called from YAML"
	HookStateUnknown        = "unknown"
)

const (
	hookFileExt          = ".sh"
	hookServiceHeader    = "## Service:"
	hookHeaderLines      = 20
	globalHookDirHomeRel = ".govard/hooks"
)

// hookFileDirs are the directories a hook file for root may live in, the
// global one first. A directory without .govard.yml has no project files.
func hookFileDirs(root string) (global, project string) {
	global = filepath.Join(GovardHomeDir(), "hooks")
	if _, err := os.Stat(filepath.Join(root, BaseConfigFile)); err == nil {
		project = filepath.Join(root, ProjectHooksDir)
		if filepath.Clean(project) == filepath.Clean(global) {
			project = ""
		}
	}
	return global, project
}

// HookFileExists reports whether a file for one of the events is present.
func HookFileExists(root string, events []string) bool {
	global, project := hookFileDirs(root)
	for _, dir := range []string{global, project} {
		for _, event := range events {
			if dir == "" {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, event+hookFileExt)); err == nil {
				return true
			}
		}
	}
	return false
}

// HookFileEvents is the events named by the hook files present for root,
// sorted. Files that are not pre_*.sh or post_*.sh are helpers.
func HookFileEvents(root string) []string {
	var events []string
	global, project := hookFileDirs(root)
	for _, dir := range []string{global, project} {
		if dir == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			event, isScript := strings.CutSuffix(entry.Name(), hookFileExt)
			if isScript && !entry.IsDir() && (strings.HasPrefix(event, "pre_") || strings.HasPrefix(event, "post_")) {
				events = append(events, event)
			}
		}
	}
	slices.Sort(events)
	return slices.Compact(events)
}

// DiscoverHookFiles is the hook files of event, the global one first.
func DiscoverHookFiles(root, event string) ([]ResolvedHook, error) {
	return discoverHookFiles(root, ResolveEffectiveProfile(root, ""), event)
}

func discoverHookFiles(root, profile, event string) ([]ResolvedHook, error) {
	global, project := hookFileDirs(root)
	var files []ResolvedHook
	for _, dir := range []string{global, project} {
		if dir == "" {
			continue
		}
		path := filepath.Join(dir, event+hookFileExt)
		content, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read hook file %s: %w", path, err)
		}
		file := ResolvedHook{
			HookStep: HookStep{Name: event + hookFileExt, Run: "bash " + conventions.ShellQuote(path)},
			Source:   path,
			State:    HookStateActive,
			path:     path,
			global:   dir == global,
		}
		if dir == project {
			if rel, err := filepath.Rel(root, path); err == nil {
				file.Source = rel
			}
		}
		if service := hookFileService(content); service != "" {
			file.Service, file.Run, file.shell = service, string(content), hookFileShell(content)
		}
		files = append(files, file)
	}
	if len(files) == 0 {
		return nil, nil
	}
	if !ValidHookEvent(event) {
		for i := range files {
			files[i].State = HookStateUnknown
		}
		return files, nil
	}

	layered, err := LayeredHooks(root, profile)
	if err != nil {
		return nil, err
	}
	for i, file := range files {
		// Called from any step, replaced and disabled ones included: otherwise
		// turning a step off would start its file.
		if hookFileCalled(layered, file) {
			files[i].State = HookStateCalledFromYAML
		}
		if slices.ContainsFunc(layered[event], func(step ResolvedHook) bool {
			return step.State == HookStateDisabled && strings.TrimSpace(step.Name) == file.Name
		}) {
			files[i].State = HookStateDisabled
		}
	}
	return files, nil
}

func hookFileService(content []byte) string {
	lines := bufio.NewScanner(bytes.NewReader(content))
	for i := 0; i < hookHeaderLines && lines.Scan(); i++ {
		if service, ok := strings.CutPrefix(lines.Text(), hookServiceHeader); ok {
			return strings.TrimSpace(service)
		}
	}
	return ""
}

func hookFileShell(content []byte) string {
	first, _, _ := bytes.Cut(content, []byte("\n"))
	if bytes.HasPrefix(first, []byte("#!")) && bytes.Contains(first, []byte("bash")) {
		return "bash"
	}
	return "sh"
}

func hookFileCalled(layered map[string][]ResolvedHook, file ResolvedHook) bool {
	for _, steps := range layered {
		for _, step := range steps {
			if callsHookFile(step.Run, file.Name, file.global) {
				return true
			}
		}
	}
	return false
}

// callsHookFile reports whether a command names the global or the project hook
// file. Both end in .govard/hooks/<name>; what comes before tells them apart.
func callsHookFile(command, name string, global bool) bool {
	command = strings.NewReplacer(`"`, "", `'`, "", "${", "$", "}", "").Replace(command)
	globalDirs := []string{
		filepath.Join(GovardHomeDir(), "hooks"),
		"~/" + globalHookDirHomeRel,
		"$HOME/" + globalHookDirHomeRel,
		"$GOVARD_HOME_DIR/hooks",
	}
	needle := "/hooks/" + name
	for rest, offset := command, 0; ; {
		at := strings.Index(rest, needle)
		if at < 0 {
			return false
		}
		start, end := offset+at, offset+at+len(needle)
		rest, offset = command[end:], end
		if end < len(command) && isFileNameByte(command[end]) {
			continue
		}
		from := strings.LastIndexAny(command[:start], " \t\n=;(&|<>") + 1
		dir := command[from:start] + "/hooks"
		if slices.Contains(globalDirs, dir) {
			if global {
				return true
			}
			continue
		}
		if !global && (dir == ProjectHooksDir || strings.HasSuffix(dir, "/"+ProjectHooksDir)) {
			return true
		}
	}
}

func isFileNameByte(b byte) bool {
	return b == '.' || b == '_' || b == '-' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
