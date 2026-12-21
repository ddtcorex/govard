package mageos_test

import (
	"testing"

	"govard/internal/frameworks"
	"govard/internal/frameworks/magento2"
	"govard/internal/frameworks/mageos"
	"govard/internal/frameworks/types"
)

func TestMageOSPHPImageTag(t *testing.T) {
	tests := []struct {
		version string
		php     string
		want    string
	}{
		{"1.0.6", "8.3", "8.3-legacy"},
		{"1.1.0", "8.3", "8.3"},
		{"2.2.0", "8.3", "8.3"},
		{"", "8.3", "8.3-legacy"},
	}

	for _, tt := range tests {
		if got := mageos.PHPImageTag(tt.version, tt.php); got != tt.want {
			t.Errorf("mageos.PHPImageTag(%q, %q) = %q, want %q", tt.version, tt.php, got, tt.want)
		}
	}

	registry, err := frameworks.NewRegistryFromSpecs([]types.FrameworkSpec{
		magento2.Spec(),
		mageos.Spec(),
	})
	if err != nil {
		t.Fatalf("build registry: %v", err)
	}
	def, ok := registry.Get("mageos")
	if !ok {
		t.Fatal("mageos missing from registry")
	}
	if def.PHPImageTag == nil {
		t.Fatal("resolved mageos definition inherited no PHPImageTag resolver")
	}
	if got := def.PHPImageTag("1.1.0", "8.3"); got != "8.3" {
		t.Errorf("resolved mageos PHPImageTag(1.1.0, 8.3) = %q, want 8.3 (override of Magento 2 rule)", got)
	}
	if got := def.PHPImageTag("1.0.6", "8.3"); got != "8.3-legacy" {
		t.Errorf("resolved mageos PHPImageTag(1.0.6, 8.3) = %q, want 8.3-legacy", got)
	}
}
