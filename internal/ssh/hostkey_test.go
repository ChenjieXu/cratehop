package sshclient

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func testSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func TestVerifyHostKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	key := testSigner(t).PublicKey()
	other := testSigner(t).PublicKey()
	fp := ssh.FingerprintSHA256(key)
	addr := "example.org:2222"
	peer := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 2222}
	path := filepath.Join(home, ".ssh", "known_hosts")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, pin, contents string
		ok                  bool
	}{
		{"unknown", "", "", false},
		{"pinned", fp, "", true},
		{"known host", "", knownhosts.Line([]string{addr}, key), true},
		{"wrong port", "", knownhosts.Line([]string{"example.org:22"}, key), false},
		{"changed host", "", knownhosts.Line([]string{addr}, other), false},
		{"pin mismatch", ssh.FingerprintSHA256(other), knownhosts.Line([]string{addr}, key), false},
		{"invalid pin", "invalid", knownhosts.Line([]string{addr}, key), false},
		{"broken file", "", "not a key", false},
		{"explicit pin wins", fp, knownhosts.Line([]string{addr}, other), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.contents != "" {
				if err := os.WriteFile(path, []byte(tc.contents+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
				defer os.Remove(path)
			}
			cfg := BuildConfig(models.Host{HostKeyFingerprint: tc.pin}, 0)
			check, err := hostKeyCallback(cfg.HostKeyFingerprint)
			if err == nil {
				err = check(addr, peer, key)
			}
			if (err == nil) != tc.ok {
				t.Fatalf("expected success=%t, got %v", tc.ok, err)
			}
			if !tc.ok && tc.name != "broken file" && !strings.Contains(err.Error(), fp) {
				t.Fatalf("missing presented fingerprint: %v", err)
			}
		})
	}
}

func TestHostKeyBeforeAuthentication(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, probe := range []bool{true, false} {
		ln, cfg := listenLocal(t)
		cfg.Password = "not-for-server"
		var auth atomic.Bool
		server := &ssh.ServerConfig{NoClientAuth: true, NoClientAuthCallback: func(ssh.ConnMetadata) (*ssh.Permissions, error) { auth.Store(true); return nil, nil }}
		signer := testSigner(t)
		server.AddHostKey(signer)
		done := make(chan struct{})
		go func() {
			defer close(done)
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			ssh.NewServerConn(conn, server)
		}()
		fp := ssh.FingerprintSHA256(signer.PublicKey())
		if probe {
			got, err := ProbeHostKey(cfg.Host, cfg.Port, cfg.Timeout)
			if err != nil || got != fp {
				t.Fatalf("probe %q: %v", got, err)
			}
		} else {
			c, err := NewClient(cfg, logger.NewLogger(logger.ERROR))
			if c != nil {
				c.Close()
			}
			if err == nil || !strings.Contains(err.Error(), fp) {
				t.Fatalf("unknown host: %v", err)
			}
		}
		<-done
		if auth.Load() {
			t.Fatal("reached authentication stage")
		}
		if _, err := os.Stat(filepath.Join(home, ".ssh", "known_hosts")); !os.IsNotExist(err) {
			t.Fatal("unexpected trust file")
		}
	}
}

func TestKnownHostSelectionAndKeyPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".ssh")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ln, cfg := listenLocal(t)
	ed := testSigner(t)
	ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other, err := ssh.NewSignerFromKey(ecdsaKey)
	if err != nil {
		t.Fatal(err)
	}
	server := &ssh.ServerConfig{NoClientAuth: true}
	server.AddHostKey(other)
	server.AddHostKey(ed)
	rawKey, err := ssh.MarshalPrivateKey(ecdsaKey, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "id"), pem.EncodeToMemory(rawKey), 0600); err != nil {
		t.Fatal(err)
	}
	known := knownhosts.Line([]string{cfg.Host}, other.PublicKey()) + "\n" + knownhosts.Line([]string{knownhosts.HashHostname(knownhosts.Normalize(ln.Addr().String()))}, ed.PublicKey()) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(known), 0600); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			ssh.NewServerConn(conn, server)
			conn.Close()
		}
	}()
	for _, mode := range []string{"password", "key"} {
		cfg.AuthMethod = mode
		cfg.KeyPath = "~/.ssh/id"
		c, err := NewClient(cfg, logger.NewLogger(logger.ERROR))
		if err != nil {
			t.Errorf("%s: %v", mode, err)
			continue
		}
		c.Close()
	}
}
