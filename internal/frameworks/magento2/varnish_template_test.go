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

// The backend probe is Magento's own (app/code/Magento/PageCache/etc/varnish7.vcl),
// so local Varnish judges backend health exactly as production does. Govard
// absorbs a cold backend in its own env up wait, never by loosening the probe.
func TestMagento2VarnishProbeMatchesTheOfficialMagentoProbe(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(testutil.RepoRoot(), "internal", "frameworks", "magento2", "blueprint", "varnish", "default.vcl"))
	if err != nil {
		t.Fatalf("read default.vcl: %v", err)
	}
	official := `    .probe = {
        .url = "/health_check.php";
        .timeout = 2s;
        .interval = 5s;
        .window = 10;
        .threshold = 5;
   }`
	if !strings.Contains(string(content), official) {
		t.Errorf("expected the official Magento backend probe:\n%s", official)
	}
}
