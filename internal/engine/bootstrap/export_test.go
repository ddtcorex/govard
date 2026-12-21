package bootstrap

import (
	"govard/internal/conventions"
)

func RunStagedCreateProjectForTest(projectDir string, runner func(command string) error, createInStage func(stageDir string) error, runnerCommand string) error {
	return runStagedCreateProject(projectDir, runner, createInStage, runnerCommand, conventions.DefaultWorkDir)
}
