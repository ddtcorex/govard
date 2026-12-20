package laravel_test

import (
	"testing"

	"govard/internal/engine"
	"govard/internal/testutil"
)

func TestLaravelDiscovery(t *testing.T) {
	testDir := testutil.TempProject(t, map[string]string{
		"composer.json": testutil.ComposerJSON(t, map[string]string{
			"laravel/framework": "11.0.0",
		}),
	})

	metadata := engine.DetectFramework(testDir)
	if metadata.Framework != "laravel" {
		t.Errorf("Expected framework laravel, got %s", metadata.Framework)
	}
	if metadata.Version != "11.0.0" {
		t.Errorf("Expected version 11.0.0, got %s", metadata.Version)
	}
}
