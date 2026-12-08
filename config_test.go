package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paperwing", "config.json")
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
