package engine_test

import (
	"reflect"
	"strings"
	"testing"

	"govard/internal/engine"
	"govard/internal/frameworks"

	"gopkg.in/yaml.v3"
)

func TestFrontendSyncDefaultsToFalse(t *testing.T) {
	config := engine.Config{}

	if config.Stack.Features.FrontendSync {
		t.Fatal("expected frontend_sync to default to false")
	}
}

func TestFrontendSyncParsesFromYAML(t *testing.T) {
	var config engine.Config
	if err := yaml.Unmarshal([]byte("stack:\n  features:\n    frontend_sync: true\n"), &config); err != nil {
		t.Fatalf("unmarshal config: %v", err)
	}

	if !config.Stack.Features.FrontendSync {
		t.Fatal("expected frontend_sync to parse as true")
	}
}

func TestFrontendSyncRejectsLegacyLiveReloadYAML(t *testing.T) {
	var config engine.Config
	err := yaml.Unmarshal([]byte("stack:\n  features:\n    livereload: true\n"), &config)
	if err == nil {
		t.Fatal("expected legacy livereload configuration to be rejected")
	}
	if !strings.Contains(err.Error(), "livereload") {
		t.Fatalf("expected livereload validation error, got %v", err)
	}
}

func TestFrontendSyncValidationUsesRegisteredFrameworkCapability(t *testing.T) {
	const capableFramework = "synthetic-frontend-capable"
	engine.RegisterFrameworkCapabilities(capableFramework, engine.FrameworkCapabilities{FrontendSync: true})

	config := engine.Config{
		ProjectName: "frontend-sync",
		Domain:      "frontend-sync.test",
		Stack: engine.Stack{
			Features: engine.Features{FrontendSync: true},
			Services: engine.Services{WebServer: "nginx", Search: "none", Cache: "none", Queue: "none"},
		},
	}

	config.Framework = capableFramework
	if err := engine.ValidateConfig(config); err != nil {
		t.Fatalf("registered frontend-sync capability was rejected: %v", err)
	}

	config.Framework = "synthetic-frontend-incapable"
	err := engine.ValidateConfig(config)
	if err == nil || !strings.Contains(err.Error(), "frontend_sync") || !strings.Contains(err.Error(), config.Framework) {
		t.Fatalf("incapable framework validation error = %v", err)
	}
}

func TestFrameworkRegistryProjectsFrontendSyncCapabilityIntoEngine(t *testing.T) {
	var capable, incapable bool
	for _, definition := range frameworks.All() {
		want := definition.FrontendSyncRenderer != nil
		if got := engine.FrameworkSupportsFrontendSync(definition.Name); got != want {
			t.Fatalf("framework %q frontend-sync capability = %t, want %t", definition.Name, got, want)
		}
		capable = capable || want
		incapable = incapable || !want
	}
	if !capable || !incapable {
		t.Fatalf("registry fixture must exercise capable and incapable frameworks: capable=%t incapable=%t", capable, incapable)
	}
}

func validFrontendConfig() engine.Config {
	return engine.Config{
		ProjectName: "sample-project",
		Framework:   "magento2",
		Domain:      "sample-project.test",
		Stack: engine.Stack{
			Services: engine.Services{WebServer: "nginx", Search: "none", Cache: "none", Queue: "none"},
		},
	}
}

func TestFrontendConfigParsesModeAndThemeDirs(t *testing.T) {
	var cfg engine.Config
	input := "frontend:\n  mode: luma\n  theme_dirs:\n    - vendor/acme/theme-frontend-shop\n"
	if err := yaml.Unmarshal([]byte(input), &cfg); err != nil {
		t.Fatalf("unmarshal frontend config: %v", err)
	}
	if cfg.Frontend.Mode != "luma" {
		t.Fatalf("frontend.mode = %q, want luma", cfg.Frontend.Mode)
	}
	if want := []string{"vendor/acme/theme-frontend-shop"}; !reflect.DeepEqual(cfg.Frontend.ThemeDirs, want) {
		t.Fatalf("frontend.theme_dirs = %#v, want %#v", cfg.Frontend.ThemeDirs, want)
	}

	valid := validFrontendConfig()
	valid.Frontend = cfg.Frontend
	if err := engine.ValidateConfig(valid); err != nil {
		t.Fatalf("valid frontend config rejected: %v", err)
	}
}

func TestFrontendConfigRejectsUnknownMode(t *testing.T) {
	cfg := validFrontendConfig()
	cfg.Frontend.Mode = "webpack"
	err := engine.ValidateConfig(cfg)
	if err == nil {
		t.Fatal("expected unknown frontend.mode to be rejected")
	}
	for _, want := range []string{"frontend.mode", "hyva", "luma"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want %q", err, want)
		}
	}
}

func TestFrontendConfigRejectsThemeDirOutsideProject(t *testing.T) {
	for _, dir := range []string{"../x", "/tmp/theme"} {
		cfg := validFrontendConfig()
		cfg.Frontend.ThemeDirs = []string{dir}
		err := engine.ValidateConfig(cfg)
		if err == nil {
			t.Fatalf("expected theme_dirs entry %q to be rejected", dir)
		}
		if !strings.Contains(err.Error(), "frontend.theme_dirs") {
			t.Fatalf("error = %v, want frontend.theme_dirs", err)
		}
	}
}
