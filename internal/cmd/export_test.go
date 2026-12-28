package cmd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"govard/internal/cli"
	"govard/internal/conventions"
	"govard/internal/deploy"
	"govard/internal/engine"
	"govard/internal/engine/remote"
	"govard/internal/frameworks"
	"govard/internal/frameworks/types"
	"govard/internal/proxy"
	"govard/internal/try"
)

// ApplyDoctorSafeFixesForTest exposes doctor fix planning/execution for tests.
func ApplyDoctorSafeFixesForTest(report engine.DoctorReport, skippedCheckIDs map[string]bool) []DoctorFixResult {
	if skippedCheckIDs == nil {
		skippedCheckIDs = make(map[string]bool)
	}
	return applyDoctorSafeFixes(report, skippedCheckIDs)
}

func ApplyFrameworkAutoConfigurationForTest(config engine.Config) error {
	return applyFrameworkAutoConfiguration(nil, config)
}

// BootstrapAdminLinesForTest exposes bootstrapAdminLines for this package's external tests.
func BootstrapAdminLinesForTest(framework, domain string, adminApplied bool) []string {
	return bootstrapAdminLines(framework, domain, adminApplied)
}

// BootstrapComposerDumpAutoloadForTest exposes bootstrapComposerDumpAutoload for this package's external tests.
func BootstrapComposerDumpAutoloadForTest(cmd *cobra.Command, cwd string) error {
	return bootstrapComposerDumpAutoload(cmd, cwd)
}

// BootstrapOffersToAddRemoteForTest exposes bootstrapOffersToAddRemote to
// this package's external tests. The interactive branch it guards cannot be driven from a
// non-terminal test run, so the decision is pinned where it is made.
func BootstrapOffersToAddRemoteForTest(source string) bool {
	return bootstrapOffersToAddRemote(source)
}

// BuildBootstrapFreshPlanForTest exposes the fresh plan for this package's external tests.
func BuildBootstrapFreshPlanForTest(config engine.Config, framework string, opts BootstrapRuntimeOptions) ([]string, error) {
	def, ok := frameworks.Get(strings.ToLower(strings.TrimSpace(framework)))
	if !ok {
		return nil, fmt.Errorf("fresh install not supported for framework: %s", framework)
	}
	return buildBootstrapFreshPlanSummary(config, def, opts, buildBootstrapFreshPlan(config, def, opts)), nil
}

func BuildBootstrapRemotePlanForTest(config engine.Config, opts BootstrapRuntimeOptions) (bootstrapExecutionPlan, error) {
	return buildBootstrapRemotePlan(config, opts)
}

// BuildCacheIDForTest exposes the entry name of a key.
func BuildCacheIDForTest(key buildCacheKey) string { return key.ID() }

// BuildCacheLookupForTest exposes lookupBuildCache.
func BuildCacheLookupForTest(dir string, key buildCacheKey) (string, bool) {
	return lookupBuildCache(dir, key)
}

// BuildCacheRestoreForTest exposes restoreFromCache.
func BuildCacheRestoreForTest(tree, output string, force bool) error {
	return restoreFromCache(tree, output, force)
}

// BuildCacheSetCopyForTest replaces the tree copy for one test and returns the
// function that puts the real one back.
func BuildCacheSetCopyForTest(fn func(src, dst string) error) func() {
	original := copyBuildTree
	copyBuildTree = fn
	return func() { copyBuildTree = original }
}

// BuildCacheStoreForTest exposes storeBuildCache.
func BuildCacheStoreForTest(dir string, key buildCacheKey, built string) error {
	return storeBuildCache(dir, key, built)
}

// BuildDBDumpCommandForTest exposes buildDBDumpCommand args for this package's external tests.
func BuildDBDumpCommandForTest(config engine.Config, options DBCommandOptions) ([]string, error) {
	command, _, err := buildDBDumpCommand(config, options)
	if err != nil {
		return nil, err
	}
	return command.Args, nil
}

// BuildDBDumpCommandWithScriptForTest exposes the dump command args together with
// the remote script when it travels on stdin, so a test can assert on both.
func BuildDBDumpCommandWithScriptForTest(config engine.Config, options DBCommandOptions) ([]string, string, error) {
	command, _, err := buildDBDumpCommand(config, options)
	if err != nil {
		return nil, "", err
	}
	script := ""
	if command.Stdin != nil {
		contents, readErr := io.ReadAll(command.Stdin)
		if readErr != nil {
			return nil, "", readErr
		}
		script = string(contents)
	}
	return command.Args, script, nil
}

// BuildDBImportCommandForTest exposes buildDBImportCommand args for this package's external tests.
func BuildDBImportCommandForTest(config engine.Config, options DBCommandOptions) ([]string, error) {
	command, _, err := buildDBImportCommand(config, options)
	if err != nil {
		return nil, err
	}
	return command.Args, nil
}

// BuildInputsDigestForTest exposes buildInputsDigest to this package's external tests.
func BuildInputsDigestForTest(recipe deploy.Recipe, hooks []deploy.Hook, options deploy.Options) string {
	return buildInputsDigest(recipe, hooks, options)
}

func BuildLocalDBConnectCommandArgsForFrameworkForTest(framework string, containerName string, username string, database string) []string {
	credentials := defaultDBCredentialsForFramework(framework)
	credentials.Username = username
	credentials.Database = database
	return buildLocalDBConnectCommand(containerName, credentials).Args
}

func BuildLocalDBImportCommandForTest(containerName string, username string, password string, database string) []string {
	command := buildLocalDBImportCommand(containerName, dbCredentials{
		Username: username,
		Password: password,
		Database: database,
	})
	return command.Args
}

func BuildLocalDBResetScriptForFrameworkForTest(framework string, database string) (string, error) {
	credentials := defaultDBCredentialsForFramework(framework)
	credentials.Database = database
	return buildLocalDBResetScript(credentials)
}

func BuildLocalDBResetScriptForTest(database string) (string, error) {
	return buildLocalDBResetScript(dbCredentials{Database: database})
}

func BuildLocalMySQLQueryCommandScriptForTest(username string, database string, query string) string {
	return buildLocalMySQLQueryCommandScript(dbCredentials{
		Username: username,
		Database: database,
	}, query)
}

func BuildOpenDBConnectionURLForTest(username string, password string, database string, localPort int) string {
	return buildOpenDBConnectionURL(dbCredentials{
		Username: username,
		Password: password,
		Database: database,
	}, localPort)
}

func BuildPHPContainerShellCommandForTest(commandLine string) string {
	return buildPHPContainerShellCommand(commandLine)
}

// BuildProcessListCommandForTest exposes the processlist command construction.
func BuildProcessListCommandForTest(username, password, query string) string {
	return buildProcessListCommand(username, password, query)
}

func BuildRemoteDBDumpCommandForFrameworkForTest(framework string, host string, port int, username string, password string, database string, compress bool) string {
	credentials := defaultDBCredentialsForFramework(framework)
	credentials.Host = host
	credentials.Port = port
	credentials.Username = username
	credentials.Password = password
	credentials.Database = database
	return buildRemoteMySQLDumpCommandString(credentials, false, false, framework, compress)
}

func BuildRemoteMySQLConnectCommandForTest(host string, port int, username string, password string, database string) string {
	return buildRemoteMySQLConnectCommandString(dbCredentials{
		Host:     host,
		Port:     port,
		Username: username,
		Password: password,
		Database: database,
	})
}

func BuildRemoteMySQLDumpCommandForTest(host string, port int, username string, password string, database string, compress bool) string {
	return buildRemoteMySQLDumpCommandString(dbCredentials{
		Host:     host,
		Port:     port,
		Username: username,
		Password: password,
		Database: database,
	}, false, false, "", compress)
}

func BuildRemoteMySQLDumpCommandWithPrefixForTest(database string, tablePrefix string, noNoise bool, noPII bool, framework string) string {
	return buildRemoteMySQLDumpCommandString(dbCredentials{
		Username:    conventions.DefaultDBUser,
		Password:    conventions.DefaultDBPass,
		Database:    database,
		TablePrefix: tablePrefix,
	}, noNoise, noPII, framework, false)
}

func BuildRemoteMySQLImportCommandForTest(host string, port int, username string, password string, database string) string {
	return buildRemoteMySQLImportCommandString(dbCredentials{
		Host:     host,
		Port:     port,
		Username: username,
		Password: password,
		Database: database,
	})
}

func BuildRemoteMySQLQueryCommandForTest(host string, port int, username string, password string, database string, query string) string {
	return buildRemoteMySQLQueryCommandString(dbCredentials{
		Host:     host,
		Port:     port,
		Username: username,
		Password: password,
		Database: database,
	}, query)
}

func BuildRemoteMySQLSizeCommandForTest(host string, port int, username string, password string, database string) string {
	return buildRemoteMySQLSizeCommandString(dbCredentials{
		Host:     host,
		Port:     port,
		Username: username,
		Password: password,
		Database: database,
	}, "SELECT 1")
}

// BuildRsyncForEndpointsForTest exposes the rsync builder for tests.
func BuildRsyncForEndpointsForTest(source SyncEndpoint, destination SyncEndpoint, sourcePath string, destinationPath string, isDir bool) (*exec.Cmd, string, error) {
	return buildRsyncForEndpoints(source, destination, sourcePath, destinationPath, isDir, false, false, false, nil, nil)
}

func BuildSFTPURLForTest(remoteCfg engine.RemoteConfig) string {
	return buildSFTPURL(remoteCfg)
}

// BuildUpLockWarningsForTest exposes lock warning rendering for tests.
func BuildUpLockWarningsForTest(expected engine.LockFile, current engine.LockFile, ignoreFields []string) []string {
	return buildUpLockWarnings(expected, current, ignoreFields)
}

// BuilderToolsForTest exposes builderTools to this package's external tests.
func BuilderToolsForTest(ctx context.Context, runner deploy.Runner) string {
	return builderTools(ctx, runner)
}

// ChecksumForAssetForTest exposes checksumForAsset for this package's external tests.
func ChecksumForAssetForTest(checksumsBody, assetName string) (string, error) {
	return checksumForAsset(checksumsBody, assetName)
}

// ClassifyCommandErrorForTest exposes classifyCommandError for this package's external tests.
func ClassifyCommandErrorForTest(err error) string { return classifyCommandError(err) }

// ClearTunnelPIDForTest exposes clearTunnelPID to this package's external tests.
func ClearTunnelPIDForTest(projectName string) {
	clearTunnelPID(projectName)
}

// ConfirmSnapshotRestoreForTest exposes confirmSnapshotRestore for tests.
func ConfirmSnapshotRestoreForTest(assumeYes bool, interactive bool, answer bool, name string) error {
	return confirmSnapshotRestore(assumeYes, interactive, func() bool { return answer }, name)
}

// DBReadinessProbeScriptForTest exposes the readiness ping script.
func DBReadinessProbeScriptForTest(username, password string) string {
	return dbReadinessPingScript(username, password)
}

// DebPackagesToInstallForTest exposes debPackagesToInstall for this package's external tests.
func DebPackagesToInstallForTest(releaseTag, goarch string, desktopInstalled, desktopRuntimeReady bool, checksumsBody string) ([]string, []string, error) {
	packages, skipped, err := debPackagesToInstall(releaseTag, goarch, desktopInstalled, desktopRuntimeReady, checksumsBody)
	assets := make([]string, 0, len(packages))
	for _, p := range packages {
		assets = append(assets, p.assetName)
	}
	var skippedAssets []string
	for _, s := range skipped {
		skippedAssets = append(skippedAssets, s.assetName)
	}
	return assets, skippedAssets, err
}

// DebugShellInvocationForTest exposes debugShellInvocation for this package's external tests.
func DebugShellInvocationForTest(projectName string, args []string) (string, []string) {
	return debugShellInvocation(projectName, "bash", args)
}

// DecideDesktopUpdateForTest exposes decideDesktopUpdate as a stable string for
// this package's external tests.
func DecideDesktopUpdateForTest(goos string, desktopTargets []string) string {
	switch decideDesktopUpdate(goos, desktopTargets) {
	case desktopUpdateAdded:
		return "added"
	case desktopUpdateNoBinary:
		return "no-desktop-binary"
	default:
		return "unsupported"
	}
}

func DefaultBootstrapRuntimeOptionsForTest() BootstrapRuntimeOptions {
	return BootstrapRuntimeOptions{
		Source:          "",
		DBImport:        true,
		MediaSync:       MediaSyncOptimized,
		ComposerInstall: true,
		AdminCreate:     true,
		StreamDB:        true,
		MetaPackage:     defaultBootstrapMetaPackage,
		HyvaToken:       defaultBootstrapHyvaToken,
	}
}

// DeployBuildRunnerForTest exposes the runner resolution for tests.
func DeployBuildRunnerForTest(config engine.Config, name, workDir, outputDir string) (deploy.Runner, error) {
	return deployBuildRunner(context.Background(), config, name, workDir, outputDir)
}

// DeployOverridesForTest parses a deploy flag list and returns the resolved
// overrides. Tests use it instead of cobra's Execute(), which re-targets a
// subcommand through the root command and never reaches RunE.
func DeployOverridesForTest(args []string) (deploy.Overrides, error) {
	command := &cobra.Command{Use: "deploy", RunE: func(*cobra.Command, []string) error { return nil }}
	bindDeployFlags(command)
	if err := command.ParseFlags(args); err != nil {
		return deploy.Overrides{}, &cli.UsageError{Err: err}
	}
	return overridesFromFlags(command)
}

// DesktopBinaryArgsForTest exposes govard-desktop argument construction for tests.
func DesktopBinaryArgsForTest(background bool) []string {
	return buildDesktopBinaryArgs(background)
}

// DesktopBuildTagsForTest exposes the desktop build tags for tests.
func DesktopBuildTagsForTest(isProd bool) string {
	return desktopBuildTags(isProd)
}

// DesktopReleaseShipsForTest exposes desktopReleaseShipsFor for this package's external tests.
func DesktopReleaseShipsForTest(goos string) bool { return desktopReleaseShipsFor(goos) }

func DetectLocalAdminURLForTest(config engine.Config) string {
	return detectLocalAdminURL(config)
}

// DetectMixedInstallChannelPairsForTest exposes mixed channel detection for this package's external tests.
func DetectMixedInstallChannelPairsForTest(binaryNames []string, localBinDir, systemBinDir string) [][2]string {
	return detectMixedInstallChannelPairs(binaryNames, localBinDir, systemBinDir)
}

// DetectPHPCSStandardForTest exposes detectPHPCSStandard to the tests package.
func DetectPHPCSStandardForTest(root string) string {
	return detectPHPCSStandard(root)
}

// DisplayPercentForTest exposes displayPercent for tests.
func DisplayPercentForTest(current, total int64) int {
	return displayPercent(current, total)
}

// DoctorFixEnabledForTest exposes the --commit-implies---fix resolution.
func DoctorFixEnabledForTest(fixFlag, commitFlag bool) bool {
	return doctorFixEnabled(fixFlag, commitFlag)
}

// EnsureBootstrapAuthJSONForTest exposes ensureBootstrapAuthJSON for this package's external tests.
func EnsureBootstrapAuthJSONForTest(config engine.Config, mageUsername, magePassword string, assumeYes bool) error {
	return ensureBootstrapAuthJSON(config, BootstrapRuntimeOptions{
		MageUsername: strings.TrimSpace(mageUsername),
		MagePassword: strings.TrimSpace(magePassword),
		AssumeYes:    assumeYes,
	})
}

// EnsureVSCodeExtensionForTest exposes ensureVSCodeExtension to the tests package.
func EnsureVSCodeExtensionForTest(extensionID, settingLabel string) bool {
	return ensureVSCodeExtension(extensionID, settingLabel)
}

// EvaluateUpLockPolicyForTest exposes lock policy evaluation for tests.
func EvaluateUpLockPolicyForTest(cwd string, config engine.Config, update bool) ([]string, error) {
	return evaluateUpLockPolicy(cwd, config, update)
}

// ExtGangwayForTest exposes the Gangway VSCode extension ID to the tests package.
func ExtGangwayForTest() string {
	return extGangway
}

// ExtensionInstalledInDirsForTest exposes extensionInstalledInDirs to the tests package.
func ExtensionInstalledInDirsForTest(extensionID string, dirs []string) bool {
	return extensionInstalledInDirs(extensionID, dirs)
}

// FetchChannelReleaseTagForTest exposes fetchChannelReleaseTag for this package's external tests.
func FetchChannelReleaseTagForTest(client *http.Client, repo, channel string) (string, error) {
	return fetchChannelReleaseTag(client, repo, channel)
}

// FindDesktopBinaryForTest exposes desktop binary discovery for external tests.
func FindDesktopBinaryForTest() (string, error) {
	return findDesktopBinary()
}

// FindProjectRootFromForTest exposes findProjectRootFrom to the tests package.
func FindProjectRootFromForTest(start string) (string, error) {
	return findProjectRootFrom(start)
}

// FixGovardOwnershipForTest runs the fix handler.
func FixGovardOwnershipForTest(check engine.DoctorCheck) DoctorFixResult {
	return fixGovardOwnership(check)
}

// FormatThroughputSuffixForTest exposes formatThroughputSuffix for tests.
func FormatThroughputSuffixForTest(deltaBytes int64, elapsed time.Duration, remaining int64) string {
	return formatThroughputSuffix(deltaBytes, elapsed, remaining)
}

// FrameworkFreshInstallManagesOwnEnvUpForTest exposes frameworkFreshInstallManagesOwnEnvUp for this package's external tests.
func FrameworkFreshInstallManagesOwnEnvUpForTest(framework string) bool {
	return frameworkFreshInstallManagesOwnEnvUp(framework)
}

// FrameworkTestCommandForTest resolves one command without starting a
// container, so tests cover registry ownership of suite availability.
func FrameworkTestCommandForTest(framework string, suite string) (types.TestCommand, bool) {
	return frameworkTestCommand(framework, suite)
}

// FrameworkToolCommandsForTest exposes only framework-owned commands; generic
// Composer/PHP/Node tools deliberately remain outside the registry.
func FrameworkToolCommandsForTest() []FrameworkCommand {
	return frameworkToolCommands()
}

// GangwayImportHintForTest exposes gangwayImportHint to the tests package.
func GangwayImportHintForTest() string {
	return gangwayImportHint()
}

// GenCompletionForTest exposes cobra completion generation for tests
// and release packaging.
func GenCompletionForTest(shell string) (string, error) {
	var buf strings.Builder
	var err error
	switch shell {
	case "bash":
		err = rootCmd.GenBashCompletion(&buf)
	case "zsh":
		err = rootCmd.GenZshCompletion(&buf)
	case "fish":
		err = rootCmd.GenFishCompletion(&buf, true)
	case "powershell":
		err = rootCmd.GenPowerShellCompletion(&buf)
	default:
		return "", fmt.Errorf("unsupported shell: %s", shell)
	}
	if err != nil {
		return "", err
	}
	return buf.String(), nil
}

// GetConfigValueForTest exposes getConfigValue to this package's external tests.
func GetConfigValueForTest(config engine.Config, key string) (string, bool) {
	return getConfigValue(config, key)
}

// GovardOwnershipChownScriptForTest exposes the helper container script.
func GovardOwnershipChownScriptForTest(govardDir string, entries []engine.OwnedPath) (string, error) {
	return govardOwnershipChownScript(govardDir, entries)
}

// HandleRsyncErrorForTest is a wrapper for testing internal error handling logic.
func HandleRsyncErrorForTest(err error, scope string) (bool, error) {
	return handleRsyncError(err, scope)
}

// HandleRsyncErrorWithOutputForTest wraps the output-aware classifier for tests.
func HandleRsyncErrorWithOutputForTest(err error, scope string, output string) (bool, error) {
	return handleRsyncErrorWithOutput(err, scope, output)
}

// HasPHPStanConfigForTest exposes hasPHPStanConfig to the tests package.
func HasPHPStanConfigForTest(root string) bool {
	return hasPHPStanConfig(root)
}

// HumanErrorMessageForTest exposes humanErrorMessage for this package's external tests.
func HumanErrorMessageForTest(err error) string { return humanErrorMessage(err) }

// InitFrameworkOptionsForTest exposes the picker data for a registry-parity
// test without coupling that test to interactive terminal input.
func InitFrameworkOptionsForTest() []FrameworkSelectionOption {
	return frameworkSelectionOptions()
}

// MergeJSONObjectFileForTest exposes mergeJSONObjectFile to the tests package.
func MergeJSONObjectFileForTest(path string, set map[string]interface{}, unset []string) error {
	return mergeJSONObjectFile(path, set, unset)
}

// MergeJSONObjectFileMergingForTest exposes mergeJSONObjectFileMerging to the tests package.
func MergeJSONObjectFileMergingForTest(path string, set map[string]interface{}, unset []string, mergeKeys []string) error {
	return mergeJSONObjectFileMerging(path, set, unset, mergeKeys)
}

// MergeLaunchConfigForTest exposes mergeLaunchConfig to the tests package.
func MergeLaunchConfigForTest(path, workdir string) error {
	return mergeLaunchConfig(path, workdir)
}

// MissingSystemDependenciesForTest exposes missingSystemDependencies for this package's external tests.
func MissingSystemDependenciesForTest(hasCertutil bool, ldconfigOut string, fileExists func(string) bool, desktopInstalled bool) []string {
	return missingSystemDependencies(hasCertutil, ldconfigOut, fileExists, desktopInstalled)
}

func NeedsRemoteEnvironmentForTest(opts BootstrapRuntimeOptions) bool {
	return needsRemoteEnvironment(opts)
}

// NewCappedBufferForTest exposes the capture buffer for tests.
func NewCappedBufferForTest(limit int) interface {
	Write([]byte) (int, error)
	String() string
} {
	return &cappedBuffer{limit: limit}
}

// NormalizeIntelephensePHPVersionForTest exposes normalizeIntelephensePHPVersion to the tests package.
func NormalizeIntelephensePHPVersionForTest(version string) string {
	return normalizeIntelephensePHPVersion(version)
}

// NormalizeReleaseTagForTest exposes normalizeReleaseTag for this package's external tests.
func NormalizeReleaseTagForTest(tag string) string {
	return normalizeReleaseTag(tag)
}

// OfferSSHKeyCopyOnAuthFailureForTest exposes offerSSHKeyCopyOnAuthFailure for tests.
func OfferSSHKeyCopyOnAuthFailureForTest(remoteName string, remoteCfg engine.RemoteConfig) error {
	return offerSSHKeyCopyOnAuthFailure(remoteName, remoteCfg)
}

func OpenAdminNoticeForTest(framework string, openedPath string) string {
	return frameworks.AdminPathNotice(framework, openedPath)
}

func OpenAdminURLForTest(config engine.Config) string {
	return openAdminURL(config)
}

// OrderProjectListRowsForTest exposes the project list ordering to the tests package.
func OrderProjectListRowsForTest(entries []engine.ProjectRegistryEntry, running map[string]bool) [][]string {
	return orderProjectListRows(entries, running)
}

func ParseEnvMapForTest(raw string) map[string]string {
	return parseEnvMap(raw)
}

// PhpstanDefaultOptionsForTest exposes phpstanDefaultOptions to the tests package.
func PhpstanDefaultOptionsForTest(framework string) []string {
	return phpstanDefaultOptions(framework)
}

// PolishRebrandedHelpForTest exposes compose-help post-processing for tests.
func PolishRebrandedHelpForTest(helpText, govardCmdName, detectedSubcommand string) string {
	return polishRebrandedHelp(helpText, govardCmdName, detectedSubcommand)
}

// PrepareFrameworkComposerForTest exposes the generic composer preparation
// dispatch for a focused capability test.
func PrepareFrameworkComposerForTest(config engine.Config) error {
	return prepareFrameworkComposer(config)
}

// ProjectRemoteDBCredentialsForTest exposes framework-aware remote metadata
// projection without creating an SSH connection.
func ProjectRemoteDBCredentialsForTest(config engine.Config, metadata remote.RemoteDatabaseMetadata, useConfigTablePrefix bool) RemoteDBCredentialsForTest {
	credentials := projectRemoteDBCredentials(config, metadata, useConfigTablePrefix)
	return RemoteDBCredentialsForTest{
		Host:        credentials.Host,
		Port:        credentials.Port,
		Username:    credentials.Username,
		Database:    credentials.Database,
		TablePrefix: credentials.TablePrefix,
	}
}

func ProxyEnvToComposeForTest(cmd *cobra.Command, args []string) error {
	return proxyEnvToCompose(cmd, args)
}

// PruneVendorExcludesForTest exposes pruneVendorExcludes to the tests package.
func PruneVendorExcludesForTest(path string) ([]string, error) {
	return pruneVendorExcludes(path)
}

// ReconcileResumeBuildModeForTest exposes reconcileResumeBuildMode to this package's external tests.
func ReconcileResumeBuildModeForTest(release *deploy.Release, options deploy.Options, explicitBuild string) (deploy.Options, error) {
	return reconcileResumeBuildMode(release, options, explicitBuild)
}

// RecordTunnelPIDForTest exposes writeTunnelPIDExclusive to this package's external tests.
func RecordTunnelPIDForTest(projectName string, pid int, argv string) error {
	return writeTunnelPIDExclusive(projectName, pid, strings.Fields(argv))
}

func RedactedOpenDBConnectionURLForTest(username string, password string, database string, localPort int) string {
	return redactedOpenDBConnectionURL(dbCredentials{
		Username: username,
		Password: password,
		Database: database,
	}, localPort)
}

// RemoteDumpSuccessMessageForTest exposes remoteDumpSuccessMessage for tests.
func RemoteDumpSuccessMessageForTest(environment string, remotePath string) string {
	return remoteDumpSuccessMessage(environment, remotePath)
}

// ResetDBFlagsForTest resets db command flags to defaults for tests.
func ResetDBFlagsForTest() {
	dbCmd.Flags().VisitAll(func(flag *pflag.Flag) {
		_ = flag.Value.Set(flag.DefValue)
		flag.Changed = false
	})
}

// ResetOpenFlagsForTest resets open command flag-backed globals for tests.
func ResetOpenFlagsForTest() {
	openEnvironment = ""
	openPma = false
	openClient = false
	openCmd.Flags().VisitAll(func(flag *pflag.Flag) {
		_ = flag.Value.Set(flag.DefValue)
		flag.Changed = false
	})
}

// ResolveBootstrapMetaVersionForTest exposes resolveBootstrapMetaVersion for this package's external tests.
func ResolveBootstrapMetaVersionForTest(framework, flagVersion, configVersion string, fresh bool) (string, string, string, error) {
	return resolveBootstrapMetaVersion(framework, flagVersion, configVersion, fresh)
}

// ResolveDBImportReaderForTest exposes resolveDBImportReader for this package's external tests.
func ResolveDBImportReaderForTest(options DBCommandOptions) (io.Reader, io.Closer, int64, error) {
	return resolveDBImportReader(options)
}

// ResolveDBRemoteForTest exposes resolveDBRemote for this package's external tests.
func ResolveDBRemoteForTest(config engine.Config, name string, forWrite bool) (engine.RemoteConfig, error) {
	return resolveDBRemote(config, name, forWrite)
}

// ResolveDesktopUpdateTargetsForTest exposes desktop update target discovery for this package's external tests.
func ResolveDesktopUpdateTargetsForTest(cliExecutablePath string) []string {
	return resolveDesktopUpdateTargets(cliExecutablePath)
}

func ResolveOpenDBEnvironmentForTest(config engine.Config, requestedEnvironment string) (string, bool, error) {
	return resolveOpenDBEnvironment(config, requestedEnvironment)
}

func ResolveOpenEnvironmentForTest(config engine.Config, requestedEnvironment string) (string, bool, error) {
	return resolveOpenEnvironment(config, requestedEnvironment)
}

// ResolvePositionalPathArgForTest exposes resolvePositionalPathArg's precedence
// rules for testing without needing a full cobra.Command. pathFlagChanged
// simulates cmd.Flags().Changed("path").
func ResolvePositionalPathArgForTest(pathFlagChanged bool, currentPath string, args []string) string {
	if pathFlagChanged || currentPath != "" {
		return currentPath
	}
	if len(args) == 0 {
		return currentPath
	}
	candidate := strings.TrimSpace(args[0])
	if candidate == "" {
		return currentPath
	}
	if _, consumedByMedia := normalizeExplicitMediaModeArg(args); consumedByMedia {
		return currentPath
	}
	return candidate
}

func ResolveToolExecutionForTest(config engine.Config, _ string) (string, string, string) {
	target := engine.ResolveToolTarget(config, "")
	return target.ContainerName, target.Workdir, target.User
}

// ResolveTryOptionsForTest exposes the flag-to-options mapping to the tests
// package, which cannot reach the command's unexported internals.
func ResolveTryOptionsForTest(args []string) (try.Options, error) {
	return resolveTryOptions(args)
}

// RunBootstrapComposerPrepareForTest exposes runBootstrapComposerPrepare for this package's external tests.
func RunBootstrapComposerPrepareForTest(config engine.Config) error {
	return runBootstrapComposerPrepare(config)
}

// RunBootstrapFrameworkFreshInstallForTest exposes runBootstrapFrameworkFreshInstall for this package's external tests.
func RunBootstrapFrameworkFreshInstallForTest(cmd *cobra.Command, config engine.Config, source, metaVersion string) error {
	return runBootstrapFrameworkFreshInstall(cmd, config, BootstrapRuntimeOptions{
		Source:      strings.TrimSpace(source),
		MetaVersion: strings.TrimSpace(metaVersion),
	})
}

// RunBootstrapFrameworkFreshInstallWithOptionsForTest exposes
// runBootstrapFrameworkFreshInstall for this package's external tests that need to set
// fields RunBootstrapFrameworkFreshInstallForTest doesn't forward (e.g.
// SkipUp).
func RunBootstrapFrameworkFreshInstallWithOptionsForTest(cmd *cobra.Command, config engine.Config, opts BootstrapRuntimeOptions) error {
	return runBootstrapFrameworkFreshInstall(cmd, config, opts)
}

// RunBootstrapFreshForTest exposes runBootstrapFresh for this package's external tests.
func RunBootstrapFreshForTest(cmd *cobra.Command, config engine.Config, opts BootstrapRuntimeOptions) (bool, error) {
	return runBootstrapFresh(cmd, config, opts)
}

// RunBootstrapHyvaInstallForTest exposes runBootstrapHyvaInstall for this package's external tests.
func RunBootstrapHyvaInstallForTest(cmd *cobra.Command, hyvaToken string) error {
	return runBootstrapHyvaInstall(cmd, BootstrapRuntimeOptions{
		HyvaToken: strings.TrimSpace(hyvaToken),
	})
}

// RunBootstrapRemoteForTest exposes runBootstrapRemote for this package's external tests.
func RunBootstrapRemoteForTest(cmd *cobra.Command, config engine.Config, opts BootstrapRuntimeOptions) error {
	return runBootstrapRemote(cmd, config, opts)
}

// RunDeployCheckPreflightForTest exposes runDeployCheckPreflight to this package's external tests.
func RunDeployCheckPreflightForTest(cmd *cobra.Command, remoteIsSandbox, serverBuild bool, preflight func() error) error {
	return runDeployCheckPreflight(cmd, remoteIsSandbox, serverBuild, preflight)
}

// RunPythonCreateProjectContainerForTest exposes runPythonCreateProjectContainer for this package's external tests.
func RunPythonCreateProjectContainerForTest(config engine.Config, projectDir string, commandLine string) error {
	return runPythonCreateProjectContainer(config, projectDir, commandLine)
}

// RunSleepForTest exposes sleep execution for tests.
func RunSleepForTest() error {
	return runSleep()
}

// RunWakeForTest exposes wake execution for tests.
func RunWakeForTest() error {
	return runWake()
}

// SSHKeyCopyConfirmPrinterForTest exposes sshKeyCopyConfirmPrinter for tests.
func SSHKeyCopyConfirmPrinterForTest() *pterm.InteractiveConfirmPrinter {
	return sshKeyCopyConfirmPrinter()
}

// SandboxComposerAuthForTest exposes sandboxComposerAuth to this package's external tests.
func SandboxComposerAuthForTest(remoteIsSandbox, serverBuild bool, getenv func(string) string, readFile func(string) ([]byte, error), home, cwd string) (string, string) {
	return sandboxComposerAuth(remoteIsSandbox, serverBuild, getenv, readFile, home, cwd)
}

// SelfUpdateLatestReleaseURLForTest exposes selfUpdateLatestReleaseURL for this package's external tests.
func SelfUpdateLatestReleaseURLForTest(repo string) string {
	return selfUpdateLatestReleaseURL(repo)
}

// SelfUpdateReleaseBaseURLForTest exposes selfUpdateReleaseBaseURL for this package's external tests.
func SelfUpdateReleaseBaseURLForTest(repo, releaseTag string) string {
	return selfUpdateReleaseBaseURL(repo, releaseTag)
}

// SetBootstrapEnsureInitForTest replaces the init step and returns a restore
// function.
func SetBootstrapEnsureInitForTest(fn func(*cobra.Command, string) error) func() {
	original := bootstrapEnsureInit
	bootstrapEnsureInit = fn
	return func() { bootstrapEnsureInit = original }
}

// SetBootstrapFreshInstallForTest replaces the fresh-install step and returns a
// restore function.
func SetBootstrapFreshInstallForTest(fn func(*cobra.Command, engine.Config, BootstrapRuntimeOptions) error) func() {
	original := bootstrapFreshInstall
	bootstrapFreshInstall = fn
	return func() { bootstrapFreshInstall = original }
}

func SetBootstrapRemoteDirExistsForTest(fn func(remoteName string, remoteCfg engine.RemoteConfig, remotePath string) bool) func() {
	previous := bootstrapRemoteDirExists
	bootstrapRemoteDirExists = fn
	return func() {
		bootstrapRemoteDirExists = previous
	}
}

// SetConfigValueForTest exposes setConfigValue to this package's external tests.
func SetConfigValueForTest(config *engine.Config, key string, value string) (bool, error) {
	return setConfigValue(config, key, value)
}

// SetDesktopExecutablePathForTest overrides os.Executable usage for tests.
func SetDesktopExecutablePathForTest(fn func() (string, error)) func() {
	previous := desktopExecutablePath
	desktopExecutablePath = fn
	return func() {
		desktopExecutablePath = previous
	}
}

// SetDesktopLookPathForTest overrides exec.LookPath usage for tests.
func SetDesktopLookPathForTest(fn func(file string) (string, error)) func() {
	previous := desktopBinaryLookPath
	desktopBinaryLookPath = fn
	return func() {
		desktopBinaryLookPath = previous
	}
}

// SetDiscoverRunningGovardProjectsForSleepForTest overrides running-project discovery for tests.
func SetDiscoverRunningGovardProjectsForSleepForTest(fn func() ([]string, error)) func() {
	previous := discoverRunningGovardProjectsForSleep
	if fn == nil {
		discoverRunningGovardProjectsForSleep = discoverRunningGovardProjects
	} else {
		discoverRunningGovardProjectsForSleep = fn
	}
	return func() {
		discoverRunningGovardProjectsForSleep = previous
	}
}

// SetDoctorDependenciesForTest overrides doctor diagnostics dependencies for tests.
func SetDoctorDependenciesForTest(dependencies engine.DoctorDependencies) func() {
	previous := doctorDependencies
	doctorDependencies = dependencies
	return func() {
		doctorDependencies = previous
	}
}

func SetEnvDependenciesForTest(deps EnvDependenciesForTest) func() {
	previous := envDeps

	if deps.RunCompose != nil {
		envDeps.RunCompose = deps.RunCompose
	} else {
		envDeps.RunCompose = engine.RunCompose
	}
	if deps.RenderBlueprintWithProfile != nil {
		envDeps.RenderBlueprintWithProfile = deps.RenderBlueprintWithProfile
	} else {
		envDeps.RenderBlueprintWithProfile = engine.RenderBlueprintWithProfile
	}
	if deps.RegisterDomains != nil {
		envDeps.RegisterDomains = deps.RegisterDomains
	} else {
		envDeps.RegisterDomains = proxy.RegisterDomains
	}
	if deps.UnregisterDomain != nil {
		envDeps.UnregisterDomain = deps.UnregisterDomain
	} else {
		envDeps.UnregisterDomain = proxy.UnregisterDomain
	}
	if deps.RegisterSearchDomains != nil {
		envDeps.RegisterSearchDomains = deps.RegisterSearchDomains
	} else {
		envDeps.RegisterSearchDomains = proxy.RegisterSearchDomains
	}
	if deps.UnregisterSearchDomain != nil {
		envDeps.UnregisterSearchDomain = deps.UnregisterSearchDomain
	} else {
		envDeps.UnregisterSearchDomain = proxy.UnregisterSearchDomain
	}
	if deps.RegisterRabbitMQDomains != nil {
		envDeps.RegisterRabbitMQDomains = deps.RegisterRabbitMQDomains
	} else {
		envDeps.RegisterRabbitMQDomains = proxy.RegisterRabbitMQDomains
	}
	if deps.UnregisterRabbitMQDomain != nil {
		envDeps.UnregisterRabbitMQDomain = deps.UnregisterRabbitMQDomain
	} else {
		envDeps.UnregisterRabbitMQDomain = proxy.UnregisterRabbitMQDomain
	}
	if deps.AddHostsEntry != nil {
		envDeps.AddHostsEntry = deps.AddHostsEntry
	} else {
		envDeps.AddHostsEntry = engine.AddHostsEntry
	}
	if deps.RemoveHostsEntry != nil {
		envDeps.RemoveHostsEntry = deps.RemoveHostsEntry
	} else {
		envDeps.RemoveHostsEntry = engine.RemoveHostsEntry
	}
	if deps.IsDomainResolvableLocally != nil {
		envDeps.IsDomainResolvableLocally = deps.IsDomainResolvableLocally
	} else {
		envDeps.IsDomainResolvableLocally = engine.IsDomainResolvableLocally
	}
	if deps.RunHooks != nil {
		envDeps.RunHooks = deps.RunHooks
	} else {
		envDeps.RunHooks = engine.RunHooks
	}
	if deps.RefreshPMAActiveProjects != nil {
		envDeps.RefreshPMAActiveProjects = deps.RefreshPMAActiveProjects
	} else {
		envDeps.RefreshPMAActiveProjects = engine.RefreshPMAActiveProjects
	}

	return func() {
		envDeps = previous
	}
}

// SetFinalizePollIntervalForTest overrides the finalize-phase poll interval for tests.
func SetFinalizePollIntervalForTest(d time.Duration) func() {
	previous := finalizePollInterval
	finalizePollInterval = d
	return func() {
		finalizePollInterval = previous
	}
}

// SetFrameworkLookupForAutoConfigureForTest swaps the framework-lookup used
// by applyFrameworkAutoConfiguration so tests can exercise a fake
// AutoConfigure closure without registering a throwaway framework in the
// real, process-global frameworks registry.
func SetFrameworkLookupForAutoConfigureForTest(fn func(name string) (types.FrameworkDefinition, bool)) func() {
	previous := frameworkLookupForAutoConfigure
	frameworkLookupForAutoConfigure = fn
	return func() {
		frameworkLookupForAutoConfigure = previous
	}
}

// SetFrameworkLookupForBootstrapForTest swaps the registry lookup used by the
// clone-bootstrap capabilities. It lets tests exercise a hook without running
// an external framework command.
func SetFrameworkLookupForBootstrapForTest(fn func(name string) (types.FrameworkDefinition, bool)) func() {
	previous := frameworkLookupForBootstrap
	frameworkLookupForBootstrap = fn
	return func() { frameworkLookupForBootstrap = previous }
}

// SetGovardOwnershipFixDepsForTest swaps the dependencies and returns a restore.
func SetGovardOwnershipFixDepsForTest(deps govardOwnershipFixDeps) func() {
	previous := ownershipFixDeps
	ownershipFixDeps = deps
	return func() { ownershipFixDeps = previous }
}

func SetGovardSubcommandRunnerForTest(fn func(cmd *cobra.Command, args ...string) error) func() {
	previous := govardSubcommandRunner
	govardSubcommandRunner = fn
	return func() {
		govardSubcommandRunner = previous
	}
}

// SetLockDependenciesForTest swaps lock dependencies and returns a restore callback.
func SetLockDependenciesForTest(deps engine.LockDependencies) func() {
	previous := lockDependencies
	lockDependencies = deps
	return func() {
		lockDependencies = previous
	}
}

// SetNodeCreateProjectRunnerForTest overrides the throwaway Node container
// runner used by Next.js's fresh-install, returning a restore function.
func SetNodeCreateProjectRunnerForTest(fn func(config engine.Config, projectDir string, commandLine string) error) func() {
	previous := nodeCreateProjectRunner
	nodeCreateProjectRunner = fn
	return func() {
		nodeCreateProjectRunner = previous
	}
}

func SetPHPContainerShellRunnerForTest(fn func(config engine.Config, commandLine string) error) func() {
	previous := phpContainerShellRunner
	if fn != nil {
		phpContainerShellRunner = fn
	}
	return func() {
		phpContainerShellRunner = previous
	}
}

// SetPythonCreateProjectRunnerForTest overrides the throwaway Python container
// runner used by Django's fresh-install, returning a restore function.
func SetPythonCreateProjectRunnerForTest(fn func(config engine.Config, projectDir string, commandLine string) error) func() {
	previous := pythonCreateProjectRunner
	if fn != nil {
		pythonCreateProjectRunner = fn
	}
	return func() {
		pythonCreateProjectRunner = previous
	}
}

// SetReadProjectRegistryEntriesForSleepForTest overrides registry reader for tests.
func SetReadProjectRegistryEntriesForSleepForTest(fn func() ([]engine.ProjectRegistryEntry, error)) func() {
	previous := readProjectRegistryEntriesForSleep
	if fn == nil {
		readProjectRegistryEntriesForSleep = engine.ReadProjectRegistryEntries
	} else {
		readProjectRegistryEntriesForSleep = fn
	}
	return func() {
		readProjectRegistryEntriesForSleep = previous
	}
}

// SetRunProjectGovardCommandForSleepForTest overrides project command runner for tests.
func SetRunProjectGovardCommandForSleepForTest(fn func(projectPath string, args ...string) error) func() {
	previous := runProjectGovardCommandForSleep
	if fn == nil {
		runProjectGovardCommandForSleep = runGovardProjectCommand
	} else {
		runProjectGovardCommandForSleep = fn
	}
	return func() {
		runProjectGovardCommandForSleep = previous
	}
}

// SetStdinIsTerminalForTest overrides terminal detection for tests.
func SetStdinIsTerminalForTest(fn func() bool) func() {
	previous := stdinIsTerminalFn
	if fn != nil {
		stdinIsTerminalFn = fn
	}
	return func() {
		stdinIsTerminalFn = previous
	}
}

// SetSyncResolveSymlinksForTest sets the opt-in for tests.
func SetSyncResolveSymlinksForTest(v bool) { syncResolveSymlinks = v }

// SetVSCodeSetupYesForTest overrides the --yes flag value for tests.
func SetVSCodeSetupYesForTest(value bool) {
	vscodeSetupYes = value
}

func ShouldIgnoreFrameworkPostCloneErrorForTest(framework string, err error, cwd string) bool {
	return shouldIgnoreFrameworkPostCloneError(engine.Config{Framework: framework}, err, cwd)
}

// ShouldOfferSSHKeyCopyForTest exposes shouldOfferSSHKeyCopy for tests.
func ShouldOfferSSHKeyCopyForTest(remoteName string, remoteCfg engine.RemoteConfig, interactive bool, pubKeyPath string) bool {
	return shouldOfferSSHKeyCopy(remoteName, remoteCfg, interactive, pubKeyPath)
}

// ShouldRunComposerDumpAutoloadForTest exposes the registry-driven policy for
// a focused regression test.
func ShouldRunComposerDumpAutoloadForTest(framework string, composerJSONExists bool) bool {
	return shouldRunComposerDumpAutoload(framework, composerJSONExists)
}

func ShouldRunFrameworkPostCloneForTest(framework string, composerInstall bool) bool {
	return shouldRunFrameworkPostClone(engine.Config{Framework: framework}, BootstrapRuntimeOptions{ComposerInstall: composerInstall})
}

func ShouldSkipBootstrapMediaSyncForTest(config engine.Config, source string, mediaMode string, clone bool, codeOnly bool) (bool, string) {
	return shouldSkipBootstrapMediaSync(config, BootstrapRuntimeOptions{
		Source:    source,
		MediaSync: mediaMode,
		Clone:     clone,
		CodeOnly:  codeOnly,
	})
}

// SignalProcessForTest exposes signalProcess to this package's external tests.
func SignalProcessForTest(pid int, sig os.Signal) error {
	return signalProcess(pid, sig)
}

// SleepStatePathForTest exposes resolved sleep-state path for tests.
func SleepStatePathForTest() string {
	return sleepStatePath()
}

// SplitPassthroughGlobalsForTest exposes the splitter so a test can pin the
// boundary without driving a whole command.
func SplitPassthroughGlobalsForTest(args []string) passthroughGlobals {
	return splitPassthroughGlobals(args)
}

// StartDevAppForTest starts the desktop-app command the way runDesktopDev does:
// in its own process group, with the whole group signalled when ctx is
// cancelled. The caller owns Wait, exactly as runDesktopDev does.
func StartDevAppForTest(ctx context.Context, name string, args ...string) (*DevProcessForTest, error) {
	c := exec.Command(name, args...)
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if _, err := startDevGrouped(ctx, c); err != nil {
		return nil, err
	}
	return &DevProcessForTest{Cmd: c, Stdout: out}, nil
}

// StartDevProcessForTest starts a command the way runDesktopDev starts Vite.
func StartDevProcessForTest(name string, args ...string) (*DevProcessForTest, error) {
	c := exec.Command(name, args...)
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	configureDevProcess(c)
	if err := c.Start(); err != nil {
		return nil, err
	}
	return &DevProcessForTest{Cmd: c, Stdout: out}, nil
}

// StatusTableDataForTest exposes statusTableData.
func StatusTableDataForTest(current string, running []string, entries []engine.ProjectRegistryEntry) pterm.TableData {
	return statusTableData(current, running, entries)
}

// StopDevProcessForTest stops a command the way runDesktopDev stops Vite.
func StopDevProcessForTest(c *exec.Cmd) { stopDevProcess(c) }

// StripSvcUpArgsForTest exposes Govard-toggle stripping for 'svc up'.
func StripSvcUpArgsForTest(args []string) []string {
	return stripSvcUpArgs(args)
}

// ToolExitCodeForTest exposes toolExitCode to the tests package.
func ToolExitCodeForTest(err error) (int, bool) {
	return toolExitCode(err)
}

// TrackProjectRegistryForTest exposes project registry tracking for tests.
func TrackProjectRegistryForTest(config engine.Config, cwd string, command string) error {
	return trackProjectRegistry(config, cwd, command)
}

// TryCommandForTest exposes the command so tests can read its annotations and
// flip its flags.
func TryCommandForTest() *cobra.Command {
	return tryCmd
}

// TunnelArgvMatchesForTest exposes tunnelArgvMatches to this package's external tests.
func TunnelArgvMatchesForTest(recorded, observed string) bool {
	return tunnelArgvMatches(recorded, observed)
}

// TunnelPIDFileForTest exposes tunnelPIDFilePath to this package's external tests.
func TunnelPIDFileForTest(projectName string) string {
	return tunnelPIDFilePath(projectName)
}

// TunnelPIDRecordForTest exposes readTunnelPIDRecord to this package's external tests.
func TunnelPIDRecordForTest(projectName string) (TunnelPIDRecord, bool) {
	record, found, err := readTunnelPIDRecord(projectName)
	if err != nil {
		return TunnelPIDRecord{}, false
	}
	return record, found
}

// UnlockForTest exposes unlockDeploy to this package's external tests.
func UnlockForTest(ctx context.Context, host deploy.Host, remote string, options deploy.Options, force bool, out io.Writer) error {
	return unlockDeploy(ctx, host, remote, options, force, out)
}

// VSCodeIndexSettingsForTest exposes vscodeIndexSettings to the tests package.
func VSCodeIndexSettingsForTest(framework string) map[string]interface{} {
	return vscodeIndexSettings(framework)
}

func ValidateFrameworkForCommandForTest(commandName string, config engine.Config) error {
	var target FrameworkCommand
	found := false
	for _, tc := range frameworkCommands {
		if tc.Name == commandName {
			target = tc
			found = true
			break
		}
		for _, alias := range tc.Aliases {
			if alias == commandName {
				target = tc
				found = true
				break
			}
		}
	}

	if !found {
		return fmt.Errorf("command not found")
	}

	if len(target.Frameworks) > 0 {
		frameworkFound := false
		for _, f := range target.Frameworks {
			if f == config.Framework {
				frameworkFound = true
				break
			}
		}
		if !frameworkFound {
			return fmt.Errorf("the '%s' command is only available for %s projects (current: %s)", commandName, strings.Join(target.Frameworks, "/"), config.Framework)
		}
	}

	return nil
}

// ValidateReleaseTagForTest exposes validateReleaseTag for this package's external tests.
func ValidateReleaseTagForTest(tag string) (string, error) {
	return validateReleaseTag(tag)
}

// VersionChannelNoticeForTest exposes versionChannelNotice for this package's external tests.
func VersionChannelNoticeForTest(channel string) string {
	return versionChannelNotice(channel)
}

// WaitForImportCompletionForTest exposes waitForImportCompletion for tests.
func WaitForImportCompletionForTest(bar *pterm.ProgressbarPrinter, label string, startedAt time.Time, importCmd *exec.Cmd, poll func() (int64, error)) error {
	return waitForImportCompletion(bar, label, startedAt, importCmd, poll)
}

// WarnRootOwnershipRiskForTest exposes the warning with injected identity.
func WarnRootOwnershipRiskForTest(w io.Writer, projectRoot string, euid int, ownerUID func(string) (int, error)) {
	warnRootOwnershipRiskWith(w, projectRoot, euid, ownerUID)
}

// WithSandboxComposerAuthForTest exposes withSandboxComposerAuth to this package's external tests.
func WithSandboxComposerAuthForTest(cmd *cobra.Command, remoteIsSandbox, serverBuild bool, run func()) {
	withSandboxComposerAuth(cmd, remoteIsSandbox, serverBuild, run)
}

// WriteDumpFileForTest exposes writeDumpFile for tests.
func WriteDumpFileForTest(dumpCommand *exec.Cmd, targetPath string) error {
	return writeDumpFile(dumpCommand, targetPath, io.Discard)
}

// WriteOperationEventForTest exposes operation event writing for tests.
func WriteOperationEventForTest(
	operation string,
	status engine.OperationStatus,
	config engine.Config,
	source string,
	destination string,
	message string,
	category string,
	duration time.Duration,
) error {
	return writeOperationEvent(operation, status, config, source, destination, message, category, duration)
}

// LocalAdminDBQueryArgsForTest exposes the local admin settings query argv.
func LocalAdminDBQueryArgsForTest(container, user, database, query string, withPassword bool) []string {
	return localAdminDBQueryArgs(container, user, database, query, withPassword)
}

// SetDoctorReportForTest replaces the doctor run, so no check or fix touches the host.
func SetDoctorReportForTest(report engine.DoctorReport) func() {
	previous := doctorRunDiagnostics
	doctorRunDiagnostics = func(engine.DoctorDependencies) engine.DoctorReport { return report }
	return func() {
		doctorRunDiagnostics = previous
	}
}

// RunProjectCustomCommandForTest runs one discovered custom command.
func RunProjectCustomCommandForTest(command engine.ProjectCommand, args []string) error {
	return runProjectCustomCommand(command, args)
}

// TuneProjectProfileForTest runs the doctor's profile tune without prompting.
func TuneProjectProfileForTest() DoctorFixResult {
	return tuneProjectProfileCore(engine.DoctorCheck{}, true, true)
}

// InstallHookEventsForTest wraps a command tree as Execute does.
func InstallHookEventsForTest(root *cobra.Command) { installHookEvents(root) }

// UnmarkHookEventsForTest forgets that command was wrapped, after a test
// replaced its RunE.
func UnmarkHookEventsForTest(command *cobra.Command) {
	delete(command.Annotations, annotationHooksFired)
}

// WrapRootForTest wraps the real command tree and returns its undo.
func WrapRootForTest() func() {
	var undo []func()
	var visit func(*cobra.Command)
	visit = func(command *cobra.Command) {
		for _, child := range command.Commands() {
			visit(child)
		}
		run, runE := command.Run, command.RunE
		if command.Annotations[annotationHooksFired] == "" {
			undo = append(undo, func() {
				command.Run, command.RunE = run, runE
				delete(command.Annotations, annotationHooksFired)
			})
		}
	}
	visit(rootCmd)
	installHookEvents(rootCmd)
	return func() {
		for _, restore := range undo {
			restore()
		}
	}
}

// HookEventsForTest exposes hookEventsFor.
func HookEventsForTest(command *cobra.Command, args []string) []string {
	return hookEventsFor(command, args)
}

// HasNoHookEventsForTest reports whether a published name is one that fires
// nothing on purpose: an excluded command, a help-only one, or a group.
func HasNoHookEventsForTest(name string, command *cobra.Command, rest []string) bool {
	first, _, _ := strings.Cut(name, " ")
	switch {
	case first == "version" || first == "hooks":
		return true
	case command.Annotations[annotationHelpOnly] != "" || !command.Runnable():
		return true
	case dispatchGroups[command.Name()] != nil || slices.Contains(serviceCommands, command.Name()):
		return len(rest) == 0
	}
	return false
}

// ToolResultErrorForTest exposes toolResultError.
func ToolResultErrorForTest(err error) error { return toolResultError(err) }
