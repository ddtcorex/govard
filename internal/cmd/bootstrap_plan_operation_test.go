package cmd_test

import (
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"

	"govard/internal/cmd"
	"govard/internal/engine"
)

func TestBootstrapPlanIsNotRecordedAsACompletedOperation(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want int
	}{
		{name: "plan", args: []string{"bootstrap", "--plan", "--no-up"}, want: 0},
		{name: "real run", args: []string{"bootstrap", "--yes", "--clone=false", "--no-up", "--no-db", "--no-media", "--no-composer"}, want: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("GOVARD_HOME_DIR", home)
			t.Setenv(engine.OperationsLogPathEnvVar, filepath.Join(home, "operations.log"))
			t.Setenv(engine.ProjectRegistryPathEnvVar, filepath.Join(home, "projects.json"))
			defer cmd.SetGovardSubcommandRunnerForTest(func(*cobra.Command, ...string) error { return nil })()

			runBootstrapPlanForTest(t, "wordpress", "", tc.args...)

			events, err := engine.ReadOperationEvents(10)
			if err != nil {
				t.Fatal(err)
			}
			runs := 0
			for _, event := range events {
				if event.Operation == "bootstrap.run" {
					runs++
				}
			}
			if runs != tc.want {
				t.Errorf("bootstrap.run events = %d, want %d (%+v)", runs, tc.want, events)
			}
			entries, err := engine.ReadProjectRegistryEntries()
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != tc.want {
				t.Errorf("registry entries = %d, want %d (%+v)", len(entries), tc.want, entries)
			}
		})
	}
}
