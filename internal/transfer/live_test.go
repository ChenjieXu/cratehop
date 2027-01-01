//go:build docker_e2e && !windows

package transfer

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenjiexu/cratehop/internal/docker"
	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
	"github.com/google/uuid"
)

// This opt-in check uses a single local daemon and a generated image.
// No registry, user image, real login or external server is required.
func TestLiveDocker(t *testing.T) {
	host := os.Getenv("DOCKER_HOST")
	if os.Getenv("CRATEHOP_LIVE_DOCKER") != "1" || !strings.HasPrefix(host, "unix:///") {
		t.Skip("requires explicit local DOCKER_HOST and CRATEHOP_LIVE_DOCKER=1")
	}
	dir := resumeDir(t)
	for _, key := range []string{"DOCKER_CONTEXT", "DOCKER_API_VERSION", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH"} {
		t.Setenv(key, "")
	}
	d, err := docker.NewManager(logger.NewLogger(logger.ERROR))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	run := func(input io.Reader, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		c := exec.CommandContext(ctx, "docker", append([]string{"--host", host, "image"}, args...)...)
		c.Stdin = input
		out, err := c.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("docker image %s: %w: %s", args[0], err, out)
		}
		return strings.TrimSpace(string(out)), nil
	}
	name := "cratehop-e2e-" + uuid.NewString()
	tag := name + ":fixture"
	t.Logf("temporary tag %s", tag)
	var root bytes.Buffer
	tw := tar.NewWriter(&root)
	const size = 4 << 20
	if err := tw.WriteHeader(&tar.Header{Name: "fixture", Size: size, Mode: 0600}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.CopyN(tw, rand.Reader, size); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := run(nil, "rm", tag); err != nil {
			t.Log(err)
		}
		if listed, err := run(nil, "ls", "--quiet", tag); err != nil || listed != "" {
			t.Errorf("verify cleanup of %s: %q %v", tag, listed, err)
		}
	})
	if _, err := run(&root, "import", "-", tag); err != nil {
		t.Fatal(err)
	}
	inspect := func() string {
		out, err := run(nil, "inspect", "--format", "{{.Id}} {{json .RootFS.Layers}}", tag)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := inspect()
	t.Logf("original %s", before)
	if ok, err := d.ImageExistsContext(t.Context(), tag); err != nil || !ok {
		t.Fatalf("image lookup: %t %v", ok, err)
	}
	transfer := func(m *Manager, cfg sshclient.Config, opts models.TransferOptions) {
		t.Helper()
		if _, err := m.StartTransfer(singleImage(name, "fixture"), cfg, opts); err != nil {
			t.Fatal(err)
		}
		if !waitUntilDone(m, 35*time.Second) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := m.Shutdown(ctx); err != nil {
				t.Errorf("waiting for cleanup: %v", err)
			}
			t.Fatal("transfer stalled")
		}
		if status := m.GetTaskStatus(); status.CompletedImages != 1 || status.OverallProgress != 100 {
			t.Fatalf("transfer failed: %+v", status)
		}
		if got := inspect(); got != before {
			t.Fatalf("image changed: %s", got)
		}
	}
	cfg, done := loopbackLoad(t, func(r io.Reader) error {
		_, err := run(r, "load")
		return err
	})
	transfer(newTestManager(d), cfg, models.TransferOptions{Stream: true, Compress: true})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	t.Log("gzip stream over SSH: docker load and inspection passed")

	// Exercise the reconnect limit at non-block boundaries with and without
	// compression. Remove the tag before each load and check actual bytes sent.
	for _, tc := range []struct {
		gzip  bool
		drops []int64
	}{
		{false, []int64{1048589}},
		{true, []int64{513, 3<<20 + 17}},
	} {
		receiver := &liveReceiver{dir: dir, run: run, tag: tag, drops: tc.drops}
		m := newTestManager(d)
		m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) {
			receiver.connections++
			return receiver, nil
		}
		opts := models.TransferOptions{Resume: true, Compress: tc.gzip, RemotePath: dir, CleanupAfterLoad: true}
		transfer(m, defaultSSHConfig(), opts)
		if receiver.connections != len(tc.drops)+1 || receiver.sent != receiver.size || receiver.size < size {
			t.Fatalf("unexpected resume: %+v", receiver)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
			t.Fatalf("archive cleanup: %v %v", files, err)
		}
		t.Logf("gzip=%t, interrupted at %v, sent %d bytes total, image ID and rootfs match", tc.gzip, tc.drops, receiver.sent)
	}
}

type liveReceiver struct {
	localReceiver
	dir, tag    string
	connections int
	drops       []int64
	size        int64
	run         func(io.Reader, ...string) (string, error)
}

func (s *liveReceiver) ExecuteStream(cmd string, input io.Reader) (string, error) {
	if s.connections <= len(s.drops) {
		s.failAt = s.drops[s.connections-1] - s.sent
		out, err := s.localReceiver.ExecuteStream(cmd, input)
		if err == errInterrupted {
			return out, io.EOF
		}
		return out, err
	}
	s.failAt = 0
	return s.localReceiver.ExecuteStream(cmd, input)
}
func (s *liveReceiver) Execute(cmd string) (string, error) {
	if !strings.HasPrefix(cmd, "docker load -i ") {
		return s.localReceiver.Execute(cmd)
	}
	files, err := os.ReadDir(s.dir)
	if err != nil || len(files) != 1 {
		return "", fmt.Errorf("archive missing: %v %v", files, err)
	}
	file := filepath.Join(s.dir, files[0].Name())
	if cmd != "docker load -i "+sshclient.ShellQuote(file) {
		return "", fmt.Errorf("invalid path in load")
	}
	st, err := os.Stat(file)
	if err != nil {
		return "", err
	}
	s.size = st.Size()
	if _, err := s.run(nil, "rm", s.tag); err != nil {
		return "", err
	}
	return s.run(nil, "load", "-i", file)
}
