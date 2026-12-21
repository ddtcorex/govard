package updater

import (
	"net/http"
	"os"
)

// InstallSourceForTest exposes detection with an explicit marker value for this package's external tests.
func InstallSourceForTest(marker string) string {
	return normalizeInstallSource(os.Getenv(installSourceEnvVar), marker)
}

// SetUpdateCheckHTTPClientForTest overrides the HTTP client used by update checks.
func SetUpdateCheckHTTPClientForTest(client *http.Client) func() {
	previous := updateCheckHTTPClient
	if client != nil {
		updateCheckHTTPClient = client
	}
	return func() {
		updateCheckHTTPClient = previous
	}
}

// ShouldNotifyUpdateForTest exposes update comparison logic for this package's external tests.
func ShouldNotifyUpdateForTest(currentVersion, latestTag string) bool {
	return shouldNotifyUpdate(currentVersion, latestTag)
}
