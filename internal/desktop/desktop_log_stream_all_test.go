package desktop_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"govard/internal/desktop"
)

func TestLiveLogsForAllServicesStreamEveryService(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\nfor name; do :; done\necho \"line of $name\"\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	cases := map[string][]string{
		"all": {"[db] line of sample-db-1", "[php] line of sample-php-1"},
		"db":  {"line of sample-db-1"},
	}
	for service, want := range cases {
		platform := &recordingPlatform{}
		desktop.StreamProjectLogsForTest(platform, "sample", []string{"php", "db"}, service)

		var got []string
		for _, emit := range platform.emits {
			if emit.event == desktop.EventLogsLine {
				got = append(got, strings.Split(emit.data.(string), "\n")...)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s streamed %q, want %q", service, got, want)
		}
	}
}
