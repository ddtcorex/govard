package remote

import (
	"govard/internal/engine"
)

func BuildRemoteSnapshotCreateCommandForTest(remoteName string, remoteCfg engine.RemoteConfig, name string, framework string) string {
	_, mediaPath := engine.ResolveRemotePathsForConfig(engine.Config{Framework: framework}, remoteCfg)
	dbDump := "echo 'mock-dump'"
	return BuildRemoteSnapshotCreateCommand(remoteCfg, name, framework, dbDump, mediaPath)
}

func BuildRemoteSnapshotDeleteCommandForTest(remoteCfg engine.RemoteConfig, name string) string {
	return BuildRemoteSnapshotDeleteCommand(remoteCfg, name)
}

func BuildRemoteSnapshotListCommandForTest(remoteCfg engine.RemoteConfig) string {
	return BuildRemoteSnapshotListCommand(remoteCfg)
}

func BuildRemoteSnapshotRestoreCommandForTest(remoteCfg engine.RemoteConfig, name string, framework string, dbOnly bool, mediaOnly bool) string {
	_, mediaPath := engine.ResolveRemotePathsForConfig(engine.Config{Framework: framework}, remoteCfg)
	dbImport := "mysql -u app app"
	return BuildRemoteSnapshotRestoreCommand(remoteCfg, name, framework, dbImport, mediaPath, dbOnly, mediaOnly)
}

func ParseRemoteSnapshotListForTest(raw string) ([]engine.SnapshotMetadata, error) {
	return ParseRemoteSnapshotList(raw)
}

func ValidateSnapshotNameForTest(name string) error {
	return ValidateSnapshotName(name)
}
