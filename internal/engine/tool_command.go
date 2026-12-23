package engine

import (
	"fmt"

	"govard/internal/conventions"
)

// ToolTarget is the container a project's framework and PHP tools run in.
type ToolTarget struct {
	ContainerName string
	Workdir       string
	User          string
}

// ResolveToolTarget is shared by `govard tool` and the desktop Tools tab, so a
// command runs in the same container as the same account from either one.
func ResolveToolTarget(config Config, defaultUser string) ToolTarget {
	user := defaultUser
	if user == "" && !FrameworkUsesNodeRuntime(config.Framework) && !FrameworkUsesPythonRuntime(config.Framework) {
		user = config.ResolveProjectExecUser(conventions.UserWWWData)
	}
	return ToolTarget{
		ContainerName: fmt.Sprintf("%s-%s%s", config.ProjectName, ResolveFrameworkAppService(config.Framework), conventions.ReplicaSuffix),
		Workdir:       ResolveFrameworkAppWorkdir(config.Framework),
		User:          user,
	}
}

// RunsInNodeContainer reports whether binary is package tooling the project's
// own application image does not provide, so it needs NodeToolRunArgs.
func RunsInNodeContainer(config Config, binary string) bool {
	switch binary {
	case "npm", "npx", "yarn", "pnpm", "grunt":
		return !FrameworkUsesNodeRuntime(config.Framework)
	default:
		return false
	}
}

// NodeToolRunArgs builds the arguments after `docker run --rm` for package
// tooling in a one-shot Node container matching stack.node_version.
func NodeToolRunArgs(config Config, projectRoot, binary string, args []string) []string {
	runArgs := []string{
		"--user", fmt.Sprintf("%d:%d", config.Stack.UserID, config.Stack.GroupID),
		"-e", "HOME=/tmp",
		"-e", "NPM_CONFIG_CACHE=/tmp/.npm",
		"-v", projectRoot + ":" + conventions.DefaultWorkDir,
		"-w", conventions.DefaultWorkDir,
		"node:" + config.Stack.NodeVersion + "-alpine",
	}
	switch binary {
	case "pnpm":
		runArgs = append(runArgs, "corepack", "pnpm")
	case "grunt":
		runArgs = append(runArgs, "npx", "grunt")
	default:
		runArgs = append(runArgs, binary)
	}
	return append(runArgs, args...)
}
