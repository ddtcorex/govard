package shopware_test

import (
	"testing"

	"govard/internal/engine"
	"govard/internal/testutil"
)

func TestShopwareDiscovery(t *testing.T) {
	testDir := testutil.TempProject(t, map[string]string{
		"composer.json": testutil.ComposerJSON(t, map[string]string{
			"shopware/core": "6.6.0.0",
		}),
	})

	metadata := engine.DetectFramework(testDir)
	if metadata.Framework != "shopware" {
		t.Errorf("Expected framework shopware, got %s", metadata.Framework)
	}
}
