package deploy_test

import (
	"testing"

	"govard/internal/deploy"
	"govard/internal/testutil"
)

func TestMain(m *testing.M) {
	// Keep the default heartbeat off in tests; a slow host would otherwise race
	// the heartbeat goroutine with a test's unsynchronized output buffer.
	deploy.SetHeartbeatForTest(0)
	testutil.Main(m)
}
