// Package deploy implements Govard's deployment pipeline: a neutral, ordered
// task model, the plan that composes a framework recipe with project hooks, and
// the executor that runs each step on a target host.
//
// The package is deliberately framework-agnostic. It never branches on a
// framework name: a framework contributes behaviour by returning a Recipe, and
// a project contributes behaviour by anchoring hooks on task ids, stage aliases
// or other hooks.
package deploy

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"govard/internal/engine"
)

// ErrInvalidConfiguration marks a value that came from the project's
// configuration and cannot be used.
//
// It exists so the CLI can map it to the configuration exit code (4) while a bad
// *flag* stays a usage error (2): one is fixed by editing `.govard.yml`, the
// other by editing the command line.
var ErrInvalidConfiguration = errors.New("invalid deploy configuration")

// ErrUnknownRemote marks a remote name the project does not configure.
//
// It is deliberately narrower than "the target could not be reached". A name that
// is not in `.govard.yml` is fixed by editing the file, which is what the
// configuration exit code (4) means; a name that *is* configured and whose target
// refuses the connection is an execution failure, and the two must never be
// merged — a script that branches on the exit code is being told which one it is.
var ErrUnknownRemote = errors.New("unknown remote")

// Publish strategies. A remote may declare one explicitly; `auto` lets the
// engine decide from the layout the server actually has.
const (
	PublishAuto    = "auto"
	PublishSymlink = "symlink"
	PublishInPlace = "in_place"
)

// Build modes. `auto` resolves by presence, never by sniffing the environment:
// an artifact directory means the caller already built one.
const (
	BuildAuto     = "auto"
	BuildServer   = "server"
	BuildArtifact = "artifact"
)

// Defaults applied when neither the project nor the remote configures a value.
const (
	DefaultCommandTimeout = 30 * time.Minute
	DefaultVerifyTimeout  = 30 * time.Second
	// DefaultLockStaleAfter is how old a deploy lock must be before
	// `deploy unlock` releases it without --force.
	DefaultLockStaleAfter = 2 * time.Hour
	// DefaultMaintenanceTimeout bounds one step inside an open maintenance
	// window (spec 7.3). It is deliberately far below DefaultCommandTimeout:
	// nothing in the window should be slow, and a stalled rsync there is what
	// leaves a site down.
	DefaultMaintenanceTimeout = 15 * time.Minute
)

// Overrides carries the CLI flag values for one invocation. Zero values mean
// "not set", so a flag can always be distinguished from an explicit default.
type Overrides struct {
	// ProjectRoot is the checkout this run belongs to; empty means the working
	// directory.
	ProjectRoot        string
	Branch             string
	Revision           string
	Tag                string
	Build              string
	ArtifactDir        string
	Publish            string
	KeepReleases       int
	Verify             *bool
	DBBackup           *bool
	Lock               *bool
	IgnoreDeployerLock bool
	CommandTimeout     time.Duration
	Resume             bool
	From               string
	Force              bool
	Yes                bool
	JSON               bool
	Verbose            bool
}

// Options is the fully resolved configuration for one deploy run: recipe
// defaults, then the project deploy block, then the per-remote override block,
// then the flags.
type Options struct {
	// ProjectRoot is the checkout this run belongs to; empty means the working
	// directory.
	ProjectRoot string
	Branch      string
	Revision    string
	Tag         string
	Repository  string
	// Build is the resolved build mode: BuildServer or BuildArtifact. `auto`
	// never reaches a caller, because a mode that still has to be decided is
	// not a mode.
	Build         string
	ArtifactDir   string
	Publish       string
	KeepReleases  int
	Verify        bool
	VerifyURL     string
	VerifyTimeout time.Duration
	// VerifyFollowRedirects and VerifyRejectPaths shape the HTTP check: the
	// engine reads them, never a framework name.
	VerifyFollowRedirects bool
	VerifyRejectPaths     []string
	// LockStaleAfter is how old a deploy lock must be for `deploy unlock` to
	// release it without --force.
	LockStaleAfter time.Duration
	// MaintenanceTimeout bounds a step that runs with the site in maintenance
	// mode. It is much smaller than CommandTimeout on purpose: a step inside the
	// window that is slow is keeping the site down, so it must fail fast. A
	// database dump on a large database is the one step that may need it raised.
	MaintenanceTimeout time.Duration
	DBBackup           bool
	// DBBackupProbe is the recipe's dump-tool probe, layered in by the command
	// layer so the preflight can run it. It is never read from configuration.
	DBBackupProbe DBBackupProbe
	// SkipLock disables locking. It is stated as a skip rather than as "take
	// the lock" so that the zero value is the safe one: an Options built
	// without resolving the CLI flags takes the lock, which is the behaviour a
	// deploy must never lose by accident.
	SkipLock           bool
	IgnoreDeployerLock bool
	CommandTimeout     time.Duration
	Resume             bool
	From               string
	Force              bool
	Yes                bool
	JSON               bool
	Verbose            bool
	Settings           map[string]any
	// RawSettings names the settings that are shell fragments and must reach a
	// command template verbatim. It is filled from the recipe's declarations
	// (SettingCommand) by WithRecipeDefaults, so a recipe states once which of
	// its settings are commands.
	RawSettings map[string]bool
	Hooks       []engine.DeployHookConfig
}

// ResolveOptions resolves one remote's effective deploy options.
func ResolveOptions(cfg engine.Config, remote string, over Overrides) (Options, error) {
	opts, name, err := resolveBaseOptions(cfg, remote, over)
	if err != nil {
		return Options{}, err
	}

	// Mutual exclusion applies to the flags only. A configured `branch` plus an
	// explicit `--revision` is the normal CI invocation: the branch is the ref
	// the target fetches, the revision is the exact commit to check out.
	if err := ValidateSourceSelector(over); err != nil {
		return Options{}, err
	}
	if opts.Branch == "" && opts.Tag == "" && opts.Revision == "" {
		return Options{}, fmt.Errorf("%w: remote %q has no branch configured and no --branch, --revision or --tag was given", ErrInvalidConfiguration, name)
	}
	if !isKnownPublishStrategy(opts.Publish) {
		return Options{}, fmt.Errorf("%w: unsupported publish strategy %q on remote %q; use %s, %s or %s", ErrInvalidConfiguration, opts.Publish, name, PublishAuto, PublishSymlink, PublishInPlace)
	}
	return opts, nil
}

// ResolveReadOptions resolves one remote's effective options for commands that
// only read the target (`releases`, `status`, `unlock`). They need the host,
// the timeouts and the lock settings, but no source selector: a remote with no
// branch configured is still readable.
func ResolveReadOptions(cfg engine.Config, remote string, over Overrides) (Options, error) {
	opts, _, err := resolveBaseOptions(cfg, remote, over)
	if err != nil {
		return Options{}, err
	}
	return opts, nil
}

// resolveBaseOptions resolves everything a source selector does not decide:
// the remote lookup, the layered configuration, and the flag overrides. Both
// ResolveOptions and ResolveReadOptions share it so a read command sees the
// same timeouts and lock settings a deploy would use.
func resolveBaseOptions(cfg engine.Config, remote string, over Overrides) (Options, string, error) {
	name := strings.ToLower(strings.TrimSpace(remote))
	var remoteCfg engine.RemoteConfig
	if name == SandboxRemoteName {
		resolved, _, err := sandboxRemoteForConfig(cfg, over.ProjectRoot)
		if err != nil {
			return Options{}, "", err
		}
		remoteCfg = resolved
	} else {
		found, ok := cfg.Remotes[name]
		if !ok {
			return Options{}, "", errUnknownRemote(remote, cfg)
		}
		remoteCfg = found
	}

	effective := cfg.Deploy
	if remoteCfg.Deploy != nil {
		effective = mergeDeployConfig(cfg.Deploy, *remoteCfg.Deploy)
	}

	opts := Options{
		ProjectRoot:           over.ProjectRoot,
		Branch:                effective.Branch,
		Repository:            effective.Repository,
		Publish:               effective.Publish,
		KeepReleases:          effective.KeepReleasesOr(),
		Verify:                true,
		DBBackup:              effective.DBBackup,
		VerifyURL:             effective.Verify.URL,
		VerifyTimeout:         DefaultVerifyTimeout,
		VerifyFollowRedirects: effective.Verify.FollowRedirects,
		CommandTimeout:        DefaultCommandTimeout,
		LockStaleAfter:        DefaultLockStaleAfter,
		MaintenanceTimeout:    DefaultMaintenanceTimeout,
		Settings:              mergedSettings(effective.Settings),
		Hooks:                 effective.Hooks,
	}

	if raw := strings.TrimSpace(effective.Verify.Timeout); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return Options{}, "", fmt.Errorf("%w: deploy.verify.timeout: %v", ErrInvalidConfiguration, err)
		}
		opts.VerifyTimeout = parsed
	}
	if raw := strings.TrimSpace(effective.CommandTimeout); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return Options{}, "", fmt.Errorf("%w: deploy.command_timeout: %v", ErrInvalidConfiguration, err)
		}
		opts.CommandTimeout = parsed
	}
	if raw := strings.TrimSpace(effective.LockStaleAfter); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return Options{}, "", fmt.Errorf("%w: deploy.lock_stale_after: %v", ErrInvalidConfiguration, err)
		}
		opts.LockStaleAfter = parsed
	}
	if raw := strings.TrimSpace(effective.MaintenanceTimeout); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return Options{}, "", fmt.Errorf("%w: deploy.maintenance_timeout: %v", ErrInvalidConfiguration, err)
		}
		opts.MaintenanceTimeout = parsed
	}

	// Flags win over every configuration layer.
	if over.Branch != "" {
		opts.Branch = over.Branch
	}
	opts.Revision, opts.Tag = over.Revision, over.Tag
	if over.Publish != "" {
		opts.Publish = over.Publish
	}
	if opts.Publish == "" {
		opts.Publish = PublishAuto
	}

	// Build mode. The flag wins, the project's deploy.artifact_dir is the
	// fallback, and the default resolves by presence: an artifact directory
	// means "somebody already built this".
	opts.ArtifactDir = strings.TrimSpace(over.ArtifactDir)
	if opts.ArtifactDir == "" {
		opts.ArtifactDir = strings.TrimSpace(effective.ArtifactDir)
	}
	build, err := ResolveBuildMode(over.Build, opts.ArtifactDir)
	if err != nil {
		return Options{}, "", err
	}
	opts.Build = build
	if over.KeepReleases > 0 {
		opts.KeepReleases = over.KeepReleases
	}
	if over.Verify != nil {
		opts.Verify = *over.Verify
	}
	if over.DBBackup != nil {
		opts.DBBackup = *over.DBBackup
	}
	if over.Lock != nil {
		opts.SkipLock = !*over.Lock
	}
	opts.IgnoreDeployerLock = over.IgnoreDeployerLock
	if over.CommandTimeout > 0 {
		opts.CommandTimeout = over.CommandTimeout
	}
	opts.Resume = over.Resume
	opts.From = strings.TrimSpace(over.From)
	opts.Force, opts.Yes, opts.JSON, opts.Verbose = over.Force, over.Yes, over.JSON, over.Verbose
	return opts, name, nil
}

// ResolveOptionsForTest exposes ResolveOptions to tests in other packages, which
// cannot call an unexported production helper across packages.
func ResolveOptionsForTest(cfg engine.Config, remote string, over Overrides) (Options, error) {
	return ResolveOptions(cfg, remote, over)
}

func isKnownPublishStrategy(value string) bool {
	switch value {
	case PublishAuto, PublishSymlink, PublishInPlace:
		return true
	default:
		return false
	}
}

// ResolveBuildMode turns the raw `--build` value into the mode the pipeline
// runs. `auto` resolves by presence: a supplied artifact directory means the
// build already happened, so there is nothing to guess about the environment.
//
// An explicit `artifact` without a directory is refused rather than silently
// downgraded to a server build: the operator asked for a mode the run cannot
// deliver, and building on the server instead is exactly the outcome the mode
// exists to avoid.
func ResolveBuildMode(requested, artifactDir string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(requested))
	if mode == "" {
		mode = BuildAuto
	}
	switch mode {
	case BuildAuto:
		if strings.TrimSpace(artifactDir) != "" {
			return BuildArtifact, nil
		}
		return BuildServer, nil
	case BuildServer:
		return BuildServer, nil
	case BuildArtifact:
		if strings.TrimSpace(artifactDir) == "" {
			return "", fmt.Errorf("--build=artifact needs an artifact to deploy: pass --artifact-dir <dir> or set deploy.artifact_dir")
		}
		return BuildArtifact, nil
	default:
		return "", fmt.Errorf("--build must be %s, %s or %s", BuildAuto, BuildServer, BuildArtifact)
	}
}

// ValidateSourceSelector refuses a flag combination the engine would have to
// guess about. It runs on the flag values (ResolveOptions) and is shared with
// the CLI layer so `deploy plan` fails the same combination the same way.
func ValidateSourceSelector(over Overrides) error {
	chosen := 0
	for _, value := range []string{over.Branch, over.Revision, over.Tag} {
		if strings.TrimSpace(value) != "" {
			chosen++
		}
	}
	if chosen > 1 {
		return fmt.Errorf("--branch, --revision and --tag are mutually exclusive")
	}
	return nil
}

// errUnknownRemote names the remotes that do exist, so a typo is fixable from
// the error alone.
//
// The sentinel supplies the class and the sentence stays as it was: the leading
// `unknown remote` is the wrapped error's own text, so nothing a caller prints
// moves when the class is added.
func errUnknownRemote(name string, cfg engine.Config) error {
	return fmt.Errorf("%w %q; configured remotes: %s", ErrUnknownRemote, name, configuredRemotes(cfg))
}

func configuredRemotes(cfg engine.Config) string {
	names := make([]string, 0, len(cfg.Remotes))
	for name := range cfg.Remotes {
		names = append(names, name)
	}
	engine.SortRemoteNames(names)
	if len(names) == 0 {
		return "(none)"
	}
	return strings.Join(names, ", ")
}

// mergeDeployConfig overlays a per-remote override block on the project block.
// Scalars win when the override sets a non-zero value; Settings merge key by
// key; Hooks replace wholesale, matching the documented list semantics of
// engine.MergeMap.
func mergeDeployConfig(project, override engine.DeployConfig) engine.DeployConfig {
	merged := project

	if override.KeepReleases > 0 {
		merged.KeepReleases = override.KeepReleases
	}
	if override.CommandTimeout != "" {
		merged.CommandTimeout = override.CommandTimeout
	}
	if override.ArtifactDir != "" {
		merged.ArtifactDir = override.ArtifactDir
	}
	if override.Repository != "" {
		merged.Repository = override.Repository
	}
	if override.Branch != "" {
		merged.Branch = override.Branch
	}
	if override.Publish != "" {
		merged.Publish = override.Publish
	}
	if override.DeployPath != "" {
		merged.DeployPath = override.DeployPath
	}
	if override.DBBackup {
		merged.DBBackup = true
	}
	if override.Verify.URL != "" {
		merged.Verify.URL = override.Verify.URL
	}
	if override.Verify.Timeout != "" {
		merged.Verify.Timeout = override.Verify.Timeout
	}
	if len(override.Hooks) > 0 {
		merged.Hooks = override.Hooks
	}
	// The capacity hint is one layer's size, not the sum of both: a sum is a
	// size computation whose result a static analyser has to treat as
	// overflowable, and a map that grows is cheaper than a security alert that
	// has to be argued about.
	merged.Settings = make(map[string]any, len(project.Settings))
	for key, value := range project.Settings {
		merged.Settings[key] = value
	}
	for key, value := range override.Settings {
		merged.Settings[key] = value
	}
	return merged
}

func mergedSettings(settings map[string]any) map[string]any {
	merged := make(map[string]any, len(settings))
	for key, value := range settings {
		merged[key] = value
	}
	return merged
}

// WithRecipeDefaults layers a recipe's defaults *under* the project's resolved
// settings: a key the project configured always wins, and a key it did not is
// filled from the recipe. Lists are replaced, not appended, matching the list
// semantics the configuration merge already documents.
//
// A default declared as ArgsSpec is not written to the settings map: it is
// rendered into "<key>_args" for the command template, so a project can express
// the same value as a string, a list or a map and the recipe stays unaware.
func WithRecipeDefaults(recipe Recipe, opts Options) Options {
	if len(recipe.Defaults) == 0 {
		return opts
	}
	layered := make(map[string]any, len(opts.Settings))
	for key, value := range opts.Settings {
		layered[key] = value
	}
	raw := make(map[string]bool, 2)
	for key := range opts.RawSettings {
		raw[key] = true
	}
	for _, setting := range recipe.Settings {
		if setting.Kind == SettingCommand {
			raw[setting.Key] = true
			// A command the project did not configure still has to render as the
			// recipe's default, so the default is materialised here.
			if _, configured := layered[setting.Key]; !configured {
				if value, ok := recipe.Defaults[setting.Key]; ok {
					layered[setting.Key] = value
				}
			}
		}
	}

	for key, value := range recipe.Defaults {
		spec, isArgs := value.(ArgsSpec)
		if !isArgs {
			if _, configured := layered[key]; !configured {
				layered[key] = value
			}
			continue
		}
		configured := layered[key]
		if configured == nil {
			switch {
			case spec.DefaultFrom != "":
				// The sibling is read as configured, not as rendered: a project
				// that set the frontend languages gets them for the backend too,
				// and one that set nothing gets no language flag for either.
				configured = layered[spec.DefaultFrom]
			case spec.Default != nil:
				configured = spec.Default
			}
		}
		layered[key+"_args"] = RenderSettingArgs(spec, configured)
	}
	opts.Settings = layered
	opts.RawSettings = raw
	return opts
}
