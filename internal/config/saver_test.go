package config

import (
	"bytes"
	"github.com/chenjiexu/cratehop/internal/models"
	"os"
	"runtime"
	"testing"
)

func TestPrivateConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	cfg := DefaultConfig()
	cfg.Hosts = []models.Host{{Name: "test", Password: "not-on-disk"}}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	path, _ := getConfigPath()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Error("config readable by others")
	}
	raw, err := os.ReadFile(path)
	if err != nil || bytes.Contains(raw, []byte("not-on-disk")) {
		t.Fatal("password leaked or unreadable config")
	}
	cfg.Hosts[0].Name = "updated"
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	next, err := Load()
	if err != nil || next.Hosts[0].Name != "updated" {
		t.Fatal("replacement failed")
	}
}
