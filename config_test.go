package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cutsidecar", "config.json")
	cfg, err := loadConfig(path)
	if err != nil || cfg != (config{}) {
		t.Fatalf("missing config: %+v %v", cfg, err)
	}
	want := config{Server: "https://print.example.com", User: "Guest-User", Login: "alice"}
	if err = saveConfig(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := loadConfig(path)
	if err != nil || got != want {
		t.Fatalf("got %+v, %v", got, err)
	}
	want.User = "other"
	if err = saveConfig(path, want); err != nil {
		t.Fatal(err)
	}
	got, err = loadConfig(path)
	if err != nil || got != want {
		t.Fatalf("updated %+v, %v", got, err)
	}
}
func TestInvalidConfigIsNotIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(path); err == nil {
		t.Fatal("expected invalid config error")
	}
}

func TestLegacyConfigFallback(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "paperwing", "config.json")
	newPath := filepath.Join(dir, "cutsidecar", "config.json")
	old := config{Server: "https://print.example.com", User: "legacy"}
	if err := saveConfig(oldPath, old); err != nil {
		t.Fatal(err)
	}
	got, err := loadConfig(newPath)
	if err != nil || got != old {
		t.Fatalf("legacy config: got %+v, %v", got, err)
	}
	updated := config{Server: old.Server, User: "updated"}
	if err := saveConfig(newPath, updated); err != nil {
		t.Fatal(err)
	}
	got, err = loadConfig(newPath)
	if err != nil || got != updated {
		t.Fatalf("new config: got %+v, %v", got, err)
	}
}
