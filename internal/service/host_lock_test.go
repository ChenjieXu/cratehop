//go:build darwin || linux || windows || freebsd || netbsd || openbsd || dragonfly || solaris

package service

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/chenjiexu/cratehop/internal/config"
	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	"github.com/zalando/go-keyring"
)

func TestProfileLockAcrossProcesses(t *testing.T) {
	const child = "CRATEHOP_TEST_CONFIG_LOCK"
	if dir := os.Getenv(child); dir != "" {
		// This process is killed by the parent without releasing its lock.
		if dir != os.Getenv("HOME") || dir != os.Getenv("APPDATA") {
			t.Fatal("expected isolated profile")
		}
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		release, err := cfg.Lock(true)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		fmt.Println("locked")
		io.Copy(io.Discard, os.Stdin)
		return
	}
	dir := t.TempDir()
	for _, key := range []string{"HOME", "APPDATA", "USERPROFILE"} {
		t.Setenv(key, dir)
	}
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	log := logger.NewLogger(logger.ERROR)
	svc := NewHostService(cfg, log)
	ssh := NewSSHService(svc, log)
	saved, err := svc.AddHost(models.Host{Host: "a.example", AuthMethod: "password", Password: "first"})
	if err != nil {
		t.Fatal(err)
	}

	// Concurrent password readers can proceed, but a writer cannot replace
	// the endpoint until every reader has finished gathering credentials.
	unlock, err := cfg.Lock(false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ssh.resolveHost(saved.ID); err != nil {
		t.Error(err)
	}
	if err := svc.UpdateSettings(9, "INFO"); !errors.Is(err, config.ErrBusy) {
		t.Errorf("settings write during read: %v", err)
	}
	unlock()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProfileLockAcrossProcesses$")
	cmd.Env = append(os.Environ(), child+"="+dir)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || line != "locked\n" {
		t.Fatal("child could not lock config", err)
	}

	check := func(action string, err error) {
		t.Helper()
		if !errors.Is(err, config.ErrBusy) {
			t.Errorf("%s during another process's write: %v", action, err)
		}
	}
	_, err = ssh.resolveHost(saved.ID)
	check("read password", err)
	saved.Password = "other"
	check("update host", svc.UpdateHost(saved))
	check("delete host", svc.DeleteHost(saved.ID))
	_, err = svc.AddHost(saved)
	check("add host", err)
	check("change settings", svc.UpdateSettings(11, "WARN"))
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	cmd.Wait()
	if ctx.Err() != nil {
		t.Fatal("lock acquisition blocked")
	}
	if h, err := ssh.resolveHost(saved.ID); err != nil || h.Password != "first" {
		t.Fatal("credential changed or lock persisted after process exit", err)
	}
	if err := svc.UpdateSettings(20, "DEBUG"); err != nil {
		t.Fatal(err)
	}
}
