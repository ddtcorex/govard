package engine_test

import (
	"strings"
	"testing"

	"govard/internal/engine"
)

func TestMediaPathSettingMovesBothEndsOfTheMediaSync(t *testing.T) {
	config := engine.Config{Framework: "laravel", MediaPath: "public/media"}
	if got := engine.ResolveLocalMediaPath(config, "/srv/app"); got != "/srv/app/public/media" {
		t.Errorf("local media = %q", got)
	}

	remote := engine.RemoteConfig{Path: "/var/www/app"}
	if _, got := engine.ResolveRemotePathsForConfig(config, remote); got != "/var/www/app/public/media" {
		t.Errorf("remote media = %q", got)
	}
	remote.Paths.Media = "/mnt/media"
	if _, got := engine.ResolveRemotePathsForConfig(config, remote); got != "/mnt/media" {
		t.Errorf("a remote's own paths.media must win, got %q", got)
	}
}

func TestMediaPathMustStayInsideTheProject(t *testing.T) {
	config := engine.Config{ProjectName: "sample-project", Domain: "sample-project.test", Framework: "laravel"}
	for _, path := range []string{"/srv/media", "../media", "."} {
		config.MediaPath = path
		err := engine.ValidateConfig(config)
		if err == nil || !strings.Contains(err.Error(), "media_path") {
			t.Errorf("media_path %q: err = %v", path, err)
		}
	}
	config.MediaPath = "public/media"
	if err := engine.ValidateConfig(config); err != nil && strings.Contains(err.Error(), "media_path") {
		t.Errorf("media_path public/media: %v", err)
	}
}
