package service

import (
	"testing"

	"github.com/chenjiexu/cratehop/internal/config"
	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	"github.com/zalando/go-keyring"
)

func TestStaleHostSnapshot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("USERPROFILE", home)
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)

	log := logger.NewLogger(logger.ERROR)
	open := func() *HostService {
		t.Helper()
		svc := NewHostService(config.DefaultConfig(), log)
		if err := svc.LoadConfig(); err != nil {
			t.Fatal(err)
		}
		return svc
	}
	const conflict = "config.yaml changed outside CrateHop. Reload in Settings before continuing."
	check := func(operation string, err error) {
		t.Helper()
		if err == nil || err.Error() != conflict {
			t.Errorf("%s did not report a configuration conflict", operation)
		}
	}
	owner, empty := open(), open()
	saved, err := owner.AddHost(models.Host{Name: "test", Host: "old.example", AuthMethod: "password", Password: "first"})
	if err != nil {
		t.Fatal(err)
	}
	stale := open()
	target := saved
	target.Host = "new.example"
	target.Password = "second"
	if err := owner.UpdateHost(target); err != nil {
		t.Fatal(err)
	}
	ssh := NewSSHService(stale, log)
	if h, err := ssh.resolveHost(saved.ID); err == nil || h != nil {
		t.Error("paired a stale destination with a replacement credential")
	}

	check("first launch", empty.UpdateSettings(17, "WARN"))
	check("settings", stale.UpdateSettings(14, "DEBUG"))
	saved.Password = "stale"
	check("edit", stale.UpdateHost(saved))
	check("delete", stale.DeleteHost(saved.ID))
	_, err = stale.AddHost(saved)
	check("add", err)
	if secret, err := config.GetPassword(saved.ID); err != nil || secret != "second" {
		t.Fatal("stale operation changed replacement credential")
	}
	if err := stale.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	h, err := ssh.resolveHost(saved.ID)
	if err != nil || h.Host != target.Host || h.Password != "second" {
		t.Fatal("reload did not recover the replacement host")
	}
	if err := stale.UpdateSettings(23, "WARN"); err != nil {
		t.Fatal(err)
	}
	if err := stale.DeleteHost(saved.ID); err != nil {
		t.Fatal(err)
	}
}
