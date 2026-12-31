package cmd

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"govard/internal/conventions"
	"govard/internal/engine"
	"govard/internal/frameworks"
	"govard/internal/proxy"
	"govard/internal/updater"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
	"govard/internal/runtime"
)

var upCmd = &cobra.Command{
	Annotations: map[string]string{
		runtime.AnnotationRequires: string(runtime.CapDocker),
	},
	Use:   "up [flags] [SERVICE...]",
	Short: "Start the development environment",
	Long: `Starts the Docker containers required for the current project.
It automatically handles framework detection, configuration validation,
Docker Compose blueprint rendering, host mapping, and proxy registration.

Naming services (e.g. 'govard env up php') starts only those services;
readiness checks are scoped to the requested services the same way.

The startup process follows these stages:
1. Detect: Identifies framework context from project files.
2. Validate: Checks Docker status, port conflicts, and layered config.
3. ProfileGuard: Confirms a profile switch when the active profile changes.
4. Render: Generates the specialized Docker Compose file.
5. SyncResources: Offers to clone the database volume for a new profile.
6. Pull: Pulls images unless disabled.
7. LocalImages: Rebuilds incompatible local Govard images when needed.
8. Start: Runs 'docker compose up' in detached mode.
9. Ready: Waits for the local runtime to accept requests.
10. Verify: Maps all configured domains to 127.0.0.1 and registers them with the Govard Proxy.

ProfileGuard and SyncResources are interactive prompts: confirm a profile
switch, or accept the database volume clone, before the pipeline continues.

Case Studies:
- Standard Startup: Simply run 'govard env up' to get your full stack running.
- Low Resource Mode: Use --quickstart to disable Elasticsearch, Varnish, Redis, Xdebug, and queue services.
- Fresh Install Recovery: If containers are broken, 'govard env up' re-renders and restarts them.
- Skip Auto-Configuration: Use --no-tuning to skip framework auto-configuration (Magento, etc.)`,
	Example: `  # Start the environment normally
  govard env up

  # Fast startup: skip heavy services (search, cache, queue, Xdebug)
  govard env up --quickstart

  # Start only the PHP service
  govard env up php

  # Start without framework auto-configuration
  govard env up --no-tuning`,
	RunE: runUpCommand,
}

const defaultUpReadinessTimeout = 90 * time.Second

// upReadinessProbeInterval is short on purpose: the checks run concurrently, so
// the interval is the resolution at which a service that becomes ready early is
// noticed, not the cost of a sequential walk.
var upReadinessProbeInterval = 250 * time.Millisecond

// upReadinessAbortWindow is how long a container may stay in an abort state
// right after creation before startup gives up on it. It is measured as elapsed
// time from the first observed abort, not counted in polls: a poll also costs a
// `docker inspect`, so a count would describe a window that is never the one the
// operator waits through.
const upReadinessAbortWindow = 4500 * time.Millisecond

// upReadinessAbortObservations is how many abort inspections are tolerated: the
// first one kickstarts the container, the second one decides.
const upReadinessAbortObservations = 2

// upReadinessStatePollEvery is how many probe attempts share one container
// state inspection. The probe is the cheap part and the inspection is a process
// per call, so at a 250ms interval inspecting every attempt would spawn about
// twenty `docker inspect` processes per second per service for up to 90s, to
// answer a question whose answer changes on a scale of seconds.
var upReadinessStatePollEvery = 4

// upReadinessContainerStart kicks a container that exited during startup. It is
// a seam so a unit test does not shell out to a real container name.
var upReadinessContainerStart = func(containerName string) {
	_ = exec.Command("docker", "start", containerName).Run()
}

var upReadinessSleep = time.Sleep
var upReadinessProbeRunner = func(containerName string, probeArgs []string) error {
	args := append([]string{"exec", containerName}, probeArgs...)
	cmd := exec.Command("docker", args...)
	output, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}

	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		return err
	}
	return fmt.Errorf("%w (%s)", err, trimmed)
}
var upContainerStateRunner = func(containerName string) (string, error) {
	cmd := exec.Command(
		"docker",
		"inspect",
		"-f",
		"{{.State.Status}}|{{.State.ExitCode}}|{{.State.OOMKilled}}|{{.State.Error}}|{{if .State.Health}}{{.State.Health.Status}}{{end}}",
		containerName,
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		trimmed := strings.TrimSpace(string(output))
		if trimmed == "" {
			return "", err
		}
		return "", fmt.Errorf("%w (%s)", err, trimmed)
	}
	return strings.TrimSpace(string(output)), nil
}

var upRefreshRunningProjectNames = engine.GetRunningProjectNames
var upRefreshReadProjectRegistryEntries = engine.ReadProjectRegistryEntries
var upRefreshLoadConfigFromDir = engine.LoadConfigFromDir
var upRefreshRenderBlueprint = engine.RenderBlueprint
var upRefreshRunCompose = engine.RunCompose

type upPipelineStage struct {
	Name         string
	OnFailureTip string
	Run          func() error
}

type upReadinessCheck struct {
	Service        string
	ContainerName  string
	ProbeArgs      []string
	RequireHealthy bool
}

type upContainerState struct {
	Status    string
	ExitCode  string
	OOMKilled string
	Error     string
	Health    string
}

type upRuntimeContext struct {
	Cwd           string
	Config        engine.Config
	Compose       string
	Loaded        []string
	Metadata      engine.ProjectMetadata
	Profile       string
	Quickstart    bool
	Pull          bool
	FallbackLocal bool
	RemoveOrphans bool
	ForceRecreate bool
	UpdateLock    bool
	SkipTuning    bool
	Services      []string
	ShiftInfo     *engine.ProfileShiftInfo
	Out           io.Writer
	Err           io.Writer
}

func buildUpPipelineStages(cmd *cobra.Command, context *upRuntimeContext) []upPipelineStage {
	return []upPipelineStage{
		{
			Name:         "Detect",
			OnFailureTip: "govard init",
			Run: func() error {
				context.Metadata = engine.DetectFramework(context.Cwd)
				if strings.TrimSpace(context.Metadata.Version) == "" {
					pterm.Info.Printf("Detected framework: %s\n", context.Metadata.Framework)
				} else {
					pterm.Info.Printf("Detected framework: %s (%s)\n", context.Metadata.Framework, context.Metadata.Version)
				}
				return nil
			},
		},
		{
			Name:         "Validate",
			OnFailureTip: "govard doctor",
			Run: func() error {
				var err error
				context.Config, context.Loaded, err = engine.LoadConfigFromDirWithProfile(context.Cwd, true, context.Profile)
				if err != nil {
					return fmt.Errorf("load layered config: %w", err)
				}
				rawConfig, _ := engine.LoadRawConfigFromDirWithProfile(context.Cwd, false, context.Profile)
				if warnings := engine.CollectProfileSyncWarnings(rawConfig, context.Metadata); len(warnings) > 0 {
					for _, warning := range warnings {
						pterm.Warning.Println(warning)
					}
				}
				if context.Quickstart {
					ApplyQuickstartProfile(&context.Config)
					pterm.Info.Println("Quickstart profile enabled: optional services reduced for faster first run.")
				}
				if err := engine.ValidateProjectIdentityUniqueness(context.Cwd, context.Config); err != nil {
					return err
				}
				context.Compose = engine.ComposeFilePathWithProfile(context.Cwd, context.Config.ProjectName, context.Profile)
				pterm.Info.Printf("Loaded config layers: %d\n", len(context.Loaded))
				if context.Profile != "" {
					pterm.Info.Printf("Using profile: %s\n", context.Profile)
				}
				lockWarnings, lockErr := evaluateUpLockPolicy(context.Cwd, context.Config, context.UpdateLock)
				for _, warning := range lockWarnings {
					pterm.Warning.Println(warning)
				}
				if len(lockWarnings) > 0 {
					pterm.Warning.Println("Run `govard lock check` for full lockfile compliance details.")
				}
				if lockErr != nil {
					return lockErr
				}

				if err := engine.CheckDockerStatus(cmd.Context()); err != nil {
					return fmt.Errorf("docker daemon is not ready: %w", err)
				}
				if err := engine.CheckDockerComposePlugin(cmd.Context()); err != nil {
					return err
				}

				if !engine.CheckPortForGovardProxy(cmd.Context(), "80") {
					pterm.Warning.Println("Port 80 is currently in use. Proxy routing may fail.")
				}
				if !engine.CheckPortForGovardProxy(cmd.Context(), "443") {
					pterm.Warning.Println("Port 443 is currently in use. HTTPS proxy routing may fail.")
				}
				if err := engine.CheckDiskScratchWrite(); err != nil {
					return fmt.Errorf("disk scratch check failed: %w", err)
				}
				if err := engine.CheckNetworkConnectivity(); err != nil {
					pterm.Warning.Printf("Network outbound probe failed: %v\n", err)
				}
				return nil
			},
		},
		{
			Name:         "ProfileGuard",
			OnFailureTip: "govard config profile apply",
			Run: func() error {
				shift := engine.DetectProfileShift(context.Config)
				if !shift.Shifted {
					return nil
				}

				// Clear previous_profile from registry after detection
				// This ensures shift is only processed once
				if err := engine.ClearPreviousProfile(context.Cwd); err != nil {
					pterm.Warning.Printf("Could not clear previous profile: %v\n", err)
				}

				// Prompt user for confirmation when the shift is implicit
				// (no --profile flag, not initial config, and TTY is available)
				explicitProfile := context.Profile != ""
				if !shift.IsInitial && !explicitProfile && stdinIsTerminal() {
					pterm.Warning.Printf("Profile shift detected: %s\n", shift.Reason)
					if shift.PreviousVersion != "" && shift.CurrentVersion != "" {
						pterm.Info.Printf("  Previous: %s (PHP %s)\n", shift.PreviousVersion, shift.PreviousPHP)
						pterm.Info.Printf("  Current:  %s (PHP %s)\n", shift.CurrentVersion, shift.CurrentPHP)
					}
					pterm.Info.Println("This will recreate infrastructure containers (Redis, etc.) to match the new profile.")

					proceed, promptErr := pterm.DefaultInteractiveConfirm.
						WithDefaultValue(true).
						Show("Continue with profile switch?")
					if promptErr != nil || !proceed {
						return fmt.Errorf("aborted by user")
					}
				} else if !shift.IsInitial {
					pterm.Info.Printf("Profile shift: %s. Preparing infrastructure...\n", shift.Reason)
				}

				// Pre-clean infrastructure before containers start
				engine.PrepareInfraForShift(context.Config.ProjectName, context.Config)
				context.ForceRecreate = true
				context.ShiftInfo = &shift
				return nil
			},
		},
		{
			Name:         "Render",
			OnFailureTip: "govard doctor --fix",
			Run: func() error {
				if err := engine.RunHooks(context.Config, engine.HookRun{Event: engine.HookPreUp, Stdout: context.Out, Stderr: context.Err}); err != nil {
					return fmt.Errorf("pre-up hooks failed: %w", err)
				}

				if err := engine.EnsureGlobalProxy(); err != nil {
					pterm.Warning.Printf("Govard Proxy not ready: %v\n", err)
				}

				if err := engine.RenderBlueprintWithProfile(context.Cwd, context.Config, context.Profile); err != nil {
					return fmt.Errorf("render blueprint: %w", err)
				}
				pterm.Success.Printf("Rendered compose file: %s\n", context.Compose)
				return nil
			},
		},
		{
			Name:         "SyncResources",
			OnFailureTip: "govard db clone-volume",
			Run: func() error {
				return ensureUpProfileResourceSync(context)
			},
		},
		{
			Name:         "Pull",
			OnFailureTip: "govard doctor --fix",
			Run: func() error {
				if !context.Pull {
					return nil
				}
				err := engine.RunCompose(cmd.Context(), engine.ComposeOptions{
					ProjectDir:  context.Cwd,
					ProjectName: context.Config.ProjectName,
					ComposeFile: context.Compose,
					Args:        []string{"pull", "--ignore-buildable"},
					Stdout:      context.Out,
					Stderr:      context.Err,
				})
				if err != nil {
					if !context.FallbackLocal {
						return fmt.Errorf("docker compose pull failed: %w", err)
					}

					// A single broken image must not stop the remaining pulls:
					// retry image by image so only failing ones fall back or fail.
					pterm.Warning.Printf("docker compose pull failed: %v\n", err)
					pterm.Info.Println("Retrieving project images one by one...")

					result, resilientErr := engine.RunResilientImagePullsFromCompose(cmd.Context(), context.Compose, engine.ResilientPullOptions{
						FallbackLocalBuild: true,
					}, context.Out, context.Err)
					if resilientErr != nil {
						return fmt.Errorf("docker compose pull failed: %w (resilient retry failed: %v)", err, resilientErr)
					}

					if len(result.Pulled) > 0 {
						pterm.Success.Printf("Pulled %d image(s): %s\n", len(result.Pulled), strings.Join(result.Pulled, ", "))
					}
					if len(result.ReusedLocal) > 0 {
						pterm.Success.Printf("Kept %d existing local image(s): %s\n", len(result.ReusedLocal), strings.Join(result.ReusedLocal, ", "))
					}
					if len(result.BuiltLocally) > 0 {
						pterm.Success.Printf("Local fallback built %d image(s): %s\n", len(result.BuiltLocally), strings.Join(result.BuiltLocally, ", "))
					}
					for _, failure := range result.Failed {
						pterm.Warning.Printf("Could not prepare %s: %v\n", failure.Image, failure.Err)
					}
				}
				return nil
			},
		},
		{
			Name:         "LocalImages",
			OnFailureTip: "govard doctor --fix",
			Run: func() error {
				if !context.FallbackLocal {
					return nil
				}
				built, err := engine.RebuildIncompatibleGovardImagesFromCompose(context.Compose, context.Out, context.Err)
				if err != nil {
					return fmt.Errorf("rebuild incompatible local Govard images: %w", err)
				}
				if len(built) > 0 {
					pterm.Success.Printf("Rebuilt %d incompatible local image(s): %s\n", len(built), strings.Join(built, ", "))
				}
				return nil
			},
		},
		{
			Name:         "Start",
			OnFailureTip: "govard doctor",
			Run: func() error {
				upArgs := buildUpStartArgs(context.RemoveOrphans, context.ForceRecreate, context.Services)

				err := engine.RunCompose(cmd.Context(), engine.ComposeOptions{
					ProjectDir:  context.Cwd,
					ProjectName: context.Config.ProjectName,
					ComposeFile: context.Compose,
					Args:        upArgs,
					Stdout:      context.Out,
					Stderr:      context.Err,
				})
				if err != nil {
					if !context.FallbackLocal {
						return fmt.Errorf("docker compose up failed: %w", err)
					}

					pterm.Warning.Printf("docker compose up failed: %v\n", err)
					pterm.Info.Println("Attempting local Govard image build fallback...")

					built, fallbackErr := engine.FallbackBuildMissingGovardImagesFromCompose(context.Compose, context.Out, context.Err)
					if fallbackErr != nil {
						return fmt.Errorf("docker compose up failed: %w (local fallback failed: %v)", err, fallbackErr)
					}
					if len(built) == 0 {
						return fmt.Errorf("docker compose up failed: %w", err)
					}

					pterm.Success.Printf("Local fallback built %d image(s): %s\n", len(built), strings.Join(built, ", "))
					pterm.Info.Println("Retrying docker compose up after local fallback build...")

					retryErr := engine.RunCompose(cmd.Context(), engine.ComposeOptions{
						ProjectDir:  context.Cwd,
						ProjectName: context.Config.ProjectName,
						ComposeFile: context.Compose,
						Args:        upArgs,
						Stdout:      context.Out,
						Stderr:      context.Err,
					})
					if retryErr != nil {
						return fmt.Errorf("docker compose up failed after local fallback retry: %w", retryErr)
					}
				}
				return nil
			},
		},
		{
			Name:         "Ready",
			OnFailureTip: "govard env logs php -f",
			Run: func() error {
				return waitForUpRuntimeReadiness(context.Cwd, context.Config, context.Services, defaultUpReadinessTimeout)
			},
		},
		{
			Name:         "Verify",
			OnFailureTip: "govard doctor",
			Run: func() error {
				{
					if err := FixComposerCompatibility(context.Config); err != nil {
						pterm.Warning.Printf("Could not ensure Composer version: %v\n", err)
					}
				}

				if definition, ok := frameworks.Get(context.Config.Framework); ok && definition.PostEnvironmentUp != nil {
					if err := definition.PostEnvironmentUp(context.Config); err != nil {
						pterm.Warning.Printf("Could not complete %s post-start compatibility: %v\n", definition.DisplayName, err)
					}
				}

				target := ResolveUpProxyTarget(context.Config)
				allDomains := context.Config.AllDomains()

				registration := proxy.EnvironmentRegistration{
					Domains:      allDomains,
					DomainTarget: target,
				}
				if context.Config.Stack.Features.Search {
					registration.SearchDomains = allDomains
					registration.SearchTarget = ResolveUpSearchProxyTarget(context.Config)
				}
				if context.Config.Stack.Services.Queue == conventions.ServiceRabbitMQ {
					registration.RabbitMQDomains = allDomains
					registration.RabbitMQTarget = ResolveUpRabbitMQProxyTarget(context.Config)
				}

				// One read and one write for every route family: each Caddy Admin API
				// trip is a `docker exec` round, and three separate calls also meant a
				// failure in one family still left the others written.
				proxyErr := proxy.RegisterEnvironment(registration)

				var wg sync.WaitGroup
				for _, domain := range allDomains {
					wg.Add(1)
					go func(d string) {
						defer wg.Done()
						if engine.IsDomainResolvableLocally(d) {
							pterm.Success.Printf("Domain %s already resolves locally\n", d)
						} else if err := engine.AddHostsEntry(d); err != nil {
							pterm.Warning.Printf("Could not update hosts file for %s: %v\n", d, err)
							pterm.Info.Printf("Please manually add '127.0.0.1 %s' to your hosts file.\n", d)
						} else {
							pterm.Success.Printf("Domain %s mapped to 127.0.0.1\n", d)
						}

						if proxyErr != nil {
							pterm.Warning.Printf("Could not register domain %s with Govard Proxy: %v\n", d, proxyErr)
						} else {
							pterm.Success.Printf("Domain %s registered with Govard Proxy -> %s\n", d, target)
						}
					}(domain)
				}
				wg.Wait()

				if err := waitForUpStorefrontReadiness(context.Config, context.Services); err != nil {
					pterm.Warning.Printf("%v\n", err)
				}

				if err := engine.RunHooks(context.Config, engine.HookRun{Event: engine.HookPostUp, Stdout: context.Out, Stderr: context.Err}); err != nil {
					return fmt.Errorf("post-up hooks failed: %w", err)
				}

				if err := engine.RefreshPMAActiveProjects(); err != nil {
					pterm.Warning.Printf("Could not refresh PMA active projects: %v\n", err)
				}

				if definition, ok := frameworks.Get(context.Config.Framework); ok && definition.ConfigureAfterProfileShift != nil {
					frameworkName := definition.DisplayName
					if context.SkipTuning {
						pterm.Info.Println("Skipping framework auto-configuration (--no-tuning)")
					} else if context.ShiftInfo != nil && context.ShiftInfo.Shifted && stdinIsTerminal() {
						// Prompt user for Magento tuning when shift is detected
						pterm.Info.Printf("%s environment detected.\n", frameworkName)
						pterm.Info.Printf("Reason: %s\n", context.ShiftInfo.Reason)
						proceed, _ := pterm.DefaultInteractiveConfirm.
							WithDefaultValue(true).
							WithDefaultText("Y = tune now, N = skip tuning").
							Show(fmt.Sprintf("Run %s auto-configuration?", frameworkName))
						if proceed {
							if err := definition.ConfigureAfterProfileShift(context.Config, context.ShiftInfo); err != nil {
								pterm.Warning.Printf("%s auto-configuration failed: %v\n", frameworkName, err)
							}
						} else {
							pterm.Info.Printf("%s tuning skipped. Run 'govard config auto' to configure later.\n", frameworkName)
						}
					} else if context.ShiftInfo != nil && context.ShiftInfo.Shifted {
						// Non-interactive mode: run without prompt if shift detected
						if err := definition.ConfigureAfterProfileShift(context.Config, context.ShiftInfo); err != nil {
							pterm.Warning.Printf("%s auto-configuration failed: %v\n", frameworkName, err)
						}
					}
					// No shift detected: skip ConfigureMagento entirely
				}

				return nil
			},
		},
	}
}

// resolveUpRemoveOrphans decides whether the Start stage passes
// --remove-orphans. An explicit flag always wins. Otherwise a full-stack start
// removes containers of services dropped from the compose file (for example a
// feature switched off), because compose scopes that cleanup to the project
// name and a stale container such as varnish would keep serving or holding
// ports. A start narrowed to named services leaves the rest alone.
func resolveUpRemoveOrphans(flagValue, flagChanged bool, services []string) bool {
	if flagChanged {
		return flagValue
	}
	return len(services) == 0
}

// buildUpStartArgs assembles the 'docker compose up' invocation for the Start
// stage. Named services narrow the start (and the Ready checks) to that
// subset; an empty list starts the whole stack.
func buildUpStartArgs(removeOrphans, forceRecreate bool, services []string) []string {
	upArgs := []string{"up", "-d"}
	if removeOrphans {
		upArgs = append(upArgs, "--remove-orphans")
	}
	if forceRecreate {
		upArgs = append(upArgs, "--force-recreate")
	}
	return append(upArgs, services...)
}

// filterUpReadinessChecks scopes readiness waiting to the services the
// operator named. An empty list keeps every check (full-stack start).
func filterUpReadinessChecks(checks []upReadinessCheck, services []string) []upReadinessCheck {
	if len(services) == 0 {
		return checks
	}
	wanted := make(map[string]struct{}, len(services))
	for _, service := range services {
		wanted[service] = struct{}{}
	}
	filtered := make([]upReadinessCheck, 0, len(checks))
	for _, check := range checks {
		if _, ok := wanted[check.Service]; ok {
			filtered = append(filtered, check)
		}
	}
	return filtered
}

func buildUpReadinessChecks(projectRoot string, config engine.Config) ([]upReadinessCheck, error) {
	if strings.TrimSpace(config.ProjectName) == "" {
		return nil, nil
	}

	requiresPHP := engine.RequiresPHP(config)
	checks := make([]upReadinessCheck, 0, 5)

	if requiresPHP {
		phpFPMProbe := []string{
			"php",
			"-r",
			`$s=@fsockopen("127.0.0.1",9000,$errno,$errstr,1); if($s===false){fwrite(STDERR,$errno . ":" . $errstr); exit(1);} fclose($s);`,
		}

		checks = append(checks, upReadinessCheck{
			Service:       "php",
			ContainerName: fmt.Sprintf("%s%s", config.ProjectName, conventions.PHPSuffix),
			ProbeArgs:     phpFPMProbe,
		})

		if config.Stack.Features.Xdebug {
			checks = append(checks, upReadinessCheck{
				Service:       "php-debug",
				ContainerName: fmt.Sprintf("%s%s", config.ProjectName, conventions.PHPDebugSuffix),
				ProbeArgs:     phpFPMProbe,
			})
		}

		if config.Stack.Features.Varnish {
			checks = append(checks, upReadinessCheck{
				Service:       "varnish",
				ContainerName: fmt.Sprintf("%s%s", config.ProjectName, conventions.VarnishSuffix),
				ProbeArgs:     []string{"true"},
			})
		}
	}

	if requiresPHP && (config.Stack.Features.Cache || config.Stack.Services.Cache != "none") {
		checks = append(checks, upReadinessCheck{
			Service:       "redis",
			ContainerName: fmt.Sprintf("%s%s", config.ProjectName, conventions.RedisSuffix),
			ProbeArgs:     []string{"redis-cli", "ping"},
		})
	}

	if dbService := strings.TrimSpace(config.Stack.Services.DB); dbService != "" && !strings.EqualFold(dbService, "none") {
		dbContainer := fmt.Sprintf("%s%s", config.ProjectName, conventions.DBSuffix)
		checks = append(checks, upReadinessCheck{
			Service:       "db",
			ContainerName: dbContainer,
			ProbeArgs:     dbReadinessProbeArgs(config, dbContainer),
		})
	}

	return checks, nil
}

// dbReadinessProbeArgs pings the database the way the application will reach
// it, so `env up` (and everything chained after it, like a bootstrap DB
// stream) only proceeds once a freshly-initialized engine accepts connections.
// Credentials resolve the same way `db` commands resolve them: the running
// container's environment first, framework defaults when it is not there yet.
// The probe runs through the container's `sh` because client binary names
// differ per image (`mariadb-admin` vs `mysqladmin`); both Ubuntu- and
// Debian-based database images ship a Bourne shell.
func dbReadinessProbeArgs(config engine.Config, containerName string) []string {
	credentials := resolveLocalDBCredentials(config, containerName)
	if strings.Contains(strings.ToLower(config.Stack.Services.DB), "postgres") {
		return []string{"pg_isready", "-h127.0.0.1", "-U" + credentials.Username}
	}
	admin := `if command -v mariadb-admin >/dev/null 2>&1; then DBADMIN=mariadb-admin; else DBADMIN=mysqladmin; fi`
	return []string{"sh", "-c", admin + "; " + dbReadinessPingScript(credentials.Username, credentials.Password)}
}

// dbReadinessPingScript passes the password as MYSQL_PWD instead of a -p
// argument. It is still visible in the command line of the `docker exec ... sh
// -c` on the host and of the container's `sh -c` process, because the export
// prefix is part of that script. The gain is narrower: the mysqladmin/mariadb-admin
// process itself carries no password in its argv and does not inherit it via -p.
func dbReadinessPingScript(username, password string) string {
	return mysqlPasswordExportPrefix(password) + fmt.Sprintf(`"$DBADMIN" ping -h127.0.0.1 -u%s`, engine.ShellQuote(username))
}

func readinessProbeAttempts(timeout time.Duration) int {
	if timeout <= 0 {
		return 1
	}
	if upReadinessProbeInterval <= 0 {
		return 1
	}

	attempts := int(timeout / upReadinessProbeInterval)
	if timeout%upReadinessProbeInterval != 0 {
		attempts++
	}
	if attempts < 1 {
		return 1
	}
	return attempts
}

func waitForUpRuntimeReadiness(projectRoot string, config engine.Config, services []string, timeout time.Duration) error {
	checks, err := buildUpReadinessChecks(projectRoot, config)
	if err != nil {
		return err
	}
	checks = filterUpReadinessChecks(checks, services)
	if len(checks) == 0 {
		return nil
	}

	maxAttempts := readinessProbeAttempts(timeout)

	// Announce every check before any of them starts, so the output reads as
	// "waiting for these" instead of interleaved announcements, and let each
	// completion report itself as it happens.
	upReadinessOutputMu.Lock()
	for _, check := range checks {
		pterm.Info.Printf("Waiting for %s runtime readiness...\n", check.Service)
	}
	upReadinessOutputMu.Unlock()

	var (
		waitGroup sync.WaitGroup
		firstErr  error
	)
	for _, check := range checks {
		check := check
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			if checkErr := waitForSingleUpReadinessCheck(check, maxAttempts, timeout); checkErr != nil {
				upReadinessOutputMu.Lock()
				if firstErr == nil {
					firstErr = checkErr
				}
				upReadinessOutputMu.Unlock()
			}
		}()
	}
	waitGroup.Wait()

	return firstErr
}

// upReadinessOutputMu serialises terminal output and the first-error capture:
// the checks run concurrently but the messages must not interleave inside a
// line, and pterm's global printer is shared state.
var upReadinessOutputMu sync.Mutex

func waitForSingleUpReadinessCheck(check upReadinessCheck, maxAttempts int, timeout time.Duration) error {
	var (
		lastErr       error
		lastState     upContainerState
		stateErr      error
		abortFrom     time.Time
		abortObserved int
	)

	statePollEvery := upReadinessStatePollEvery
	if statePollEvery < 1 {
		statePollEvery = 1
	}

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		// While a container is in an abort state every poll inspects it: the
		// reduced cadence reuses the previous answer, and counting a reused
		// "exited" as a second observation failed a kickstarted container on the
		// very next poll, before it could have restarted.
		if attempt == 1 || attempt%statePollEvery == 0 || abortObserved > 0 {
			lastState, stateErr = inspectUpContainerState(check.ContainerName)
		}

		if stateErr == nil && shouldAbortReadinessForContainerState(lastState) {
			if abortObserved == 0 {
				abortFrom = time.Now()
				// A container that crashed on creation is worth one kickstart:
				// this covers the entrypoint identity change crash.
				upReadinessContainerStart(check.ContainerName)
			}
			abortObserved++

			// Still aborting on the inspection after the kickstart is terminal: a
			// restarting container reports "restarting", not "exited", so this one
			// is not coming back on its own. The elapsed window is the backstop for
			// a host where inspections are sparse.
			if abortObserved >= upReadinessAbortObservations || time.Since(abortFrom) >= upReadinessAbortWindow {
				return fmt.Errorf("%s container %s is %s (exit code %s, oom=%s): %s", check.Service, check.ContainerName, lastState.Status, lastState.ExitCode, lastState.OOMKilled, engine.FirstNonEmpty(lastState.Error, "container stopped during startup"))
			}

			lastErr = fmt.Errorf("container is in state %s", lastState.Status)
		} else {
			abortObserved = 0
			abortFrom = time.Time{} // Reset once the container is not aborting

			switch {
			case check.RequireHealthy && stateErr != nil:
				lastErr = fmt.Errorf("inspect container health: %w", stateErr)
			case check.RequireHealthy && !strings.EqualFold(strings.TrimSpace(lastState.Health), "healthy"):
				lastErr = fmt.Errorf("container health is %s", engine.FirstNonEmpty(lastState.Health, "unknown"))
			case len(check.ProbeArgs) == 0:
				lastErr = nil
			default:
				lastErr = upReadinessProbeRunner(check.ContainerName, check.ProbeArgs)
			}
			if lastErr == nil {
				upReadinessOutputMu.Lock()
				pterm.Success.Printf("%s runtime is ready\n", check.Service)
				upReadinessOutputMu.Unlock()
				return nil
			}
		}

		if attempt < maxAttempts {
			upReadinessSleep(upReadinessProbeInterval)
		}
	}

	if lastErr == nil {
		lastErr = errors.New("readiness was not confirmed")
	}
	return fmt.Errorf("%s runtime did not become ready after %s: %w", check.Service, timeout, lastErr)
}

// upStorefrontProbeInterval and upStorefrontTimeout bound the wait for the
// project's own domain to answer after the stack is up. A var so a test can
// shorten it; the wait never fails the command, it warns.
var (
	upStorefrontProbeInterval = 250 * time.Millisecond
	upStorefrontTimeout       = 20 * time.Second
	// upStorefrontRootCAs returns the pool that trusts the Govard proxy and only
	// the Govard proxy. A seam so a test can aim the probe at its own TLS server.
	upStorefrontRootCAs = engine.LocalRootCAPool
	// upStorefrontRefreshCA re-extracts the root CA from the proxy when the
	// exported copy is stale. A seam so a test does not touch a container.
	upStorefrontRefreshCA = func() error {
		_, err := engine.RefreshLocalRootCAPool()
		return err
	}
	upStorefrontProbe = func(url string) error {
		// The proxy issues every project certificate from the Govard local CA, so
		// the probe verifies against that authority instead of disabling
		// verification. When the CA cannot be loaded the probe falls back to plain
		// HTTP on the same host: the proxy redirects it to HTTPS, and a redirect is
		// an answer, which is all this wait needs.
		pool, poolErr := upStorefrontRootCAs()
		scheme := "https"
		if poolErr != nil {
			scheme = "http"
		}

		client := &http.Client{
			Timeout: 3 * time.Second,
			// The redirect is the answer: following it would land on an HTTPS
			// certificate the plain-HTTP fallback has no CA for and fail.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
		if poolErr == nil {
			client.Transport = &http.Transport{
				TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
			}
		}

		if scheme == "http" {
			url = strings.Replace(url, "https://", "http://", 1)
		}

		response, err := client.Get(url)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		// Anything below 500 means the stack is serving: a redirect, 403 or 404 is
		// an application answer, while 502/503 come from a backend that is not up.
		if response.StatusCode >= 500 {
			return fmt.Errorf("storefront answered HTTP %d", response.StatusCode)
		}
		return nil
	}
)

// waitForUpStorefrontReadiness waits until the project's own domain answers, so
// `env up` does not return success while the first request still hits a 503.
// It gives up quietly after the timeout: a wait that cannot succeed must not
// turn a working environment into a failed command.
//
// A partial start (`env up redis`) does not start the storefront, so it does not
// wait for it. A certificate the Govard CA does not vouch for is not a stack that
// is still starting: the exported CA is refreshed once, and if the certificate is
// still untrusted the wait stops instead of running out its timeout.
// An expired certificate is waited for: the proxy renews it shortly after a start.
func waitForUpStorefrontReadiness(config engine.Config, services []string) error {
	domain := strings.TrimSpace(config.Domain)
	if domain == "" || len(services) > 0 {
		return nil
	}

	url := "https://" + domain + "/"
	attempts := int(upStorefrontTimeout / upStorefrontProbeInterval)
	if attempts < 1 {
		attempts = 1
	}

	var lastErr error
	refreshed := false
	started := time.Now()
	// A probe can itself take seconds (a slow DNS lookup), so the attempt count
	// alone does not hold the limit.
	for attempt := 1; attempt <= attempts && time.Since(started) < upStorefrontTimeout; attempt++ {
		lastErr = upStorefrontProbe(url)
		if lastErr == nil {
			return nil
		}
		var untrusted *tls.CertificateVerificationError
		if errors.As(lastErr, &untrusted) && !isExpiredCertificate(lastErr) {
			if refreshed {
				return fmt.Errorf("storefront at %s presented a certificate the Govard CA does not vouch for (run `govard doctor trust`): %w", url, lastErr)
			}
			refreshed = true
			_ = upStorefrontRefreshCA()
			continue
		}
		if attempt < attempts {
			upReadinessSleep(upStorefrontProbeInterval)
		}
	}
	if isExpiredCertificate(lastErr) {
		return fmt.Errorf("storefront at %s still serves an expired certificate after %s (run `govard svc restart` to have the proxy renew it): %w", url, upStorefrontTimeout, lastErr)
	}
	return fmt.Errorf("storefront at %s did not answer within %s: %w", url, upStorefrontTimeout, lastErr)
}

// isExpiredCertificate separates a certificate the proxy has yet to renew from
// one signed by an unknown CA, which waiting does not fix.
func isExpiredCertificate(err error) bool {
	var invalid x509.CertificateInvalidError
	return errors.As(err, &invalid) && invalid.Reason == x509.Expired
}

func inspectUpContainerState(containerName string) (upContainerState, error) {
	raw, err := upContainerStateRunner(containerName)
	if err != nil {
		return upContainerState{}, err
	}

	parts := strings.SplitN(raw, "|", 5)
	for len(parts) < 5 {
		parts = append(parts, "")
	}

	return upContainerState{
		Status:    strings.TrimSpace(parts[0]),
		ExitCode:  strings.TrimSpace(parts[1]),
		OOMKilled: strings.TrimSpace(parts[2]),
		Error:     strings.TrimSpace(parts[3]),
		Health:    strings.TrimSpace(parts[4]),
	}, nil
}

func shouldAbortReadinessForContainerState(state upContainerState) bool {
	switch strings.ToLower(strings.TrimSpace(state.Status)) {
	case "exited", "dead", "removing":
		return true
	default:
		return false
	}
}

func runUpPipeline(stages []upPipelineStage) error {
	total := len(stages)
	for index, stage := range stages {
		step := fmt.Sprintf("[%d/%d] %s", index+1, total, stage.Name)
		pterm.Info.Printf("%s...\n", step)

		started := time.Now()
		if err := stage.Run(); err != nil {
			err = fmt.Errorf("%s failed (%s): %w", step, time.Since(started).Round(time.Millisecond), err)
			if stage.OnFailureTip != "" {
				pterm.Info.Printf("Suggested next command: %s\n", stage.OnFailureTip)
			}
			return err
		}
		pterm.Success.Printf("%s completed (%s)\n", step, time.Since(started).Round(time.Millisecond))
	}
	return nil
}

func refreshCrossProjectRuntimeHosts(ctx context.Context, currentProjectRoot string, currentConfig engine.Config, stdout, stderr io.Writer) error {
	currentProjectName := strings.TrimSpace(currentConfig.ProjectName)
	if currentProjectName == "" {
		return nil
	}

	runningProjects, err := upRefreshRunningProjectNames(ctx)
	if err != nil || len(runningProjects) == 0 {
		return err
	}

	entries, err := upRefreshReadProjectRegistryEntries()
	if err != nil {
		return err
	}

	entryByProjectName := make(map[string]engine.ProjectRegistryEntry, len(entries))
	for _, entry := range entries {
		projectName := strings.TrimSpace(entry.ProjectName)
		if projectName == "" {
			continue
		}
		entryByProjectName[projectName] = entry
	}

	cleanCurrentRoot := filepath.Clean(strings.TrimSpace(currentProjectRoot))
	var refreshErrors []string

	for _, runningProjectName := range runningProjects {
		projectName := strings.TrimSpace(runningProjectName)
		if projectName == "" || projectName == currentProjectName {
			continue
		}

		entry, ok := entryByProjectName[projectName]
		if !ok {
			continue
		}

		projectRoot := filepath.Clean(strings.TrimSpace(entry.Path))
		if projectRoot == "" || projectRoot == cleanCurrentRoot {
			continue
		}

		projectConfig, _, loadErr := upRefreshLoadConfigFromDir(projectRoot, false)
		if loadErr != nil {
			refreshErrors = append(refreshErrors, fmt.Sprintf("%s load config: %v", projectName, loadErr))
			continue
		}

		// Targeted refresh: Only restart if the running project has explicitly
		// declared that it needs to see the current project.
		if !projectDependsOn(projectConfig, currentProjectName) {
			continue
		}

		frameworkConfig, ok := engine.GetFrameworkConfig(projectConfig.Framework)
		if !ok || frameworkConfig.Runtime != "php" {
			continue
		}

		warnRootOwnershipRisk(os.Stderr, projectRoot)
		if renderErr := upRefreshRenderBlueprint(projectRoot, projectConfig); renderErr != nil {
			refreshErrors = append(refreshErrors, fmt.Sprintf("%s render blueprint: %v", projectName, renderErr))
			continue
		}

		pterm.Info.Printf("Refreshing cross-project dependencies for %s...\n", projectName)

		args := []string{"up", "-d", "--no-deps", "php"}
		if projectConfig.Stack.Features.Xdebug {
			args = append(args, "php-debug")
		}
		composePath := engine.ComposeFilePathWithProfile(projectRoot, projectConfig.ProjectName, projectConfig.Profile)
		if composeErr := upRefreshRunCompose(ctx, engine.ComposeOptions{
			ProjectDir:  projectRoot,
			ProjectName: projectConfig.ProjectName,
			ComposeFile: composePath,
			Args:        args,
			Stdout:      stdout,
			Stderr:      stderr,
		}); composeErr != nil {
			refreshErrors = append(refreshErrors, fmt.Sprintf("%s refresh runtime hosts: %v", projectName, composeErr))
		}
	}

	if len(refreshErrors) > 0 {
		return fmt.Errorf("failed updates: %s", strings.Join(refreshErrors, "; "))
	}

	return nil
}

func projectDependsOn(config engine.Config, projectName string) bool {
	for _, host := range config.LinkedProjects {
		if strings.TrimSpace(host) == projectName {
			return true
		}
	}
	return false
}

// ResolveUpProxyTarget resolves the upstream container for proxy registration.
func ResolveUpProxyTarget(config engine.Config) string {
	target := config.ProjectName + "-web" + conventions.ReplicaSuffix
	if config.Stack.Features.Varnish {
		target = config.ProjectName + conventions.VarnishSuffix
	}
	return target
}

// ResolveUpSearchProxyTarget resolves the upstream container for the search-engine proxy route.
func ResolveUpSearchProxyTarget(config engine.Config) string {
	return config.ProjectName + conventions.ElasticsearchSuffix
}

// ResolveUpRabbitMQProxyTarget resolves the upstream container for the RabbitMQ management-UI proxy route.
func ResolveUpRabbitMQProxyTarget(config engine.Config) string {
	return config.ProjectName + conventions.RabbitMQSuffix
}

// ApplyQuickstartProfile trims optional runtime services for faster first startup.
func ApplyQuickstartProfile(config *engine.Config) {
	if config == nil {
		return
	}

	config.Stack.Features.Xdebug = false
	config.Stack.Features.Varnish = false

	config.Stack.Services.Search = "none"
	config.Stack.SearchVersion = ""
	config.Stack.Features.Search = false

	config.Stack.Services.Cache = "none"
	config.Stack.CacheVersion = ""
	config.Stack.Features.Cache = false

	config.Stack.Services.Queue = "none"
	config.Stack.QueueVersion = ""
}

func compareNumericDotVersions(left, right string) (int, bool) {
	return engine.CompareNumericDotVersions(left, right)
}

// startUpUpdateCheck starts the background release check unless stdout must stay
// a single JSON envelope: with --error-json the notice would interleave with the
// machine-readable output the caller parses.
func startUpUpdateCheck(writeJSON bool) (finish func()) {
	if writeJSON {
		return func() {}
	}
	return updater.StartUpdateCheck(Version)
}

func runUpCommand(cmd *cobra.Command, args []string) (err error) {
	// The update check runs in the background and reports only if its result is
	// already in hand when the command returns: env up must not wait on the
	// network before it starts the first container.
	finishUpdateCheck := startUpUpdateCheck(errorJSON)
	defer finishUpdateCheck()

	startedAt := time.Now()

	quickstart, _ := cmd.Flags().GetBool("quickstart")
	explicitProfile, _ := cmd.Flags().GetString("profile")
	pull, _ := cmd.Flags().GetBool("pull")
	fallbackLocalBuild := boolFlagOrDefault(cmd, "fallback-local-build", true)
	removeOrphansFlag, _ := cmd.Flags().GetBool("remove-orphans")
	removeOrphans := resolveUpRemoveOrphans(removeOrphansFlag, cmd.Flags().Changed("remove-orphans"), args)
	forceRecreate, _ := cmd.Flags().GetBool("force-recreate")
	updateLock, _ := cmd.Flags().GetBool("update-lock")
	skipTuning, _ := cmd.Flags().GetBool("no-tuning")
	cwd, _ := os.Getwd()
	// Resolve profile: explicit flag > project registry (last-used) > empty (default)
	profile := engine.ResolveEffectiveProfile(cwd, explicitProfile)
	context := upRuntimeContext{
		Cwd:           cwd,
		Profile:       profile,
		Quickstart:    quickstart,
		Pull:          pull,
		FallbackLocal: fallbackLocalBuild,
		RemoveOrphans: removeOrphans,
		ForceRecreate: forceRecreate,
		UpdateLock:    updateLock,
		SkipTuning:    skipTuning,
		Services:      args,
		Out:           cmd.OutOrStdout(),
		Err:           cmd.ErrOrStderr(),
	}
	defer func() {
		status := engine.OperationStatusSuccess
		message := "up completed"
		if err != nil {
			status = engine.OperationStatusFailure
			message = err.Error()
		}
		writeOperationEventBestEffort(
			"up.run",
			status,
			context.Config,
			"",
			"",
			message,
			"",
			time.Since(startedAt),
		)
	}()
	stages := buildUpPipelineStages(cmd, &context)
	if err = runUpPipeline(stages); err != nil {
		return err
	}
	trackProjectRegistryBestEffort(context.Config, cwd, "up")
	if refreshErr := refreshCrossProjectRuntimeHosts(cmd.Context(), cwd, context.Config, context.Out, context.Err); refreshErr != nil {
		pterm.Warning.Printf("Could not refresh cross-project runtime hosts: %v\n", refreshErr)
	}
	pterm.Success.Printf("Environment is up and running at https://%s\n", context.Config.Domain)
	return nil
}

func ensureUpProfileResourceSync(context *upRuntimeContext) error {
	if context.Profile == "" {
		return nil
	}

	if context.Config.Stack.Services.DB == "" || context.Config.Stack.Services.DB == "none" {
		return nil
	}

	targetVolume := fmt.Sprintf("%s_db-data-%s", context.Config.ProjectName, context.Profile)
	isEmpty, err := engine.IsVolumeEmpty(targetVolume)
	if err != nil {
		return fmt.Errorf("check target volume: %w", err)
	}

	if !isEmpty {
		return nil
	}

	// Target is empty, look for a source volume from default profile
	sourceVolume := fmt.Sprintf("%s_db-data", context.Config.ProjectName)
	sourceEmpty, err := engine.IsVolumeEmpty(sourceVolume)
	if err != nil || sourceEmpty {
		return nil // No source data found, nothing to clone
	}

	pterm.Info.Printf("Detected empty database volume for profile %q, but found data in default profile.\n", context.Profile)
	proceed, err := pterm.DefaultInteractiveConfirm.
		WithDefaultValue(true).
		Show(fmt.Sprintf("Clone data from '%s' to '%s'?", sourceVolume, targetVolume))

	if err != nil || !proceed {
		return nil
	}

	pterm.Info.Printf("Cloning database data...\n")

	// Ensure target volume exists with correct labels
	checkTarget := exec.Command("docker", "volume", "inspect", targetVolume)
	if err := checkTarget.Run(); err != nil {
		composeVolumeName := fmt.Sprintf("db-data-%s", context.Profile)
		createVol := exec.Command("docker", "volume", "create",
			"--name", targetVolume,
			"--label", fmt.Sprintf("com.docker.compose.project=%s", context.Config.ProjectName),
			"--label", fmt.Sprintf("com.docker.compose.volume=%s", composeVolumeName),
		)
		if err := createVol.Run(); err != nil {
			return fmt.Errorf("failed to create target volume: %w", err)
		}
	}

	if err := engine.CloneVolume(sourceVolume, targetVolume); err != nil {
		return fmt.Errorf("volume clone failed: %w", err)
	}

	pterm.Success.Println("Database volume successfully cloned!")
	return nil
}

func addUpFlags(command *cobra.Command) {
	command.Flags().Bool("quickstart", false, "Use a minimal runtime profile for faster first run")
	command.Flags().String("profile", "", "Environment scope (profile) to use")
	command.Flags().Bool("pull", false, "Pull latest images before starting")
	command.Flags().Bool("fallback-local-build", true, "When pull/start fails due missing Govard images, build missing Govard-managed images locally and retry")
	command.Flags().Bool("remove-orphans", false, "Remove containers for services not defined in the compose file (default on for a full-stack start, use --remove-orphans=false to keep them)")
	command.Flags().Bool("force-recreate", false, "Recreate containers even if their configuration and image haven't changed")
	command.Flags().Bool("update-lock", false, "Automatically update govard.lock if mismatches are found")
	command.Flags().Bool("no-tuning", false, "Skip framework auto-configuration after environment starts")
}

func init() {
	addUpFlags(upCmd)
	// up runs a real Govard pipeline, not a compose passthrough: render the
	// standard command help (Long, Example, the 9 accepted flags) instead of
	// inheriting env's rebranded 'docker compose up --help' page, whose
	// options this command rejects.
	upCmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		standardHelpFunc()(cmd, args)
	})
}
