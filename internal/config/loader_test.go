package config

import (
	"os"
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
