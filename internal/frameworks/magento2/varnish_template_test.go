package magento2_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/testutil"
)

func TestMagento2VarnishTemplateTracksOfficialMagentoDefaults(t *testing.T) {
	projectRoot := testutil.RepoRoot()
	vclPath := filepath.Join(projectRoot, "internal", "frameworks", "magento2", "blueprint", "varnish", "default.vcl")

	content, err := os.ReadFile(vclPath)
	if err != nil {
		t.Fatalf("read %s: %v", vclPath, err)
	}
	vcl := string(content)

	for _, expected := range []string{
		`set req.url = std.querysort(req.url);`,
		`gad_source|gbraid|wbraid|_gl|dclid|gclsrc|srsltid|msclkid|gclid|cx|_kx`,
		`if (obj.ttl + 300s > 0s) {`,
		`return (synth(400, "X-Magento-Tags-Pattern or X-Pool header required"));`,
	} {
		if !strings.Contains(vcl, expected) {
			t.Fatalf("expected Magento 2 Varnish template to contain %q, got:\n%s", expected, vcl)
		}
	}

	if strings.Contains(vcl, `unset resp.http.Content-Security-Policy;`) {
		t.Fatalf("expected Magento 2 Varnish template to preserve Content-Security-Policy like the official template, got:\n%s", vcl)
	}
}

// A cold Magento answers health_check.php in more than 2s, so a 2s probe marks
// the only backend sick and Varnish serves 503 after every env up.
func TestMagento2VarnishProbeStartsHealthyAndToleratesAColdBackend(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(testutil.RepoRoot(), "internal", "frameworks", "magento2", "blueprint", "varnish", "default.vcl"))
	if err != nil {
		t.Fatalf("read default.vcl: %v", err)
	}
	for _, expected := range []string{".timeout = 10s;", ".threshold = 5;", ".initial = 5;"} {
		if !strings.Contains(string(content), expected) {
			t.Errorf("expected the backend probe to contain %q", expected)
		}
	}
}
