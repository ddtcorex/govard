package engine_test

import (
	"testing"

	"govard/internal/engine"
)

func TestRequiredRuntimeImagesMagento(t *testing.T) {
	images := engine.RequiredRuntimeImages(engine.Config{
		Framework: "magento2",
		Stack: engine.Stack{
			PHPVersion: "8.3",

			DBVersion:     "10.6",
			CacheVersion:  "7.4",
			SearchVersion: "2.12.0",
			QueueVersion:  "4.2",
			Services: engine.Services{
				WebServer: "nginx",
				DB:        "mariadb",
				Cache:     "redis",
				Search:    "opensearch",
				Queue:     "rabbitmq",
			},
			Features: engine.Features{
				Varnish: true,
				Cache:   true,
				Search:  true,
				Queue:   true,
			},
		},
	}, "")

	expected := map[string]bool{
		"ddtcorex/govard-nginx:1.28":              true,
		"ddtcorex/govard-php-magento2:8.3-legacy": true,
		"mariadb:10.6":                            true,
		"redis:7.4-alpine":                        true,
		"ddtcorex/govard-opensearch:2.12.0":       true,
		"rabbitmq:4.2-management-alpine":          true,
		"varnish:8.0":                             true,
	}

	for _, image := range images {
		delete(expected, image)
	}

	if len(expected) > 0 {
		t.Fatalf("missing expected images: %+v (got %v)", expected, images)
	}
}

func TestRequiredRuntimeImagesNextjs(t *testing.T) {
	images := engine.RequiredRuntimeImages(engine.Config{
		Framework: "nextjs",
		Stack: engine.Stack{
			NodeVersion:  "24",
			CacheVersion: "7.4",
			QueueVersion: "4.2",
			Services: engine.Services{
				Cache: "redis",
				Queue: "rabbitmq",
			},
			Features: engine.Features{
				Cache: true,
				Queue: true,
			},
		},
	}, "")

	expected := map[string]bool{
		"node:24":                        true,
		"redis:7.4-alpine":               true,
		"rabbitmq:4.2-management-alpine": true,
	}

	for _, image := range images {
		delete(expected, image)
		if image == "ddtcorex/govard-php:8.4" || image == "ddtcorex/govard-nginx:latest" {
			t.Fatalf("unexpected non-nextjs image: %s", image)
		}
	}

	if len(expected) > 0 {
		t.Fatalf("missing expected images: %+v (got %v)", expected, images)
	}
}

func TestRequiredRuntimeImagesEmdash(t *testing.T) {
	images := engine.RequiredRuntimeImages(engine.Config{
		Framework: "emdash",
		Stack: engine.Stack{
			NodeVersion: "22",
		},
	}, "")

	expected := map[string]bool{
		"node:22": true,
	}

	for _, image := range images {
		delete(expected, image)
		if image == "ddtcorex/govard-php:8.4" || image == "ddtcorex/govard-nginx:1.28" {
			t.Fatalf("unexpected php/webserver image for emdash: %s", image)
		}
	}

	if len(expected) > 0 {
		t.Fatalf("missing expected images: %+v (got %v)", expected, images)
	}
}

func TestRequiredRuntimeImagesMagentoHybrid(t *testing.T) {
	images := engine.RequiredRuntimeImages(engine.Config{
		Framework: "magento2",
		Stack: engine.Stack{
			PHPVersion: "8.3",

			DBVersion: "10.6",
			Services: engine.Services{
				WebServer: "hybrid",
				DB:        "mariadb",
				Cache:     "none",
				Search:    "none",
				Queue:     "none",
			},
		},
	}, "")

	expected := map[string]bool{
		"ddtcorex/govard-nginx:1.28":              true,
		"ddtcorex/govard-apache:2.4":              true,
		"ddtcorex/govard-php-magento2:8.3-legacy": true,
		"mariadb:10.6":                            true,
	}

	for _, image := range images {
		delete(expected, image)
	}

	if len(expected) > 0 {
		t.Fatalf("missing expected images: %+v (got %v)", expected, images)
	}
}
