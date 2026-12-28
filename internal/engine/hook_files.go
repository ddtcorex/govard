package engine

import (
	"os"
	"path/filepath"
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
			if _, err := os.Stat(filepath.Join(dir, event+".sh")); err == nil {
				return true
			}
		}
	}
	return false
}
