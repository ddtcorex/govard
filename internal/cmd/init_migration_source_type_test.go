package cmd_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/cmd"
	"govard/internal/engine"
	"govard/internal/testutil"
)

func TestInitFromDDEVWithAGenericPHPTypeKeepsWhatItDetects(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{name: "nothing detected", want: "framework: custom"},
		{
			name:  "detected from composer.json",
			files: map[string]string{"composer.json": testutil.ComposerJSON(t, map[string]string{"laravel/framework": "11.0.0"})},
			want:  "framework: laravel",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := testutil.TempProject(t, tc.files)
			if err := os.MkdirAll(filepath.Join(dir, ".ddev"), 0o755); err != nil {
				t.Fatal(err)
			}
			ddev := "name: sample-project\ntype: php\nphp_version: \"8.2\"\n"
			if err := os.WriteFile(filepath.Join(dir, ".ddev", "config.yaml"), []byte(ddev), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			t.Setenv("DOCKER_HOST", "unix:///nonexistent")
			defer cmd.SetDoctorReportForTest(engine.DoctorReport{})()

			root := cmd.RootCommandForTest()
			root.SetOut(io.Discard)
			root.SetErr(io.Discard)
			// Flag values outlive a command run, so the overrides are cleared by hand.
			root.SetArgs([]string{"init", "--migrate-from", "ddev", "--framework=", "--framework-version=", "--yes"})
			if err := root.Execute(); err != nil {
				t.Fatalf("init: %v", err)
			}

			config, err := os.ReadFile(filepath.Join(dir, ".govard.yml"))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{tc.want, "php_version: \"8.2\""} {
				if !strings.Contains(string(config), want) {
					t.Errorf(".govard.yml lacks %q:\n%s", want, config)
				}
			}
		})
	}
}
