package django_test

import (
	"testing"

	"govard/internal/engine"
	"govard/internal/testutil"
)

func TestDjangoDiscovery(t *testing.T) {
	testDir := testutil.TempProject(t, map[string]string{
		"manage.py": "#!/usr/bin/env python\nimport django\n",
	})

	metadata := engine.DetectFramework(testDir)
	if metadata.Framework != "django" {
		t.Errorf("Expected framework django, got %s", metadata.Framework)
	}
}
