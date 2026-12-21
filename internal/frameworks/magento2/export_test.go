package magento2

import (
	"bytes"
	"context"
	"encoding/json"
	"io"

	"govard/internal/engine"
)

// IsMagentoConfigPathUnavailableForTest exposes isMagentoConfigPathUnavailable for this package's external tests.
func IsMagentoConfigPathUnavailableForTest(output string) bool {
	return isMagentoConfigPathUnavailable(output)
}

// IsMagentoElasticsuiteProjectForTest exposes isMagentoElasticsuiteProject for this package's external tests.
func IsMagentoElasticsuiteProjectForTest() bool {
	return isMagentoElasticsuiteProject()
}

// MaybeRunMagentoComposerInstallForTest exposes maybeRunMagentoComposerInstall for this package's external tests.
func MaybeRunMagentoComposerInstallForTest(projectName string, config engine.Config) {
	maybeRunMagentoComposerInstall(projectName, config)
}

func MergeComposerMapKeysForTest(current map[string]interface{}, target map[string]interface{}, key string) {
	mergeComposerMapKeys(current, target, key, "magento/")
}

// ResolveFrontendSyncLumaThemesFileForTest exposes resolveFrontendSyncLumaThemesFile for tests.
func ResolveFrontendSyncLumaThemesFileForTest(root string) (string, error) {
	return resolveFrontendSyncLumaThemesFile(root)
}

// RunPreservingUnchangedConfigPHPForTest exposes runPreservingUnchangedConfigPHP for tests.
func RunPreservingUnchangedConfigPHPForTest(projectRoot string, run func() error) error {
	return runPreservingUnchangedConfigPHP(projectRoot, run)
}

// SetFrontendPrepareComposeRunnerForTest replaces the Compose runner that reads
// the Luma theme map.
func SetFrontendPrepareComposeRunnerForTest(fn func(ctx context.Context, root string, config engine.Config, composePath string) (string, error)) func() {
	previous := frontendPrepareRunCompose
	frontendPrepareRunCompose = fn
	return func() { frontendPrepareRunCompose = previous }
}

// SetFrontendPrepareDockerExecForTest replaces the docker exec runner used to
// deploy Luma theme sources.
func SetFrontendPrepareDockerExecForTest(fn func(ctx context.Context, args []string) error) func() {
	previous := frontendPrepareDockerExec
	frontendPrepareDockerExec = fn
	return func() { frontendPrepareDockerExec = previous }
}

// SetMagentoComposerInstallRunnerForTest overrides the composer-install runner used by
// maybeRunMagentoComposerInstall for tests.
func SetMagentoComposerInstallRunnerForTest(fn func(projectName string, config engine.Config, stdout, stderr io.Writer) error) func() {
	prev := runMagentoComposerInstallFn
	runMagentoComposerInstallFn = fn
	return func() {
		runMagentoComposerInstallFn = prev
	}
}

// UpgradeVariantForTest exposes Magento 2's own UpgradeVariant for tests.
func UpgradeVariantForTest() UpgradeVariant {
	return defaultUpgradeVariant
}

// ValidateProfilesJSONStrictForTest decodes the embedded profiles.json with
// DisallowUnknownFields and returns the first decode error, so tests catch a
// key the structs above do not model. The runtime loader in init stays
// lenient on purpose: a strict decode failure there would leave every
// profile empty.
func ValidateProfilesJSONStrictForTest() error {
	data, err := profilesJSON.ReadFile("profiles.json")
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var registry profileRegistry
	return decoder.Decode(&registry)
}
