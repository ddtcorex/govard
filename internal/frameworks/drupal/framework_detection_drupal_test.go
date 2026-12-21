package drupal_test

import (
	"testing"

	"govard/internal/engine"
	"govard/internal/testutil"
)

func TestDrupalDiscovery(t *testing.T) {
	testDir := testutil.TempProject(t, map[string]string{
		"composer.json": testutil.ComposerJSON(t, map[string]string{
			"drupal/core": "10.0.0",
		}),
	})

	metadata := engine.DetectFramework(testDir)
	if metadata.Framework != "drupal" {
		t.Errorf("Expected framework drupal, got %s", metadata.Framework)
	}
}
