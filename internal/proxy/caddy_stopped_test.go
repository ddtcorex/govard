package proxy_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/proxy"
)

// Stopping a project must not wait for a proxy that is not there.
func TestUnregisterDoesNotRetryAStoppedProxy(t *testing.T) {
	for name, inspect := range map[string]string{
		"stopped": "echo false false",
		"absent":  "echo 'Error: No such object: govard-proxy-caddy' >&2; exit 1",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			log := filepath.Join(dir, "docker.log")
			script := fmt.Sprintf("#!/bin/sh\necho \"$1\" >> '%s'\n[ \"$1\" = inspect ] && { %s; exit; }\necho 'container is not running' >&2\nexit 1\n", log, inspect)
			if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

			if err := proxy.UnregisterDomain("sample.test"); err != nil {
				t.Fatal(err)
			}
			calls, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Fields(string(calls)); len(got) != 1 || got[0] != "inspect" {
				t.Errorf("docker calls = %v, want one inspect", got)
			}
		})
	}
}
