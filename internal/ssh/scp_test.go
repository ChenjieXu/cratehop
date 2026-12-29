package sshclient

import (
	"bufio"
	"context"

	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chenjiexu/cratehop/internal/logger"
	"golang.org/x/crypto/ssh"
)

func listenLocal(t *testing.T) (net.Listener, Config) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln, Config{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, User: "test", AuthMethod: "password", Timeout: 3 * time.Second}
}

// scpClient runs one local SSH session, without relying on the host sshd or Docker.
func scpClient(t *testing.T, receive func(ssh.Channel, string) error) *Client {
	t.Helper()
	ln, cfg := listenLocal(t)
	signer := testSigner(t)
	cfg.HostKeyFingerprint = ssh.FingerprintSHA256(signer.PublicKey())
	server := &ssh.ServerConfig{NoClientAuth: true}
	server.AddHostKey(signer)
	done := make(chan error, 1)
	go func() {
		done <- func() error {
			conn, err := ln.Accept()
			if err != nil {
				return err
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(5 * time.Second))
			s, chans, reqs, err := ssh.NewServerConn(conn, server)
			if err != nil {
				return err
			}
			defer s.Close()
			go ssh.DiscardRequests(reqs)
			ch, ok := <-chans
			if !ok {
				return io.EOF
			}
			stream, requests, err := ch.Accept()
			if err != nil {
				return err
			}
			defer stream.Close()
			req := <-requests
			if req == nil || req.Type != "exec" {
				return fmt.Errorf("missing exec")
			}
			var payload struct{ Command string }
			if err := ssh.Unmarshal(req.Payload, &payload); err != nil {
				return err
			}
			if err := req.Reply(true, nil); err != nil {
				return err
			}
			if err := receive(stream, payload.Command); err != nil {
				return err
			}
			stream.SendRequest("exit-status", false, binary.BigEndian.AppendUint32(nil, 0))
			// Let the peer finish reading the channel before tearing down TCP.
			stream.Close()
			s.Wait()
			return nil
		}()
	}()
	client, err := NewClient(cfg, logger.NewLogger(logger.ERROR))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		client.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return client
}

func archive(t *testing.T, size int) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "image.tar")
	if err := os.WriteFile(name, make([]byte, size), 0600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestSCPUpload(t *testing.T) {
	const size = 8 * 1024 * 1024
	c := scpClient(t, func(ch ssh.Channel, cmd string) error {
		if cmd != "scp -t -- '/tmp/user dir/$img'" {
			return fmt.Errorf("unexpected command %q", cmd)
		}
		ch.Write([]byte{0})
		reader := bufio.NewReader(ch)
		header, err := reader.ReadString('\n')
		if err != nil || header != fmt.Sprintf("C0600 %d image.tar\n", size) {
			return fmt.Errorf("header %q: %v", header, err)
		}
		ch.Write([]byte{0})
		if _, err := io.CopyN(io.Discard, reader, size); err != nil {
			return err
		}
		if b, err := reader.ReadByte(); err != nil || b != 0 {
			return fmt.Errorf("missing end marker")
		}
		ch.Write([]byte{0})
		_, err = io.Copy(io.Discard, reader)
		return err
	})
	var count int
	var last int64
	err := c.UploadFile(archive(t, size), "/tmp/user dir/$img", func(n, total int64) {
		count++
		if total != size || n <= last || n > total {
			t.Errorf("progress %d -> %d/%d", last, n, total)
		}
		last = n
	})
	if err != nil || last != size || count > 32 {
		t.Fatalf("progress calls %d, last %d: %v", count, last, err)
	}
}

func TestSCPRejection(t *testing.T) {
	c := scpClient(t, func(ch ssh.Channel, _ string) error {
		_, err := io.WriteString(ch, "\x01scp: directory unavailable\n")
		return err
	})
	err := c.UploadFile(archive(t, 0), "/tmp/img", nil)
	if err == nil || !strings.Contains(err.Error(), "directory unavailable") {
		t.Errorf("missing reason: %v", err)
	}
}

func TestCloseInterruptsSCP(t *testing.T) {
	ready := make(chan struct{})
	c := scpClient(t, func(ch ssh.Channel, _ string) error {
		close(ready)
		io.Copy(io.Discard, ch)
		return nil
	})
	name := archive(t, 1)
	result := make(chan error, 1)
	go func() { result <- c.UploadFile(name, "/tmp/img", nil) }()
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("no session")
	}
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := c.Close(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	select {
	case err := <-result:
		if err == nil {
			t.Error("upload succeeded after disconnect")
		}
	case <-time.After(time.Second):
		t.Error("upload blocked")
	}
}

func TestHandshakeCancellation(t *testing.T) {
	ln, cfg := listenLocal(t)
	cfg.HostKeyFingerprint = ssh.FingerprintSHA256(testSigner(t).PublicKey())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := NewClientContext(ctx, cfg, logger.NewLogger(logger.ERROR)); done <- err }()
	conn, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Error("unexpected success")
		}
	case <-time.After(time.Second):
		t.Error("handshake blocked")
	}
}

func TestSCPTruncatedArchive(t *testing.T) {
	name := archive(t, 1024)
	c := scpClient(t, func(ch ssh.Channel, _ string) error {
		ch.Write([]byte{0})
		reader := bufio.NewReader(ch)
		if _, err := reader.ReadString('\n'); err != nil {
			return err
		}
		if err := os.Truncate(name, 0); err != nil {
			return err
		}
		ch.Write([]byte{0})
		if n, _ := io.Copy(io.Discard, reader); n != 0 {
			return fmt.Errorf("sent %d bytes after truncation", n)
		}
		return nil
	})
	err := c.UploadFile(name, "/tmp/img", nil)
	if err == nil || !strings.Contains(err.Error(), "failed to read archive") {
		t.Errorf("expected truncated archive error, got %v", err)
	}
}
