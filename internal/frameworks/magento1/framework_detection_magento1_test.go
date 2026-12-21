package magento1_test

import (
	"testing"

	"govard/internal/engine"
	"govard/internal/testutil"
)

func TestMagento1Discovery(t *testing.T) {
	testDir := testutil.TempProject(t, map[string]string{
		"app/Mage.php": "",
	})

	metadata := engine.DetectFramework(testDir)
	if metadata.Framework != "magento1" {
		t.Errorf("Expected framework magento1, got %s", metadata.Framework)
	}
}

func TestMagento1LocalXMLDiscovery(t *testing.T) {
	testDir := testutil.TempProject(t, map[string]string{
		"app/etc/local.xml": "<config></config>",
	})

	metadata := engine.DetectFramework(testDir)
	if metadata.Framework != "magento1" {
		t.Errorf("Expected framework magento1, got %s", metadata.Framework)
	}
}
