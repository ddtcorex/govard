package proxy_test

import (
	"testing"

	"govard/internal/proxy"
)

func TestEnsureTLSConfigAddsTestPolicyAndListenPorts(t *testing.T) {
	config := map[string]interface{}{}

	changed := proxy.EnsureTLSConfigForTest(config)
	if !changed {
		t.Fatalf("Expected ensureTLSConfig to report changes")
	}

	apps, ok := config["apps"].(map[string]interface{})
	if !ok {
		t.Fatalf("Expected apps to be a map")
	}

	http, ok := apps["http"].(map[string]interface{})
	if !ok {
		t.Fatalf("Expected http to be a map")
	}

	servers, ok := http["servers"].(map[string]interface{})
	if !ok {
		t.Fatalf("Expected servers to be a map")
	}

	srv0, ok := servers["srv0"].(map[string]interface{})
	if !ok {
		t.Fatalf("Expected srv0 to be a map")
	}

	listen, ok := srv0["listen"].([]interface{})
	if !ok {
		t.Fatalf("Expected listen to be a slice")
	}

	if proxy.StringSliceContainsForTest(listen, ":80") {
		t.Fatalf("Expected srv0 NOT to include :80")
	}
	if !proxy.StringSliceContainsForTest(listen, ":443") {
		t.Fatalf("Expected srv0 to include :443")
	}

	srvRedirect, ok := servers["srv_redirect"].(map[string]interface{})
	if !ok {
		t.Fatalf("Expected srv_redirect to be a map")
	}

	listenRedirect, ok := srvRedirect["listen"].([]interface{})
	if !ok {
		t.Fatalf("Expected srv_redirect listen to be a slice")
	}

	if !proxy.StringSliceContainsForTest(listenRedirect, ":80") {
		t.Fatalf("Expected srv_redirect to include :80")
	}

	tls, ok := apps["tls"].(map[string]interface{})
	if !ok {
		t.Fatalf("Expected tls to be a map")
	}
	automation, ok := tls["automation"].(map[string]interface{})
	if !ok {
		t.Fatalf("Expected automation to be a map")
	}
	policies, ok := automation["policies"].([]interface{})
	if !ok {
		t.Fatalf("Expected policies to be a slice")
	}

	if !proxy.PolicyIncludesSubjectForTest(policies, "*.test") {
		t.Fatalf("Expected policies to include *.test")
	}
	if !proxy.PolicyIncludesSubjectForTest(policies, "*.govard.test") {
		t.Fatalf("Expected policies to include *.govard.test")
	}
}

func TestForgetDomainRemovesItsOwnPolicyOnly(t *testing.T) {
	config := map[string]interface{}{}
	proxy.EnsureTLSConfigForTest(config)
	proxy.EnsureDomainPolicyForTest(config, "gone.test")
	proxy.EnsureDomainPolicyForTest(config, "kept.test")
	proxy.UpsertDomainRouteForTest(config, "gone.test", "gone-web-1")

	if !proxy.ForgetDomainForTest(config, "gone.test") {
		t.Fatal("expected a change")
	}
	policies := config["apps"].(map[string]interface{})["tls"].(map[string]interface{})["automation"].(map[string]interface{})["policies"].([]interface{})
	if proxy.PolicyIncludesSubjectForTest(policies, "gone.test") {
		t.Fatalf("gone.test is still in %v", policies)
	}
	for _, subject := range []string{"kept.test", "*.test", "*.govard.test"} {
		if !proxy.PolicyIncludesSubjectForTest(policies, subject) {
			t.Fatalf("%s was removed: %v", subject, policies)
		}
	}
	if proxy.ForgetDomainForTest(config, "gone.test") {
		t.Fatal("a second removal must not report a change")
	}
}
