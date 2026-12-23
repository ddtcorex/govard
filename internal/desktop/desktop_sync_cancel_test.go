package desktop_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"govard/internal/desktop"
)

// startSyncFixture isolates one project with a staging remote and a govard
// shim on PATH that runs script.
func startSyncFixture(t *testing.T, script string) (*desktop.App, *desktop.FakePlatform, string) {
	t.Helper()
	t.Setenv("GOVARD_HOME_DIR", t.TempDir())
	desktop.ResetStateForTest()
	desktop.ResetSyncingProjectsForTest()
	desktop.ResetOperationRegistryForTest()
	t.Cleanup(desktop.ResetSyncingProjectsForTest)
	t.Cleanup(desktop.ResetOperationRegistryForTest)
	root := t.TempDir()
	writeSyncGuardProject(t, root)
	installGovardShim(t, script)
	fake := &desktop.FakePlatform{}
	return desktop.NewApp(desktop.WithPlatform(fake)), fake, root
}

func startSync(t *testing.T, app *desktop.App, root, preset string) {
	t.Helper()
	if _, err := app.Remote.RunRemoteSync(root, "staging", preset, nil); err != nil {
		t.Fatalf("RunRemoteSync: %v", err)
	}
}

func runningSync(t *testing.T) desktop.OpInfo {
	t.Helper()
	ops := desktop.ListOps()
	if len(ops) != 1 || ops[0].Kind != "sync" {
		t.Fatalf("ListOps = %+v, want one sync", ops)
	}
	return ops[0]
}

func syncResult(t *testing.T, fake *desktop.FakePlatform, event string) desktop.SyncResultPayload {
	t.Helper()
	payload, ok := waitForSyncEvent(t, fake, event, 5*time.Second)[0].(desktop.SyncResultPayload)
	if !ok {
		t.Fatalf("%s payload is not a SyncResultPayload", event)
	}
	return payload
}

func TestARunningSyncIsListedWithItsRemoteAndPreset(t *testing.T) {
	app, fake, root := startSyncFixture(t, "exec sleep 5")
	startSync(t, app, root, "files")

	op := runningSync(t)
	if op.Project != "sample-project" || !slices.Equal(op.Args, []string{"staging", "files"}) {
		t.Fatalf("op = %+v, want sample-project [staging files]", op)
	}
	started := fake.EventsNamed(desktop.EventSyncStarted)
	if len(started) != 1 || started[0].(desktop.SyncStartedPayload).OpID != op.ID {
		t.Fatalf("sync:started = %+v, want opId %q", started, op.ID)
	}
	desktop.CancelOp(op.ID)
	syncResult(t, fake, desktop.EventSyncCancelled)
}

func TestCancellingASyncStopsItsWholeProcessTree(t *testing.T) {
	beat := filepath.Join(t.TempDir(), "beat")
	// The child is bounded so a failed kill cannot leave it running for good.
	app, fake, root := startSyncFixture(t, `(i=0; while [ $i -lt 50 ]; do echo x >> "`+beat+`"; sleep 0.1; i=$((i+1)); done) &
wait`)
	startSync(t, app, root, "db")
	size := func() int64 {
		info, err := os.Stat(beat)
		if err != nil {
			return 0
		}
		return info.Size()
	}
	for deadline := time.Now().Add(3 * time.Second); size() == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the background child never started")
		}
	}

	op := runningSync(t)
	if !desktop.CancelOp(op.ID) {
		t.Fatal("CancelOp = false")
	}
	result := syncResult(t, fake, desktop.EventSyncCancelled)
	if result.OpID != op.ID || result.Project != "sample-project" || !strings.Contains(result.Message, "database may be incomplete") {
		t.Fatalf("sync:cancelled = %+v", result)
	}
	stopped := size()
	time.Sleep(400 * time.Millisecond)
	if size() != stopped {
		t.Fatal("the background child outlived the cancel")
	}
	if records := desktop.ListHistory(0); len(records) != 1 || records[0].Status != desktop.OpStatusCancelled {
		t.Fatalf("history = %+v, want one cancelled record", records)
	}
	if failed := fake.EventsNamed(desktop.EventSyncFailed); len(failed) != 0 {
		t.Fatalf("sync:failed = %+v, want none", failed)
	}
}

func TestACancelledSyncFreesTheProject(t *testing.T) {
	app, fake, root := startSyncFixture(t, "exec sleep 5")
	startSync(t, app, root, "files")
	desktop.CancelOp(runningSync(t).ID)
	syncResult(t, fake, desktop.EventSyncCancelled)

	if got := desktop.GetSyncingRemote("sample-project"); got != "" {
		t.Fatalf("claim still held by %q", got)
	}
	startSync(t, app, root, "files")
	desktop.CancelOp(runningSync(t).ID)
	waitForSyncEvents(t, fake, desktop.EventSyncCancelled, 2)
}

func TestACancelledSyncScannerDoesNotShowAPipeError(t *testing.T) {
	readErr := errors.New("read |0: file already closed")

	live := &desktop.FakePlatform{}
	desktop.ScanSyncPipeWithContextForTest(context.Background(), live, iotest.ErrReader(readErr))
	if got := live.EventsNamed(desktop.EventLogsError); len(got) != 1 {
		t.Fatalf("live logs:error = %+v, want one scanner error", got)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	quiet := &desktop.FakePlatform{}
	desktop.ScanSyncPipeWithContextForTest(cancelled, quiet, iotest.ErrReader(readErr))
	if got := quiet.EventsNamed(desktop.EventLogsError); len(got) != 0 {
		t.Fatalf("cancelled logs:error = %+v, want none", got)
	}
}

func waitForSyncEvents(t *testing.T, fake *desktop.FakePlatform, event string, want int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); len(fake.EventsNamed(event)) < want; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("got %d %s events, want %d", len(fake.EventsNamed(event)), event, want)
		}
	}
}

func TestAFailedSyncIsRecordedAsFailed(t *testing.T) {
	app, fake, root := startSyncFixture(t, "exit 1")
	startSync(t, app, root, "files")
	syncResult(t, fake, desktop.EventSyncFailed)
	wantOutcome(t, desktop.OpStatusFailed, "exit status 1")
}

func TestATimedOutSyncIsRecordedAsFailed(t *testing.T) {
	app, fake, root := startSyncFixture(t, "exec sleep 5")
	t.Cleanup(desktop.SetBackgroundSyncIdleTimeoutForTest(300 * time.Millisecond))
	startSync(t, app, root, "files")
	syncResult(t, fake, desktop.EventSyncFailed)
	wantOutcome(t, desktop.OpStatusFailed, "timed out")
}

func TestASyncThatCannotStartLeavesNoRunningOperation(t *testing.T) {
	app, _, root := startSyncFixture(t, "exit 0")
	t.Setenv("PATH", t.TempDir())
	if _, err := app.Remote.RunRemoteSync(root, "staging", "files", nil); err == nil {
		t.Fatal("RunRemoteSync error = nil, want the missing CLI")
	}
	if ops := desktop.ListOps(); len(ops) != 0 {
		t.Fatalf("ListOps = %+v, want none", ops)
	}
	if got := desktop.GetSyncingRemote("sample-project"); got != "" {
		t.Fatalf("claim still held by %q", got)
	}
	wantOutcome(t, desktop.OpStatusFailed, "govard CLI not found")
}

func TestASyncStoppedByAppShutdownIsRecordedAsInterrupted(t *testing.T) {
	app, fake, root := startSyncFixture(t, "exec sleep 5")
	ctx, shutdown := context.WithCancel(context.Background())
	defer shutdown()
	desktop.SetRemoteServiceContextForTest(app.Remote, ctx)
	startSync(t, app, root, "files")
	shutdown()
	syncResult(t, fake, desktop.EventSyncFailed)
	wantOutcome(t, desktop.OpStatusInterrupted, "")
}

func TestSyncOptionsSurviveTheRetryRoundTrip(t *testing.T) {
	isolateOperations(t)
	options := map[string]bool{"noPii": true, "compress": false}
	args := desktop.SyncOpArgsForTest("staging", "db", options)
	desktop.RegisterOpWithArgs("sync:one", "sample-project", "sync", args, func() {})
	desktop.FinishOpWithStatus("sync:one", desktop.OpStatusFailed, "boom")

	remote, preset, got, err := desktop.ParseSyncOpArgsForTest(desktop.ListHistory(1)[0].Args)
	if err != nil || remote != "staging" || preset != "db" || !reflect.DeepEqual(got, options) {
		t.Fatalf("round trip = %q %q %v %v", remote, preset, got, err)
	}
}

func TestRetryingAFailedSyncRunsItAgain(t *testing.T) {
	argvLog := filepath.Join(t.TempDir(), "argv")
	app, fake, root := startSyncFixture(t, `echo "$@" >> "`+argvLog+`"; exit 1`)
	if _, err := app.Remote.RunRemoteSync(root, "staging", "db", map[string]bool{"noPii": true}); err != nil {
		t.Fatalf("RunRemoteSync: %v", err)
	}
	syncResult(t, fake, desktop.EventSyncFailed)
	first := lastOutcome(t)

	newID, err := desktop.RetryOp(first.ID)
	if err != nil {
		t.Fatalf("RetryOp: %v", err)
	}
	if newID == "" || newID == first.ID {
		t.Fatalf("retry id = %q, want a new one", newID)
	}
	waitForSyncEvents(t, fake, desktop.EventSyncFailed, 2)
	data, err := os.ReadFile(argvLog)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || lines[0] != lines[1] {
		t.Fatalf("argv = %q, want the same call twice", lines)
	}
}

func TestRetryIsRefusedWhileTheProjectIsSyncing(t *testing.T) {
	app, fake, root := startSyncFixture(t, `case "$*" in *--db*) exit 1 ;; esac; exec sleep 5`)
	startSync(t, app, root, "db")
	syncResult(t, fake, desktop.EventSyncFailed)
	failed := lastOutcome(t)
	startSync(t, app, root, "files")

	if _, err := desktop.RetryOp(failed.ID); err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Fatalf("RetryOp error = %v, want a refusal naming the running sync", err)
	}
	desktop.CancelOp(runningSync(t).ID)
	syncResult(t, fake, desktop.EventSyncCancelled)
}
