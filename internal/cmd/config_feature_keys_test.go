package cmd_test

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"govard/internal/cmd"
	"govard/internal/testutil"
)

func runConfigForTest(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := cmd.RootCommandForTest()
	out := &bytes.Buffer{}
	root.SetOut(out)
	root.SetErr(io.Discard)
	root.SetArgs(append([]string{"config"}, args...))
	err := root.Execute()
	return out.String(), err
}

func featureProject(t *testing.T, framework string) string {
	t.Helper()
	dir := t.TempDir()
	testutil.Chdir(t, dir)
	testutil.WriteRuntimeConfig(t, dir, "project_name: sample-project\ndomain: sample.test\nframework: "+framework+"\n")
	return dir
}

func readProjectConfig(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(".govard.yml")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestConfigFeatureKeysRoundTrip(t *testing.T) {
	for _, feature := range []string{"varnish", "xdebug", "isolated", "frontend_sync", "mftf"} {
		t.Run(feature, func(t *testing.T) {
			featureProject(t, "magento2")
			key := "stack.features." + feature
			for _, value := range []string{"true", "false"} {
				if _, err := runConfigForTest(t, "set", key, value); err != nil {
					t.Fatalf("set %s %s: %v", key, value, err)
				}
				got, err := runConfigForTest(t, "get", key)
				if err != nil || got != value+"\n" {
					t.Fatalf("get %s = %q, %v; want %s\n%s", key, got, err, value, readProjectConfig(t))
				}
			}
		})
	}
}

func TestConfigFeatureRejectsOtherValues(t *testing.T) {
	featureProject(t, "magento2")
	before := readProjectConfig(t)
	_, err := runConfigForTest(t, "set", "stack.features.varnish", "yes")
	if err == nil || !strings.Contains(err.Error(), "stack.features.varnish must be true or false") {
		t.Fatalf("error = %v", err)
	}
	if after := readProjectConfig(t); after != before {
		t.Fatalf("file changed:\n%s", after)
	}
}

func TestConfigFeatureUnknownKeyStillFails(t *testing.T) {
	featureProject(t, "magento2")
	for _, args := range [][]string{{"set", "stack.features.nope", "true"}, {"get", "stack.features.nope"}} {
		if _, err := runConfigForTest(t, args...); err == nil || !strings.Contains(err.Error(), "unknown config key") {
			t.Fatalf("config %v error = %v", args, err)
		}
	}
}

func TestConfigFeatureKeepsValidation(t *testing.T) {
	featureProject(t, "laravel")
	before := readProjectConfig(t)
	_, err := runConfigForTest(t, "set", "stack.features.frontend_sync", "true")
	if err == nil || !strings.Contains(err.Error(), "not supported for framework") {
		t.Fatalf("error = %v", err)
	}
	if after := readProjectConfig(t); after != before {
		t.Fatalf("file changed:\n%s", after)
	}
}

func TestConfigFeatureVarnishOffKeepsAPinnedVersion(t *testing.T) {
	dir := featureProject(t, "magento2")
	testutil.WriteRuntimeConfig(t, dir, "project_name: sample-project\ndomain: sample.test\nframework: magento2\nstack:\n  varnish_version: \"7.5\"\n  features:\n    varnish: true\n")
	for _, value := range []string{"false", "true"} {
		if _, err := runConfigForTest(t, "set", "stack.features.varnish", value); err != nil {
			t.Fatal(err)
		}
		if got := readProjectConfig(t); !strings.Contains(got, "varnish_version: \"7.5\"") {
			t.Fatalf("varnish %s lost the pinned version:\n%s", value, got)
		}
	}
}
