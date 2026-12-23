package cmd

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"govard/internal/conventions"
	"govard/internal/engine"

	"github.com/pterm/pterm"
)

type SyncExecutionOptions struct {
	Files      bool
	Media      string
	DB         bool
	Delete     bool
	Resume     bool
	NoCompress bool
	NoNoise    bool
	NoPII      bool
	Path       string
	Include    []string
	Exclude    []string
	// PlanOnly marks a --plan review: a remote DB credential probe that fails
	// then degrades into a plan that says so, instead of failing the review.
	PlanOnly bool
}

const (
	MediaSyncNone      = "none"
	MediaSyncMinimal   = "minimal"
	MediaSyncOptimized = "optimized"
	MediaSyncAll       = "all"
)

const (
	SyncScopeFiles = "Files"
	SyncScopeMedia = "Media"
	SyncScopeDB    = "DB"
)

// Descriptions and Commands are display-only text for plans and the
// confirmation prompt. Commands may carry redacted placeholders (for example
// the DB password as ***), so they must never be executed; execution uses
// RsyncCommands and DatabaseActions, which hold the real commands.
type SyncExecutionPlan struct {
	Descriptions    []string
	RsyncScopes     []string
	Commands        []string
	RsyncCommands   []*exec.Cmd
	DatabaseActions []func() error
}

// stderr is where the decorated progress output goes; stdout carries the
// machine-readable plan.
func buildSyncExecutionPlan(config engine.Config, endpoints ResolvedSyncEndpoints, opts SyncExecutionOptions, stderr io.Writer) (SyncExecutionPlan, error) {
	plan := SyncExecutionPlan{
		Descriptions: []string{},
	}

	if opts.Files {
		sourcePath := endpoints.Source.RootPath
		destinationPath := endpoints.Destination.RootPath
		if strings.TrimSpace(opts.Path) != "" {
			sourcePath = filepath.Join(endpoints.Source.RootPath, opts.Path)
			destinationPath = filepath.Join(endpoints.Destination.RootPath, opts.Path)
			if endpoints.Destination.IsLocal {
				if err := os.MkdirAll(filepath.Dir(destinationPath), conventions.DefaultDirPerm); err != nil {
					return SyncExecutionPlan{}, fmt.Errorf("failed to create destination parent directory: %w", err)
				}
			}
		}
		excludes := append([]string{}, opts.Exclude...)
		if opts.NoNoise {
			excludes = append(excludes, getSyncNoiseExcludes(config.Framework)...)
		}
		if opts.Delete {
			// --delete removes anything the source does not have, and a deploy
			// release has no .git/, .env or node_modules/. The protected list is
			// framework independent and holds on either endpoint: wiping a
			// laptop's history and wiping a server's auth.json are both
			// unrecoverable.
			excludes = append(excludes, engine.GetSyncProtectedExcludes(config.Framework)...)
		}

		rsyncCmd, _, err := buildRsyncForEndpoints(
			endpoints.Source,
			endpoints.Destination,
			sourcePath,
			destinationPath,
			isSyncingDirectory(opts.Path, sourcePath, destinationPath, endpoints.Source.IsLocal, endpoints.Destination.IsLocal),
			opts.Delete,
			opts.Resume,
			opts.NoCompress,
			opts.Include,
			excludes,
		)
		if err != nil {
			return SyncExecutionPlan{}, err
		}
		plan.RsyncCommands = append(plan.RsyncCommands, rsyncCmd)
		plan.Descriptions = append(plan.Descriptions, "Syncing files and source code...")
		plan.RsyncScopes = append(plan.RsyncScopes, SyncScopeFiles)
		plan.Commands = append(plan.Commands, rsyncCmd.String())
	}

	if opts.Media != "" {
		if opts.Media == MediaSyncNone {
			// Skip media sync entirely if mode is "none"
			return plan, nil
		}

		excludes := append([]string{}, opts.Exclude...)
		excludes = append(excludes, engine.GetFrameworkMediaExcludes(config.Framework, opts.Media)...)
		if opts.Delete {
			// Media has the same destructive mode as files, so it carries the same
			// protection: a media --delete pull must not remove the project's
			// source control, secrets or local-only framework files either.
			excludes = append(excludes, engine.GetSyncProtectedExcludes(config.Framework)...)
		}

		rsyncCmd, _, err := buildRsyncForEndpoints(
			endpoints.Source,
			endpoints.Destination,
			endpoints.Source.MediaPath,
			endpoints.Destination.MediaPath,
			true,
			opts.Delete,
			opts.Resume,
			opts.NoCompress,
			opts.Include,
			excludes,
		)
		if err != nil {
			return SyncExecutionPlan{}, err
		}
		plan.RsyncCommands = append(plan.RsyncCommands, rsyncCmd)
		plan.Descriptions = append(plan.Descriptions, "Syncing media and static assets...")
		plan.RsyncScopes = append(plan.RsyncScopes, SyncScopeMedia)
		plan.Commands = append(plan.Commands, rsyncCmd.String())
	}

	if opts.DB {
		dbDesc, action, err := buildDatabaseSyncAction(config, endpoints.Source, endpoints.Destination, opts.NoNoise, opts.NoPII, opts.PlanOnly, stderr)
		if err != nil {
			return SyncExecutionPlan{}, err
		}
		plan.Descriptions = append(plan.Descriptions, "Synchronizing database...")
		plan.Commands = append(plan.Commands, dbDesc)
		plan.DatabaseActions = append(plan.DatabaseActions, action)
	}

	return plan, nil
}

func evaluateSyncPolicy(endpoints ResolvedSyncEndpoints, opts SyncExecutionOptions) ([]string, error) {
	if endpoints.Source.Name == endpoints.Destination.Name {
		return nil, fmt.Errorf("source and destination must be different environments (both were '%s')", endpoints.Source.Name)
	}
	if endpoints.Source.IsLocal == endpoints.Destination.IsLocal {
		return nil, fmt.Errorf("synchronization is currently only supported between local and remote environments")
	}
	if !endpoints.Destination.IsLocal {
		if blocked, reason := engine.RemoteWriteBlocked(endpoints.Destination.Name, endpoints.Destination.RemoteCfg); blocked {
			return nil, fmt.Errorf("destination remote '%s' is Write-protected: %s", endpoints.Destination.Name, reason)
		}
	}

	if opts.Files {
		if err := ensureSyncCapability(endpoints, engine.RemoteCapabilityFiles); err != nil {
			return nil, err
		}
	}
	if opts.Media != "" {
		if err := ensureSyncCapability(endpoints, engine.RemoteCapabilityMedia); err != nil {
			return nil, err
		}
	}
	if opts.DB {
		if err := ensureSyncCapability(endpoints, engine.RemoteCapabilityDB); err != nil {
			return nil, err
		}
	}

	warnings := []string{}
	if opts.Path != "" && (opts.Media != "" || opts.DB) {
		warnings = append(warnings, "Path filter only applies to file synchronization; media and database will use full configured paths.")
	}
	if opts.Files && strings.TrimSpace(opts.Path) == "" {
		if opts.Delete {
			warnings = append(warnings, "No --path specified: the ENTIRE project root will be synced, and --delete is enabled — files outside any single subfolder may be permanently removed. Re-run with -p/--path if you meant to target a specific path.")
		} else {
			warnings = append(warnings, "No --path specified: the ENTIRE project root will be synced, not a subfolder. Re-run with -p/--path if you meant to target a specific path.")
		}
	}
	if len(opts.Include) > 0 && !opts.Files && opts.Media == "" {
		warnings = append(warnings, "Include patterns are only applicable to file or media rsync operations.")
	}
	if len(opts.Exclude) > 0 && !opts.Files && opts.Media == "" {
		warnings = append(warnings, "Exclude patterns are only applicable to file or media rsync operations.")
	}
	if opts.Resume && !opts.Files && opts.Media == "" {
		warnings = append(warnings, "Resume mode is only applicable to file or media rsync operations.")
	}
	if opts.NoCompress && !opts.Files && opts.Media == "" {
		warnings = append(warnings, "Compression settings are only applicable to file or media rsync operations.")
	}
	if !endpoints.Destination.IsLocal {
		warnings = append(warnings, fmt.Sprintf("action Required: This operation will overwrite files on the remote destination '%s'", endpoints.Destination.Name))
	}
	if opts.Delete {
		warnings = append(warnings, "Caution: Delete mode is enabled. Files on the destination that do not exist on the source will be permanently removed.")
	}
	if opts.DB {
		warnings = append(warnings, "Warning: The destination database will be entirely overwritten with data from the source.")
	}
	return warnings, nil
}

// createLocalMediaParent makes the directory rsync puts the media directory in:
// rsync creates the last path component only.
func createLocalMediaParent(endpoints ResolvedSyncEndpoints, opts SyncExecutionOptions) error {
	if !endpoints.Destination.IsLocal || opts.Media == "" || opts.Media == MediaSyncNone {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(endpoints.Destination.MediaPath), conventions.DefaultDirPerm); err != nil {
		return fmt.Errorf("failed to create the parent of the media directory: %w", err)
	}
	return nil
}

// movedMediaWarning names the media directory a project still has where the
// framework's media used to be, because the sync no longer covers it.
func movedMediaWarning(config engine.Config, endpoints ResolvedSyncEndpoints, opts SyncExecutionOptions) string {
	manifest, _ := engine.GetFrameworkManifestConfig(config.Framework)
	old := manifest.Paths.UnrecordedSnapshotMedia
	if old == "" || config.MediaPath != "" || opts.Media == "" || opts.Media == MediaSyncNone {
		return ""
	}
	for _, endpoint := range []SyncEndpoint{endpoints.Source, endpoints.Destination} {
		if !endpoint.IsLocal {
			continue
		}
		if info, err := os.Stat(filepath.Join(endpoint.RootPath, filepath.FromSlash(old))); err == nil && info.IsDir() {
			return fmt.Sprintf("Media now syncs %s, not %s. If this project keeps its media in %s, add `media_path: %s` to .govard.yml.",
				engine.ResolveLocalMediaSubpath(config), old, old, old)
		}
	}
	return ""
}

func buildSyncPlanSummary(endpoints ResolvedSyncEndpoints, execution SyncExecutionPlan, opts SyncExecutionOptions, warnings []string) []string {
	lines := []string{
		"",
		pterm.NewStyle(pterm.BgLightBlue, pterm.FgBlack, pterm.Bold).Sprint(" Synchronization Plan Review "),
		"",
		fmt.Sprintf("%s %s", pterm.LightCyan("  Source:     "), describeSyncEndpoint(endpoints.Source)),
		fmt.Sprintf("%s %s", pterm.LightCyan("  Destination:"), describeSyncEndpoint(endpoints.Destination)),
		"",
		fmt.Sprintf("%s %s", pterm.LightCyan("  Scopes:     "), strings.Join(syncScopes(opts), ", ")),
		fmt.Sprintf("%s %s", pterm.LightCyan("  Path Filter:"), syncPathFilter(opts.Path)),
		fmt.Sprintf("%s %s", pterm.LightCyan("  Includes:   "), syncPatternSummary(opts.Include)),
		fmt.Sprintf("%s %s", pterm.LightCyan("  Excludes:   "), syncPatternSummary(opts.Exclude)),
		fmt.Sprintf("%s %s", pterm.LightCyan("  Resume Mode:"), boolLabel(opts.Resume, "Enabled", "Disabled")),
		fmt.Sprintf("%s %s", pterm.LightCyan("  Compression:"), boolLabel(!opts.NoCompress, "Enabled", "Disabled")),
		fmt.Sprintf("%s %s", pterm.LightCyan("  Delete Mode:"), boolLabel(opts.Delete, "Enabled (destructive)", "Disabled")),
	}

	risk, reasons := syncRiskLevel(endpoints, opts)
	lines = append(lines, fmt.Sprintf("  Risk Level:  %s (%s)", risk, strings.Join(reasons, "; ")))

	if len(warnings) > 0 {
		lines = append(lines, "", pterm.Yellow("Policy Warnings:"))
		for _, warning := range warnings {
			lines = append(lines, "  ! "+warning)
		}
	}

	lines = append(lines, "", pterm.LightMagenta("Planned Actions:"), "")
	if len(execution.Descriptions) == 0 {
		lines = append(lines, "  (No transfer actions selected)")
		return lines
	}
	for i, description := range execution.Descriptions {
		lines = append(lines, fmt.Sprintf(" %d. %s", i+1, description))
		if i < len(execution.Commands) {
			lines = append(lines, pterm.NewStyle(pterm.FgCyan, pterm.Bold).Sprintf("    ↳ sh: %s", execution.Commands[i]))
		}
	}
	return lines
}

func buildFallbackSyncPlanSummary(source, destination string, opts SyncExecutionOptions, resolveErr error) []string {
	lines := []string{
		"",
		pterm.NewStyle(pterm.BgLightBlue, pterm.FgBlack, pterm.Bold).Sprint(" Synchronization Plan Review (Fallback) "),
		"",
		fmt.Sprintf("  Source:      %s", source),
		fmt.Sprintf("  Destination: %s", destination),
		fmt.Sprintf("  Scopes:      %s", strings.Join(syncScopes(opts), ", ")),
		fmt.Sprintf("  Path Filter: %s", syncPathFilter(opts.Path)),
		fmt.Sprintf("  Includes:    %s", syncPatternSummary(opts.Include)),
		fmt.Sprintf("  Excludes:    %s", syncPatternSummary(opts.Exclude)),
		fmt.Sprintf("  Resume Mode: %s", boolLabel(opts.Resume, "Enabled", "Disabled")),
		fmt.Sprintf("  Compression: %s", boolLabel(!opts.NoCompress, "Enabled", "Disabled")),
		fmt.Sprintf("  Delete Mode: %s", boolLabel(opts.Delete, "Enabled (destructive)", "Disabled")),
		fmt.Sprintf("  Risk Level:  %s (Endpoint details unavailable)", pterm.Yellow("MEDIUM RISK")),
		pterm.Yellow(fmt.Sprintf("Warning: Full endpoint resolution failed: %v", resolveErr)),
		"",
		"Planned Actions:",
		"",
		// No rsync command is printed here on purpose. A display-only builder drifts
		// from the argv the real builder produces, so a "planned" command that cannot be executed is worse than none: say what
		// the plan would cover and why the command itself is not available.
		" 1. The exact rsync command needs resolved endpoints; fix the remote",
		"    configuration above and re-run, or use --path to narrow the sync.",
	}
	return lines
}

func syncScopes(opts SyncExecutionOptions) []string {
	scopes := []string{}
	if opts.Files {
		scopes = append(scopes, "files")
	}
	if opts.Media != "" {
		scopes = append(scopes, fmt.Sprintf("media (%s)", opts.Media))
	}
	if opts.DB {
		scopes = append(scopes, "db")
	}
	if len(scopes) == 0 {
		return []string{"(none)"}
	}
	return scopes
}

func syncPathFilter(path string) string {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "(none)"
	}
	return trimmed
}

func syncRiskLevel(endpoints ResolvedSyncEndpoints, opts SyncExecutionOptions) (string, []string) {
	reasons := []string{"Standard file synchronization"}
	if !endpoints.Destination.IsLocal {
		reasons = append(reasons, "Writing to a remote destination")
	}
	if opts.DB {
		reasons = append(reasons, "Destination database will be overwritten")
	}
	if opts.Delete {
		reasons = append(reasons, "File deletion mode enabled")
	}

	switch {
	case opts.DB || opts.Delete:
		return pterm.Red("HIGH RISK"), reasons
	case !endpoints.Destination.IsLocal:
		return pterm.Yellow("MEDIUM RISK"), reasons
	default:
		return pterm.Green("LOW RISK"), reasons
	}
}

func boolLabel(value bool, yes, no string) string {
	if value {
		return yes
	}
	return no
}

func normalizeSyncPatterns(patterns []string) []string {
	if len(patterns) == 0 {
		return nil
	}
	normalized := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		trimmed := strings.TrimSpace(pattern)
		if trimmed == "" {
			continue
		}
		normalized = append(normalized, trimmed)
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

func syncPatternSummary(patterns []string) string {
	if len(patterns) == 0 {
		return "(none)"
	}
	return strings.Join(patterns, ",")
}

func resolveSyncResumeMode(resume bool, noResume bool) bool {
	if noResume {
		return false
	}
	return resume
}

func getSyncNoiseExcludes(framework string) []string {
	return engine.GetFrameworkSyncNoiseExcludes(framework)
}

func isSyncingDirectory(path, sourcePath, destinationPath string, sourceIsLocal, destinationIsLocal bool) bool {
	if path == "" || strings.HasSuffix(path, "/") || strings.HasSuffix(path, "\\") {
		return true
	}

	if sourceIsLocal {
		if info, err := os.Stat(sourcePath); err == nil {
			return info.IsDir()
		}
	}
	if destinationIsLocal {
		if info, err := os.Stat(destinationPath); err == nil {
			return info.IsDir()
		}
	}

	// Neither side is resolvable locally (or the path doesn't exist yet):
	// fall back to an extension check. Paths without a file extension are
	// assumed to be directories -- covers arbitrary framework paths (theme
	// folders, storage dirs, etc.) without needing a hardcoded list. A real
	// directory whose name contains a dot can still be forced with a
	// trailing slash.
	return filepath.Ext(path) == ""
}

// BuildSyncExecutionPlanForTest exposes buildSyncExecutionPlan for tests in other packages.
func BuildSyncExecutionPlanForTest(config engine.Config, endpoints ResolvedSyncEndpoints, opts SyncExecutionOptions) (SyncExecutionPlan, error) {
	return buildSyncExecutionPlan(config, endpoints, opts, os.Stderr)
}

// SyncExecutionOptionsForTest creates a SyncExecutionOptions for testing.
func SyncExecutionOptionsForTest(files bool, mediaMode string, db bool) SyncExecutionOptions {
	return SyncExecutionOptions{
		Files: files,
		Media: mediaMode,
		DB:    db,
	}
}

// BuildSyncPlanSummaryForTest exposes buildSyncPlanSummary for tests in other packages.
func BuildSyncPlanSummaryForTest(endpoints ResolvedSyncEndpoints, execution SyncExecutionPlan, opts SyncExecutionOptions) []string {
	return buildSyncPlanSummary(endpoints, execution, opts, nil)
}
