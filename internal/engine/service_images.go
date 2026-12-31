package engine

import "strings"

// ServiceImageReference returns the Docker image reference for a stack
// service. Govard only relabels mariadb, mysql, postgres, redis, valkey, rabbitmq and
// varnish, so those resolve to the official images directly and ignore repo
// (GOVARD_IMAGE_REPOSITORY applies to Govard-built images only). Every other
// service resolves to the Govard-built image under repo.
func ServiceImageReference(service, version, repo string) string {
	service = strings.ToLower(strings.TrimSpace(service))
	version = strings.TrimSpace(version)
	switch service {
	case "mariadb":
		return "mariadb:" + version
	case "mysql":
		return "mysql:" + version
	case "postgres", "postgresql":
		return "postgres:" + version
	case "redis":
		// redis:latest-alpine does not exist upstream.
		if version == "latest" {
			return "redis:alpine"
		}
		return "redis:" + version + "-alpine"
	case "valkey":
		return "valkey/valkey:" + version
	case "rabbitmq":
		// rabbitmq:latest-management-alpine does not exist upstream.
		if version == "latest" {
			return "rabbitmq:management-alpine"
		}
		return "rabbitmq:" + version + "-management-alpine"
	case "varnish":
		return "varnish:" + version
	default:
		return repo + service + ":" + version
	}
}
