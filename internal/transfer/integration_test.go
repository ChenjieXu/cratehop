package transfer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chenjiexu/cratehop/internal/docker"
	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
)

// Exercise both SDKs and the actual transfer pipeline. Only the Docker
// endpoints are fixtures. Never connect to the developer's Docker socket.
func TestStreamOverLoopback(t *testing.T) {
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	payload := make([]byte, 4<<20)
	if _, err := rand.Read(payload); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: "fixture", Mode: 0600, Size: int64(len(payload))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/_ping"):
			w.Header().Set("API-Version", "1.47")
			fmt.Fprint(w, "OK")
		case strings.HasSuffix(r.URL.Path, "/images/json"):
			fmt.Fprint(w, `[{"RepoTags":["fixture:latest"]}]`)
		case strings.HasSuffix(r.URL.Path, "/images/get"):
			w.Write(archive.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()
	t.Setenv("DOCKER_HOST", "tcp://"+api.Listener.Addr().String())
	t.Setenv("DOCKER_API_VERSION", "1.47")
	t.Setenv("DOCKER_CERT_PATH", "")
	t.Setenv("DOCKER_TLS_VERIFY", "")
	d, err := docker.NewManager(logger.NewLogger(logger.ERROR))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	cfg, result := loopbackLoad(t, func(input io.Reader) error {
		want := archive.Bytes()
		z, err := gzip.NewReader(input)
		if err != nil {
			return err
		}
		defer z.Close()
		got, err := io.ReadAll(io.LimitReader(z, int64(len(want)+1)))
		if err != nil {
			return err
		}
		if !bytes.Equal(got, want) {
			return fmt.Errorf("archive differs after transport")
		}
		return nil
	})
	m := newTestManager(d)
	if _, err := m.StartTransfer(singleImage("fixture", "latest"), cfg, models.TransferOptions{Stream: true, Compress: true}); err != nil {
		t.Fatal(err)
	}
	if !waitUntilDone(m, 10*time.Second) {
		m.StopTransfer()
		t.Fatal("stream stalled")
	}
	if s := m.GetTaskStatus(); s.CompletedImages != 1 || s.OverallProgress != 100 {
		t.Fatalf("stream failed: %+v", s)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

// Accept one authenticated docker load on a temporary loopback socket.
func loopbackLoad(t *testing.T, load func(io.Reader) error) (sshclient.Config, <-chan error) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	password := uuid.NewString()
	server := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if string(p) != password {
			return nil, fmt.Errorf("invalid fixture password")
		}
		return nil, nil
	}}
	server.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		defer close(result)
		result <- receiveArchive(ln, server, load)
	}()

	t.Cleanup(func() {
		ln.Close()
		// Join the receiver even on early test failure, before removing the image.
		for range result {
		}
	})
	cfg := defaultSSHConfig()
	cfg.Password = password
	cfg.Host = "127.0.0.1"
	cfg.Port = ln.Addr().(*net.TCPAddr).Port
	cfg.HostKeyFingerprint = ssh.FingerprintSHA256(signer.PublicKey())
	return cfg, result
}

func receiveArchive(ln net.Listener, cfg *ssh.ServerConfig, load func(io.Reader) error) error {
	conn, err := ln.Accept()
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(30 * time.Second))
	server, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return err
	}
	defer server.Close()
	go ssh.DiscardRequests(reqs)
	session, ok := <-chans
	if !ok {
		return io.ErrUnexpectedEOF
	}
	ch, commands, err := session.Accept()
	if err != nil {
		return err
	}
	defer ch.Close()
	req, ok := <-commands
	var exec struct{ Command string }
	if !ok || req.Type != "exec" || ssh.Unmarshal(req.Payload, &exec) != nil || exec.Command != "docker load" {
		return fmt.Errorf("unexpected remote command")
	}
	if err := req.Reply(true, nil); err != nil {
		return err
	}
	if err := load(ch); err != nil {
		return err
	}
	_, err = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{0}))
	return err
}
