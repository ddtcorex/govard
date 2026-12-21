package engine

import "strings"

// PHPImageReference builds the PHP image reference for config:
// <repo>php[-<variant>]:<tag>[-debug[-xdebug-<x>]]. <tag> comes from the
// framework's registered PHPImageTag resolver when it has one, otherwise from
// the configured PHP version. It is the single place that builds a PHP image
// name; the blueprint render data and RequiredRuntimeImages both call it.
func PHPImageReference(config Config, repo string, debug bool, xdebugVersion string) string {
	image := strings.TrimSpace(repo) + "php"
	if variant := PHPImageVariantForFramework(config.Framework); variant != "" {
		image += "-" + variant
	}
	tag := phpImageTagForFramework(config.Framework, config.FrameworkVersion, strings.TrimSpace(config.Stack.PHPVersion))
	image += ":" + tag
	if debug {
		image += "-debug"
		if xdebugVersion = strings.TrimSpace(xdebugVersion); xdebugVersion != "" {
			image += "-xdebug-" + xdebugVersion
		}
	}
	return image
}
