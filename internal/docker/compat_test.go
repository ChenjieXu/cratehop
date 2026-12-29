package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/chenjiexu/cratehop/internal/logger"
)

func tarFixture(t *testing.T, data string) string {
	t.Helper()
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	if err := tw.WriteHeader(&tar.Header{Name: "blobs/sha256/fixture", Mode: 0600, Size: int64(len(data))}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(tw, data); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestDamagedExport(t *testing.T) {
	valid := tarFixture(t, strings.Repeat("x", 4096))
	for name, data := range map[string]string{
		"daemon error":     `{"error":"storage failed"}`,
		"bad checksum":     "!" + valid[1:],
		"truncated member": valid[:1024],
		"missing trailer":  valid[:len(valid)-1024],
		"missing block":    valid[:len(valid)-512],
		"error suffix":     valid + `{"error":"stream failed"}`,
		"no members":       strings.Repeat("\x00", 1024),
	} {
		t.Run(name, func(t *testing.T) {
			m := testManager(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, data) })
			if err := m.WriteImageContext(t.Context(), "alpine", io.Discard, true); err == nil {
				t.Error("accepted corrupted stream")
			}
			path := filepath.Join(t.TempDir(), "backup")
			if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := m.SaveImage("alpine", path, false, nil); err == nil {
				t.Error("published corrupted file")
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != "original" {
				t.Error("existing backup overwritten")
			}
		})
	}
}

func TestLocalImageTags(t *testing.T) {
	m := testManager(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"RepoTags":["","<none>:<none>","registry:5000/app:v2","registry:5000/app","app:","registry:5000/app@sha256:deaf","broken ref:v1"]}]`)
	})
	images, err := m.GetLocalImages()
	if err != nil || len(images) != 3 || images[0].FullName() != "registry:5000/app:v2" || images[1].FullName() != "registry:5000/app:latest" || images[2].FullName() != "app:latest" {
		t.Errorf("images=%+v err=%v", images, err)
	}
	if ok, err := m.ImageExists("registry:5000/app:latest"); err != nil || !ok {
		t.Errorf("latest: %v, %v", ok, err)
	}
	if ok, err := m.ImageExists("registry:5000/app:v3"); err != nil || ok {
		t.Errorf("nonexistent tag: %v, %v", ok, err)
	}
}

func TestExplicitEmptyTag(t *testing.T) {
	archive := tarFixture(t, "image")
	m := testManager(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case strings.HasSuffix(r.URL.Path, "/images/create"):
			if q.Get("tag") != "latest" || q.Get("fromImage") != "registry:5000/app" {
				t.Errorf("pull query %v", q)
			}
			fmt.Fprint(w, `{"status":"pulled"}`)
		case strings.HasSuffix(r.URL.Path, "/images/get"):
			if q.Get("names") != "registry:5000/app:latest" {
				t.Errorf("export query %v", q)
			}
			io.WriteString(w, archive)
		}
	})
	if err := m.PullImage("registry:5000/app:", nil); err != nil {
		t.Error(err)
	}
	if err := m.WriteImageContext(context.Background(), "registry:5000/app:", io.Discard, false); err != nil {
		t.Error(err)
	}
}

func TestDockerEnvHost(t *testing.T) {
	t.Setenv("DOCKER_HOST", "tcp://127.0.0.1:12345")
	t.Setenv("DOCKER_CONTEXT", "desktop-linux")
	t.Setenv("DOCKER_API_VERSION", "1.47")
	t.Setenv("DOCKER_CERT_PATH", "")
	t.Setenv("DOCKER_TLS_VERIFY", "")
	m, err := NewManager(logger.NewLogger(logger.ERROR))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.client.DaemonHost() != "tcp://127.0.0.1:12345" || m.client.ClientVersion() != "1.47" {
		t.Error("explicit Docker SDK settings overridden")
	}
}

func TestDesktopSelection(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix socket fixture")
	}
	dir, err := os.MkdirTemp("/tmp", "cratehop-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	t.Setenv("HOME", dir)
	t.Setenv("DOCKER_CONFIG", "")
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("DOCKER_HOST", "")
	cfg := filepath.Join(dir, ".docker")
	path := filepath.Join(cfg, "run", "docker.sock")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	put := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	defaultSock := filepath.Join(dir, "default")
	put(filepath.Join(cfg, "config.json"), `{"currentContext":"desktop-linux"}`)
	meta := filepath.Join(cfg, "contexts", "meta", fmt.Sprintf("%x", sha256.Sum256([]byte("desktop-linux"))), "meta.json")
	check := func(want string) {
		t.Helper()
		if got := desktopHost(defaultSock); got != want {
			t.Errorf("desktop host=%q want=%q", got, want)
		}
	}
	check("")
	put(meta, `{"Name":"desktop-linux","Endpoints":{"docker":{"Host":"ssh://unrelated"}}}`)
	check("")
	host := "unix://" + path
	put(meta, fmt.Sprintf(`{"Name":"desktop-linux","Endpoints":{"docker":{"Host":%q}}}`, host))
	check(host)
	t.Setenv("DOCKER_CONTEXT", "remote")
	check("")
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("DOCKER_HOST", "tcp://localhost:1234")
	check("")
	t.Setenv("DOCKER_HOST", "")
	put(defaultSock, "exists")
	check("")
}

type observedWriter struct {
	calls   int
	written int
}

func (w *observedWriter) Write(p []byte) (int, error) {
	w.calls++
	w.written += len(p)
	return len(p), nil
}

func TestExportWriteBatching(t *testing.T) {
	data := tarFixture(t, strings.Repeat("x", 1<<20))
	m := testManager(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, data) })
	var dst observedWriter
	if err := m.WriteImageContext(t.Context(), "alpine", &dst, false); err != nil {
		t.Fatal(err)
	}
	t.Logf("streamed %d bytes with %d writes", dst.written, dst.calls)
	if dst.written != len(data) || dst.calls > 32 {
		t.Fatalf("streamed %d bytes with %d writes", dst.written, dst.calls)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestExportReportsWriterFailure(t *testing.T) {
	data := tarFixture(t, "x")
	m := testManager(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, data) })
	for _, compress := range []bool{true, false} {
		if err := m.WriteImageContext(t.Context(), "alpine", failingWriter{}, compress); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("compress=%t: %v", compress, err)
		}
	}
}
