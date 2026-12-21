package magento2_test

import (
	"reflect"
	"strings"
	"testing"

	"govard/internal/engine"
	"govard/internal/frameworks/magento2"
)

// A response cached before Magento was installed (the env up readiness check
// gets nginx's 404 for an empty webroot) carries no X-Magento-Tags, so
// bin/magento cache:flush cannot purge it; post-install clears Varnish last.
func TestPostInstallClearsTheVarnishCacheLast(t *testing.T) {
	config := engine.Config{ProjectName: "sample-project", Domain: "sample-project.test"}
	config.Stack.Features.Varnish = true

	commands := magento2.MagentoConfigCommandsForTest("sample-project", config)
	last := commands[len(commands)-1]
	want := []string{"exec", "sample-project-varnish-1", "varnishadm", "ban", "req.url ~ ."}
	if !reflect.DeepEqual(last.Args, want) {
		t.Fatalf("last post-install command = %q, want %q", last.Args, want)
	}
	if !last.Optional {
		t.Error("clearing the Varnish cache must not fail the bootstrap")
	}
}

func TestPostInstallLeavesVarnishAloneWhenItIsDisabled(t *testing.T) {
	config := engine.Config{ProjectName: "sample-project", Domain: "sample-project.test"}
	for _, command := range magento2.MagentoConfigCommandsForTest("sample-project", config) {
		if strings.Contains(strings.Join(command.Args, " "), "varnishadm") {
			t.Fatalf("unexpected Varnish command without Varnish: %q", command.Args)
		}
	}
}
