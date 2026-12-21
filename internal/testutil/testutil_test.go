package testutil_test

import (
	"os/exec"
	"strings"
	"testing"

	"govard/internal/testutil"
)

// A deploy preflight asks the target `php -r ...` twice (OPcache, version). In a
// test the "target" is this machine, so an unstubbed run executes whatever php
// the developer has: on a host where that is a docker shim, every ask costs a
// container start (0.5s quiet, 10s+ loaded) and the answer depends on the
// machine. HermeticPHP puts a stand-in first on PATH for the one test, so the
// assertions are about the preflight and not about the toolchain.
func TestHermeticPHPStandsInForTheHostPHP(t *testing.T) {
	testutil.HermeticPHP(t)
	for args, want := range map[string]string{
		"-r 'echo PHP_VERSION;'":                              "8.3.6",
		`-r 'echo extension_loaded("Zend OPcache") ? 1 : 0;'`: "0",
	} {
		out, err := exec.Command("sh", "-c", "php "+args).Output()
		if err != nil || strings.TrimSpace(string(out)) != want {
			t.Fatalf("php %s = %q, %v; want %q", args, out, err, want)
		}
	}
}
