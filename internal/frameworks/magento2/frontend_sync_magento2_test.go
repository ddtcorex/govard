package magento2_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"govard/internal/engine"
	"govard/internal/frameworks"
	"govard/internal/frameworks/magento2"

	"gopkg.in/yaml.v3"
	"govard/internal/testutil"
)

type frontendSyncCommand struct {
	Args []string
	Raw  string
}

func (c *frontendSyncCommand) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.SequenceNode {
		if err := value.Decode(&c.Args); err != nil {
			return err
		}
		c.Raw = strings.Join(c.Args, " ")
		return nil
	}
	var raw string
	if err := value.Decode(&raw); err != nil {
		return err
	}
	c.Raw = raw
	return nil
}

func (c frontendSyncCommand) String() string { return c.Raw }

func (c frontendSyncCommand) Contains(want string) bool { return strings.Contains(c.Raw, want) }

type frontendSyncComposeService struct {
	Image       string                `yaml:"image"`
	User        string                `yaml:"user"`
	WorkingDir  string                `yaml:"working_dir"`
	Command     frontendSyncCommand   `yaml:"command"`
	Volumes     []string              `yaml:"volumes"`
	Networks    []string              `yaml:"networks"`
	Environment interface{}           `yaml:"environment"`
	DependsOn   frontendSyncDependsOn `yaml:"depends_on"`
	Ports       []string              `yaml:"ports"`
	Healthcheck struct {
		Test []string `yaml:"test"`
	} `yaml:"healthcheck"`
}

type frontendSyncDependsOnCondition struct {
	Condition string `yaml:"condition"`
}

type frontendSyncDependsOn map[string]frontendSyncDependsOnCondition

func (d *frontendSyncDependsOn) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.SequenceNode {
		var names []string
		if err := value.Decode(&names); err != nil {
			return err
		}
		result := frontendSyncDependsOn{}
		for _, name := range names {
			result[name] = frontendSyncDependsOnCondition{}
		}
		*d = result
		return nil
	}
	var mapped map[string]frontendSyncDependsOnCondition
	if err := value.Decode(&mapped); err != nil {
		return err
	}
	*d = mapped
	return nil
}

type frontendSyncCompose struct {
	Services map[string]frontendSyncComposeService `yaml:"services"`
	Volumes  map[string]interface{}                `yaml:"volumes"`
	Networks map[string]struct {
		External bool   `yaml:"external"`
		Name     string `yaml:"name"`
	} `yaml:"networks"`
}

func TestEnvironmentRenderOmitsFrontendServices(t *testing.T) {
	root := t.TempDir()
	testutil.SetTestGovardHome(t, t.TempDir())
	testutil.WriteFrontendSyncTheme(t, root, "Vendor", "Theme", "theme-lock")

	config := frontendSyncRenderConfig()
	if err := engine.RenderBlueprint(root, config); err != nil {
		t.Fatalf("render application blueprint: %v", err)
	}

	compose := readFrontendSyncCompose(t, engine.ComposeFilePath(root, config.ProjectName))
	for name := range compose.Services {
		if name == "sync" || strings.HasPrefix(name, "watch-") {
			t.Fatalf("application compose must omit frontend service %q", name)
		}
	}
	for name := range compose.Volumes {
		if strings.HasPrefix(name, "frontend-sync-") {
			t.Fatalf("application compose must omit frontend volume %q", name)
		}
	}
}

func TestFrontendRenderCreatesHyvaBrowserSyncAndWatchers(t *testing.T) {
	root := t.TempDir()
	testutil.SetTestGovardHome(t, t.TempDir())
	testutil.WriteFrontendSyncTheme(t, root, "Vendor", "Theme", "theme-lock")
	testutil.WriteFrontendSyncThemeWithoutBrowserSync(t, root, "Vendor", "Additional", "additional-lock")

	config := frontendSyncRenderConfig()
	config.Stack.NodeVersion = "22"
	runtime, composePath, err := magento2.RenderFrontendBlueprint(root, config)
	if err != nil {
		t.Fatalf("render Hyva frontend blueprint: %v", err)
	}
	if runtime.Mode != magento2.FrontendSyncModeHyva {
		t.Fatalf("runtime mode = %q, want Hyva", runtime.Mode)
	}
	if composePath != engine.FrontendComposeFilePath(root, config.ProjectName, config.Profile) {
		t.Fatalf("frontend compose path = %q", composePath)
	}

	compose := readFrontendSyncCompose(t, composePath)
	browserSync, ok := compose.Services["sync"]
	if !ok {
		t.Fatalf("frontend compose must contain BrowserSync, got %v", sortedFrontendSyncMapKeys(compose.Services))
	}
	if browserSync.Image != "node:22-alpine" || !browserSync.Command.Contains("npm ci") || !browserSync.Command.Contains("exec npm run browser-sync") {
		t.Fatalf("unexpected BrowserSync service: %#v", browserSync)
	}
	if !slices.Contains(browserSync.Networks, "govard-net") || !slices.Contains(browserSync.Networks, "govard-proxy") {
		t.Fatalf("BrowserSync networks = %#v", browserSync.Networks)
	}
	if len(browserSync.DependsOn) != 0 {
		t.Fatalf("standalone BrowserSync must not declare application dependencies: %#v", browserSync.DependsOn)
	}
	for name, wantNetworkName := range map[string]string{"govard-net": "synthetic-store_govard-net", "govard-proxy": "govard-proxy"} {
		network, ok := compose.Networks[name]
		if !ok || !network.External || network.Name != wantNetworkName {
			t.Fatalf("frontend compose network %q = %#v, want external network named %q", name, network, wantNetworkName)
		}
	}
	for _, watcher := range []string{"watch-vendor-additional", "watch-vendor-theme"} {
		service, ok := compose.Services[watcher]
		if !ok {
			t.Fatalf("frontend compose must contain watcher %q, got %v", watcher, sortedFrontendSyncMapKeys(compose.Services))
		}
		if !service.Command.Contains("npm ci") || !service.Command.Contains("exec env NODE_NO_TTY=1 npm run watch") {
			t.Fatalf("unexpected watcher command %q", service.Command)
		}
	}

	injector, ok := compose.Services["inject"]
	if !ok {
		t.Fatalf("frontend compose must contain the BrowserSync HTML injector, got %v", sortedFrontendSyncMapKeys(compose.Services))
	}
	if injector.Image != "node:22-alpine" || !injector.Command.Contains("frontend-inject.mjs") {
		t.Fatalf("unexpected Hyva injector service: %#v", injector)
	}
	if got := frontendSyncEnvironmentValue(t, injector.Environment, "GOVARD_FRONTEND_INJECT_UPSTREAM"); got != "http://synthetic-store-web-1" {
		t.Fatalf("injector upstream = %q", got)
	}
	if got := frontendSyncEnvironmentValue(t, injector.Environment, "GOVARD_FRONTEND_INJECT_SCRIPT_HTML"); got != `<script src="/browser-sync/browser-sync-client.js"></script>` {
		t.Fatalf("injector script = %q", got)
	}
	if !slices.Contains(injector.Networks, "govard-net") || !slices.Contains(injector.Networks, "govard-proxy") {
		t.Fatalf("injector networks = %#v", injector.Networks)
	}
	if got, want := injector.Healthcheck.Test, []string{"CMD-SHELL", "wget --quiet --spider http://127.0.0.1:3000/__govard_frontend_health"}; !slices.Equal(got, want) {
		t.Fatalf("injector healthcheck = %#v, want %#v", got, want)
	}
}

func TestFrontendRenderCreatesLumaProjectOwnedWatcher(t *testing.T) {
	root := t.TempDir()
	testutil.SetTestGovardHome(t, t.TempDir())
	testutil.WriteFrontendSyncLumaRoot(t, root)

	config := frontendSyncRenderConfig()
	config.Stack.NodeVersion = "22"
	runtime, composePath, err := magento2.RenderFrontendBlueprint(root, config)
	if err != nil {
		t.Fatalf("render Luma frontend blueprint: %v", err)
	}
	if runtime.Mode != magento2.FrontendSyncModeLuma {
		t.Fatalf("runtime mode = %q, want Luma", runtime.Mode)
	}

	compose := readFrontendSyncCompose(t, composePath)
	luma, ok := compose.Services["sync"]
	if !ok {
		t.Fatalf("frontend compose must contain Luma watcher, got %v", sortedFrontendSyncMapKeys(compose.Services))
	}
	if luma.Image != "node:22-alpine" || luma.WorkingDir != "/var/www/html" {
		t.Fatalf("unexpected Luma service: %#v", luma)
	}
	if !luma.Command.Contains("npm ci") || !luma.Command.Contains("exec npx grunt watch") {
		t.Fatalf("Luma service must use project-owned npm and Grunt: %q", luma.Command.Raw)
	}
	if !slices.Contains(luma.Volumes, "frontend-sync-luma-node-modules-e25b3e26894b0261fafd86d044f10b48e92e8cd8670493effd8207ff149019e5:/var/www/html/node_modules") {
		t.Fatalf("Luma service must mount its private node_modules volume: %#v", luma.Volumes)
	}
	for name, wantNetworkName := range map[string]string{"govard-net": "synthetic-store_govard-net", "govard-proxy": "govard-proxy"} {
		network, ok := compose.Networks[name]
		if !ok || !network.External || network.Name != wantNetworkName {
			t.Fatalf("frontend compose network %q = %#v, want external network named %q", name, network, wantNetworkName)
		}
	}
	if got, want := luma.Healthcheck.Test, []string{"CMD-SHELL", "wget --quiet --spider http://127.0.0.1:35729"}; !slices.Equal(got, want) {
		t.Fatalf("Luma healthcheck = %#v, want %#v", got, want)
	}

	injector, ok := compose.Services["inject"]
	if !ok {
		t.Fatalf("frontend compose must contain the Luma HTML injector, got %v", sortedFrontendSyncMapKeys(compose.Services))
	}
	if injector.Image != "node:22-alpine" || !injector.Command.Contains("frontend-inject.mjs") {
		t.Fatalf("unexpected Luma injector service: %#v", injector)
	}
	if got := frontendSyncEnvironmentValue(t, injector.Environment, "GOVARD_FRONTEND_INJECT_UPSTREAM"); got != "http://synthetic-store-web-1" {
		t.Fatalf("injector upstream = %q", got)
	}
	if got := frontendSyncEnvironmentValue(t, injector.Environment, "GOVARD_FRONTEND_INJECT_SCRIPT_HTML"); got != `<script src="/livereload/livereload.js?snipver=1&port=443&path=livereload/livereload"></script>` {
		t.Fatalf("injector script = %q", got)
	}
	if !slices.Contains(injector.Networks, "govard-net") || !slices.Contains(injector.Networks, "govard-proxy") {
		t.Fatalf("injector networks = %#v", injector.Networks)
	}
	if got, want := injector.Healthcheck.Test, []string{"CMD-SHELL", "wget --quiet --spider http://127.0.0.1:3000/__govard_frontend_health"}; !slices.Equal(got, want) {
		t.Fatalf("injector healthcheck = %#v, want %#v", got, want)
	}
}

func TestFrontendRenderHyvaRunsWatchersAsHostUser(t *testing.T) {
	root := t.TempDir()
	testutil.SetTestGovardHome(t, t.TempDir())
	testutil.WriteFrontendSyncTheme(t, root, "Vendor", "Theme", "theme-lock")
	testutil.WriteFrontendSyncThemeWithoutBrowserSync(t, root, "Vendor", "Additional", "additional-lock")

	config := frontendSyncRenderConfig()
	config.Stack.UserID = 1000
	config.Stack.GroupID = 1000
	_, composePath, err := magento2.RenderFrontendBlueprint(root, config)
	if err != nil {
		t.Fatalf("render Hyva frontend blueprint: %v", err)
	}

	compose := readFrontendSyncCompose(t, composePath)
	for _, name := range []string{"sync", "watch-vendor-theme", "watch-vendor-additional"} {
		service, ok := compose.Services[name]
		if !ok {
			t.Fatalf("missing service %q", name)
		}
		if service.User != "1000:1000" {
			t.Fatalf("%s user = %q, want 1000:1000", name, service.User)
		}
		if got := frontendSyncEnvironmentValue(t, service.Environment, "HOME"); got != "/tmp" {
			t.Fatalf("%s HOME = %q, want /tmp", name, got)
		}
		if got := service.DependsOn["volume-init"].Condition; got != "service_completed_successfully" {
			t.Fatalf("%s volume-init condition = %q", name, got)
		}
	}
}

func TestFrontendRenderHyvaVolumeInitChownsVolumesAndCSSOutput(t *testing.T) {
	root := t.TempDir()
	testutil.SetTestGovardHome(t, t.TempDir())
	testutil.WriteFrontendSyncTheme(t, root, "Vendor", "Theme", "theme-lock")
	testutil.WriteFrontendSyncThemeWithoutBrowserSync(t, root, "Vendor", "Additional", "additional-lock")

	config := frontendSyncRenderConfig()
	config.Stack.UserID = 1000
	config.Stack.GroupID = 1000
	config.Stack.NodeVersion = "24"
	_, composePath, err := magento2.RenderFrontendBlueprint(root, config)
	if err != nil {
		t.Fatalf("render Hyva frontend blueprint: %v", err)
	}

	compose := readFrontendSyncCompose(t, composePath)
	init, ok := compose.Services["volume-init"]
	if !ok {
		t.Fatalf("missing volume-init service, got %v", sortedFrontendSyncMapKeys(compose.Services))
	}
	if init.Image != "node:24-alpine" {
		t.Fatalf("volume-init image = %q, want node:24-alpine", init.Image)
	}
	if init.User != "0:0" {
		t.Fatalf("volume-init user = %q, want 0:0", init.User)
	}
	volumeInitSources := map[string]bool{}
	volumeInitTargets := map[string]bool{}
	for _, mount := range init.Volumes {
		parts := strings.SplitN(mount, ":", 2)
		if len(parts) != 2 || parts[0] == "." {
			continue
		}
		if volumeInitTargets[parts[1]] {
			t.Fatalf("volume-init mounts two volumes at the same destination %q: %#v", parts[1], init.Volumes)
		}
		volumeInitTargets[parts[1]] = true
		volumeInitSources[parts[0]] = true
	}
	expectedSources := map[string]bool{}
	for _, serviceName := range []string{"sync", "watch-vendor-theme", "watch-vendor-additional"} {
		for _, mount := range compose.Services[serviceName].Volumes {
			parts := strings.SplitN(mount, ":", 2)
			if len(parts) == 2 && strings.HasSuffix(parts[1], "/node_modules") {
				expectedSources[parts[0]] = true
			}
		}
	}
	for source := range expectedSources {
		if !volumeInitSources[source] {
			t.Fatalf("volume-init does not mount and chown node_modules volume %q: %#v", source, init.Volumes)
		}
	}
	for target := range volumeInitTargets {
		if !init.Command.Contains(target) {
			t.Fatalf("volume-init command = %q, want chown for volume mount %s", init.Command, target)
		}
	}
	for _, path := range []string{
		"/var/www/html/app/design/frontend/Vendor/Theme/web/css",
		"/var/www/html/app/design/frontend/Vendor/Additional/web/css",
	} {
		if !init.Command.Contains("chown -R 1000:1000") || !init.Command.Contains(path) {
			t.Fatalf("volume-init command = %q, want chown -R 1000:1000 for %s", init.Command, path)
		}
	}
}

func TestFrontendVolumeInitQuotesThemePathsAgainstShellInjection(t *testing.T) {
	root := t.TempDir()
	testutil.SetTestGovardHome(t, t.TempDir())
	testutil.WriteFrontendSyncThemeAt(t, root, "app/design/frontend/Vendor/theme-$(touch pwn)", "theme-lock")

	config := frontendSyncRenderConfig()
	config.Stack.UserID = 1000
	config.Stack.GroupID = 1000
	_, composePath, err := magento2.RenderFrontendBlueprint(root, config)
	if err != nil {
		t.Fatalf("render Hyva frontend blueprint: %v", err)
	}
	compose := readFrontendSyncCompose(t, composePath)
	command := compose.Services["volume-init"].Command
	workdir := t.TempDir()
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "chown"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write chown stub: %v", err)
	}
	var cmd *exec.Cmd
	if len(command.Args) > 0 {
		args := make([]string, len(command.Args))
		for i, arg := range command.Args {
			args[i] = strings.ReplaceAll(arg, "$$", "$")
		}
		cmd = exec.Command(args[0], args[1:]...)
	} else {
		cmd = exec.Command("sh", "-c", command.Raw)
	}
	cmd.Dir = workdir
	cmd.Env = append(os.Environ(), "PATH="+binDir+":"+os.Getenv("PATH"))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("run volume-init command %q: %v: %s", command.Raw, err, output)
	}
	if _, err := os.Stat(filepath.Join(workdir, "pwn")); err == nil {
		t.Fatalf("volume-init command executed a command substitution from the theme path: %s", command.Raw)
	}
}

func TestFrontendRenderLumaRunsSyncAsHostUser(t *testing.T) {
	root := t.TempDir()
	testutil.SetTestGovardHome(t, t.TempDir())
	testutil.WriteFrontendSyncLumaRoot(t, root)

	config := frontendSyncRenderConfig()
	config.Stack.UserID = 1000
	config.Stack.GroupID = 1000
	_, composePath, err := magento2.RenderFrontendBlueprint(root, config)
	if err != nil {
		t.Fatalf("render Luma frontend blueprint: %v", err)
	}

	compose := readFrontendSyncCompose(t, composePath)
	sync, ok := compose.Services["sync"]
	if !ok {
		t.Fatalf("missing Luma sync service, got %v", sortedFrontendSyncMapKeys(compose.Services))
	}
	if sync.User != "1000:1000" {
		t.Fatalf("sync user = %q, want 1000:1000", sync.User)
	}
	if got := frontendSyncEnvironmentValue(t, sync.Environment, "HOME"); got != "/tmp" {
		t.Fatalf("sync HOME = %q, want /tmp", got)
	}
	if got := sync.DependsOn["volume-init"].Condition; got != "service_completed_successfully" {
		t.Fatalf("sync volume-init condition = %q", got)
	}
	init, ok := compose.Services["volume-init"]
	if !ok {
		t.Fatalf("missing volume-init service, got %v", sortedFrontendSyncMapKeys(compose.Services))
	}
	if !init.Command.Contains("chown -R 1000:1000") || !init.Command.Contains("/var/www/html/node_modules") {
		t.Fatalf("volume-init command = %q, want chown of the node_modules volume", init.Command)
	}
}

func TestFrontendRenderWithoutUserIDKeepsRootRuntime(t *testing.T) {
	root := t.TempDir()
	testutil.SetTestGovardHome(t, t.TempDir())
	testutil.WriteFrontendSyncTheme(t, root, "Vendor", "Theme", "theme-lock")

	config := frontendSyncRenderConfig()
	_, composePath, err := magento2.RenderFrontendBlueprint(root, config)
	if err != nil {
		t.Fatalf("render Hyva frontend blueprint: %v", err)
	}

	compose := readFrontendSyncCompose(t, composePath)
	if _, ok := compose.Services["volume-init"]; ok {
		t.Fatal("volume-init must be omitted when no host user is configured")
	}
	for _, name := range []string{"sync", "watch-vendor-theme", "inject"} {
		service, ok := compose.Services[name]
		if !ok {
			t.Fatalf("missing service %q", name)
		}
		if service.User != "" {
			t.Fatalf("%s user = %q, want no user key", name, service.User)
		}
		if len(service.DependsOn) != 0 {
			t.Fatalf("%s depends_on = %#v, want none", name, service.DependsOn)
		}
	}
}

func TestFrontendProviderServicesExcludeVolumeInit(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFrontendSyncTheme(t, root, "Vendor", "Theme", "theme-lock")
	discover, ok := frameworks.FrontendSyncDiscoverer("magento2")
	if !ok {
		t.Fatal("Magento 2 must register a frontend sync discoverer")
	}
	runtime, err := discover(root, engine.Config{})
	if err != nil {
		t.Fatalf("discover Hyva runtime: %v", err)
	}
	for _, service := range runtime.Services {
		if service == "volume-init" {
			t.Fatalf("provider services must exclude volume-init: %v", runtime.Services)
		}
	}

	lumaRoot := t.TempDir()
	testutil.WriteFrontendSyncLumaRoot(t, lumaRoot)
	lumaRuntime, err := discover(lumaRoot, engine.Config{})
	if err != nil {
		t.Fatalf("discover Luma runtime: %v", err)
	}
	for _, service := range lumaRuntime.Services {
		if service == "volume-init" {
			t.Fatalf("provider services must exclude volume-init: %v", lumaRuntime.Services)
		}
	}
}

func frontendSyncEnvironmentValue(t *testing.T, environment interface{}, key string) string {
	t.Helper()
	switch values := environment.(type) {
	case map[string]interface{}:
		value, _ := values[key].(string)
		return value
	case map[string]string:
		return values[key]
	default:
		t.Fatalf("environment = %#v, want map form", environment)
		return ""
	}
}

func readFrontendSyncCompose(t *testing.T, composePath string) frontendSyncCompose {
	t.Helper()
	content, err := os.ReadFile(composePath)
	if err != nil {
		t.Fatalf("read rendered compose: %v", err)
	}
	var compose frontendSyncCompose
	if err := yaml.Unmarshal(content, &compose); err != nil {
		t.Fatalf("parse rendered compose: %v", err)
	}
	return compose
}

func sortedFrontendSyncMapKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func frontendSyncRenderConfig() engine.Config {
	return engine.Config{
		ProjectName: "synthetic-store",
		Framework:   "magento2",
		Domain:      "synthetic-store.test",
		Stack: engine.Stack{
			Features: engine.Features{FrontendSync: true},
			Services: engine.Services{WebServer: "nginx", Search: "none", Cache: "none", Queue: "none"},
		},
	}
}

func TestFrontendRenderLumaCompilesLessBeforeWatch(t *testing.T) {
	root := t.TempDir()
	testutil.SetTestGovardHome(t, t.TempDir())
	testutil.WriteFrontendSyncLumaRoot(t, root)

	_, composePath, err := magento2.RenderFrontendBlueprint(root, frontendSyncRenderConfig())
	if err != nil {
		t.Fatalf("render Luma frontend blueprint: %v", err)
	}
	compose := readFrontendSyncCompose(t, composePath)
	command := compose.Services["sync"].Command.String()
	less := strings.Index(command, "npx grunt less")
	watch := strings.Index(command, "exec npx grunt watch")
	if less < 0 || watch < 0 || less > watch {
		t.Fatalf("sync command = %q, want npx grunt less before exec npx grunt watch", command)
	}
}
