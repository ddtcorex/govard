package testutil

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"govard/internal/cmd"
	"govard/internal/engine"

	"gopkg.in/yaml.v3"
)

// A remote that uses every field `remote add` has no flag for: url, the db
// credentials, paths.media and the whole nested deploy block are YAML-only, so
// a re-add that does not merge deletes them.
const RemoteAddExistingYAML = `project_name: mergecase
framework: magento2
domain: mergecase.test
remotes:
    r1:
        host: first.example
        user: deploy
        port: 2222
        path: /var/www/app
        url: https://r1.example
        db_name: shopdb
        db_user: shopuser
        db_pass: secret
        protected: true
        capabilities:
            db: false
        paths:
            media: pub/media
        deploy:
            branch: release
            repository: git@example.com:shop.git
`

const RemoteAddFreshYAML = `project_name: mergecase
framework: magento2
domain: mergecase.test
`

// RemoteAddEnv runs `remote add`/`remote list` against a temporary project
// config and auth store.
type RemoteAddEnv struct {
	t      testing.TB
	Config string
}

// NewRemoteAddEnv creates a temp project with configYAML and changes into it.
func NewRemoteAddEnv(t testing.TB, configYAML string) *RemoteAddEnv {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GOVARD_AUTH_STORE_PATH", filepath.Join(dir, "auth.json"))

	configPath := filepath.Join(dir, ".govard.yml")
	if err := os.WriteFile(configPath, []byte(configYAML), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	return &RemoteAddEnv{t: t, Config: configPath}
}

// Add runs one `remote add`, resetting the flags first: pflag never clears
// Changed, so in a single process a second invocation would look as if it had
// passed every flag the first one used. The flags are reset again on cleanup,
// because that state is package-global and would otherwise leak into the remote
// tests living in other files.
func (e *RemoteAddEnv) Add(args ...string) error {
	e.t.Helper()
	root := cmd.RootCommandForTest()
	addCmd, _, err := root.Find([]string{"remote", "add"})
	if err != nil {
		e.t.Fatalf("find remote add: %v", err)
	}
	ResetCommandFlags(addCmd)
	e.t.Cleanup(func() { ResetCommandFlags(addCmd) })

	root.SetArgs(append([]string{"remote", "add"}, args...))
	return root.Execute()
}

// List runs one `remote list` and returns its output.
func (e *RemoteAddEnv) List(args ...string) (string, error) {
	e.t.Helper()
	root := cmd.RootCommandForTest()
	listCmd, _, err := root.Find([]string{"remote", "list"})
	if err != nil {
		e.t.Fatalf("find remote list: %v", err)
	}
	ResetCommandFlags(listCmd)

	// cobra hands the buffer to OutOrStdout, so the table never touches fd 1;
	// the writers are cleared again because rootCmd is a package-level command.
	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetErr(io.Discard)
	e.t.Cleanup(func() {
		root.SetOut(nil)
		root.SetErr(nil)
	})

	root.SetArgs(append([]string{"remote", "list"}, args...))
	// Not `return buf.String(), root.Execute()`: Go evaluates the operands
	// left to right, so the buffer would be read before the command ran.
	runErr := root.Execute()
	return buf.String(), runErr
}

// Remote reads one named remote from the project config.
func (e *RemoteAddEnv) Remote(name string) engine.RemoteConfig {
	e.t.Helper()
	data, err := os.ReadFile(e.Config)
	if err != nil {
		e.t.Fatalf("read config: %v", err)
	}
	var doc struct {
		Remotes map[string]engine.RemoteConfig `yaml:"remotes"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		e.t.Fatalf("unmarshal config: %v", err)
	}
	remote, ok := doc.Remotes[name]
	if !ok {
		e.t.Fatalf("remote %q is not in the config:\n%s", name, data)
	}
	return remote
}

// Remotes reads all remotes from the project config.
func (e *RemoteAddEnv) Remotes() map[string]engine.RemoteConfig {
	e.t.Helper()
	data, err := os.ReadFile(e.Config)
	if err != nil {
		e.t.Fatalf("read config: %v", err)
	}
	var doc struct {
		Remotes map[string]engine.RemoteConfig `yaml:"remotes"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		e.t.Fatalf("unmarshal config: %v", err)
	}
	return doc.Remotes
}

// AuthStore reads the auth store file as a flat string map.
func (e *RemoteAddEnv) AuthStore() map[string]string {
	e.t.Helper()
	data, err := os.ReadFile(os.Getenv("GOVARD_AUTH_STORE_PATH"))
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}
		}
		e.t.Fatalf("read auth store: %v", err)
	}
	var entries map[string]string
	if err := json.Unmarshal(data, &entries); err != nil {
		e.t.Fatalf("parse auth store: %v", err)
	}
	return entries
}
