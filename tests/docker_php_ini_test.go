package tests

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func phpImageFile(t *testing.T, rel string) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve test file path")
	}
	content, err := os.ReadFile(filepath.Join(filepath.Dir(filename), "..", rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(content)
}

func TestPHPImageIniRevalidatesOpcacheEveryRequest(t *testing.T) {
	content := phpImageFile(t, "docker/php/etc/php.ini")
	count := 0
	value := ""
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch key {
		case "opcache.revalidate_freq":
			count++
			value = val
		case "opcache.validate_timestamps":
			if val == "0" {
				t.Fatal("opcache.validate_timestamps must not be disabled")
			}
		}
	}
	if count != 1 {
		t.Fatalf("opcache.revalidate_freq entries = %d, want 1", count)
	}
	if value != "0" {
		t.Fatalf("opcache.revalidate_freq = %q, want 0", value)
	}
}

func TestPHPImageBuildsGDWithWebP(t *testing.T) {
	dockerfile := phpImageFile(t, "docker/php/Dockerfile")
	if !strings.Contains(dockerfile, "libwebp-dev") {
		t.Fatal("docker/php/Dockerfile must install libwebp-dev")
	}
	var modernLine, legacyLine string
	for _, line := range strings.Split(dockerfile, "\n") {
		if strings.Contains(line, "--with-freetype --with-jpeg") {
			modernLine = line
		}
		if strings.Contains(line, "--with-freetype-dir=/usr/include/ --with-jpeg-dir=/usr/include/") {
			legacyLine = line
		}
	}
	if modernLine == "" || !strings.Contains(modernLine, "--with-webp") {
		t.Fatalf("GD configure line for PHP >= 7.4 must enable WebP, got %q", modernLine)
	}
	if legacyLine == "" || !strings.Contains(legacyLine, "--with-webp-dir=/usr/include/") {
		t.Fatalf("GD configure line for PHP < 7.4 must enable WebP, got %q", legacyLine)
	}
}
