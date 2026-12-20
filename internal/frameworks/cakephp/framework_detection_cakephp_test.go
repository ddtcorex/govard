package cakephp_test

import (
	"testing"

	"govard/internal/engine"
	"govard/internal/testutil"
)

func TestCakephpDiscovery(t *testing.T) {
	testDir := testutil.TempProject(t, map[string]string{
		"composer.json": testutil.ComposerJSON(t, map[string]string{
			"cakephp/cakephp": "5.0.0",
		}),
	})

	metadata := engine.DetectFramework(testDir)
	if metadata.Framework != "cakephp" {
		t.Errorf("Expected framework cakephp, got %s", metadata.Framework)
	}
}
