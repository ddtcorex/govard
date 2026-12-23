package desktop_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"govard/internal/desktop"
)

func isolateOperations(t *testing.T) {
	t.Helper()
	t.Setenv("GOVARD_HOME_DIR", t.TempDir())
	desktop.ResetOperationRegistryForTest()
	desktop.ResetOpRetryHandlersForTest()
	t.Cleanup(desktop.ResetOperationRegistryForTest)
	t.Cleanup(desktop.ResetOpRetryHandlersForTest)
}

func recordChanges(t *testing.T) *[]int {
	t.Helper()
	counts := &[]int{}
	desktop.SetOperationsChangedHookForTest(func(running int) { *counts = append(*counts, running) })
	t.Cleanup(func() { desktop.SetOperationsChangedHookForTest(nil) })
	return counts
}

func TestOperationsChangedFiresOnRegisterFinishAndCancel(t *testing.T) {
	isolateOperations(t)
	counts := recordChanges(t)

	desktop.RegisterOp("one", "sample-project", "sync", func() {})
	desktop.FinishOp("one")
	if ok, _ := desktop.RegisterDBTransferOp("two", "sample-project", "db-dump", func() {}); !ok {
		t.Fatal("RegisterDBTransferOp = false")
	}
	desktop.CancelOp("two")

	if want := []int{1, 0, 1, 0}; !slices.Equal(*counts, want) {
		t.Fatalf("running counts = %v, want %v", *counts, want)
	}
}

func TestARefusedRegistrationDoesNotAnnounceAChange(t *testing.T) {
	isolateOperations(t)
	desktop.RegisterDBTransferOp("one", "sample-project", "db-dump", func() {})
	counts := recordChanges(t)

	desktop.RegisterOp("one", "sample-project", "sync", func() {})
	desktop.RegisterDBTransferOp("two", "sample-project", "db-dump", func() {})
	desktop.FinishOp("unknown")
	desktop.CancelOp("unknown")

	if len(*counts) != 0 {
		t.Fatalf("running counts = %v, want no announcement", *counts)
	}
}

func TestTheChangeHookMayListOperations(t *testing.T) {
	isolateOperations(t)
	seen := make(chan int, 4)
	desktop.SetOperationsChangedHookForTest(func(int) { seen <- len(desktop.ListOps()) })
	t.Cleanup(func() { desktop.SetOperationsChangedHookForTest(nil) })

	done := make(chan struct{})
	go func() {
		defer close(done)
		desktop.RegisterOp("one", "sample-project", "sync", func() {})
		desktop.FinishOp("one")
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the hook deadlocked against the registry")
	}
	if len(seen) != 2 {
		t.Fatalf("hook ran %d times, want 2", len(seen))
	}
}

func TestTheWatcherEmitsOperationsChanged(t *testing.T) {
	isolateOperations(t)
	fake := &desktop.FakePlatform{}
	app := desktop.NewApp(desktop.WithPlatform(fake))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	desktop.StartOperationWatcherForTest(app, ctx)
	t.Cleanup(func() { desktop.StopOperationWatcherForTest(app) })

	desktop.RegisterOp("one", "sample-project", "sync", func() {})

	events := fake.EventsNamed(desktop.EventOperationsChanged)
	if len(events) != 1 || events[0] != (desktop.OperationsChangedPayload{Running: 1}) {
		t.Fatalf("operations:changed = %+v, want running 1", events)
	}
	desktop.StopOperationWatcherForTest(app)
	desktop.FinishOp("one")
	if got := len(fake.EventsNamed(desktop.EventOperationsChanged)); got != 1 {
		t.Fatalf("events after stop = %d, want 1", got)
	}
}

func finishAs(t *testing.T, id, kind string, args []string, status desktop.OpStatus) {
	t.Helper()
	desktop.RegisterOpWithArgs(id, "sample-project", kind, args, func() {})
	desktop.FinishOpWithStatus(id, status, "")
}

func seedRetryRecords(t *testing.T) {
	t.Helper()
	isolateOperations(t)
	desktop.RegisterOpRetryHandler("sync", func(context.Context, string, []string) (string, error) { return "", nil })
	finishAs(t, "replayable", "sync", []string{"origin"}, desktop.OpStatusFailed)
	finishAs(t, "no-handler", "tool", nil, desktop.OpStatusFailed)
	finishAs(t, "scrubbed", "sync", []string{"--password", "secret"}, desktop.OpStatusFailed)
	finishAs(t, "cancelled", "sync", nil, desktop.OpStatusCancelled)
	finishAs(t, "completed", "sync", nil, desktop.OpStatusCompleted)
}

func TestHistoryMarksOnlyReplayableFailuresRetryable(t *testing.T) {
	seedRetryRecords(t)
	var retryable []string
	for _, record := range desktop.ListHistory(0) {
		if record.Retryable {
			retryable = append(retryable, record.ID)
		}
	}
	if !slices.Equal(retryable, []string{"replayable"}) {
		t.Fatalf("retryable = %v, want only replayable", retryable)
	}
}

func TestRetryableIsNotWrittenToTheHistoryFile(t *testing.T) {
	seedRetryRecords(t)
	_ = desktop.ListHistory(0)
	finishAs(t, "later", "sync", nil, desktop.OpStatusFailed)
	data, err := os.ReadFile(desktop.OperationHistoryPathForTest())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "retryable") {
		t.Fatalf("history file stores the computed flag:\n%s", data)
	}
}
