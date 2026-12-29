package service

import (
	"os"
	"testing"

	"github.com/chenjiexu/cratehop/internal/config"
	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
)

func TestHostSnapshot(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Hosts = []models.Host{{Name: "original"}}
	svc := NewHostService(cfg, logger.NewLogger(logger.INFO))
	svc.GetHosts()[0].Name = "mutated"
	if cfg.Hosts[0].Name != "original" {
		t.Error("host list aliases shared configuration")
	}
}

func TestConcurrentHostSnapshots(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	cfg := config.DefaultConfig()
	cfg.Hosts = []models.Host{{ID: "a", Name: "original"}}
	svc := NewHostService(cfg, logger.NewLogger(logger.INFO))
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 1000 {
			svc.GetHosts()
		}
	}()
	for range 3 {
		if err := svc.UpdateHost(models.Host{ID: "a", Name: "updated"}); err != nil {
			t.Fatal(err)
		}
	}
	<-done
}

func TestReloadSharedConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	cfg := config.DefaultConfig()
	svc := NewHostService(cfg, logger.NewLogger(logger.INFO))
	fresh := config.DefaultConfig()
	fresh.Hosts = []models.Host{{ID: "fresh", Name: "fresh"}}
	fresh.Transfer.RemoteDockerPath = "/custom/docker"
	if err := config.Save(fresh); err != nil {
		t.Fatal(err)
	}
	if err := svc.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	if len(svc.GetHosts()) != 1 || cfg.Transfer.RemoteDockerPath != "/custom/docker" {
		t.Fatal("services retained stale configuration")
	}
}

func TestFailedHostSaveDoesNotMutateMemory(t *testing.T) {
	blocked := t.TempDir() + "/file"
	if err := os.WriteFile(blocked, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", blocked)
	t.Setenv("APPDATA", blocked)
	cfg := config.DefaultConfig()
	cfg.Hosts = []models.Host{{ID: "before", Name: "before", IsDefault: true}}
	svc := NewHostService(cfg, logger.NewLogger(logger.INFO))
	if _, err := svc.AddHost(models.Host{Name: "after", AuthMethod: "key", IsDefault: true}); err == nil {
		t.Fatal("expected save failure")
	}
	if len(cfg.Hosts) != 1 || !cfg.Hosts[0].IsDefault {
		t.Fatal("committed unsuccessful change")
	}
}

func TestSettingsValidation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	svc := NewHostService(config.DefaultConfig(), logger.NewLogger(logger.INFO))
	if svc.UpdateSettings(0, "WARN") == nil || svc.UpdateSettings(10, "bogus") == nil {
		t.Fatal("bad settings accepted")
	}
	if err := svc.UpdateSettings(30, "WARN"); err != nil {
		t.Fatal(err)
	}
	saved, err := config.Load()
	if err != nil || saved.SSH.TimeoutSeconds != 30 || saved.Logging.Level != "WARN" {
		t.Fatal("lost settings")
	}
}
