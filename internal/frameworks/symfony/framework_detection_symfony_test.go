package symfony_test

import (
	"testing"

	"govard/internal/engine"
	"govard/internal/testutil"
)

func TestSymfonyDiscovery(t *testing.T) {
	testDir := testutil.TempProject(t, map[string]string{
		"composer.json": testutil.ComposerJSON(t, map[string]string{
			"symfony/framework-bundle": "7.0.0",
		}),
	})

	metadata := engine.DetectFramework(testDir)
	if metadata.Framework != "symfony" {
		t.Errorf("Expected framework symfony, got %s", metadata.Framework)
	}
}
