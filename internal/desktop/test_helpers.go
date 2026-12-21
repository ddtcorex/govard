package desktop

import (
	"strings"

	"govard/internal/engine"
)

// BuildRemoteAdminURLForTest exposes remote admin URL formatting for tests.
func BuildRemoteAdminURLForTest(remote RemoteConfigSnapshot, adminPath string) string {
	return buildRemoteAdminURLForDesktop(engine.RemoteConfig{
		Host: strings.TrimSpace(remote.Host),
		URL:  strings.TrimSpace(remote.URL),
	}, adminPath)
}

func containsCapability(capabilities []string, name string) bool {
	for _, capability := range capabilities {
		if strings.EqualFold(strings.TrimSpace(capability), name) {
			return true
		}
	}
	return false
}

func desktopBoolPtr(v bool) *bool {
	if v {
		return nil
	}
	return engine.BoolPtr(false)
}
