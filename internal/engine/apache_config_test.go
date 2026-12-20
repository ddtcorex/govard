package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/testutil"
)

func TestApacheHTTPDConfigIncludesRequiredModules(t *testing.T) {
	content := readApacheHTTPDConfig(t)

	if !strings.Contains(content, "LoadModule unixd_module") {
		t.Fatalf("expected mod_unixd to be loaded in apache httpd.conf")
	}
	if !strings.Contains(content, "LoadModule version_module") {
		t.Fatalf("expected mod_version to be loaded in apache httpd.conf")
	}
}

func TestApacheHTTPDConfigAvoidsUnsupportedProxyPassEnvParameter(t *testing.T) {
	content := readApacheHTTPDConfig(t)
	if strings.Contains(content, "env=use_debug") {
		t.Fatalf("expected apache config to avoid unsupported env=use_debug ProxyPassMatch parameter")
	}
}

func TestApacheHTTPDConfigAllowsMagentoRootHtaccessOverrides(t *testing.T) {
	content := readApacheHTTPDConfig(t)
	if !strings.Contains(content, "<Directory \"@CONVENTIONS_WORK_DIR@\">") {
		t.Fatalf("expected apache config to allow overrides from Magento root directory")
	}
}

func readApacheHTTPDConfig(t *testing.T) string {
	t.Helper()

	projectRoot := testutil.RepoRoot()
	configPath := filepath.Join(projectRoot, "docker", "apache", "etc", "httpd.conf")

	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("failed to read apache httpd.conf: %v", err)
	}
	return string(content)
}
