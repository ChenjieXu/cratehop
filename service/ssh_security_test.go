package service

import (
	"errors"
	"reflect"
	"testing"

	"github.com/chenjiexu/cratehop/config"
	"github.com/chenjiexu/cratehop/models"
	"github.com/zalando/go-keyring"
)

func TestSSHCredentialIsolation(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	cfg := config.DefaultConfig()
	cfg.Hosts = []models.Host{
		{ID: "key", AuthMethod: "key", Password: "stale config secret"},
		{ID: "password", AuthMethod: "password"},
	}
	svc := NewSSHService(NewHostService(cfg, nil), nil)
	for _, h := range cfg.Hosts {
		if err := config.SetPassword(h.ID, "secret-"+h.ID); err != nil {
			t.Fatal(err)
		}
	}
	host, err := svc.resolveHost("key")
	if err != nil || host.Password != "" {
		t.Fatal("key authentication inherited stale credentials")
	}
	host, err = svc.resolveHost("password")
	if err != nil || host.Password != "secret-password" || cfg.Hosts[1].Password != "" {
		t.Fatal("password not isolated to resolved copy")
	}

	locked := errors.New("keyring locked")
	keyring.MockInitWithError(locked)
	if host, err := svc.resolveHost("password"); host != nil || !errors.Is(err, locked) {
		t.Errorf("ignored credential lookup failure: %v", err)
	}
	if host, err := svc.resolveHost("key"); err != nil || host.Password != "" {
		t.Error("key authentication depends on password storage")
	}
}

func TestSSHServiceSurface(t *testing.T) {
	svc := reflect.TypeOf((*SSHService)(nil))
	for _, method := range []string{"ExecuteCommand", "ListRemoteImages", "RemoteImageExists", "LoadRemoteImage"} {
		if _, ok := svc.MethodByName(method); ok {
			t.Errorf("unexpected remote operation %s", method)
		}
	}
}
