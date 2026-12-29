package transfer

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
)

type streamSource struct {
	mockDockerManager
	export func(context.Context, io.Writer, bool) error
}

func (s *streamSource) WriteImageContext(ctx context.Context, name string, w io.Writer, compress bool) error {
	return s.export(ctx, w, compress)
}

type streamTarget struct {
	mockSSHClient
	load func(string, io.Reader) (string, error)
}

func (s *streamTarget) ExecuteStream(cmd string, input io.Reader) (string, error) {
	return s.load(cmd, input)
}

func startStream(t *testing.T, src *streamSource, dest *streamTarget) *Manager {
	t.Helper()
	m := newTestManager(src)
	m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) { return dest, nil }
	opts := models.TransferOptions{Stream: true, Compress: true, RemoteDockerPath: "/opt/my docker", CleanupAfterLoad: true}
	if _, err := m.StartTransfer(singleImage("test", "v1"), defaultSSHConfig(), opts); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestStreamNoArchive(t *testing.T) {
	src := &streamSource{export: func(ctx context.Context, w io.Writer, compress bool) error {
		if !compress {
			t.Error("missing compression flag")
		}
		_, err := io.WriteString(w, "payload")
		return err
	}}
	dest := &streamTarget{load: func(cmd string, input io.Reader) (string, error) {
		if cmd != "'/opt/my docker' load" {
			t.Errorf("command %q", cmd)
		}
		got, err := io.ReadAll(input)
		if string(got) != "payload" {
			t.Errorf("payload %q", got)
		}
		return "", err
	}}
	m := startStream(t, src, dest)
	if !waitUntilDone(m, time.Second) {
		t.Fatal("stream stalled")
	}
	s := m.GetTaskStatus()
	if s.CompletedImages != 1 || s.OverallProgress != 100 || src.saveCalled != 0 || dest.uploadCalled != 0 || dest.executeCalled != 0 || dest.closeCalled != 1 {
		t.Fatalf("unexpected stream result %+v", s)
	}
	for _, step := range s.Tasks[0].Steps {
		if step.Status != models.TaskCompleted || step.Progress != 100 {
			t.Errorf("unfinished step %+v", step)
		}
	}
}

func TestStreamErrors(t *testing.T) {
	for _, failure := range []string{"export failed", "remote failed"} {
		t.Run(failure, func(t *testing.T) {
			src := &streamSource{export: func(ctx context.Context, w io.Writer, compress bool) error {
				if failure == "export failed" {
					return errors.New(failure)
				}
				_, err := io.WriteString(w, "blocked")
				return err
			}}
			dest := &streamTarget{load: func(cmd string, input io.Reader) (string, error) {
				if failure == "remote failed" {
					return "remote failed", errors.New("exit 1")
				}
				_, err := io.Copy(io.Discard, input)
				return "", err
			}}
			m := startStream(t, src, dest)
			if !waitUntilDone(m, time.Second) {
				t.Fatal("stream stalled")
			}
			s := m.GetTaskStatus()
			if s.FailedImages != 1 || !strings.Contains(s.Tasks[0].Error, failure) {
				t.Errorf("missing cause: %+v", s)
			}
		})
	}
}

func TestStreamShutdown(t *testing.T) {
	started := make(chan struct{})
	src := &streamSource{export: func(ctx context.Context, w io.Writer, compress bool) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}}
	dest := &streamTarget{load: func(cmd string, input io.Reader) (string, error) {
		_, err := io.Copy(io.Discard, input)
		return "", err
	}}
	m := startStream(t, src, dest)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("no stream")
	}
	if err := m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if s := m.GetTaskStatus(); s.CancelledImages != 1 || s.IsRunning || dest.closeCalled != 1 {
		t.Fatalf("unexpected shutdown %+v", s)
	}
	if _, err := m.StartTransfer(singleImage("x", "1"), defaultSSHConfig(), defaultOptions()); err == nil {
		t.Error("started after shutdown")
	}
}

func TestStreamRejectsSudo(t *testing.T) {
	m := newTestManager(&streamSource{})
	if _, err := m.StartTransfer(singleImage("x", "1"), defaultSSHConfig(), models.TransferOptions{Stream: true, UseSudo: true}); err == nil || !strings.Contains(err.Error(), "sudo") {
		t.Fatalf("expected sudo rejection, got %v", err)
	}
}

func TestShutdownDeadlineAndRetry(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	src := &streamSource{export: func(ctx context.Context, w io.Writer, compress bool) error {
		close(started)
		<-release
		return ctx.Err()
	}}
	dest := &streamTarget{load: func(cmd string, input io.Reader) (string, error) {
		_, err := io.Copy(io.Discard, input)
		return "", err
	}}
	m := startStream(t, src, dest)
	select {
	case <-started:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("no exporter")
	}
	expired, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	err := m.Shutdown(expired)
	close(release)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("shutdown deadline: %v", err)
	}
	ctx, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	if err := m.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown retry: %v", err)
	}
}

func TestStreamRemoteFailureCancelsBlockedExport(t *testing.T) {
	started := make(chan struct{})
	src := &streamSource{export: func(ctx context.Context, w io.Writer, compress bool) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}}
	dest := &streamTarget{load: func(cmd string, input io.Reader) (string, error) {
		<-started
		return "no Docker access", errors.New("exit status 1")
	}}
	m := startStream(t, src, dest)
	if !waitUntilDone(m, time.Second) {
		t.Fatal("exporter remained active after remote exit")
	}
	s := m.GetTaskStatus()
	if s.FailedImages != 1 || !strings.Contains(s.Tasks[0].Error, "no Docker access") {
		t.Fatalf("remote error missing: %+v", s)
	}
}
