package magento2

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"govard/internal/conventions"
	"govard/internal/engine"

	"github.com/pterm/pterm"
)

const lumaThemesScript = `var router = require('./dev/tools/grunt/tools/files-router'); router.set('themes', 'dev/tools/grunt/configs/themes'); process.stdout.write(JSON.stringify(router.get('themes')));`

var (
	frontendPrepareRunCompose = defaultFrontendPrepareRunCompose
	frontendPrepareDockerExec = defaultFrontendPrepareDockerExec
)

type lumaGruntTheme struct {
	Area   string   `json:"area"`
	Name   string   `json:"name"`
	Locale string   `json:"locale"`
	DSL    string   `json:"dsl"`
	Files  []string `json:"files"`
}

// PrepareFrontendRuntime prepares frontend runtime mount points before the
// frontend services start and deploys Luma theme sources. The node_modules
// directories must exist on the host first; otherwise Docker creates them
// root-owned when it mounts the named volumes through the project bind mount.
func PrepareFrontendRuntime(ctx context.Context, root string, config engine.Config, composePath string) error {
	runtime, err := DiscoverFrontendSyncRuntime(root, frontendSyncOptions(config))
	if err != nil {
		return err
	}
	if runtime.Mode != FrontendSyncModeLuma {
		ensureFrontendNodeModulesMountPoint(filepath.Join(root, filepath.FromSlash(runtime.BrowserSync.TailwindDir), "node_modules"))
		for _, theme := range runtime.Themes {
			ensureFrontendNodeModulesMountPoint(filepath.Join(root, filepath.FromSlash(theme.TailwindDir), "node_modules"))
		}
		return nil
	}
	ensureFrontendNodeModulesMountPoint(filepath.Join(root, "node_modules"))

	output, err := frontendPrepareRunCompose(ctx, root, config, composePath)
	if err != nil {
		return fmt.Errorf("read Luma theme config: %w", err)
	}
	var themes map[string]lumaGruntTheme
	if err := json.Unmarshal([]byte(output), &themes); err != nil {
		return fmt.Errorf("read Luma theme config: %w", err)
	}

	keys := make([]string, 0, len(themes))
	for key := range themes {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	containerName := fmt.Sprintf("%s%s", config.ProjectName, conventions.PHPSuffix)
	for _, key := range keys {
		theme := themes[key]
		if strings.TrimSpace(theme.Name) == "" {
			return fmt.Errorf("luma theme %q has no name in the Grunt theme config", key)
		}
		if !strings.EqualFold(strings.TrimSpace(theme.DSL), "less") {
			continue
		}
		args := append([]string{"dev:source-theme:deploy"}, theme.Files...)
		args = append(args, "--type=less", "--locale="+theme.Locale, "--area="+theme.Area, "--theme="+theme.Name)
		execArgs := magentoDockerExecArgs(containerName, config, append([]string{BinMagento}, args...)...)
		if err := frontendPrepareDockerExec(ctx, execArgs); err != nil {
			return fmt.Errorf("deploy Luma theme %q sources: %w", key, err)
		}
	}
	return nil
}

func ensureFrontendNodeModulesMountPoint(path string) {
	if err := os.MkdirAll(path, 0o755); err != nil {
		warnFrontendMountPointNotWritable(path, err)
		return
	}
	probe, err := os.CreateTemp(path, ".govard-write-probe-*")
	if err != nil {
		warnFrontendMountPointNotWritable(path, err)
		return
	}
	probeName := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probeName)
}

func warnFrontendMountPointNotWritable(path string, err error) {
	pterm.Warning.Printf(
		"Frontend mount point %s is not writable by the host user (%v); Docker may create files there as root. Fix it with: sudo chown -R $(id -u):$(id -g) %s\n",
		path, err, path,
	)
}

func defaultFrontendPrepareRunCompose(ctx context.Context, root string, config engine.Config, composePath string) (string, error) {
	var stdout bytes.Buffer
	err := engine.RunCompose(ctx, engine.ComposeOptions{
		ProjectDir:  root,
		ProjectName: strings.TrimSpace(config.ProjectName) + "-frontend",
		ComposeFile: composePath,
		Args:        []string{"run", "--rm", "--no-deps", "-T", "sync", "node", "-e", lumaThemesScript},
		Stdout:      &stdout,
		Stderr:      os.Stderr,
	})
	if err != nil {
		return "", err
	}
	return stdout.String(), nil
}

func defaultFrontendPrepareDockerExec(ctx context.Context, args []string) error {
	output, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}
