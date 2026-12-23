package testutil

import (
	"net"
	"testing"
	"time"
)

func TestMainKeepsLookupsOffTheHostResolver(t *testing.T) {
	start := time.Now()
	if ips, err := net.LookupIP("sample-project.test"); err == nil {
		t.Errorf("sample-project.test resolved to %v", ips)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("the lookup waited %s for the host's DNS", took)
	}
	if _, err := net.LookupIP("localhost"); err != nil {
		t.Errorf("localhost: %v", err)
	}
}
