package cmd

import (
	"os"
	"testing"
)

// serial: replaces the process-wide os.Stdin.
func TestGlobalComposerAuthIsUsedWithoutPromptWhenStdinIsDevNull(t *testing.T) {
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	defer devNull.Close()
	saved := os.Stdin
	os.Stdin = devNull
	defer func() { os.Stdin = saved }()

	if !shouldUseGlobalAuthByDefault() {
		t.Fatal("stdin is /dev/null (a character device, not a terminal), so bootstrap must not prompt for the global auth.json")
	}
}
