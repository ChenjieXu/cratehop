package sshclient

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestExecuteStream(t *testing.T) {
	c := scpClient(t, func(ch ssh.Channel, _ string) error {
		_, err := io.Copy(ch, ch)
		return err
	})
	data := strings.Repeat("test", 1024*1024)
	got, err := c.ExecuteStream("cat", strings.NewReader(data))
	if err != nil || got != data {
		t.Fatalf("received %d bytes: %v", len(got), err)
	}
}

func TestExecuteStreamReadError(t *testing.T) {
	c := scpClient(t, func(ch ssh.Channel, _ string) error {
		_, err := io.Copy(io.Discard, ch)
		return err
	})
	sourceErr := errors.New("archive failed")
	_, err := c.ExecuteStream("cat", iotest.ErrReader(sourceErr))
	if !errors.Is(err, sourceErr) {
		t.Fatalf("lost input error: %v", err)
	}
}

func TestExecuteStreamRemoteExit(t *testing.T) {
	c := scpClient(t, func(ch ssh.Channel, _ string) error {
		_, err := io.WriteString(ch.Stderr(), "early exit")
		return err
	})
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	done := make(chan error, 1)
	go func() {
		got, err := c.ExecuteStream("cat", r)
		if got != "early exit" {
			err = errors.New("lost stderr")
		}
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("expected premature exit: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waiting for blocked local input")
	}
}
