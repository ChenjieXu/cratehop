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

	"github.com/chenjiexu/cratehop/docker"
	"github.com/chenjiexu/cratehop/logger"
	"github.com/chenjiexu/cratehop/models"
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
	server := &ssh.ServerConfig{NoClientAuth: true}
	server.AddHostKey(signer)
	result := make(chan error, 1)
	go func() { result <- receiveArchive(ln, server, archive.Bytes()) }()
	cfg := defaultSSHConfig()
	cfg.Host = "127.0.0.1"
	cfg.Port = ln.Addr().(*net.TCPAddr).Port
	cfg.HostKeyFingerprint = ssh.FingerprintSHA256(signer.PublicKey())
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

func receiveArchive(ln net.Listener, cfg *ssh.ServerConfig, want []byte) error {
	conn, err := ln.Accept()
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(9 * time.Second))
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
	z, err := gzip.NewReader(ch)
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
	_, err = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{0}))
	return err
}
