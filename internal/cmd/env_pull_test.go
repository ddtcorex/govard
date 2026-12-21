package cmd_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"govard/internal/cmd"
	"govard/internal/engine"
	"govard/internal/testutil"

	"github.com/spf13/cobra"
)

func TestEnvPullRendersBeforePulling(t *testing.T) {
	tempDir := t.TempDir()
	testutil.Chdir(t, tempDir)
	testutil.WriteRuntimeConfig(t, tempDir, `project_name: pull-demo
domain: pull-demo.test
framework: wordpress
`)

	composePath := engine.ComposeFilePathWithProfile(tempDir, "pull-demo", "local")
	if err := os.MkdirAll(filepath.Dir(composePath), 0o755); err != nil {
		t.Fatalf("create compose dir: %v", err)
	}
	if err := os.WriteFile(composePath, []byte("services:\n  web:\n    image: stale/image:1\n"), 0o644); err != nil {
		t.Fatalf("write stale compose file: %v", err)
	}

	var calls []string
	var renderRoot string
	var renderConfig engine.Config
	var renderProfile string

	restore := cmd.SetEnvDependenciesForTest(cmd.EnvDependenciesForTest{
		RenderBlueprintWithProfile: func(root string, cfg engine.Config, profile string) error {
			calls = append(calls, "render")
			renderRoot = root
			renderConfig = cfg
			renderProfile = profile
			return nil
		},
		RunCompose: func(_ context.Context, opts engine.ComposeOptions) error {
			calls = append(calls, "compose")
			if opts.ComposeFile != composePath {
				t.Errorf("compose file = %q, want %q", opts.ComposeFile, composePath)
			}
			return nil
		},
	})
	defer restore()

	command := &cobra.Command{}
	command.Flags().String("profile", "", "")
	if err := command.Flags().Set("profile", "local"); err != nil {
		t.Fatalf("set profile flag: %v", err)
	}
	command.SetOut(io.Discard)
	command.SetErr(io.Discard)

	if err := cmd.ProxyEnvToComposeForTest(command, []string{"pull"}); err != nil {
		t.Fatalf("execute env pull: %v", err)
	}

	if !reflect.DeepEqual(calls, []string{"render", "compose"}) {
		t.Fatalf("call order = %v, want [render compose]", calls)
	}
	if renderRoot != tempDir {
		t.Errorf("render root = %q, want %q", renderRoot, tempDir)
	}
	if renderConfig.ProjectName != "pull-demo" {
		t.Errorf("render config project = %q, want pull-demo", renderConfig.ProjectName)
	}
	if renderProfile != "local" || renderProfile != renderConfig.Profile {
		t.Errorf("render profile = %q, want loaded profile %q", renderProfile, renderConfig.Profile)
	}
}
