//go:build desktop

package desktop

import "github.com/wailsapp/wails/v3/pkg/application"

// registerEvents declares every backend event with its payload type so the
// bindings generator emits typed declarations. Called once before
// application.New.
func registerEvents() {
	application.RegisterEvent[string](EventLogsLine)
	application.RegisterEvent[string](EventLogsStatus)
	application.RegisterEvent[string](EventLogsError)
	application.RegisterEvent[string](EventGlobalLogsLine)
	application.RegisterEvent[string](EventGlobalLogsStatus)
	application.RegisterEvent[string](EventGlobalLogsError)
	application.RegisterEvent[SyncStartedPayload](EventSyncStarted)
	application.RegisterEvent[string](EventSyncOutput)
	application.RegisterEvent[SyncProgressPayload](EventSyncProgress)
	application.RegisterEvent[SyncResultPayload](EventSyncFailed)
	application.RegisterEvent[SyncResultPayload](EventSyncCompleted)
	application.RegisterEvent[SyncResultPayload](EventSyncCancelled)
	application.RegisterEvent[ToolOutputPayload](EventToolOutput)
	application.RegisterEvent[ToolResultPayload](EventToolCompleted)
	application.RegisterEvent[ToolResultPayload](EventToolFailed)
	application.RegisterEvent[OnboardingProgressPayload](EventOnboardingProgress)
	application.RegisterEvent[OperationNotification](EventOperationsNotification)
	application.RegisterEvent[OperationsChangedPayload](EventOperationsChanged)
	application.RegisterEvent[AuditProgressPayload](EventAuditProgress)
	application.RegisterEvent[DBTransferProgress](EventDBProgress)
	application.RegisterEvent[DBTransferCompleted](EventDBCompleted)
	application.RegisterEvent[DBTransferFailed](EventDBFailed)
	application.RegisterEvent[SnapshotOpCompleted](EventSnapshotCompleted)
	application.RegisterEvent[SnapshotOpFailed](EventSnapshotFailed)
}
