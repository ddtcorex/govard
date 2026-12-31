package engine_test

import (
	"os"
	"strings"
	"testing"

	"govard/internal/engine"
)

func TestServiceImageReference(t *testing.T) {
	tests := []struct {
		service string
		version string
		repo    string
		want    string
	}{
		{"mariadb", "11.4", "ddtcorex/govard-", "mariadb:11.4"},
		{"mysql", "8.4", "ddtcorex/govard-", "mysql:8.4"},
		{"postgres", "16", "ddtcorex/govard-", "postgres:16"},
		{"postgresql", "16", "ddtcorex/govard-", "postgres:16"},
		{"redis", "7.4", "ddtcorex/govard-", "redis:7.4-alpine"},
		{"redis", "latest", "ddtcorex/govard-", "redis:alpine"},
		{"valkey", "8.0", "ddtcorex/govard-", "valkey/valkey:8.0"},
		{"rabbitmq", "4.1", "ddtcorex/govard-", "rabbitmq:4.1-management-alpine"},
		{"rabbitmq", "latest", "ddtcorex/govard-", "rabbitmq:management-alpine"},
		{"varnish", "7.6", "ddtcorex/govard-", "varnish:7.6"},
		{"opensearch", "2.19", "ddtcorex/govard-", "ddtcorex/govard-opensearch:2.19"},
		{"mariadb", "11.4", "registry.example/", "mariadb:11.4"},
		{"opensearch", "2.19", "registry.example/", "registry.example/opensearch:2.19"},
	}

	for _, tt := range tests {
		t.Run(tt.service+":"+tt.version+"@"+tt.repo, func(t *testing.T) {
			if got := engine.ServiceImageReference(tt.service, tt.version, tt.repo); got != tt.want {
				t.Fatalf("ServiceImageReference(%q, %q, %q) = %q, want %q", tt.service, tt.version, tt.repo, got, tt.want)
			}
		})
	}

	t.Run("GOVARD_IMAGE_REPOSITORY", func(t *testing.T) {
		t.Setenv("GOVARD_IMAGE_REPOSITORY", "registry.example/")
		repo := os.Getenv("GOVARD_IMAGE_REPOSITORY")
		if got := engine.ServiceImageReference("mariadb", "11.4", repo); got != "mariadb:11.4" {
			t.Fatalf("mariadb with mirror = %q, want mariadb:11.4", got)
		}
		if got := engine.ServiceImageReference("opensearch", "2.19", repo); got != "registry.example/opensearch:2.19" {
			t.Fatalf("opensearch with mirror = %q, want registry.example/opensearch:2.19", got)
		}
	})
}

func TestRequiredRuntimeImagesUsesOfficialServiceImages(t *testing.T) {
	tests := []struct {
		name         string
		cache        string
		cacheVersion string
		wantCache    string
	}{
		{"redis", "redis", "7.4", "redis:7.4-alpine"},
		{"valkey", "valkey", "9.0", "valkey/valkey:9.0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			images := engine.RequiredRuntimeImages(engine.Config{
				Framework:        "magento2",
				FrameworkVersion: "2.4.9",
				Stack: engine.Stack{
					PHPVersion:     "8.3",
					DBVersion:      "11.4",
					CacheVersion:   tt.cacheVersion,
					SearchVersion:  "2.19",
					QueueVersion:   "4.2",
					VarnishVersion: "7.6",
					Services: engine.Services{
						WebServer: "nginx",
						DB:        "mariadb",
						Cache:     tt.cache,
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

			joined := "\n" + strings.Join(images, "\n") + "\n"
			for _, want := range []string{
				"\nmariadb:11.4\n",
				"\n" + tt.wantCache + "\n",
				"\nrabbitmq:4.2-management-alpine\n",
				"\nvarnish:7.6\n",
				"\nddtcorex/govard-opensearch:2.19\n",
			} {
				if !strings.Contains(joined, want) {
					t.Errorf("required images %v missing %q", images, strings.TrimSpace(want))
				}
			}
			for _, forbidden := range []string{"govard-mariadb", "govard-redis", "govard-valkey", "govard-rabbitmq", "govard-varnish"} {
				if strings.Contains(joined, forbidden) {
					t.Errorf("required images %v still contain %q", images, forbidden)
				}
			}
		})
	}
}
