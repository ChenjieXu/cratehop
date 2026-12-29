package config

import (
	"os"
	"strings"
	"testing"
)

func TestLoadRequiresSingleDocument(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	if _, err := Load(); err != nil {
		t.Fatal("missing file must support first launch", err)
	}
	if err := Save(DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	path, err := getConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"", "# comment only\n", "{}\n"} {
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(); err != nil {
			t.Fatalf("empty settings lost defaults: %v", err)
		}
	}
	for _, text := range []string{
		"ssh: {timeout_seconds: 12}\n---\nhosts: [{id: lab}]\n",
		"hosts: []\n---\ninvalid: [",
	} {
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(); err == nil {
			t.Error("trailing configuration document silently ignored")
		}
	}
	if err := os.WriteFile(path, []byte("---\nhosts: [{id: lab}]\n...\n# retained comment\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil || len(cfg.Hosts) != 1 || cfg.Hosts[0].ID != "lab" || cfg.SSH.TimeoutSeconds != DefaultConfig().SSH.TimeoutSeconds {
		t.Error("valid single document lost fields or defaults", err)
	}
}

func TestLoadRejectsAmbiguousHostIDs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("USERPROFILE", home)
	if err := Save(DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	path, err := getConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ hosts, reason string }{
		{"[{name: lab}]", "empty host ID"},
		{"[{id: ''}]", "empty host ID"},
		{"[{id: '   '}]", "empty host ID"},
		{"[{id: shared, host: a.example}, {id: shared, host: b.example}]", "duplicate host ID"},
	} {
		if err := os.WriteFile(path, []byte("hosts: "+tc.hosts+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load()
		if cfg != nil || err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("expected %s: %v", tc.reason, err)
		}
	}
	// Legacy IDs need not be UUIDs. Display names are not credential keys.
	if err := os.WriteFile(path, []byte("hosts: [{id: old-a, name: lab}, {id: old-b, name: lab}]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil || len(cfg.Hosts) != 2 || cfg.Hosts[0].ID != "old-a" || cfg.Hosts[1].ID != "old-b" {
		t.Fatal("legacy host IDs lost", err)
	}
}
