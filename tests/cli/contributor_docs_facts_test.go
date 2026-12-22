package clitests

import (
	"strings"
	"testing"

	"govard/internal/testutil"
)

// The Wails 3 migration moved the desktop frontend to Vite + React islands
// and the toolchain to Node.js 26; contributor docs must not teach the old facts.
func TestContributorDocsDropStaleDesktopFacts(t *testing.T) {
	for _, rel := range []string{
		"AGENTS.md",
		"docs/developer/architecture.md",
		"docs/vi/developer/architecture.md",
		"docs/developer/contributing.md",
		"docs/vi/developer/contributing.md",
	} {
		if strings.Contains(strings.ToLower(testutil.ReadRepoFile(t, rel)), "vanilla js") {
			t.Errorf("%s still describes the desktop frontend as vanilla JS", rel)
		}
	}
	agents := testutil.ReadRepoFile(t, "AGENTS.md")
	if strings.Contains(agents, "Node.js 20") {
		t.Error("AGENTS.md still lists Node.js 20 as the runtime")
	}
	if strings.Contains(agents, "Node.js 24") {
		t.Error("AGENTS.md still lists Node.js 24 as the runtime")
	}
	if !strings.Contains(agents, "Node.js 26") {
		t.Error("AGENTS.md must list Node.js 26 (the desktop toolchain and CI floor)")
	}
	readme := testutil.ReadRepoFile(t, "README.md")
	if strings.Contains(readme, "Node 24+") {
		t.Error("README.md contributor build floor must be Node 26+")
	}
	if !strings.Contains(readme, "Node 26+") {
		t.Error("README.md must list Node 26+ as the contributor build floor")
	}
	if !strings.Contains(readme, "Node 20+, CLI only") {
		t.Error("README.md must keep the npm channel's own Node 20+ floor")
	}
}
