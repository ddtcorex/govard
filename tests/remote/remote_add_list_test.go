package remotetests

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"govard/internal/cmd"
	"govard/internal/deploy"
	"govard/internal/engine"
	"govard/internal/testutil"
)

func TestRemoteAddReAddPreservesFieldsWithoutFlags(t *testing.T) {
	env := testutil.NewRemoteAddEnv(t, testutil.RemoteAddExistingYAML)
	if err := env.Add("r1", "--host", "second.example"); err != nil {
		t.Fatalf("remote add: %v", err)
	}
	got := env.Remote("r1")

	if got.Host != "second.example" {
		t.Errorf("host = %q, want the value just passed", got.Host)
	}

	// Flags that exist but were not passed keep their previous value.
	if got.User != "deploy" || got.Port != 2222 || got.Path != "/var/www/app" {
		t.Errorf("unspecified flags were reset: user=%q port=%d path=%q", got.User, got.Port, got.Path)
	}

	// Fields with no flag at all can only survive by merging.
	if got.URL != "https://r1.example" {
		t.Errorf("url = %q, want it preserved", got.URL)
	}
	if got.DBName != "shopdb" || got.DBUser != "shopuser" || got.DBPass != "secret" {
		t.Errorf("db credentials were dropped: name=%q user=%q pass=%q", got.DBName, got.DBUser, got.DBPass)
	}
	if got.Paths.Media != "pub/media" {
		t.Errorf("paths.media = %q, want it preserved", got.Paths.Media)
	}
	if got.Deploy == nil || got.Deploy.Branch != "release" || got.Deploy.Repository != "git@example.com:shop.git" {
		t.Errorf("deploy block was dropped: %+v", got.Deploy)
	}
	if got.Protected == nil || !*got.Protected {
		t.Errorf("protected was dropped: %+v", got.Protected)
	}
	if got.Capabilities == nil || got.Capabilities.DB == nil || *got.Capabilities.DB {
		t.Errorf("capabilities.db:false was dropped: %+v", got.Capabilities)
	}
}

func TestRemoteAddCanStillClearProtectionAndCapabilities(t *testing.T) {
	env := testutil.NewRemoteAddEnv(t, testutil.RemoteAddExistingYAML)
	if err := env.Add("r1", "--protected=false", "--capabilities", "none"); err != nil {
		t.Fatalf("remote add: %v", err)
	}
	got := env.Remote("r1")

	if got.Protected != nil && *got.Protected {
		t.Errorf("--protected=false must clear protection, got %+v", got.Protected)
	}
	if got.Capabilities != nil && got.Capabilities.DB != nil {
		t.Errorf("--capabilities none must reset the restriction, got %+v", got.Capabilities)
	}
}

func TestRemoteAddReplaceDropsUnspecifiedFields(t *testing.T) {
	env := testutil.NewRemoteAddEnv(t, testutil.RemoteAddExistingYAML)
	if err := env.Add("r1", "--host", "second.example", "--user", "deploy", "--path", "/var/www/app", "--replace"); err != nil {
		t.Fatalf("remote add --replace: %v", err)
	}
	got := env.Remote("r1")

	if got.Host != "second.example" {
		t.Errorf("host = %q, want the value passed", got.Host)
	}
	if got.DBPass != "" || got.URL != "" || got.Deploy != nil {
		t.Errorf("--replace must not merge: db_pass=%q url=%q deploy=%+v", got.DBPass, got.URL, got.Deploy)
	}
	if got.Protected != nil {
		t.Errorf("--replace must not carry protection over, got %+v", got.Protected)
	}
}

func TestRemoteAddNewRemoteTakesFlagDefaults(t *testing.T) {
	env := testutil.NewRemoteAddEnv(t, testutil.RemoteAddFreshYAML)
	if err := env.Add("fresh", "--host", "h.example", "--user", "u", "--path", "/tmp"); err != nil {
		t.Fatalf("remote add: %v", err)
	}
	got := env.Remote("fresh")

	if got.Host != "h.example" || got.User != "u" || got.Path != "/tmp" {
		t.Errorf("new remote = %+v, want the passed values", got)
	}
	if got.Port != 22 {
		t.Errorf("port = %d, want the flag default 22", got.Port)
	}
	if got.Protected != nil {
		t.Errorf("a new remote must stay unprotected when --protected is omitted, got %+v", got.Protected)
	}
}

// The key path was invisible: with the default keychain method it lives only in
// the auth store, `.govard.yml` records nothing, and `remote list` showed
// neither the method nor the key — so "did --key-path take effect?" had no
// answer from the CLI. The source label comes from ResolveSSHKeyPath, which
// already reports whether the value came from config, the store, the
// environment or a default probe.
func TestRemoteListShowsAuthMethodAndResolvedKey(t *testing.T) {
	env := testutil.NewRemoteAddEnv(t, testutil.RemoteAddFreshYAML)

	keyPath := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(keyPath, []byte("PRIVATE KEY"), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	if err := env.Add("kf", "--host", "h.example", "--user", "u", "--path", "/tmp",
		"--auth-method", "keyfile", "--key-path", keyPath); err != nil {
		t.Fatalf("remote add: %v", err)
	}

	out, err := env.List()
	if err != nil {
		t.Fatalf("remote list: %v", err)
	}
	for _, want := range []string{"AUTH", "KEY", "keyfile", keyPath + " [config]"} {
		if !strings.Contains(out, want) {
			t.Errorf("remote list output is missing %q:\n%s", want, out)
		}
	}
}

func TestRemoteListShowsKeychainKeyFromTheAuthStore(t *testing.T) {
	env := testutil.NewRemoteAddEnv(t, testutil.RemoteAddFreshYAML)

	keyPath := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(keyPath, []byte("PRIVATE KEY"), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	if err := env.Add("kc", "--host", "h.example", "--user", "u", "--path", "/tmp",
		"--key-path", keyPath); err != nil {
		t.Fatalf("remote add: %v", err)
	}

	out, err := env.List()
	if err != nil {
		t.Fatalf("remote list: %v", err)
	}
	// The store entry is the only record of this key, so the row must name both
	// the path and where it came from.
	for _, want := range []string{"keychain", keyPath + " [store:keychain]"} {
		if !strings.Contains(out, want) {
			t.Errorf("remote list output is missing %q:\n%s", want, out)
		}
	}
}

// A key path that cannot be an ssh identity used to be stored as a success; the
// only symptom was an ssh "Identity file ... not accessible" warning buried in
// an error govard classifies as a network failure.
func TestRemoteAddRefusesAKeyPathThatDoesNotExist(t *testing.T) {
	env := testutil.NewRemoteAddEnv(t, testutil.RemoteAddFreshYAML)
	missing := filepath.Join(t.TempDir(), "nope")

	err := env.Add("bad", "--host", "h.example", "--user", "u", "--path", "/tmp", "--key-path", missing)
	if err == nil {
		t.Fatal("a key path that does not exist must be refused")
	}
	if !strings.Contains(err.Error(), "--force") {
		t.Errorf("the refusal should name the escape hatch: %v", err)
	}
	if _, saved := env.Remotes()["bad"]; saved {
		t.Error("a refused key path must not save the remote")
	}
}

func TestRemoteAddForceStoresAKeyPathAnyway(t *testing.T) {
	env := testutil.NewRemoteAddEnv(t, testutil.RemoteAddFreshYAML)
	missing := filepath.Join(t.TempDir(), "nope")

	if err := env.Add("bad", "--host", "h.example", "--user", "u", "--path", "/tmp", "--key-path", missing, "--force"); err != nil {
		t.Fatalf("--force must store the path anyway: %v", err)
	}
	if got := env.AuthStore()["remote.bad.key_path"]; got != missing {
		t.Errorf("auth store holds %q, want %q", got, missing)
	}
}

func TestRemoteAddRefusesAPublicKeyAndNamesThePrivateOne(t *testing.T) {
	dir := t.TempDir()
	private := filepath.Join(dir, "id_ed25519")
	public := private + ".pub"
	if err := os.WriteFile(private, []byte("PRIVATE KEY"), 0o600); err != nil {
		t.Fatalf("write private key: %v", err)
	}
	if err := os.WriteFile(public, []byte("ssh-ed25519 AAAA"), 0o644); err != nil {
		t.Fatalf("write public key: %v", err)
	}

	env := testutil.NewRemoteAddEnv(t, testutil.RemoteAddFreshYAML)
	err := env.Add("bad", "--host", "h.example", "--user", "u", "--path", "/tmp", "--key-path", public)
	if err == nil {
		t.Fatal("a public key must be refused")
	}
	if !strings.Contains(err.Error(), private) {
		t.Errorf("the refusal should name the private key %s: %v", private, err)
	}
}

// Both storage destinations must hold the same absolute path: the keychain
// branch normalised the value while the keyfile branch wrote the literal tilde.
func TestRemoteAddNormalisesTheKeyPathForBothAuthMethods(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	key := filepath.Join(home, ".ssh", "id_ed25519")
	if err := os.WriteFile(key, []byte("PRIVATE KEY"), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	t.Setenv("HOME", home)

	env := testutil.NewRemoteAddEnv(t, testutil.RemoteAddFreshYAML)

	if err := env.Add("kf", "--host", "h.example", "--user", "u", "--path", "/tmp",
		"--auth-method", "keyfile", "--key-path", "~/.ssh/id_ed25519"); err != nil {
		t.Fatalf("keyfile add: %v", err)
	}
	if got := env.Remote("kf").Auth.KeyPath; got != key {
		t.Errorf("keyfile stored %q in the config, want the absolute %q", got, key)
	}

	if err := env.Add("kc", "--host", "h.example", "--user", "u", "--path", "/tmp",
		"--key-path", "~/.ssh/id_ed25519"); err != nil {
		t.Fatalf("keychain add: %v", err)
	}
	if got := env.AuthStore()["remote.kc.key_path"]; got != key {
		t.Errorf("keychain stored %q in the auth store, want the absolute %q", got, key)
	}
}

// Re-adding a keyfile remote without repeating --auth-method used to compare the
// flag's default (keychain) against nothing and push the rotated key into the
// auth store, blanking the config value — a silent migration of where the key
// lives, invisible in `.govard.yml`.
func TestRemoteAddKeyDestinationFollowsTheStoredAuthMethod(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "id_ed25519")
	rotated := filepath.Join(dir, "id_ed25519_rotated")
	for _, path := range []string{first, rotated} {
		if err := os.WriteFile(path, []byte("PRIVATE KEY"), 0o600); err != nil {
			t.Fatalf("write key: %v", err)
		}
	}

	env := testutil.NewRemoteAddEnv(t, testutil.RemoteAddFreshYAML)
	if err := env.Add("kf", "--host", "h.example", "--user", "u", "--path", "/tmp",
		"--auth-method", "keyfile", "--key-path", first); err != nil {
		t.Fatalf("first add: %v", err)
	}

	// Rotate the key without naming --auth-method again.
	if err := env.Add("kf", "--key-path", rotated); err != nil {
		t.Fatalf("re-add: %v", err)
	}

	if got := env.Remote("kf").Auth.KeyPath; got != rotated {
		t.Errorf("auth.key_path = %q, want the rotated key %q kept in the config", got, rotated)
	}
	if got := env.Remote("kf").Auth.Method; got != "keyfile" {
		t.Errorf("auth.method = %q, want the stored method preserved", got)
	}
	if got := env.AuthStore()["remote.kf.key_path"]; got != "" {
		t.Errorf("the re-add moved the key into the auth store: %q", got)
	}
}

// The sandbox is a real ssh target with a real identity — `sandbox up`
// provisions a keyfile — so its row names that identity instead of "-".
func TestRemoteListShowsTheSandboxIdentity(t *testing.T) {
	env := testutil.NewRemoteAddEnv(t, testutil.RemoteAddFreshYAML)

	sandboxCfg := engine.RemoteConfig{
		Host:    "127.0.0.1",
		Port:    32998,
		User:    "deployer",
		Sandbox: true,
		Auth:    engine.RemoteAuth{Method: "keyfile", KeyPath: ".govard/sandbox/id_ed25519"},
	}
	restore := cmd.StubSandboxResolverForTest(func(context.Context, string) (engine.RemoteConfig, deploy.SandboxLiveness, error) {
		return sandboxCfg, deploy.SandboxLivenessRunning, nil
	})
	t.Cleanup(restore)

	out, err := env.List()
	if err != nil {
		t.Fatalf("remote list: %v", err)
	}
	for _, want := range []string{"running", "keyfile", ".govard/sandbox/id_ed25519 [config]"} {
		if !strings.Contains(out, want) {
			t.Errorf("the sandbox row is missing %q:\n%s", want, out)
		}
	}
}
