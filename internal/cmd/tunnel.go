package cmd

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"govard/internal/engine"
	"govard/internal/engine/tunnel"
	"govard/internal/frameworks"
	"govard/internal/proxy"

	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
	"govard/internal/runtime"
)

type tunnelCommandDependencies struct {
	NewProvider func(ref engine.ProviderRef) (tunnel.Provider, error)
	// StartProcess launches the provider process. It is the one step between
	// the pre-start record check and the exclusive record write, so a test can
	// land a competing start's record exactly there without racing a goroutine.
	StartProcess    func(process *exec.Cmd) error
	ReadProcessArgv func(pid int) (string, bool)
	ProcessAlive    func(pid int) bool
	SignalProcess   func(pid int, sig os.Signal) error
	Now             func() time.Time
	// Sleep is the wait between liveness polls while a tunnel shuts down. It is
	// a dependency so a test can control *when* the grace period expires (with
	// Now) without also paying for it in real time. Those are two separate
	// decisions: a test that can only move the clock still has to sit through
	// every sleep that clock would have skipped.
	Sleep func(d time.Duration)
	// ListProcesses reads the host's process table, read-only, so stop and
	// status can point at a cloudflared govard cannot attribute to a record.
	ListProcesses func() []TunnelHostProcess
}

var tunnelDeps = tunnelCommandDependencies{
	NewProvider:     tunnel.NewProvider,
	StartProcess:    startTunnelProcess,
	ReadProcessArgv: readProcessArgv,
	ProcessAlive:    processAlive,
	SignalProcess:   signalProcess,
	Now:             time.Now,
	Sleep:           time.Sleep,
	ListProcesses:   listHostProcesses,
}

// TunnelDependenciesForTest allows tests to swap tunnel command dependencies.
type TunnelDependenciesForTest struct {
	NewProvider     func(ref engine.ProviderRef) (tunnel.Provider, error)
	StartProcess    func(process *exec.Cmd) error
	ReadProcessArgv func(pid int) (string, bool)
	ProcessAlive    func(pid int) bool
	SignalProcess   func(pid int, sig os.Signal) error
	Now             func() time.Time
	Sleep           func(d time.Duration)
	// ListProcesses is nil to keep the current value (unlike the others, which
	// reset to production), so a test host that really runs cloudflared can be
	// hidden once for a whole test.
	ListProcesses func() []TunnelHostProcess
}

// ResolveTunnelAliasTarget resolves the upstream container a tunnel hostname proxies to.
//
// It is the same target the project's own domain uses, because the tunnel has to take the
// same path through the stack. A route straight to the web container skips Varnish, so
// Magento's page cache answers with its ESI placeholders unresolved and every hole-punched
// block, the storefront menu among them, disappears from the page.
func ResolveTunnelAliasTarget(config engine.Config) string {
	return ResolveUpProxyTarget(config)
}

var tunnelCmd = &cobra.Command{
	// Only `tunnel start` runs cloudflared and re-declares it below; `stop`
	// signals one recorded pid and `status` reads one record (#469), so the
	// group itself needs nothing.
	Annotations: map[string]string{
		annotationHelpOnly:         "true",
		runtime.AnnotationRequires: string(runtime.CapNone),
	},
	Use:   "tunnel",
	Short: "Manage local project tunnels",
	Long: `Manage local project tunnels. Tunnels allow you to securely
expose your local environment to the internet via Cloudflare Tunnels.

Note: 'tunnel start' requires the 'cloudflared' binary to be installed on your
host; 'tunnel stop' and 'tunnel status' only read the record govard keeps and
need nothing else. You can install cloudflared via the official Cloudflare
repository or by downloading it from:
https://github.com/cloudflare/cloudflared/releases`,
	Run: func(cmd *cobra.Command, args []string) {
		_ = cmd.Help()
	},
}

var tunnelStartCmd = &cobra.Command{
	Annotations: map[string]string{
		runtime.AnnotationRequires: string(runtime.CapCloudflared),
	},
	Use:   "start [url]",
	Short: "Start a public tunnel to the local project",
	Long: `Start a new public tunnel session. This command will launch 'cloudflared'
and automatically update your project's base URL (e.g. for Magento or Laravel)
to match the temporary tunnel URL. When you stop the tunnel (Ctrl+C), the
original base URL will be restored.
Give the target either as the positional url or as --url, not both.

Prerequisite: You must have 'cloudflared' installed and available in your PATH.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) (err error) {
		startedAt := time.Now()
		config, err := loadFullConfig()
		if err != nil {

			return err
		}
		cwd, _ := os.Getwd()
		operationStatus := engine.OperationStatusFailure
		operationMessage := ""
		operationCategory := ""

		defer func() {
			if err != nil && operationMessage == "" {
				operationMessage = err.Error()
			}
			if err == nil && operationStatus == engine.OperationStatusFailure {
				operationStatus = engine.OperationStatusSuccess
			}
			if err != nil && operationCategory == "" {
				operationCategory = classifyTunnelError(err)
			}
			writeOperationEventBestEffort(
				"tunnel.start",
				operationStatus,
				config,
				"",
				"",
				operationMessage,
				operationCategory,
				time.Since(startedAt),
			)
			if err == nil {
				trackProjectRegistryBestEffort(config, cwd, "tunnel-start")
			}
		}()

		providerName, _ := cmd.Flags().GetString("provider")
		targetFlag, _ := cmd.Flags().GetString("url")
		noTLSVerify, _ := cmd.Flags().GetBool("no-tls-verify")
		planOnly, _ := cmd.Flags().GetBool("plan")

		targetURL, err := resolveTunnelTarget(config, targetFlag, args)
		if err != nil {
			return &tunnelValidationError{err: err}
		}

		provider, err := tunnelDeps.NewProvider(engine.ProviderRef{
			Kind: engine.ProviderKindTunnel,
			Name: providerName,
		})
		if err != nil {
			return &tunnelValidationError{err: err}
		}

		// We will NOT override the Host header for tunnels by default.
		// Instead, we will register the tunnel domain in Caddy as an alias.
		// This keeps the Host header intact so applications (like Magento) don't get confused.
		var hostHeader string

		plan, err := provider.BuildStartPlan(tunnel.StartOptions{
			TargetURL:   targetURL,
			NoTLSVerify: noTLSVerify,
			HostHeader:  hostHeader,
		})
		if err != nil {
			return &tunnelValidationError{err: err}
		}

		if planOnly {
			fmt.Fprintln(cmd.OutOrStdout(), "Tunnel Plan")
			fmt.Fprintf(cmd.OutOrStdout(), "provider: %s\n", provider.Name())
			fmt.Fprintf(cmd.OutOrStdout(), "target: %s\n", targetURL)
			fmt.Fprintf(cmd.OutOrStdout(), "command: %s\n", plan.CommandString())
			operationStatus = engine.OperationStatusPlan
			operationMessage = "tunnel plan generated"
			return nil
		}

		pterm.Info.Printf("Starting tunnel provider '%s' to %s. Press Ctrl+C to stop.\n", provider.Name(), targetURL)

		// #469: one process per record. A tunnel govard already started is not
		// replaced by a second one behind the operator's back.
		record, recorded, err := readTunnelPIDRecord(config.ProjectName)
		if err != nil {
			return err
		}
		if recorded {
			if recordIsLiveAndOwned(record, tunnelDeps.ProcessAlive, tunnelDeps.ReadProcessArgv) {
				return tunnelAlreadyStartedError(config.ProjectName, record.PID)
			}
			// The recorded process is gone, or its pid was recycled; either way
			// this record points at nothing govard owns. Only that record is
			// removed: a concurrent start may already have replaced it.
			clearTunnelPIDIfOwner(config.ProjectName, record.PID)
		}

		mgr := frameworks.NewBaseURLManager(config.Framework)
		if err := mgr.Backup(cwd, config); err != nil {
			pterm.Warning.Printf("Failed to backup base URL: %v\n", err)
		}

		process := exec.Command(plan.Binary, plan.Args...)
		process.Env = append(os.Environ(), plan.Env...)
		process.Stdin = cmd.InOrStdin()

		// Capture stderr to find the tunnel URL
		stderr, _ := process.StderrPipe()
		process.Stdout = cmd.OutOrStdout()

		if err := tunnelDeps.StartProcess(process); err != nil {
			return &tunnelRuntimeError{err: fmt.Errorf("failed to start tunnel provider %s: %w", provider.Name(), err)}
		}
		startedPID := process.Process.Pid

		// Handle Revert on exit
		hostSlot := &tunnelHostSlot{}
		// claimed is set once this start owns the record. Until then the base
		// URL and the proxy alias belong to whichever start does own it, so a
		// start that lost the race must not revert or unalias them.
		claimed := false
		defer func() {
			// The record lives exactly as long as the process it names, so a
			// crash, a Ctrl+C or a `tunnel stop` all leave none behind. Only a
			// record naming this start's own process is removed: a start that
			// lost the race to the record must leave the winner's in place.
			clearTunnelPIDIfOwner(config.ProjectName, startedPID)
			if !claimed {
				return
			}
			if host := hostSlot.get(); host != "" {
				pterm.Info.Printf("Cleaning up tunnel alias for %s...\n", host)
				_ = proxy.UnregisterDomain(host)
			}
			pterm.Info.Println("Reverting base URL...")
			if rerr := mgr.Revert(cwd, config); rerr != nil {
				pterm.Warning.Printf("Failed to revert base URL: %v\n", rerr)
			}
		}()

		// Record the pid and the argv it was started with, so `tunnel stop` can
		// reach exactly this process instead of matching a name on the host.
		argv := append([]string{plan.Binary}, plan.Args...)
		if resolved, lookErr := exec.LookPath(plan.Binary); lookErr == nil {
			argv[0] = resolved
		}
		if err := claimTunnelPIDRecord(config.ProjectName, startedPID, argv); err != nil {
			// A tunnel govard cannot stop is not a tunnel worth leaving running,
			// and neither is one that lost the record to a concurrent start.
			_ = process.Process.Kill()
			_ = process.Wait()
			return err
		}
		claimed = true

		// Monitor stderr for the tunnel URL
		go func() {
			scanner := bufio.NewScanner(stderr)
			for scanner.Scan() {
				line := scanner.Text()
				fmt.Fprintln(cmd.ErrOrStderr(), line)

				if strings.Contains(line, ".trycloudflare.com") {
					// Extract URL
					parts := strings.Fields(line)
					for _, p := range parts {
						if strings.HasPrefix(p, "https://") && strings.Contains(p, ".trycloudflare.com") {
							pterm.Success.Printf("Tunnel URL detected: %s\n", p)
							if parsed, perr := url.Parse(p); perr == nil {
								hostSlot.set(parsed.Host)
								aliasTarget := ResolveTunnelAliasTarget(config)
								pterm.Info.Printf("Registering tunnel alias %s -> %s...\n", parsed.Host, aliasTarget)
								_ = proxy.RegisterDomain(parsed.Host, aliasTarget)
							}

							pterm.Info.Println("Updating application base URL...")
							if uerr := mgr.Update(cwd, config, p); uerr != nil {
								pterm.Warning.Printf("Failed to update base URL: %v\n", uerr)
							} else {
								// The rewrite is what makes the local admin 404 for the
								// whole session, and the storefront keeps working, which
								// hides it. Say where the admin moved to, using the
								// framework's own declared admin path.
								adminPath := frameworks.DefaultAdminPath(config.Framework)
								pterm.Info.Println(tunnelAdminNotice(hostSlot.get(), adminPath))
								// Frameworks with no stock admin route say so instead of
								// sending the operator to a path that 404s.
								if notice := frameworks.AdminPathNotice(config.Framework, adminPath); notice != "" {
									pterm.Info.Println(notice)
								}
							}
							break
						}
					}
				}
			}
		}()

		if err := process.Wait(); err != nil {
			// Ctrl+C (SIGINT) and this repo's own `tunnel stop` (SIGTERM) both
			// end the session on purpose; neither is a failure.
			if isInterruptExit(err) || isTerminationExit(err) {
				return nil
			}
			return &tunnelRuntimeError{err: fmt.Errorf("tunnel provider %s failed: %w", provider.Name(), err)}
		}

		operationStatus = engine.OperationStatusSuccess
		operationMessage = "tunnel session completed"
		pterm.Success.Println("Tunnel session completed.")
		return nil
	},
}

var tunnelStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the running tunnel provider",
	Long: `Stop the running tunnel provider and restore the project's base URL.

Only the tunnel govard started for this project is stopped: it is the process
recorded under $GOVARD_HOME_DIR/tunnels/<project>.pid, and govard signals it only
while the process still carries the argv it was started with. A pid govard did
not start — or one whose argv cannot be read — is refused with an error instead
of being matched by name, so no other cloudflared on this host is touched.

A tunnel started by an older govard left no record. If one is still running,
stop prints its pid and the 'kill <pid>' command to run yourself, restores the
base URL, and exits 1.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// The record is keyed by project_name, so the config has to be readable
		// before anything can be signalled. cloudflared does not usually run in
		// the background unless told to, but the pid govard started is still
		// worth reaching: it is the one process this project owns.
		config, err := loadFullConfig()
		if err != nil {
			return fmt.Errorf("cannot tell which tunnel to stop without the project config: %w", err)
		}

		record, recorded, err := readTunnelPIDRecord(config.ProjectName)
		if err != nil {
			return err
		}

		if recorded {
			pterm.Info.Println("Stopping tunnel provider...")
			if err := signalRecordedTunnel(
				config.ProjectName,
				tunnelDeps.ReadProcessArgv,
				tunnelDeps.ProcessAlive,
				tunnelDeps.Now,
			); err != nil {
				// Refused: nothing was signalled, so the base URL must keep
				// pointing at a tunnel that is still up.
				return err
			}
		} else {
			pterm.Info.Println("No tunnel started by govard for this project.")
		}
		var legacy []TunnelHostProcess
		if !recorded {
			legacy = unattributedGovardTunnels(config)
			printLegacyTunnelWarning(legacy)
		}

		cwd, _ := os.Getwd()
		mgr := frameworks.NewBaseURLManager(config.Framework)
		pterm.Info.Println("Reverting base URL...")
		revertTunnelBaseURLOnStop(func() error { return mgr.Revert(cwd, config) })

		if recorded {
			pterm.Success.Printf("Tunnel stopped (pid %d).\n", record.PID)
		}
		if len(legacy) > 0 {
			// Same stance as the other refusals: a tunnel is still up and govard
			// did not stop it, so the command must not exit 0. The base URL is
			// reverted anyway, because the user asked for the local URL back.
			return fmt.Errorf(
				"a cloudflared govard cannot attribute to a record is still running (%s): stop it with the kill command above",
				describeTunnelPIDs(legacy))
		}
		return nil
	},
}

var tunnelStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check tunnel status",
	RunE: func(cmd *cobra.Command, args []string) error {
		config, err := loadFullConfig()
		if err != nil {
			return fmt.Errorf("cannot tell which tunnel to report on without the project config: %w", err)
		}

		record, recorded, err := readTunnelPIDRecord(config.ProjectName)
		if err != nil {
			return err
		}
		if !recorded {
			pterm.Info.Println("Tunnel is INACTIVE.")
			printLegacyTunnelWarning(unattributedGovardTunnels(config))
			return nil
		}
		if !tunnelDeps.ProcessAlive(record.PID) {
			// Nothing is running under that pid: the record is what is stale.
			clearTunnelPIDIfOwner(config.ProjectName, record.PID)
			pterm.Info.Println("Tunnel is INACTIVE (stale record removed).")
			return nil
		}
		observed, readable := tunnelDeps.ReadProcessArgv(record.PID)
		if !readable || !tunnelArgvMatches(record.Argv, observed) {
			// "Govard has no tunnel here" is true even when something else owns
			// that pid, so this reports INACTIVE rather than erroring.
			pterm.Info.Println("Tunnel is INACTIVE.")
			return nil
		}
		pterm.Success.Printf("Tunnel is ACTIVE (pid %d).\n", record.PID)
		return nil
	},
}

func init() {
	tunnelStartCmd.Flags().String("provider", "cloudflare", "Tunnel provider (cloudflare)")
	tunnelStartCmd.Flags().String("url", "", "Target URL to expose (defaults to https://<domain> from config)")
	tunnelStartCmd.Flags().Bool("no-tls-verify", true, "Disable TLS verification against the target URL (verification stays on with --no-tls-verify=false)")
	tunnelStartCmd.Flags().Bool("plan", false, "Print tunnel execution plan and exit")
	tunnelCmd.AddCommand(tunnelStartCmd)
	tunnelCmd.AddCommand(tunnelStopCmd)
	tunnelCmd.AddCommand(tunnelStatusCmd)
}

func resolveTunnelTarget(config engine.Config, targetFlag string, args []string) (string, error) {
	targetArg := ""
	if len(args) > 0 {
		targetArg = strings.TrimSpace(args[0])
	}
	trimmedFlag := strings.TrimSpace(targetFlag)
	if trimmedFlag != "" && targetArg != "" {
		return "", fmt.Errorf("specify either positional [url] or --url, not both")
	}

	switch {
	case trimmedFlag != "":
		return trimmedFlag, nil
	case targetArg != "":
		return targetArg, nil
	}

	domain := strings.TrimSpace(config.Domain)
	if domain == "" {
		return "", fmt.Errorf("domain is required to infer tunnel URL; set domain in .govard.yml or pass --url")
	}
	if strings.HasPrefix(strings.ToLower(domain), "http://") || strings.HasPrefix(strings.ToLower(domain), "https://") {
		return domain, nil
	}
	return "https://" + domain, nil
}

// tunnelValidationError marks a failure caused by the operator's input: the
// target URL, the provider name, or a plan the provider refused to build.
type tunnelValidationError struct{ err error }

func (e *tunnelValidationError) Error() string { return e.err.Error() }
func (e *tunnelValidationError) Unwrap() error { return e.err }

// tunnelRuntimeError marks a failure of the provider process itself: it could
// not be started, or it ended with an error.
type tunnelRuntimeError struct{ err error }

func (e *tunnelRuntimeError) Error() string { return e.err.Error() }
func (e *tunnelRuntimeError) Unwrap() error { return e.err }

// classifyTunnelError reads the category the call site attached to the error.
// An error with no category (a PID record failure, an ownership refusal) is a
// runtime failure. The message text is never consulted: runtime failures name
// the provider too, so a word match filed a cloudflared crash as validation.
func classifyTunnelError(err error) string {
	if err == nil {
		return ""
	}
	var validation *tunnelValidationError
	if errors.As(err, &validation) {
		return "validation"
	}
	return "runtime"
}

// startTunnelProcess is the production StartProcess: it starts the provider
// without waiting for it, so the caller can record the pid while it runs.
func startTunnelProcess(process *exec.Cmd) error {
	return process.Start()
}

// SetTunnelDependenciesForTest swaps tunnel command dependencies and returns a restore callback.
func SetTunnelDependenciesForTest(deps TunnelDependenciesForTest) func() {
	previous := tunnelDeps
	if deps.NewProvider != nil {
		tunnelDeps.NewProvider = deps.NewProvider
	} else {
		tunnelDeps.NewProvider = tunnel.NewProvider
	}
	if deps.StartProcess != nil {
		tunnelDeps.StartProcess = deps.StartProcess
	} else {
		tunnelDeps.StartProcess = startTunnelProcess
	}
	if deps.ReadProcessArgv != nil {
		tunnelDeps.ReadProcessArgv = deps.ReadProcessArgv
	} else {
		tunnelDeps.ReadProcessArgv = readProcessArgv
	}
	if deps.ProcessAlive != nil {
		tunnelDeps.ProcessAlive = deps.ProcessAlive
	} else {
		tunnelDeps.ProcessAlive = processAlive
	}
	if deps.SignalProcess != nil {
		tunnelDeps.SignalProcess = deps.SignalProcess
	} else {
		tunnelDeps.SignalProcess = signalProcess
	}
	if deps.Now != nil {
		tunnelDeps.Now = deps.Now
	} else {
		tunnelDeps.Now = time.Now
	}
	if deps.Sleep != nil {
		tunnelDeps.Sleep = deps.Sleep
	} else {
		tunnelDeps.Sleep = time.Sleep
	}
	if deps.ListProcesses != nil {
		tunnelDeps.ListProcesses = deps.ListProcesses
	}
	return func() {
		tunnelDeps = previous
	}
}

// TunnelHostProcess is one row of the host's process table.
type TunnelHostProcess struct {
	PID  int
	Argv string
}

// listHostProcesses reads `ps` (read-only). An unreadable table yields nothing:
// the hint it feeds is advisory and must never make stop or status fail.
func listHostProcesses() []TunnelHostProcess {
	output, err := exec.Command("ps", "-axo", "pid=,args=").Output()
	if err != nil {
		return nil
	}
	var processes []TunnelHostProcess
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, convErr := strconv.Atoi(fields[0])
		if convErr != nil || pid <= 0 {
			continue
		}
		processes = append(processes, TunnelHostProcess{PID: pid, Argv: strings.Join(fields[1:], " ")})
	}
	return processes
}

// isGovardQuickTunnelArgvFor matches the exact shape govard launches
// (`cloudflared tunnel --url <target> ...`) AND a target that names this
// project's domain, which is what a v1.77.0 `tunnel start` used by default. A
// named-tunnel unit, a user's own `--url http://localhost:3000` and another
// project's tunnel never match, so they are never reported.
func isGovardQuickTunnelArgvFor(argv string, config engine.Config) bool {
	tokens := strings.Fields(argv)
	if len(tokens) < 4 || filepath.Base(tokens[0]) != "cloudflared" ||
		tokens[1] != "tunnel" || tokens[2] != "--url" {
		return false
	}
	target, err := resolveTunnelTarget(config, "", nil)
	if err != nil {
		return false
	}
	want, err := url.Parse(target)
	if err != nil || want.Hostname() == "" {
		return false
	}
	got, err := url.Parse(tokens[3])
	if err != nil || got.Hostname() == "" {
		return false
	}
	return strings.EqualFold(got.Hostname(), want.Hostname())
}

// unattributedGovardTunnels returns running cloudflared processes that no PID
// record names and that govard v1.77.0 would have started for this project:
// what a v1.77.0 `tunnel start` leaves after an upgrade, since that version
// wrote no record. Nothing is signalled.
func unattributedGovardTunnels(config engine.Config) []TunnelHostProcess {
	recorded := recordedTunnelPIDs(config.ProjectName)
	var found []TunnelHostProcess
	for _, process := range tunnelDeps.ListProcesses() {
		if recorded[process.PID] || !isGovardQuickTunnelArgvFor(process.Argv, config) {
			continue
		}
		found = append(found, process)
	}
	return found
}

// recordedTunnelPIDs collects every PID any project's record names, so a tunnel
// that has a record elsewhere is not mistaken for a legacy one.
func recordedTunnelPIDs(projectName string) map[int]bool {
	pids := map[int]bool{}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(tunnelPIDFilePath(projectName)), "*.pid"))
	for _, file := range files {
		payload, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var record TunnelPIDRecord
		if json.Unmarshal(payload, &record) == nil && record.PID > 0 {
			pids[record.PID] = true
		}
	}
	return pids
}

func describeTunnelPIDs(processes []TunnelHostProcess) string {
	parts := make([]string, 0, len(processes))
	for _, process := range processes {
		parts = append(parts, "pid "+strconv.Itoa(process.PID))
	}
	return strings.Join(parts, ", ")
}

func printLegacyTunnelWarning(processes []TunnelHostProcess) {
	for _, process := range processes {
		pterm.Warning.Printf(
			"A cloudflared govard cannot attribute to a record is running (pid %d: %s). "+
				"It was probably started by an older govard that kept no record; govard never stops a process it did not start. "+
				"Stop it yourself: kill %d\n",
			process.PID, process.Argv, process.PID)
	}
}

// tunnelHostSlot carries the detected tunnel host from the stderr monitor
// goroutine to the deferred cleanup, which runs on the command goroutine. A
// plain string there is a data race: the detector reports it once the scanner
// assigns it and the cleanup reads it.
type tunnelHostSlot struct {
	mu   sync.Mutex
	host string
}

func (s *tunnelHostSlot) set(host string) {
	s.mu.Lock()
	s.host = host
	s.mu.Unlock()
}

func (s *tunnelHostSlot) get() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.host
}

// tunnelContainerRuntimeAvailable reports whether a revert can reach the
// project's container. It is a seam so the skip path is testable.
var tunnelContainerRuntimeAvailable = func() bool { return runtime.Probe(runtime.CapDocker) == nil }

// revertTunnelBaseURLOnStop runs the revert and reports a failure instead of
// discarding it. The start path already warns on its deferred revert, and the stop
// path must not drop the error. A base URL that was not reverted
// outlives the tunnel and breaks every absolute URL the store emits, so silence
// there is the one outcome the operator cannot diagnose.
//
// The revert runs `docker exec` inside the project container, while `tunnel
// stop` declares no requirement of its own: on a host with no container runtime
// there is nothing to reach, and surfacing that as a raw runtime error would
// read as a failure of the command instead of a state it cannot change.
func revertTunnelBaseURLOnStop(revert func() error) {
	if !tunnelContainerRuntimeAvailable() {
		pterm.Info.Println("No container runtime available on this host; the application base URL was left unchanged.")
		return
	}
	if err := revert(); err != nil {
		pterm.Warning.Printf("base URL was not reverted: %v\n", err)
	}
}

// tunnelAdminNotice says where the admin is reachable while the tunnel's base URL
// rewrite is active. The path is the framework's declared default: a store with a
// custom admin URL (Magento's backend front name) is not detected, so the notice
// says so instead of sending the operator to a path that may 404.
func tunnelAdminNotice(tunnelHost, adminPath string) string {
	return fmt.Sprintf("While the tunnel runs, open the admin at https://%s/%s (the framework's default admin path; a custom admin URL is not detected). The local domain serves the storefront only.", tunnelHost, adminPath)
}
