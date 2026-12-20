package testutil

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pterm/pterm"
	"govard/internal/cmd"
	"govard/internal/engine"
	"govard/internal/engine/tunnel"
)

// FakeTunnelProvider is a tunnel.Provider that records the options it was asked
// about and returns a canned plan.
type FakeTunnelProvider struct {
	ProviderName string
	BuildErr     error
	Captured     []tunnel.StartOptions
	ReturnPlan   tunnel.StartPlan
}

func (provider *FakeTunnelProvider) Name() string {
	if strings.TrimSpace(provider.ProviderName) == "" {
		return "fake"
	}
	return provider.ProviderName
}

func (provider *FakeTunnelProvider) BuildStartPlan(options tunnel.StartOptions) (tunnel.StartPlan, error) {
	provider.Captured = append(provider.Captured, options)
	if provider.BuildErr != nil {
		return tunnel.StartPlan{}, provider.BuildErr
	}
	return provider.ReturnPlan, nil
}

// FakePlanProvider returns a tunnel dependency factory that answers with a
// FakeTunnelProvider returning plan.
func FakePlanProvider(plan tunnel.StartPlan) func(engine.ProviderRef) (tunnel.Provider, error) {
	return func(engine.ProviderRef) (tunnel.Provider, error) {
		return &FakeTunnelProvider{ProviderName: "fake", ReturnPlan: plan}, nil
	}
}

// TunnelProjectForTest creates a temp Laravel project config and changes into
// it.
func TunnelProjectForTest(t testing.TB) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".govard.yml"),
		[]byte("project_name: demo\ndomain: demo.test\nframework: laravel\n"), 0o644); err != nil {
		t.Fatalf("write project: %v", err)
	}
	Chdir(t, dir)
}

// NewTunnelRunner executes the real command. tunnel's messages go through
// pterm, whose writer is initialised to os.Stdout, so capturing needs both
// writers; the runner is built before any goroutine so the restore is
// registered in time.
func NewTunnelRunner(t testing.TB) func(args ...string) (string, error) {
	t.Helper()
	out := &strings.Builder{}
	pterm.SetDefaultOutput(out)
	t.Cleanup(func() { pterm.SetDefaultOutput(os.Stdout) })
	root := cmd.RootCommandForTest()
	// The tree is process-wide and cobra parses onto the live command, so a
	// --plan or --url left set by this test would change what the next one
	// executes. Restored before any goroutine so the cleanup is registered in
	// time.
	t.Cleanup(SnapshotCommandTreeFlags(t, root))
	root.SetOut(out)
	root.SetErr(io.Discard)
	return func(args ...string) (string, error) {
		root.SetArgs(args)
		err := root.Execute()
		return out.String(), err
	}
}

// RunTunnel runs the real tunnel command with a fresh captured runner.
func RunTunnel(t testing.TB, args ...string) (string, error) {
	t.Helper()
	return NewTunnelRunner(t)(args...)
}
