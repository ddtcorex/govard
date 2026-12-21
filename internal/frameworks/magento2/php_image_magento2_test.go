package magento2_test

import (
	"testing"

	"govard/internal/frameworks/magento2"
)

func TestMagento2PHPImageTag(t *testing.T) {
	tests := []struct {
		version string
		php     string
		want    string
	}{
		{"2.4.7", "8.3", "8.3-legacy"},
		{"2.4.7-p9", "8.3", "8.3-legacy"},
		{"2.4.8", "8.3", "8.3"},
		{"2.4.9", "8.3", "8.3"},
		{"", "8.3", "8.3-legacy"},
		{"garbage", "8.3", "8.3-legacy"},
		{"2.4.7", "8.2", "8.2"},
		{"2.4.7", "8.4", "8.4"},
		{"2.3.0", "7.1", "7.1"},
	}

	def := magento2.Definition()
	if def.PHPImageTag == nil {
		t.Fatal("magento2 Definition has no PHPImageTag resolver")
	}

	for _, tt := range tests {
		if got := def.PHPImageTag(tt.version, tt.php); got != tt.want {
			t.Errorf("PHPImageTag(%q, %q) = %q, want %q", tt.version, tt.php, got, tt.want)
		}
		if got := magento2.PHPImageTag(tt.version, tt.php); got != tt.want {
			t.Errorf("magento2.PHPImageTag(%q, %q) = %q, want %q", tt.version, tt.php, got, tt.want)
		}
	}
}
