package desktop_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"govard/internal/audit"
	"govard/internal/deploy"
	"govard/internal/desktop"
	"govard/internal/engine"
	"govard/internal/testutil"
)

// lastOutcome waits for the registry to drain (an event can precede the
// deferred finish) and returns the newest history record.
func lastOutcome(t *testing.T) desktop.OpRecord {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if len(desktop.ListOps()) == 0 {
			if records := desktop.ListHistory(1); len(records) == 1 {
				return records[0]
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no operation was recorded")
	return desktop.OpRecord{}
}

func wantOutcome(t *testing.T, status desktop.OpStatus, message string) desktop.OpRecord {
	t.Helper()
	record := lastOutcome(t)
	if record.Status != status {
		t.Fatalf("status = %q (%q), want %q", record.Status, record.Message, status)
	}
	if !strings.Contains(record.Message, message) {
		t.Fatalf("message = %q, want it to contain %q", record.Message, message)
	}
	return record
}

func runAudit(t *testing.T, result audit.RunResult, runErr error) {
	t.Helper()
	setupAuditServiceTest(t)
	stubAuditResolve(t, "project-test")
	t.Cleanup(desktop.SetAuditRunnerForDesktopForTest(
		func(context.Context, audit.RunRequest) (audit.RunResult, error) { return result, runErr }))
	_, _ = desktop.RunIntegrityAudit(&desktop.FakePlatform{}, "/tmp/sample-project")
}

func TestAFailedAuditIsRecordedAsFailed(t *testing.T) {
	runAudit(t, audit.RunResult{}, errors.New("analyzer exploded"))
	wantOutcome(t, desktop.OpStatusFailed, "analyzer exploded")
}

func TestAnAuditWithFindingsIsRecordedAsCompleted(t *testing.T) {
	result := passedIntegrityResult()
	result.Status = audit.StatusFailed
	result.Jobs[0].Status = audit.StatusFailed
	result.Jobs[0].Evidence = map[string]any{"findings": []audit.LintFinding{
		{Tool: "composer", Rule: "composer-validate", Path: "composer.json", Line: 3, Message: "license missing"},
	}}
	runAudit(t, result, errors.New("findings"))
	wantOutcome(t, desktop.OpStatusCompleted, "")
}

func startTool(t *testing.T, ctx context.Context, fake *toolRunFake) string {
	t.Helper()
	project := seedToolRunnerProject(t, "custom")
	installToolRunFake(t, fake)
	opID, err := desktop.RunTool(ctx, &desktop.FakePlatform{}, project, "npm-install", nil)
	if err != nil {
		t.Fatalf("RunTool: %v", err)
	}
	return opID
}

func TestAFailedToolRunIsRecordedAsFailed(t *testing.T) {
	startTool(t, context.Background(), &toolRunFake{waitErr: errors.New("exit status 1")})
	wantOutcome(t, desktop.OpStatusFailed, "exit status 1")
}

func TestATimedOutToolRunIsRecordedAsFailed(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	startTool(t, ctx, &toolRunFake{block: true})
	wantOutcome(t, desktop.OpStatusFailed, "timed out")
}

func TestAToolThatCannotStartIsRecordedAsFailed(t *testing.T) {
	project := seedToolRunnerProject(t, "custom")
	desktop.ResetOperationRegistryForTest()
	t.Cleanup(desktop.ResetOperationRegistryForTest)
	t.Cleanup(desktop.SetStartToolProcessForTest(func(context.Context, string, []string) (io.Reader, io.Reader, func() error, error) {
		return nil, nil, nil, errors.New("no such binary")
	}))
	if _, err := desktop.RunTool(context.Background(), &desktop.FakePlatform{}, project, "npm-install", nil); err == nil {
		t.Fatal("RunTool error = nil, want the start failure")
	}
	wantOutcome(t, desktop.OpStatusFailed, "no such binary")
}

func TestACancelledToolRunKeepsOneCancelledRecord(t *testing.T) {
	opID := startTool(t, context.Background(), &toolRunFake{block: true})
	if !desktop.CancelToolRun(opID) {
		t.Fatal("CancelToolRun = false")
	}
	wantOutcome(t, desktop.OpStatusCancelled, "")
	// The watcher finishes after the cancel; it must not add a second record.
	time.Sleep(100 * time.Millisecond)
	if records := desktop.ListHistory(0); len(records) != 1 || records[0].ID != opID {
		t.Fatalf("history = %+v, want one record for %q", records, opID)
	}
}

func TestAnOperationStoppedByAppShutdownIsRecordedAsInterrupted(t *testing.T) {
	ctx, shutdown := context.WithCancel(context.Background())
	defer shutdown()
	startTool(t, ctx, &toolRunFake{block: true})
	shutdown()
	wantOutcome(t, desktop.OpStatusInterrupted, "")
}

func TestAFailedDumpIsRecordedAsFailed(t *testing.T) {
	prepareDBTransferTest(t)
	stubDBTransferSpace(t, 1<<20, 10<<30)
	t.Cleanup(desktop.SetOpenDBDumpReaderForDesktopForTest(
		func(context.Context, desktop.DBTransferTarget) (io.ReadCloser, func() error, error) {
			return nil, nil, errors.New("database is down")
		}))
	svc, fake := newDBTransferService()
	if _, err := svc.DumpDB("sample-project", filepath.Join(t.TempDir(), "dump.sql")); err != nil {
		t.Fatalf("DumpDB: %v", err)
	}
	wantDBFailureRecorded(t, fake)
}

func TestAFailedImportIsRecordedAsFailed(t *testing.T) {
	prepareDBTransferTest(t)
	t.Cleanup(desktop.SetOpenDBImportWriterForDesktopForTest(
		func(context.Context, desktop.DBTransferTarget) (io.WriteCloser, func() error, error) {
			return nil, nil, errors.New("database is down")
		}))
	svc, fake := newDBTransferService()
	src := filepath.Join(t.TempDir(), "dump.sql")
	writeDBTransferFile(t, src, []byte(dbTransferMySQLDump))
	if _, err := svc.ImportDB("sample-project", src); err != nil {
		t.Fatalf("ImportDB: %v", err)
	}
	wantDBFailureRecorded(t, fake)
}

func wantDBFailureRecorded(t *testing.T, fake *desktop.FakePlatform) {
	t.Helper()
	record := wantOutcome(t, desktop.OpStatusFailed, "database is down")
	events := fake.EventsNamed("db:failed")
	if len(events) != 1 || events[0].(desktop.DBTransferFailed).Message != record.Message {
		t.Fatalf("db:failed = %+v, want the recorded message %q", events, record.Message)
	}
}

func TestAFailedSnapshotIsRecordedAsFailed(t *testing.T) {
	broken := errors.New("engine broke")
	cases := map[string]func(t *testing.T, svc *desktop.SnapshotService) error{
		"create": func(t *testing.T, svc *desktop.SnapshotService) error {
			t.Cleanup(desktop.SetCreateSnapshotForDesktopForTest(
				func(context.Context, string, engine.Config, string) (string, error) { return "", broken }))
			_, err := svc.CreateSnapshot("sample-project", "nightly")
			return err
		},
		"restore": func(t *testing.T, svc *desktop.SnapshotService) error {
			t.Cleanup(desktop.SetRestoreSnapshotForDesktopForTest(
				func(context.Context, desktop.SnapshotRestoreTarget) error { return broken }))
			preview, err := svc.PreviewSnapshotRestore("sample-project", "nightly", false, false)
			if err != nil {
				return err
			}
			_, err = svc.ApplySnapshotRestore("sample-project", "nightly", preview.PreviewToken, true, false, false)
			return err
		},
		"export": func(t *testing.T, svc *desktop.SnapshotService) error {
			t.Cleanup(desktop.SetExportSnapshotForDesktopForTest(
				func(context.Context, string, string, string) error { return broken }))
			_, err := svc.ExportSnapshot("sample-project", "nightly", filepath.Join(t.TempDir(), "nightly.tar.gz"))
			return err
		},
	}
	for name, start := range cases {
		t.Run(name, func(t *testing.T) {
			prepareSnapshotServiceTest(t)
			stubSnapshotContext(t)
			stubSnapshotList(t, sampleSnapshotMetas())
			fake := &desktop.FakePlatform{}
			if err := start(t, desktop.NewSnapshotServiceWithPlatform(fake)); err != nil {
				t.Fatalf("start: %v", err)
			}
			record := wantOutcome(t, desktop.OpStatusFailed, "engine broke")
			events := snapshotFailedEvents(fake)
			if len(events) != 1 || events[0].Message != record.Message {
				t.Fatalf("snapshot:failed = %+v, want the recorded message %q", events, record.Message)
			}
		})
	}
}

func TestARefusedRollbackIsRecordedAsFailed(t *testing.T) {
	desktop.ResetStateForTest()
	desktop.ResetOperationRegistryForTest()
	t.Cleanup(desktop.ResetOperationRegistryForTest)
	root, deployPath, currentPath, releasesPath := releasesFixturePaths(t)
	stubMutatingHost(t, newTapeDeployRunner(t, releasesPath, currentPath, true), deployPath, currentPath)
	svc := desktop.NewDeployService()
	preview, err := svc.PreviewRollback(root, "fixture", "")
	if err != nil {
		t.Fatalf("PreviewRollback: %v", err)
	}
	t.Cleanup(desktop.SetDeploySelectRollbackTargetForTest(
		func(context.Context, deploy.Host, string) (*deploy.Release, error) {
			return &deploy.Release{Release: "1", Revision: "moved"}, nil
		}))
	if _, err := svc.ApplyRollback(root, preview.Token, true); err == nil {
		t.Fatal("ApplyRollback error = nil, want the moved target refused")
	}
	wantOutcome(t, desktop.OpStatusFailed, "moved since the preview")
}

func sandboxFixture(t *testing.T, fake *testutil.FakeSandboxRuntime) (string, *desktop.DeployService) {
	t.Helper()
	desktop.ResetStateForTest()
	desktop.ResetOperationRegistryForTest()
	t.Cleanup(desktop.ResetOperationRegistryForTest)
	t.Cleanup(desktop.SetDeploySandboxRuntimeForTest(func() deploy.SandboxRuntime {
		return deploy.NewDockerCLIForTest(fake.Run)
	}))
	t.Cleanup(desktop.SetDeploySandboxProbeForTest(func(context.Context, string, int, time.Duration) error { return nil }))
	return testutil.SandboxProject(t), desktop.NewDeployService()
}

func TestAFailedSandboxCreationIsRecordedAsFailed(t *testing.T) {
	fake := testutil.AbsentContainerFake()
	root, svc := sandboxFixture(t, fake)
	preview, err := svc.PreviewSandboxUp(root, deploy.SandboxProfilePHP, false)
	if err != nil {
		t.Fatalf("PreviewSandboxUp: %v", err)
	}
	fake.Fail["run --detach"] = "no space left on device"
	if _, err := svc.SandboxUp(root, preview.Token, true); err == nil {
		t.Fatal("SandboxUp error = nil, want the failure")
	}
	wantOutcome(t, desktop.OpStatusFailed, "no space left on device")
}

func TestAFailedSandboxRemovalIsRecordedAsFailed(t *testing.T) {
	fake := testutil.SandboxFake().ContainerProfile(deploy.SandboxProfilePHP)
	root, svc := sandboxFixture(t, fake)
	preview, err := svc.PreviewSandboxDown(root, false, false)
	if err != nil {
		t.Fatalf("PreviewSandboxDown: %v", err)
	}
	fake.Fail["rm "] = "container is busy"
	if _, err := svc.SandboxDown(root, preview.Token, true); err == nil {
		t.Fatal("SandboxDown error = nil, want the failure")
	}
	wantOutcome(t, desktop.OpStatusFailed, "container is busy")
}

func TestAPanickingOperationIsRecordedAsFailed(t *testing.T) {
	root, svc := sandboxFixture(t, testutil.AbsentContainerFake())
	preview, err := svc.PreviewSandboxUp(root, deploy.SandboxProfilePHP, false)
	if err != nil {
		t.Fatalf("PreviewSandboxUp: %v", err)
	}
	t.Cleanup(desktop.SetDeploySandboxRuntimeForTest(func() deploy.SandboxRuntime { panic("runtime blew up") }))
	if _, err := svc.SandboxUp(root, preview.Token, true); err == nil {
		t.Fatal("SandboxUp error = nil, want the recovered panic")
	}
	wantOutcome(t, desktop.OpStatusFailed, "internal error: runtime blew up")
}

func TestAFailedDoctorFixIsRecordedAsFailedForItsProject(t *testing.T) {
	t.Setenv("GOVARD_HOME_DIR", t.TempDir())
	setupDoctorServiceTest(t)
	// A directory where the registry file belongs makes this safe fix fail.
	if err := os.MkdirAll(engine.ProjectRegistryPath(), 0o755); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(t.TempDir(), "sample-project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := desktop.ApplyDoctorFixForProject("host.govard.registry", "", false, project); err == nil {
		t.Fatal("ApplyDoctorFixForProject error = nil, want the failure")
	}
	record := wantOutcome(t, desktop.OpStatusFailed, "manual repair required")
	if !strings.HasSuffix(strings.ToLower(record.Project), "sample-project") {
		t.Fatalf("project = %q, want the selected project", record.Project)
	}
}

func TestATimedOutTransferOrSnapshotIsNotReportedAsAUserStop(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancel()
	for _, message := range []string{
		desktop.DBTransferFailureMessageForTest(ctx),
		desktop.SnapshotOpFailureMessageForTest(ctx),
	} {
		if !strings.Contains(message, "timed out") {
			t.Errorf("message = %q, want it to say it timed out", message)
		}
	}
}

func TestASandboxCreationStoppedByAppShutdownIsRecordedAsInterrupted(t *testing.T) {
	fake := testutil.AbsentContainerFake()
	root, svc := sandboxFixture(t, fake)
	ctx, shutdown := context.WithCancel(context.Background())
	defer shutdown()
	desktop.SetDeployServiceContextForTest(svc, ctx)
	preview, err := svc.PreviewSandboxUp(root, deploy.SandboxProfilePHP, false)
	if err != nil {
		t.Fatalf("PreviewSandboxUp: %v", err)
	}
	blocker := &blockingSandboxRuntime{
		SandboxRuntime: deploy.NewDockerCLIForTest(fake.Run),
		entered:        make(chan struct{}),
		block:          "RunContainer",
	}
	t.Cleanup(desktop.SetDeploySandboxRuntimeForTest(func() deploy.SandboxRuntime { return blocker }))
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = svc.SandboxUp(root, preview.Token, true)
	}()
	select {
	case <-blocker.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the creation never reached the container")
	}
	shutdown()
	<-done
	wantOutcome(t, desktop.OpStatusInterrupted, "")
}

func TestAnOperationThatHitItsDeadlineSaysItTimedOut(t *testing.T) {
	runAudit(t, audit.RunResult{}, context.DeadlineExceeded)
	wantOutcome(t, desktop.OpStatusFailed, "timed out")
}
