package mageos

import "govard/internal/engine"

// PHPImageTag selects the PHP image tag for a Mage-OS version. Mage-OS 1.1.0
// and later validate against the current libxml2, while 1.0.x (and an empty
// or unparseable version) keep the pinned legacy PHP 8.3 image.
func PHPImageTag(frameworkVersion string, phpVersion string) string {
	if phpVersion != "8.3" {
		return phpVersion
	}
	if engine.IsNumericDotVersionAtLeast(frameworkVersion, "1.1.0") {
		return phpVersion
	}
	return "8.3-legacy"
}
