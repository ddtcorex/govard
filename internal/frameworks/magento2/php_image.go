package magento2

import "govard/internal/engine"

// PHPImageTag selects the PHP image tag for a Magento 2 version. PHP 8.3 is
// split: Magento 2.4.8 and later validate against the current libxml2, while
// 2.4.7 and older (and an empty or unparseable version) need the Alpine 3.19
// pin and get the legacy image. Every other PHP version keeps its own tag.
func PHPImageTag(frameworkVersion string, phpVersion string) string {
	if phpVersion != "8.3" {
		return phpVersion
	}
	if engine.IsNumericDotVersionAtLeast(frameworkVersion, "2.4.8") {
		return phpVersion
	}
	return "8.3-legacy"
}
