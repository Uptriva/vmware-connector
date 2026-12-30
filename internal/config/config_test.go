package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadValidConfig(t *testing.T) {
	path := writeTempConfig(t, `
vsphere:
  url: vcenter.example.com
  username: "monitoring@vsphere.local"
  password: "secret"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.VSphere.URL != "https://vcenter.example.com" {
		t.Fatalf("expected https scheme upgrade, got %q", cfg.VSphere.URL)
	}
	if cfg.VSphere.TimeoutSeconds != 15 {
		t.Fatalf("expected default timeout 15, got %d", cfg.VSphere.TimeoutSeconds)
	}
	if cfg.Update.Repo != "uptriva/vmware-connector" {
		t.Fatalf("expected default update repo, got %q", cfg.Update.Repo)
	}
}

func TestLoadRejectsMissingCredentials(t *testing.T) {
	path := writeTempConfig(t, `
vsphere:
  url: https://vcenter.example.com
`)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for missing credentials")
	}
}

func TestEnvExpansion(t *testing.T) {
	t.Setenv("VSPHERE_TEST_PASS", "expanded-secret")
	path := writeTempConfig(t, `
vsphere:
  url: https://vcenter.example.com
  username: "monitoring@vsphere.local"
  password: "$VSPHERE_TEST_PASS"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.VSphere.Password != "expanded-secret" {
		t.Fatalf("env expansion failed: %q", cfg.VSphere.Password)
	}
}
