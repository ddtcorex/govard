package engine_test

import (
	"os"
	"strings"
	"testing"

	"govard/internal/engine"
	_ "govard/internal/frameworks"
	"govard/internal/testutil"
)

func TestPHPImageReference(t *testing.T) {
	tests := []struct {
		name   string
		config engine.Config
		repo   string
		debug  bool
		xdebug string
		want   string
	}{
		{
			name: "magento2 2.4.7 legacy",
			config: engine.Config{
				Framework:        "magento2",
				FrameworkVersion: "2.4.7",
				Stack:            engine.Stack{PHPVersion: "8.3"},
			},
			repo: "ddtcorex/govard-",
			want: "ddtcorex/govard-php-magento2:8.3-legacy",
		},
		{
			name: "magento2 2.4.7 legacy debug with xdebug",
			config: engine.Config{
				Framework:        "magento2",
				FrameworkVersion: "2.4.7",
				Stack:            engine.Stack{PHPVersion: "8.3"},
			},
			repo:   "ddtcorex/govard-",
			debug:  true,
			xdebug: "3.3",
			want:   "ddtcorex/govard-php-magento2:8.3-legacy-debug-xdebug-3.3",
		},
		{
			name: "laravel without resolver",
			config: engine.Config{
				Framework: "laravel",
				Stack:     engine.Stack{PHPVersion: "8.3"},
			},
			repo: "ddtcorex/govard-",
			want: "ddtcorex/govard-php:8.3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := engine.PHPImageReference(tt.config, tt.repo, tt.debug, tt.xdebug); got != tt.want {
				t.Fatalf("PHPImageReference() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMagento2RendersLegacyPHPImageFor247(t *testing.T) {
	tempDir := t.TempDir()
	testutil.SetTestGovardHome(t, tempDir)

	config := engine.Config{
		ProjectName:      "sample-project",
		Framework:        "magento2",
		FrameworkVersion: "2.4.7",
		Domain:           "sample-project.test",
		Stack: engine.Stack{
			PHPVersion:  "8.3",
			NodeVersion: "24",
			WebServer:   "nginx",
			Services: engine.Services{
				DB: "mariadb",
			},
			Features: engine.Features{
				Xdebug: true,
			},
		},
	}

	if err := engine.RenderBlueprint(tempDir, config); err != nil {
		t.Fatalf("render blueprint: %v", err)
	}
	content, err := os.ReadFile(engine.ComposeFilePath(tempDir, config.ProjectName))
	if err != nil {
		t.Fatalf("read compose file: %v", err)
	}

	compose := string(content)
	for _, want := range []string{
		"image: ddtcorex/govard-php-magento2:8.3-legacy\n",
		"image: ddtcorex/govard-php-magento2:8.3-legacy-debug\n",
	} {
		if !strings.Contains(compose, want) {
			t.Errorf("compose file missing %q", want)
		}
	}
}
