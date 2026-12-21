package magento2_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"govard/internal/engine/bootstrap"
	"govard/internal/frameworks/magento2"
	"govard/internal/frameworks/mageos"
)

func TestBuildMagentoFreshCreateProjectCommandUsesMagentoRepositoryForMagento2(t *testing.T) {
	commandLine := magento2.BuildFreshCreateProjectCommand(magento2.Variant, bootstrap.Options{
		MetaPackage: "magento/project-community-edition",
	})
	if !strings.Contains(commandLine, "https://repo.magento.com") {
		t.Errorf("expected magento2 fresh-install command to reference https://repo.magento.com, got: %s", commandLine)
	}
	if strings.Contains(commandLine, "repo.mage-os.org") {
		t.Errorf("expected magento2 fresh-install command to NOT reference repo.mage-os.org, got: %s", commandLine)
	}
}

func TestBuildMagentoFreshCreateProjectCommandUsesMageOSRepositoryForMageOS(t *testing.T) {
	commandLine := magento2.BuildFreshCreateProjectCommand(mageos.Variant, bootstrap.Options{
		MetaPackage: "mage-os/project-community-edition",
	})
	if !strings.Contains(commandLine, "https://repo.mage-os.org") {
		t.Errorf("expected mageos fresh-install command to reference https://repo.mage-os.org, got: %s", commandLine)
	}
	if strings.Contains(commandLine, "repo.magento.com") {
		t.Errorf("expected mageos fresh-install command to NOT reference repo.magento.com, got: %s", commandLine)
	}
}

func TestBuildMagentoFreshCreateProjectCommandIncludesVersionWhenSet(t *testing.T) {
	commandLine := magento2.BuildFreshCreateProjectCommand(magento2.Variant, bootstrap.Options{
		MetaPackage: "magento/project-community-edition",
		Version:     "2.4.8",
	})
	if !strings.Contains(commandLine, "'magento/project-community-edition' /tmp/govard-create-project '2.4.8'") {
		t.Errorf("expected version to be appended to the create-project command, got: %s", commandLine)
	}
}

// TestBuildMagentoFreshCreateProjectCommandBuildsExpectedCommand covers the
// same ground as the pre-migration
// TestRunBootstrapFreshCreateProjectForTestBuildsExpectedCommand (deleted
// from internal/cmd/bootstrap_fresh_install_test.go along with
// cmd.RunBootstrapFreshCreateProjectForTest in Task 3) - the full composer
// invocation (including the -n --ignore-platform-reqs flags, which are
// easy to silently drop in a refactor since they're not exercised by any
// other assertion here) and the /tmp/govard-create-project cleanup step.
func TestBuildMagentoFreshCreateProjectCommandBuildsExpectedCommand(t *testing.T) {
	commandLine := magento2.BuildFreshCreateProjectCommand(magento2.Variant, bootstrap.Options{
		MetaPackage: "magento/project-community-edition",
		Version:     "2.4.8",
	})

	if !strings.Contains(commandLine, "composer create-project -n --ignore-platform-reqs --repository-url=https://repo.magento.com 'magento/project-community-edition' /tmp/govard-create-project '2.4.8'") {
		t.Fatalf("unexpected create-project command: %s", commandLine)
	}
	if !strings.Contains(commandLine, "rm -rf /tmp/govard-create-project") {
		t.Fatalf("expected cleanup commands in shell line: %s", commandLine)
	}
}

func TestBuildMagentoFreshCreateProjectCommandOmitsVersionWhenEmpty(t *testing.T) {
	commandLine := magento2.BuildFreshCreateProjectCommand(magento2.Variant, bootstrap.Options{
		MetaPackage: "magento/project-community-edition",
	})
	if !strings.Contains(commandLine, "'magento/project-community-edition' /tmp/govard-create-project && ") {
		t.Errorf("expected no version suffix on the create-project command, got: %s", commandLine)
	}
}

func TestBuildMagentoSetupInstallArgsUsesMagentoDBCredentialsForMagento2(t *testing.T) {
	args := magento2.BuildSetupInstallArgs(magento2.Variant, "", "admin@sample.test", "")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--db-name=magento") || !strings.Contains(joined, "--db-user=magento") || !strings.Contains(joined, "--db-password=magento") {
		t.Fatalf("expected magento db credentials in setup args, got %q", joined)
	}
	if !strings.Contains(joined, "--admin-email=admin@sample.test") {
		t.Fatalf("expected admin email in setup args, got %q", joined)
	}
}

func TestBuildMagentoSetupInstallArgsUsesMageOSDBCredentials(t *testing.T) {
	args := magento2.BuildSetupInstallArgs(mageos.Variant, "", "admin@sample.test", "")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--db-name=mageos") || !strings.Contains(joined, "--db-user=mageos") || !strings.Contains(joined, "--db-password=mageos") {
		t.Fatalf("expected mageos db credentials in setup args, got %q", joined)
	}
}

func TestBuildMagentoSetupInstallArgsUsesConfigTablePrefix(t *testing.T) {
	args := magento2.BuildSetupInstallArgs(magento2.Variant, "", "admin@sample.test", "demo_")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--db-prefix=demo_") {
		t.Fatalf("expected setup args to contain table prefix, got %q", joined)
	}
}

func TestBuildMagentoSetupInstallArgsUsesElasticsearch7ForLegacyMagento2Version(t *testing.T) {
	// Lines before 2.4.6 take elasticsearch7 even on an OpenSearch backend.
	args := magento2.BuildSetupInstallArgs(magento2.Variant, "2.4.5", "admin@sample.test", "")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--search-engine=elasticsearch7") {
		t.Fatalf("expected elasticsearch7 engine for legacy versions, args: %s", joined)
	}
	if strings.Contains(joined, "--search-engine=opensearch") {
		t.Fatalf("did not expect opensearch args for legacy version: %s", joined)
	}
}

func TestBuildMagentoSetupInstallArgsUsesOpenSearchForRecentMagento2Version(t *testing.T) {
	args := magento2.BuildSetupInstallArgs(magento2.Variant, "2.4.8", "admin@sample.test", "")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--search-engine=opensearch") {
		t.Fatalf("expected opensearch args for 2.4.8+, got: %s", joined)
	}
}

func TestBuildMagentoSetupInstallArgsUsesOpenSearchForMageOSRegardlessOfVersion(t *testing.T) {
	args := magento2.BuildSetupInstallArgs(mageos.Variant, "1.3.0", "admin@sample.test", "")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--search-engine=opensearch") {
		t.Fatalf("expected Mage-OS 1.x to use OpenSearch regardless of version (pre-existing asymmetry, not fixed by this migration), got %q", joined)
	}
	if strings.Contains(joined, "--search-engine=elasticsearch7") {
		t.Fatalf("expected Mage-OS to never hit the elasticsearch7 branch (magento2-only), got %q", joined)
	}
}

func TestMagentoFamilyPreConfigureCallsEnsureFrameworkEnvironment(t *testing.T) {
	called := false
	helpers := bootstrap.CmdHelpers{
		EnsureFrameworkEnvironment: func() error {
			called = true
			return nil
		},
	}

	if err := magento2.PreConfigure(bootstrap.Options{}, "/tmp/whatever", helpers); err != nil {
		t.Fatalf("PreConfigure() error = %v", err)
	}
	if !called {
		t.Fatal("expected EnsureFrameworkEnvironment to be called")
	}
}

func TestMagentoFamilyPreConfigurePropagatesError(t *testing.T) {
	wantErr := errors.New("env.php generation failed")
	helpers := bootstrap.CmdHelpers{
		EnsureFrameworkEnvironment: func() error {
			return wantErr
		},
	}

	err := magento2.PreConfigure(bootstrap.Options{}, "/tmp/whatever", helpers)
	if !errors.Is(err, wantErr) {
		t.Fatalf("PreConfigure() error = %v, want %v", err, wantErr)
	}
}

func TestMagentoFamilyPostCloneCreatesAdminThenReindexesWhenAdminCreateTrue(t *testing.T) {
	var calls []string
	helpers := bootstrap.CmdHelpers{
		RunToolSilent: func(tool string, args []string) error {
			calls = append(calls, "admin-create")
			return nil
		},
		RunTool: func(tool string, args []string) error {
			calls = append(calls, "reindex")
			return nil
		},
	}

	if err := magento2.PostClone(bootstrap.Options{AdminCreate: true}, "/tmp/whatever", helpers); err != nil {
		t.Fatalf("PostClone() error = %v", err)
	}
	want := []string{"admin-create", "reindex"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %#v, want %#v", calls, want)
	}
}

func TestMagentoFamilyPostCloneSkipsAdminCreateWhenFalse(t *testing.T) {
	var calls []string
	helpers := bootstrap.CmdHelpers{
		RunToolSilent: func(tool string, args []string) error {
			calls = append(calls, "admin-create")
			return nil
		},
		RunTool: func(tool string, args []string) error {
			calls = append(calls, "reindex")
			return nil
		},
	}

	if err := magento2.PostClone(bootstrap.Options{AdminCreate: false}, "/tmp/whatever", helpers); err != nil {
		t.Fatalf("PostClone() error = %v", err)
	}
	want := []string{"reindex"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %#v, want %#v (admin-create must be skipped)", calls, want)
	}
}

func TestMagentoFamilyPostClonePropagatesReindexError(t *testing.T) {
	wantErr := errors.New("reindex failed")
	helpers := bootstrap.CmdHelpers{
		RunToolSilent: func(tool string, args []string) error {
			return nil
		},
		RunTool: func(tool string, args []string) error {
			return wantErr
		},
	}

	err := magento2.PostClone(bootstrap.Options{AdminCreate: true}, "/tmp/whatever", helpers)
	if !errors.Is(err, wantErr) {
		t.Fatalf("PostClone() error = %v, want %v", err, wantErr)
	}
}

func TestMagentoFamilySampleDataUsesMagentoToolWorkflow(t *testing.T) {
	var calls []string
	helpers := bootstrap.CmdHelpers{
		RunTool: func(tool string, args []string) error {
			calls = append(calls, tool+" "+strings.Join(args, " "))
			return nil
		},
	}

	if err := magento2.RunSampleData(helpers); err != nil {
		t.Fatalf("RunSampleData() error = %v", err)
	}
	want := []string{
		"magento sample:deploy",
		"magento setup:upgrade",
		"magento indexer:reindex",
		"magento cache:flush",
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("tool calls = %#v, want %#v", calls, want)
	}
}

// The host's ~/.composer/config.json is mounted read-only, so the global
// audit.block-insecure=false write can fail; the fresh install must turn
// Composer's policy blocking off for its own commands, with and without the
// platform pin.
func TestBuildMagentoFreshCreateProjectCommandDisablesComposerBlocking(t *testing.T) {
	for name, opts := range map[string]bootstrap.Options{
		"platform pin":    {MetaPackage: "magento/project-community-edition", Version: "2.4.8-p3", PHPVersion: "8.4"},
		"no platform pin": {MetaPackage: "magento/project-community-edition", Version: "2.4.8-p3"},
	} {
		t.Run(name, func(t *testing.T) {
			commandLine := magento2.BuildFreshCreateProjectCommand(magento2.Variant, opts)
			if !strings.HasPrefix(commandLine, "set -e && export COMPOSER_NO_BLOCKING=1 && ") {
				t.Errorf("expected Composer blocking off before any composer call, got: %s", commandLine)
			}
		})
	}
}
