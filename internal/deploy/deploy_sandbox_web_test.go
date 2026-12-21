package deploy_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"govard/internal/deploy"
	"govard/internal/runtime"
	"govard/internal/testutil"
)

// A sandbox that cannot serve the release cannot rehearse the last step of a
// deploy: `deploy:verify` only checks a URL when the remote sets
// `deploy.verify.url`, and without a web server in the container that check had
// never run against anything but a stub. These tests state what the web tier is
// and that a sandbox turns the check on by itself.

func TestSandboxWebTierBelongsToTheProfilesWithPHP(t *testing.T) {
	t.Parallel()
	for _, profile := range []string{deploy.SandboxProfileBasic} {
		if deploy.SandboxServesWeb(profile) {
			t.Errorf("the %s profile has no interpreter, so it must not serve web", profile)
		}
	}
	for _, profile := range []string{deploy.SandboxProfilePHP, deploy.SandboxProfileFull} {
		if !deploy.SandboxServesWeb(profile) {
			t.Errorf("the %s profile ships PHP and must serve it", profile)
		}
	}
}

func TestSandboxWebDocumentRootFollowsTheProjectWebRoot(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"":      "/home/deployer/public_html",
		"/":     "/home/deployer/public_html",
		"pub":   "/home/deployer/public_html/pub",
		"/pub":  "/home/deployer/public_html/pub",
		"/pub/": "/home/deployer/public_html/pub",
		" /pub": "/home/deployer/public_html/pub",
	}
	for webRoot, want := range cases {
		if got := deploy.SandboxWebDocumentRoot(webRoot); got != want {
			t.Errorf("SandboxWebDocumentRoot(%q) = %q, want %q", webRoot, got, want)
		}
	}
}

func TestSandboxDockerfileServesWebForAPHPProfile(t *testing.T) {
	t.Parallel()
	spec := deploy.SandboxSpec{
		Profile: deploy.SandboxProfileFull,
		PHP:     "8.4",
		WebRoot: "/pub",
	}
	dockerfile, err := deploy.SandboxDockerfile(spec)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	// The interpreter is the series the rest of the image uses, and the server
	// comes with it.
	for _, want := range []string{"'nginx'", "'php8.4-fpm'", "EXPOSE 22 80", "govard-sandbox-nginx.conf"} {
		if !strings.Contains(dockerfile, want) {
			t.Errorf("a web-serving sandbox must contain %q, got:\n%s", want, dockerfile)
		}
	}
	// The entrypoint starts the tier through the service list, and the pool runs
	// as the deploy user so the application can write the directories
	// `deploy:writable` handed over.
	if !strings.Contains(dockerfile, "govard-sandbox-web") {
		t.Error("the web tier is not in the service list the entrypoint starts")
	}
	if !strings.Contains(dockerfile, "user = deployer") {
		t.Error("the FPM pool does not run as the deploy user")
	}
}

func TestSandboxDockerfileWithoutWebLeavesHTTPOff(t *testing.T) {
	t.Parallel()
	dockerfile, err := deploy.SandboxDockerfile(deploy.SandboxSpec{Profile: deploy.SandboxProfileBasic})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, absent := range []string{"nginx", "fpm", "govard-sandbox-web", "EXPOSE 22 80"} {
		if strings.Contains(dockerfile, absent) {
			t.Errorf("the basic profile must not carry the web tier, found %q", absent)
		}
	}
	if files := deploy.SandboxBuildFiles(deploy.SandboxSpec{Profile: deploy.SandboxProfileBasic}); len(files) != 0 {
		t.Errorf("the basic profile must copy no web files, got %v", files)
	}
}

func TestSandboxWebFilesAreTheServerAndTheInitScript(t *testing.T) {
	t.Parallel()
	files := deploy.SandboxBuildFiles(deploy.SandboxSpec{
		Profile: deploy.SandboxProfilePHP,
		PHP:     "8.4",
		WebRoot: "/pub",
	})
	if len(files) != 2 {
		t.Fatalf("want the nginx server block and the init script, got %d files: %v", len(files), files)
	}

	var nginx string
	for _, content := range files {
		if strings.Contains(content, "server {") {
			nginx = content
		}
	}
	if nginx == "" {
		t.Fatal("no nginx server block among the build files")
	}
	// The two lines that make it a front controller rather than a file server.
	for _, want := range []string{
		"root /home/deployer/public_html/pub;",
		"try_files $uri $uri/ /index.php$is_args$args;",
		"fastcgi_pass unix:/run/php/govard-sandbox-fpm.sock;",
	} {
		if !strings.Contains(nginx, want) {
			t.Errorf("the server block must contain %q, got:\n%s", want, nginx)
		}
	}
}

func TestSandboxImageTagTracksTheWebRoot(t *testing.T) {
	t.Parallel()
	// The copied files are part of the definition. Hashing only the Dockerfile
	// would reuse an image whose nginx serves the previous project's web root.
	tag := func(webRoot string) string {
		t.Helper()
		value, err := deploy.SandboxImageTag(deploy.SandboxSpec{
			Project: "sample-project",
			Profile: deploy.SandboxProfilePHP,
			WebRoot: webRoot,
		})
		if err != nil {
			t.Fatalf("tag for %q: %v", webRoot, err)
		}
		return value
	}
	pub, root, empty := tag("/pub"), tag("/"), tag("")
	if pub == root {
		t.Fatal("two web roots share an image tag")
	}
	if root != empty {
		t.Fatal("an unset web root must mean the project root, not another image")
	}
}

// serial: uses runtime.StubSatisfiedCapabilitiesForTest
func TestSandboxUpPublishesTheWebPortAndPointsVerifyAtIt(t *testing.T) {
	root := testutil.SandboxProject(t)
	// A container that does not exist yet, because publishing the web port is part
	// of creating it: a reused container keeps the ports it was created with.
	fake := testutil.AbsentContainerFake()
	fake.Fail["image inspect"] = "Error: No such image"

	state, err := deploy.SandboxUp(context.Background(), deploy.NewDockerCLIForTest(fake.Run), deploy.LocalRunner{}, deploy.SandboxRequest{
		ProjectRoot: root,
		ProjectName: "sample-project",
		Profile:     deploy.SandboxProfilePHP,
		PHP:         "8.4",
		WebRoot:     "/pub",
		Probe:       func(context.Context, string, int, time.Duration) error { return nil },
	})
	if err != nil {
		t.Fatalf("sandbox up: %v", err)
	}
	if !fake.Has("--publish 127.0.0.1::80") {
		t.Fatalf("the web port was not published: %v", fake.Calls)
	}
	if state.WebPort == 0 {
		t.Fatal("the published web port was not read back")
	}

	// The container `up` created answers the probes now: drop the absence the
	// fake was scripted with so the resolution below observes a running
	// sandbox rather than the missing one `up` started from.
	delete(fake.Fail, "inspect")
	restore := runtime.StubSatisfiedCapabilitiesForTest(runtime.CapDocker)
	defer restore()
	remote, liveness, err := deploy.ResolveSyntheticSandboxRemoteForTest(context.Background(), deploy.NewDockerCLIForTest(fake.Run), deploy.LocalRunner{}, root, "sample-project")
	if err != nil {
		t.Fatalf("resolve the sandbox remote: %v", err)
	}
	if liveness != deploy.SandboxLivenessRunning {
		t.Fatalf("liveness = %q, want running right after up", liveness)
	}
	want := "http://127.0.0.1:" + testutil.Itoa(state.WebPort) + "/"
	if got := remote.Deploy.Verify.URL; got != want {
		t.Fatalf("verify url = %q, want %q — without it the HTTP half of deploy:verify never runs", got, want)
	}
}

// serial: uses runtime.StubSatisfiedCapabilitiesForTest
func TestSandboxUpWithoutWebPublishesNoHTTPPort(t *testing.T) {
	root := testutil.SandboxProject(t)
	fake := testutil.SandboxFake().ContainerProfile(deploy.SandboxProfileBasic)
	fake.Answers["image inspect"] = "sha256:abc\n"

	state, err := deploy.SandboxUp(context.Background(), deploy.NewDockerCLIForTest(fake.Run), deploy.LocalRunner{}, deploy.SandboxRequest{
		ProjectRoot: root,
		ProjectName: "sample-project",
		Profile:     deploy.SandboxProfileBasic,
		Probe:       func(context.Context, string, int, time.Duration) error { return nil },
	})
	if err != nil {
		t.Fatalf("sandbox up: %v", err)
	}
	if fake.Has("127.0.0.1::80") {
		t.Fatalf("a profile with no web tier must not publish an HTTP port: %v", fake.Calls)
	}
	if state.WebPort != 0 {
		t.Fatalf("web port = %d, want 0", state.WebPort)
	}
	restore := runtime.StubSatisfiedCapabilitiesForTest(runtime.CapDocker)
	defer restore()
	remote, _, err := deploy.ResolveSyntheticSandboxRemoteForTest(context.Background(), deploy.NewDockerCLIForTest(fake.Run), deploy.LocalRunner{}, root, "sample-project")
	if err != nil {
		t.Fatalf("read the sandbox remote: %v", err)
	}
	if remote.Deploy.Verify.URL != "" {
		t.Fatalf("verify url = %q, want none for a profile that serves nothing", remote.Deploy.Verify.URL)
	}
}

func TestSandboxStatusReportsTheServedURL(t *testing.T) {
	t.Parallel()
	// `up` prints the URL once; `status` has to answer the same question later,
	// on a terminal that has since scrolled away.
	root := testutil.SandboxProject(t)
	fake := testutil.SandboxFake()
	fake.Answers["image inspect"] = "sha256:abc\n"

	if _, err := deploy.SandboxUp(context.Background(), deploy.NewDockerCLIForTest(fake.Run), deploy.LocalRunner{}, deploy.SandboxRequest{
		ProjectRoot: root,
		ProjectName: "sample-project",
		Profile:     deploy.SandboxProfilePHP,
		Probe:       func(context.Context, string, int, time.Duration) error { return nil },
	}); err != nil {
		t.Fatalf("sandbox up: %v", err)
	}

	state, err := deploy.SandboxStatus(context.Background(), deploy.NewDockerCLIForTest(fake.Run), deploy.SandboxRequest{
		ProjectRoot: root,
		ProjectName: "sample-project",
	})
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if state.WebPort == 0 {
		t.Fatal("status does not report the web port of a serving sandbox")
	}
	// A stopped container keeps its labels but answers nothing, and reporting a
	// URL nobody can reach would be worse than reporting none.
	stopped := testutil.SandboxFake()
	stopped.Answers["image inspect"] = "sha256:abc\n"
	stopped.Answers["inspect --format {{.State.Running}}"] = "false\n"
	state, err = deploy.SandboxStatus(context.Background(), deploy.NewDockerCLIForTest(stopped.Run), deploy.SandboxRequest{
		ProjectRoot: root,
		ProjectName: "sample-project",
	})
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if state.Running {
		t.Fatal("the stopped fake reported a running container")
	}
}

// The sandbox is served on an ephemeral host port, and Debian's fastcgi_params
// sets HTTP_HOST from `$host`, which drops that port. An application that
// canonicalises on the host it was asked for then sees a host different from the
// one it is configured with: measured with WordPress, the client asked for
// http://127.0.0.1:PORT/ while PHP received HTTP_HOST=127.0.0.1 and
// SERVER_PORT=80, and "/" answered 301 to "/" until the redirect limit.
func TestSandboxWebPassesTheClientsHostToTheApplication(t *testing.T) {
	t.Parallel()
	files := deploy.SandboxBuildFiles(deploy.SandboxSpec{
		Profile: deploy.SandboxProfileFull,
		PHP:     "8.3",
	})
	var nginx string
	for _, content := range files {
		if strings.Contains(content, "server {") {
			nginx = content
		}
	}
	if nginx == "" {
		t.Fatal("no nginx server block among the build files")
	}
	// $http_host is the Host header as the client sent it, port included.
	if !strings.Contains(nginx, "fastcgi_param HTTP_HOST $http_host;") {
		t.Errorf("the web tier does not pass the client's host, so a canonicalising application loops:\n%s", nginx)
	}
	// The rest of the PHP location must stay: the fix adds one parameter.
	for _, want := range []string{"include fastcgi_params;", "fastcgi_param SCRIPT_FILENAME $realpath_root$fastcgi_script_name;"} {
		if !strings.Contains(nginx, want) {
			t.Errorf("the web tier lost %q:\n%s", want, nginx)
		}
	}
}

// A storefront answers with many Set-Cookie and cache-tag headers, and nginx's
// default FastCGI header buffer (4k or 8k) rejects them with "upstream sent too
// big header", which the client sees as a 502 on a release that is healthy. The
// values match the development stack's own nginx blueprint so the sandbox and
// the dev stack tolerate the same responses.
func TestSandboxWebBuffersLargeResponseHeaders(t *testing.T) {
	t.Parallel()
	files := deploy.SandboxBuildFiles(deploy.SandboxSpec{
		Profile: deploy.SandboxProfileFull,
		PHP:     "8.3",
	})
	var nginx string
	for _, content := range files {
		if strings.Contains(content, "server {") {
			nginx = content
		}
	}
	if nginx == "" {
		t.Fatal("no nginx server block among the build files")
	}
	for _, want := range []string{"fastcgi_buffer_size 128k;", "fastcgi_buffers 1024 4k;"} {
		if !strings.Contains(nginx, want) {
			t.Errorf("the web tier does not set %q, so large response headers return 502:\n%s", want, nginx)
		}
	}
}

// `current` is a symlink the publish step swaps. With $document_root PHP-FPM is
// handed the path through the symlink, and its realpath and opcache entries stay
// keyed on that path, so the pool keeps serving the previous release (measured
// against a real php-fpm and nginx: the second request still answered with the
// first release). $realpath_root gives FPM the resolved release path, which
// changes with every release. The old expectation of $document_root in
// TestSandboxWebPassesTheClientsHostToTheApplication encoded the bug and was updated with it.
func TestSandboxWebResolvesTheSymlinkBeforeHandingTheScriptToFPM(t *testing.T) {
	t.Parallel()
	files := deploy.SandboxBuildFiles(deploy.SandboxSpec{
		Profile: deploy.SandboxProfileFull,
		PHP:     "8.3",
	})
	var nginx string
	for _, content := range files {
		if strings.Contains(content, "server {") {
			nginx = content
		}
	}
	if strings.Contains(nginx, "$document_root$fastcgi_script_name") {
		t.Errorf("SCRIPT_FILENAME must not go through the current symlink:\n%s", nginx)
	}
	for _, want := range []string{"$realpath_root$fastcgi_script_name"} {
		if !strings.Contains(nginx, want) {
			t.Errorf("missing %q:\n%s", want, nginx)
		}
	}
}
