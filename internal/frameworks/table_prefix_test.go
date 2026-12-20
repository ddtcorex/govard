package frameworks_test

import (
	"os"
	"path/filepath"
	"testing"

	"govard/internal/engine"
)

func TestNormalizeConfigDetectsMagento2TablePrefix(t *testing.T) {
	root := t.TempDir()
	etcDir := filepath.Join(root, "app", "etc")
	if err := os.MkdirAll(etcDir, 0o755); err != nil {
		t.Fatalf("mkdir app/etc: %v", err)
	}
	if err := os.WriteFile(filepath.Join(etcDir, "env.php"), []byte(`<?php
return [
    'db' => [
        'table_prefix' => 'demo_',
    ],
];
`), 0o644); err != nil {
		t.Fatalf("write env.php: %v", err)
	}

	config := engine.Config{Framework: "magento2"}
	engine.NormalizeConfig(&config, root)

	if config.TablePrefix != "demo_" {
		t.Fatalf("expected table prefix demo_, got %q", config.TablePrefix)
	}
}

func TestNormalizeConfigDetectsMagento1TablePrefix(t *testing.T) {
	root := t.TempDir()
	etcDir := filepath.Join(root, "app", "etc")
	if err := os.MkdirAll(etcDir, 0o755); err != nil {
		t.Fatalf("mkdir app/etc: %v", err)
	}
	if err := os.WriteFile(filepath.Join(etcDir, "local.xml"), []byte(`<?xml version="1.0"?>
<config>
    <global>
        <resources>
            <db>
                <table_prefix><![CDATA[demo_]]></table_prefix>
            </db>
        </resources>
    </global>
</config>
`), 0o644); err != nil {
		t.Fatalf("write local.xml: %v", err)
	}

	config := engine.Config{Framework: "openmage"}
	engine.NormalizeConfig(&config, root)

	if config.TablePrefix != "demo_" {
		t.Fatalf("expected table prefix demo_, got %q", config.TablePrefix)
	}
}

func TestValidateConfigRejectsUnsafeTablePrefix(t *testing.T) {
	config := engine.Config{
		ProjectName: "sample-project",
		Framework:   "magento2",
		Domain:      "sample.test",
		TablePrefix: "demo_;DROP",
	}
	engine.NormalizeConfig(&config, "")

	if err := engine.ValidateConfig(config); err == nil {
		t.Fatal("expected unsafe table_prefix to be rejected")
	}
}
