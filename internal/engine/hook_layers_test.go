package engine_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"govard/internal/engine"
)

const hookProjectBase = "project_name: demo\ndomain: demo.test\n"

// writeLayers writes config layers into a new project directory.
func writeLayers(t *testing.T, layers map[string]string) string {
	t.Helper()
	t.Setenv("GOVARD_ENV", "")
	root := t.TempDir()
	for name, content := range layers {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func layeredSteps(t *testing.T, base, local, event string) []engine.HookStep {
	t.Helper()
	root := writeLayers(t, map[string]string{".govard.yml": hookProjectBase + base, ".govard.local.yml": local})
	cfg, _, err := engine.LoadConfigFromDir(root, true)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Hooks[event]
}

func stepRuns(steps []engine.HookStep) []string {
	var runs []string
	for _, step := range steps {
		runs = append(runs, step.Run)
	}
	return runs
}

func TestHookLayersAppend(t *testing.T) {
	steps := layeredSteps(t,
		"hooks:\n  post_up:\n    - {name: team, run: team}\n",
		"hooks:\n  post_up:\n    - {name: mine, run: mine}\n",
		engine.HookPostUp)
	if got, want := stepRuns(steps), []string{"team", "mine"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestHookLayerReplacesByNameInPlace(t *testing.T) {
	steps := layeredSteps(t,
		"hooks:\n  post_up:\n    - {name: a, run: a1}\n    - {name: b, run: b}\n    - {name: a, run: a2}\n",
		"hooks:\n  post_up:\n    - {name: ' a ', run: mine}\n",
		engine.HookPostUp)
	if got, want := stepRuns(steps), []string{"mine", "b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSameNameInOneFileStillRunsBoth(t *testing.T) {
	file := "hooks:\n  post_up:\n    - {name: a, run: a1}\n    - {name: a, run: a2}\n"
	if got, want := stepRuns(layeredSteps(t, file, "", engine.HookPostUp)), []string{"a1", "a2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("one file: got %v, want %v", got, want)
	}
	steps := layeredSteps(t,
		"hooks:\n  post_up:\n    - {name: a, run: team}\n    - {name: b, run: b}\n",
		file, engine.HookPostUp)
	if got, want := stepRuns(steps), []string{"a1", "b", "a2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("later layer: got %v, want %v", got, want)
	}
}

func TestHookLayerDisablesByName(t *testing.T) {
	steps := layeredSteps(t,
		"hooks:\n  post_up:\n    - {name: team, run: touch team-ran}\n",
		"hooks:\n  post_up:\n    - {name: team, disabled: true}\n",
		engine.HookPostUp)
	if len(steps) != 1 || !steps[0].Disabled {
		t.Fatalf("want one disabled step, got %+v", steps)
	}

	t.Chdir(t.TempDir())
	cfg := engine.Config{Hooks: map[string][]engine.HookStep{
		engine.HookPostUp: {{Name: "off", Run: "touch ran", Disabled: true}},
	}}
	if err := engine.RunHooks(cfg, engine.HookRun{Event: engine.HookPostUp}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("ran"); err == nil {
		t.Fatal("a disabled step ran")
	}
}

func TestUnnamedHookStepsAlwaysAppend(t *testing.T) {
	file := "hooks:\n  post_up:\n    - {run: same}\n"
	if got, want := stepRuns(layeredSteps(t, file, file, engine.HookPostUp)), []string{"same", "same"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDeployHooksStillReplace(t *testing.T) {
	root := writeLayers(t, map[string]string{
		".govard.yml":       hookProjectBase + "deploy:\n  hooks:\n    - {name: team, on: 'publish:activate', run: team}\n",
		".govard.local.yml": "deploy:\n  hooks:\n    - {name: mine, on: 'publish:activate', run: mine}\n",
	})
	cfg, _, err := engine.LoadConfigFromDir(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Deploy.Hooks) != 1 || cfg.Deploy.Hooks[0].Name != "mine" {
		t.Fatalf("deploy.hooks = %+v, want only the later list", cfg.Deploy.Hooks)
	}
}

func TestRawLoaderCombinesHooksTheSameWay(t *testing.T) {
	root := writeLayers(t, map[string]string{
		".govard.yml":       hookProjectBase + "hooks:\n  post_up:\n    - {name: a, run: team}\n    - {name: b, run: b}\n",
		".govard.local.yml": "hooks:\n  post_up:\n    - {name: a, run: mine}\n    - {run: extra}\n",
	})
	cfg, err := engine.LoadRawConfigFromDirWithProfile(root, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := stepRuns(cfg.Hooks[engine.HookPostUp]), []string{"mine", "b", "extra"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestServiceRejectedWithoutContainers(t *testing.T) {
	for _, event := range []string{engine.HookPreUp, engine.HookPostStop, engine.HookPostDelete} {
		root := writeLayers(t, map[string]string{
			".govard.yml": hookProjectBase + "hooks:\n  " + event + ":\n    - {run: 'true', service: php}\n",
		})
		_, _, err := engine.LoadConfigFromDir(root, true)
		if err == nil || !strings.Contains(err.Error(), event) || !strings.Contains(err.Error(), "service") {
			t.Errorf("%s: error = %v, want the event and service named", event, err)
		}
	}
}

func TestHookStepOptionalKeysStayOutOfRewrittenConfig(t *testing.T) {
	out, err := yaml.Marshal(engine.HookStep{Name: "a", Run: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), "name: a\nrun: b\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// GOVARD_ENV=local names .govard.local.yml a second time.
func TestHookLayerListedTwiceIsReadOnce(t *testing.T) {
	root := writeLayers(t, map[string]string{
		".govard.yml":       hookProjectBase,
		".govard.local.yml": "hooks:\n  post_up:\n    - {run: once}\n",
	})
	t.Setenv("GOVARD_ENV", "local")
	cfg, _, err := engine.LoadConfigFromDir(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := stepRuns(cfg.Hooks[engine.HookPostUp]), []string{"once"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	listed, err := engine.LayeredHooks(root, "local")
	if err != nil {
		t.Fatal(err)
	}
	if got := len(listed[engine.HookPostUp]); got != 1 {
		t.Fatalf("hooks list shows %d steps, want 1", got)
	}
}
