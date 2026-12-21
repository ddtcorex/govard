package engine

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"govard/internal/conventions"
)

// RequiredRuntimeImages returns all Docker images needed by the current runtime config.
func RequiredRuntimeImages(config Config, root string) []string {
	NormalizeConfig(&config, root)

	imageRepo := strings.TrimSpace(os.Getenv("GOVARD_IMAGE_REPOSITORY"))
	if imageRepo == "" {
		imageRepo = conventions.DefaultImageRepoPrefix
	}

	images := make([]string, 0, 8)
	push := func(image string) {
		image = strings.TrimSpace(image)
		if image != "" {
			images = append(images, image)
		}
	}

	if FrameworkUsesNodeRuntime(config.Framework) {
		if NodeImageFlavorForFramework(config.Framework) == "standard" {
			push(fmt.Sprintf("node:%s", config.Stack.NodeVersion))
		} else {
			push(fmt.Sprintf("node:%s-alpine", config.Stack.NodeVersion))
		}
	} else if FrameworkUsesPythonRuntime(config.Framework) {
		push(fmt.Sprintf("python:%s-slim", config.Stack.PythonVersion))
	} else {
		switch strings.ToLower(config.Stack.Services.WebServer) {
		case "apache":
			push(fmt.Sprintf("%sapache:%s", imageRepo, config.Stack.ApacheVersion))
		case "hybrid":
			push(fmt.Sprintf("%snginx:%s", imageRepo, config.Stack.NginxVersion))
			push(fmt.Sprintf("%sapache:%s", imageRepo, config.Stack.ApacheVersion))
		default:
			push(fmt.Sprintf("%snginx:%s", imageRepo, config.Stack.NginxVersion))
		}
		push(PHPImageReference(config, imageRepo, false, ""))
	}

	if config.Stack.Services.DB != "" && config.Stack.Services.DB != "none" && !FrameworkUsesNodeRuntime(config.Framework) {
		push(ServiceImageReference(config.Stack.Services.DB, config.Stack.DBVersion, imageRepo))
	}

	switch config.Stack.Services.Cache {
	case "redis", "valkey":
		push(ServiceImageReference(config.Stack.Services.Cache, config.Stack.CacheVersion, imageRepo))
	}

	switch config.Stack.Services.Search {
	case "elasticsearch", "opensearch":
		push(ServiceImageReference(config.Stack.Services.Search, config.Stack.SearchVersion, imageRepo))
	}

	if config.Stack.Services.Queue == "rabbitmq" {
		push(ServiceImageReference(config.Stack.Services.Queue, config.Stack.QueueVersion, imageRepo))
	}

	if config.Stack.Features.Varnish {
		push(ServiceImageReference("varnish", config.Stack.VarnishVersion, imageRepo))
	}

	seen := make(map[string]struct{}, len(images))
	uniq := make([]string, 0, len(images))
	for _, image := range images {
		if _, exists := seen[image]; exists {
			continue
		}
		seen[image] = struct{}{}
		uniq = append(uniq, image)
	}
	sort.Strings(uniq)
	return uniq
}
