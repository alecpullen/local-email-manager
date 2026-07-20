package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadJSONMap(t *testing.T) {
	dir := t.TempDir()

	// Write a valid JSON file
	validPath := filepath.Join(dir, "valid.json")
	if err := os.WriteFile(validPath, []byte(`{"google.com": "Google", "github.com": "GitHub"}`), 0644); err != nil {
		t.Fatal(err)
	}

	m, err := loadJSONMap(validPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(m) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(m))
	}
	if v, ok := m["google.com"]; !ok || v != "Google" {
		t.Fatalf("expected google.com -> Google, got %q (ok=%v)", v, ok)
	}
	if v, ok := m["github.com"]; !ok || v != "GitHub" {
		t.Fatalf("expected github.com -> GitHub, got %q (ok=%v)", v, ok)
	}
}

func TestLoadJSONMap_FileNotFound(t *testing.T) {
	_, err := loadJSONMap("/nonexistent/path.json")
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

func TestLoadJSONMap_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	badPath := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badPath, []byte(`{invalid`), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := loadJSONMap(badPath)
	if err == nil {
		t.Fatal("expected error for invalid JSON, got nil")
	}
}

func TestLoad_WithKnownServicesAndBlacklist(t *testing.T) {
	// Set up env vars for accounts
	os.Setenv("ACCOUNT_1_EMAIL", "test@example.com")
	defer os.Unsetenv("ACCOUNT_1_EMAIL")

	// Write temp known_services.json and blacklist_domains.json in config/
	origDir, _ := os.Getwd()
	defer os.Chdir(origDir)

	// Create a temp dir that mimics the project root with config/ subdir
	root := t.TempDir()
	configDir := filepath.Join(root, "config")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatal(err)
	}

	ksPath := filepath.Join(configDir, "known_services.json")
	if err := os.WriteFile(ksPath, []byte(`{"testservice.com": "Test Service"}`), 0644); err != nil {
		t.Fatal(err)
	}

	blPath := filepath.Join(configDir, "blacklist_domains.json")
	if err := os.WriteFile(blPath, []byte(`{"spoof-test.com": "test spoof"}`), 0644); err != nil {
		t.Fatal(err)
	}

	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.KnownServices == nil {
		t.Fatal("KnownServices is nil")
	}
	if v, ok := cfg.KnownServices["testservice.com"]; !ok || v != "Test Service" {
		t.Fatalf("expected testservice.com -> Test Service, got %q (ok=%v)", v, ok)
	}

	if cfg.Blacklist == nil {
		t.Fatal("Blacklist is nil")
	}
	if v, ok := cfg.Blacklist["spoof-test.com"]; !ok || v != "test spoof" {
		t.Fatalf("expected spoof-test.com -> test spoof, got %q (ok=%v)", v, ok)
	}
}

func TestLoad_MissingKnownServices(t *testing.T) {
	os.Setenv("ACCOUNT_1_EMAIL", "test@example.com")
	defer os.Unsetenv("ACCOUNT_1_EMAIL")

	root := t.TempDir()
	configDir := filepath.Join(root, "config")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Write blacklist but not known_services
	blPath := filepath.Join(configDir, "blacklist_domains.json")
	if err := os.WriteFile(blPath, []byte(`{"spoof-test.com": "test spoof"}`), 0644); err != nil {
		t.Fatal(err)
	}

	origDir, _ := os.Getwd()
	defer os.Chdir(origDir)
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}

	_, err := Load("")
	if err == nil {
		t.Fatal("expected error for missing known_services.json, got nil")
	}
}
