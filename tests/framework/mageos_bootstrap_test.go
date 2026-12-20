package frameworktests

import (
	"testing"

	"govard/internal/engine/bootstrap"
	"govard/internal/frameworks/mageos"
	"govard/internal/testutil"
)

func TestMageOSBootstrapDispatcherFreshCommands(t *testing.T) {
	cmds := mageos.FreshCommands(bootstrap.Options{})
	if len(cmds) == 0 {
		t.Fatal("expected at least one fresh command for mageos")
	}
	if !testutil.ContainsSubstring(cmds[0], "mage-os/project-community-edition") {
		t.Errorf("expected command to reference mage-os/project-community-edition, got %q", cmds[0])
	}
	if !testutil.ContainsSubstring(cmds[0], "repo.mage-os.org") {
		t.Errorf("expected command to reference repo.mage-os.org, got %q", cmds[0])
	}
}

func TestMageOSFreshCommandsUsesExplicitVersion(t *testing.T) {
	cmds := mageos.FreshCommands(bootstrap.Options{Version: "1.3.1"})
	if len(cmds) != 1 {
		t.Fatalf("expected one command, got %d", len(cmds))
	}
	if !testutil.ContainsSubstring(cmds[0], "mage-os/project-community-edition:1.3.1") || !testutil.ContainsSubstring(cmds[0], "https://repo.mage-os.org") {
		t.Fatalf("unexpected Mage-OS create-project command: %q", cmds[0])
	}
}
