package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"govard/internal/proxy"
)

// DeleteProject performs a full cleanup of a project's Govard-managed resources.
// It stops containers, removes volumes, unregisters domains from proxy and hosts,
// runs lifecycle hooks, and removes the project from the registry.
func DeleteProject(ctx context.Context, projectPath string, stdout, stderr io.Writer) error {
	projectPath = filepath.Clean(strings.TrimSpace(projectPath))
	if projectPath == "" {
		return fmt.Errorf("project path is required")
	}

	// 1. Load config (best effort)
	config, _, loadErr := LoadConfigFromDir(projectPath, true)

	// Derive project name: from config if available, otherwise from directory name
	projectName := filepath.Base(projectPath)
	var profiles []string
	entry, registered := GetProjectRegistryEntry(projectPath)
	if registered {
		// The registry remembers the name and profiles even when the project
		// directory or its config is gone.
		if entry.ProjectName != "" {
			projectName = entry.ProjectName
		}
		profiles = append(profiles, entry.Profile, entry.PreviousProfile)
	}
	if loadErr == nil && config.ProjectName != "" {
		projectName = config.ProjectName
	}
	if loadErr == nil && config.Profile != "" {
		profiles = append(profiles, config.Profile)
	}

	// Docker resources, routes and hosts belong to the project name. A moved
	// project registered at its new path still uses them.
	if owner := LiveProjectWithName(projectPath, projectName); owner != "" {
		// The compose files are named after the path, so these are its own.
		RemoveProjectArtifacts(ProjectArtifacts{Files: CollectProjectArtifacts(projectName, projectPath, profiles).Files}, stderr)
		if err := DeleteProjectRegistryEntry(projectPath); err != nil {
			return fmt.Errorf("failed to remove project from registry: %w", err)
		}
		fmt.Fprintf(stdout, "Only the registration of %s was removed. The containers, volumes and domains of %s are kept because %s uses them.\n", projectPath, projectName, owner)
		return nil
	}

	// 2. Pre-delete hooks (only if config exists)
	if loadErr == nil {
		if err := RunHooks(config, HookRun{Event: HookPreDelete, Root: projectPath, Stdout: stdout, Stderr: stderr}); err != nil {
			fmt.Fprintf(stderr, "Warning: pre-delete hooks failed: %v\n", err)
		}
	}

	// 3. Stop containers and remove volumes (down -v)
	// We use the project name explicitly to allow cleanup even if compose file is missing
	composePath := ""
	if loadErr == nil {
		path := ComposeFilePathWithProfile(projectPath, projectName, config.Profile)
		if _, err := os.Stat(path); err == nil {
			composePath = path
		}
	}

	stderr = quietStderr(stderr)
	// Compose cannot start in a directory that is gone; the by-name cleanup
	// below covers that case.
	reserved := !SafeProjectArtifactName(projectName)
	if _, statErr := os.Stat(projectPath); statErr == nil && !reserved {
		if err := RunCompose(ctx, ComposeOptions{
			ProjectDir:  projectPath,
			ProjectName: projectName,
			ComposeFile: composePath,
			Args:        []string{"down", "-v", "--remove-orphans"},
			Stdout:      stdout,
			Stderr:      stderr,
			Stdin:       os.Stdin,
		}); err != nil {
			fmt.Fprintf(stderr, "Warning: docker compose down -v: %v\n", err)
		}
	}

	// 3b. The frontend compose project, leftover containers/networks/volumes
	// and the rendered files under the Govard home. Matched by exact name only.
	residueErr := cleanupProjectResidue(ctx, projectName, projectPath, profiles, stdout, stderr)
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("project %s was not fully deleted: %w", projectName, err)
	}

	// 4. Unregister domains from proxy and hosts. Without a config the
	// registry remembers them.
	var domains []string
	if loadErr == nil {
		domains = config.AllDomains()
	} else if registered {
		domains = entry.allDomains()
	}
	used := domainsOfOtherProjects(projectPath, projectName)
	var left []string
	for _, domain := range domains {
		if domain == "" {
			continue
		}
		if used[domain] {
			fmt.Fprintf(stdout, "Kept %s: another project uses it.\n", domain)
			continue
		}
		for _, unregister := range []func(string) error{proxy.UnregisterDomain, proxy.UnregisterSearchDomain, proxy.UnregisterRabbitMQDomain} {
			if err := unregister(domain); err != nil {
				left = append(left, fmt.Sprintf("proxy route for %s: %v", domain, err))
				break
			}
		}
		// A normal user cannot write the hosts file, so that alone is no failure.
		if err := RemoveHostsEntry(domain); errors.Is(err, os.ErrPermission) {
			fmt.Fprintf(stderr, "Warning: the hosts entry for %s is still there; remove it as root: %v\n", domain, err)
		} else if err != nil {
			left = append(left, fmt.Sprintf("hosts entry for %s: %v", domain, err))
		}
	}

	// An interrupt also kills the proxy calls, which then look like a proxy that
	// is not running.
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("project %s was not fully deleted: %w", projectName, err)
	}

	// 5. Post-delete hooks (only if config exists)
	if loadErr == nil {
		if err := RunHooks(config, HookRun{Event: HookPostDelete, Root: projectPath, Stdout: stdout, Stderr: stderr}); err != nil {
			fmt.Fprintf(stderr, "Warning: post-delete hooks failed: %v\n", err)
		}
	}

	// 6. Remove from registry, unless Docker resources are left: the entry is
	// what a retry finds the project by.
	var dockerLeft *dockerCleanupError
	if !errors.As(residueErr, &dockerLeft) {
		if err := DeleteProjectRegistryEntry(projectPath); err != nil {
			return fmt.Errorf("failed to remove project from registry: %w", err)
		}
	}

	if reserved {
		left = append(left, fmt.Sprintf("Docker resources were not touched because the name %q is reserved", projectName))
	}
	if residueErr != nil {
		left = append([]string{residueErr.Error()}, left...)
	}
	if len(left) > 0 {
		return fmt.Errorf("project %s was not fully deleted: %s", projectName, strings.Join(left, "; "))
	}
	return nil
}

// LiveProjectWithName returns the path of another registered project with this
// name whose directory exists, or "".
func LiveProjectWithName(projectPath, projectName string) string {
	entries, err := ReadProjectRegistryEntries()
	if err != nil {
		return ""
	}
	for _, other := range entries {
		if other.Path == normalizeProjectRegistryPath(projectPath) || !strings.EqualFold(other.ProjectName, projectName) {
			continue
		}
		if info, err := os.Stat(other.Path); err == nil && info.IsDir() {
			return other.Path
		}
	}
	return ""
}

// domainsOfOtherProjects lists the domains every other registered project uses.
// An entry with the same name is this project under another path.
func domainsOfOtherProjects(projectPath, projectName string) map[string]bool {
	used := map[string]bool{}
	entries, err := ReadProjectRegistryEntries()
	if err != nil {
		return used
	}
	for _, other := range entries {
		if normalizeProjectRegistryPath(other.Path) == normalizeProjectRegistryPath(projectPath) || other.ProjectName == projectName {
			continue
		}
		for _, domain := range other.allDomains() {
			used[domain] = true
		}
	}
	return used
}
