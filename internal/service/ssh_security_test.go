package service

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/chenjiexu/cratehop/internal/logger"
	"golang.org/x/crypto/ssh"
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/chenjiexu/cratehop/internal/config"
	"github.com/chenjiexu/cratehop/internal/models"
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

func TestSSHPreviewDeadline(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	server := &ssh.ServerConfig{NoClientAuth: true}
	server.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(4 * time.Second))
				s, _, _, err := ssh.NewServerConn(conn, server)
				if err == nil {
					s.Wait()
				}
			}()
		}
	}()
	cfg := config.DefaultConfig()
	cfg.SSH.TimeoutSeconds = 1
	cfg.Hosts = []models.Host{{ID: "test", AuthMethod: "password", Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, HostKeyFingerprint: ssh.FingerprintSHA256(signer.PublicKey())}}
	log := logger.NewLogger(logger.ERROR)
	svc := NewSSHService(NewHostService(cfg, log), log)
	done := make(chan error, 2)
	go func() { _, err := svc.TestConnection("test"); done <- err }()
	go func() { _, err := svc.ListRemoteTags("test", false); done <- err }()
	deadline := time.After(2500 * time.Millisecond)
	for range 2 {
		select {
		case err := <-done:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("expected command timeout: %v", err)
			}
		case <-deadline:
			t.Fatal("SSH command hung after handshake")
		}
	}
}

func TestReloadFailurePreventsStaleConnections(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Hosts = []models.Host{{ID: "old", Host: "saved.example", AuthMethod: "key"}}
	hosts := NewHostService(cfg, nil)
	hosts.loadErr = fmt.Errorf("unreadable config")
	if _, err := NewSSHService(hosts, nil).resolveHost("old"); err != hosts.loadErr {
		t.Fatal("resolved stale host after configuration failure")
	}
}
