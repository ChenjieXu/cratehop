package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chenjiexu/cratehop/internal/config"
	"github.com/chenjiexu/cratehop/internal/models"
	"github.com/chenjiexu/cratehop/internal/service"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/ssh"
)

func TestDesktopBridge(t *testing.T) {
	typ := reflect.TypeOf(&App{})
	for _, name := range []string{"ExecuteCommand", "SetConfig", "SaveImage", "LoadRemoteImage"} {
		if _, ok := typ.MethodByName(name); ok {
			t.Errorf("unrestricted bridge method %s", name)
		}
	}
	for _, name := range []string{"GetLocalImages", "StartTransfer", "StopTransfer", "ProbeHostKey", "ProbeEndpoint", "GetHosts", "GetLogs"} {
		if _, ok := typ.MethodByName(name); !ok {
			t.Errorf("missing %s", name)
		}
	}
}

func hostFormApp(t *testing.T) *App {
	t.Helper()
	home := t.TempDir()
	for _, env := range []string{"HOME", "APPDATA", "USERPROFILE"} {
		t.Setenv(env, home)
	}
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	a := NewApp()
	a.sshSvc = service.NewSSHService(a.hostSvc, nil)
	return a
}

func TestHostFormValidation(t *testing.T) {
	a := hostFormApp(t)
	base := models.Host{Name: "server", Host: "db.example.org", Port: 22, User: "test", AuthMethod: "password", Password: "secret-not-for-output"}
	for _, invalid := range []func(*models.Host){
		func(h *models.Host) { h.Name = "   " },
		func(h *models.Host) { h.User = "\n" },
		func(h *models.Host) { h.Host = "ssh://127.0.0.1" },
		func(h *models.Host) { h.Port = 65536 },
		func(h *models.Host) { h.AuthMethod = "other" },
		func(h *models.Host) { h.AuthMethod = "key"; h.KeyPath = " " },
		func(h *models.Host) { h.HostKeyFingerprint = "MD5:" + strings.Repeat("a", 43) },
		func(h *models.Host) { h.HostKeyFingerprint = "SHA256:" + strings.Repeat("a", 43) },
		func(h *models.Host) { h.HostKeyFingerprint = "SHA256:" + strings.Repeat("A", 42) },
	} {
		h := base
		invalid(&h)
		if result, err := a.AddHost(h); err == nil || result != (models.Host{}) || strings.Contains(err.Error(), base.Password) {
			t.Error("bad AddHost response")
		}
	}
	if hosts, err := a.GetHosts(); err != nil || len(hosts) != 0 {
		t.Fatal("invalid form persisted")
	}
	h := base
	h.Password = ""
	if _, err := a.AddHost(h); err == nil {
		t.Error("accepted new password host without password")
	}
	base.HostKeyFingerprint = "SHA256:" + strings.Repeat("A", 43)
	saved, err := a.AddHost(base)
	if err != nil || saved.Password != "" {
		t.Fatalf("save: %v", err)
	}
	if err := a.UpdateHost(saved); err != nil {
		t.Errorf("keep password: %v", err)
	}
	for _, change := range []func(*models.Host){
		func(h *models.Host) { h.HostKeyFingerprint = "bad" },
		func(h *models.Host) { h.Host = "other.example.org" },
		func(h *models.Host) { h.Port = 2222 },
		func(h *models.Host) { h.User = "another" },
	} {
		h := saved
		change(&h)
		if err := a.UpdateHost(h); err == nil {
			t.Error("invalid update accepted")
		}
		if hosts, err := a.GetHosts(); err != nil || len(hosts) != 1 || hosts[0] != saved {
			t.Fatal("failed update modified host")
		}
	}
	if secret, err := config.GetPassword(saved.ID); err != nil || secret != base.Password {
		t.Fatal("credential changed on failure")
	}
}

func TestProbeEndpoint(t *testing.T) {
	a := hostFormApp(t)
	keyring.MockInitWithError(errors.New("no keychain access"))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(signer)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		ssh.NewServerConn(conn, cfg)
	}()
	fp, err := a.ProbeEndpoint("127.0.0.1", ln.Addr().(*net.TCPAddr).Port)
	hosts, loadErr := a.GetHosts()
	if err != nil || fp != ssh.FingerprintSHA256(signer.PublicKey()) || loadErr != nil || len(hosts) != 0 {
		t.Fatalf("probe failed: %v", err)
	}
}

func TestConfigLoadFailureGuardsWrites(t *testing.T) {
	a := hostFormApp(t)
	if hosts, err := a.GetHosts(); err != nil || len(hosts) != 0 {
		t.Fatal("missing file must support first launch")
	}
	saved, err := a.AddHost(models.Host{Name: "server", Host: "host", Port: 22, User: "user", AuthMethod: "password", Password: "initial"})
	if err != nil {
		t.Fatal(err)
	}
	var path string
	if err := filepath.WalkDir(os.Getenv("HOME"), func(file string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == "config.yaml" {
			path = file
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const broken = "hosts: private-value\n"
	if err := os.WriteFile(path, []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "config.yaml") || strings.Contains(err.Error(), "private-value") {
			t.Fatal("missing or unsafe read-only error")
		}
	}
	check(a.LoadConfig())
	for _, app := range []*App{a, NewApp()} {
		hosts, err := app.GetHosts()
		check(err)
		if len(hosts) != 0 {
			t.Fatal("exposed invalid configuration")
		}
		saved.Password = "replacement"
		_, err = app.AddHost(saved)
		check(err)
		check(app.UpdateHost(saved))
		check(app.DeleteHost(saved.ID))
		check(app.UpdateSettings(15, "ERROR"))
		if data, err := os.ReadFile(path); err != nil || string(data) != broken {
			t.Fatal("overwrote unreadable configuration")
		}
		if secret, err := config.GetPassword(saved.ID); err != nil || secret != "initial" {
			t.Fatal("changed keyring")
		}
	}
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	check(a.UpdateSettings(15, "WARN"))
	if err := a.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	if hosts, err := a.GetHosts(); err != nil || len(hosts) != 1 || hosts[0].ID != saved.ID {
		t.Fatal("recovery lost host")
	}
	if err := a.UpdateSettings(15, "WARN"); err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteHost(saved.ID); err != nil {
		t.Fatal(err)
	}
}

//go:embed scripts/desktop-smoke.js
var desktopSmokeJS string

var desktopSmoke = flag.Bool("desktop-smoke", false, "exercise a native window with temporary settings")

// Cocoa must start on the main thread, before testing launches goroutines.
func TestMain(m *testing.M) {
	flag.Parse()
	if *desktopSmoke {
		if err := smokeDesktop(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("Native desktop passed: preview, cancel, import, filter, select, no-host guard")
	}
	os.Exit(m.Run())
}

func smokeDesktop() error {
	home, err := os.MkdirTemp("", "cratehop-smoke-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	for _, key := range []string{"HOME", "APPDATA", "USERPROFILE", "WEBVIEW2_USER_DATA_FOLDER"} {
		if err := os.Setenv(key, home); err != nil {
			return err
		}
	}
	keyring.MockInit()
	opts := desktopOptions(NewApp())
	result := make(chan string, 1)
	opts.OnDomReady = func(ctx context.Context) {
		runtime.EventsOnce(ctx, "SmokeFinished", func(data ...any) {
			result <- fmt.Sprint(data...)
			runtime.Quit(ctx)
		})
		runtime.WindowExecJS(ctx, desktopSmokeJS)
	}
	timer := time.AfterFunc(45*time.Second, func() {
		fmt.Fprintln(os.Stderr, "Native desktop timed out")
		os.Exit(1)
	})
	defer timer.Stop()
	if err := wails.Run(opts); err != nil {
		return err
	}
	select {
	case report := <-result:
		if report != "ok" {
			return fmt.Errorf("native desktop: %s", report)
		}
		return nil
	default:
		return errors.New("native window closed before completing the checks")
	}
}
