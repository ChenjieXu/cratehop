package docker

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/docker/docker/client"
)

func testManager(t *testing.T, handler http.HandlerFunc) *Manager {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	cli, err := client.NewClientWithOpts(client.WithHost("tcp://"+server.Listener.Addr().String()), client.WithVersion("1.47"), client.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cli.Close() })
	return &Manager{client: cli, logger: logger.NewLogger(logger.ERROR)}
}

func TestImageExistsFiltered(t *testing.T) {
	m := testManager(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Query().Get("filters"), "registry:5000/test") {
			t.Error("missing reference filter")
		}
		fmt.Fprint(w, `[{"RepoTags":["registry:5000/test:v1","registry:5000/test:v2"]}]`)
	})
	for name, want := range map[string]bool{"registry:5000/test:v1": true, "registry:5000/test": true, "registry:5000/test:v3": false} {
		if got, err := m.ImageExists(name); err != nil || got != want {
			t.Errorf("%s = %v, %v", name, got, err)
		}
	}
}

func TestPullProgressAndStreamErrors(t *testing.T) {
	for _, failure := range []string{`{"errorDetail":{"message":"denied"}}`, `{"error":"denied"}`} {
		m := testManager(t, func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"id":"a","progressDetail":{"current":1,"total":10}}
{"id":"b","progressDetail":{"current":5,"total":8}}
{"id":"a","progressDetail":{"current":3,"total":12}}
`, failure)
		})
		var got [][2]int64
		err := m.PullImage("alpine:latest", func(current, total int64) { got = append(got, [2]int64{current, total}) })
		if !slices.Equal(got, [][2]int64{{1, 10}, {6, 18}, {8, 20}}) {
			t.Errorf("progress %v", got)
		}
		if err == nil || !strings.Contains(err.Error(), "denied") {
			t.Errorf("expected pull error, got %v", err)
		}
	}
}

func TestSaveArchive(t *testing.T) {
	data := tarFixture(t, strings.Repeat("archive", 1024))
	m := testManager(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, data) })
	path := filepath.Join(t.TempDir(), "archive")
	for _, compressed := range []bool{false, true} {
		var written int64
		if err := m.SaveImage("alpine", path, compressed, func(n int64) { written = n }); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		var src io.Reader = f
		if compressed {
			gz, err := gzip.NewReader(f)
			if err != nil {
				t.Fatal(err)
			}
			src = gz
		}
		got, err := io.ReadAll(src)
		f.Close()
		if err != nil || string(got) != data || written != int64(len(data)) {
			t.Fatalf("length=%d, progress=%d, err=%v", len(got), written, err)
		}
	}
}

func TestBrokenSavePreservesExistingFile(t *testing.T) {
	m := testManager(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		fmt.Fprint(w, "truncated")
	})
	dir := t.TempDir()
	path := filepath.Join(dir, "existing")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.SaveImage("alpine", path, true, nil); err == nil {
		t.Fatal("accepted incomplete stream")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "original" {
		t.Errorf("existing archive damaged: %v", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Errorf("staging file leaked: %v, %v", files, err)
	}
}

func TestCancelledDockerOperations(t *testing.T) {
	archive := tarFixture(t, "archive")
	m := testManager(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1.47/images/create" {
			fmt.Fprint(w, `{"id":"a","progressDetail":{"current":1,"total":10}}`)
			return
		}
		fmt.Fprint(w, archive)
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := m.PullImageContext(ctx, "alpine", func(int64, int64) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("pull = %v", err)
	}
	if _, err := m.ImageExistsContext(ctx, "alpine"); !errors.Is(err, context.Canceled) {
		t.Errorf("exists = %v", err)
	}
	dir := t.TempDir()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	err = m.SaveImageContext(ctx, "alpine", filepath.Join(dir, "archive"), true, func(int64) { stop() })
	if !errors.Is(err, context.Canceled) {
		t.Errorf("save = %v", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Errorf("cancelled save left files: %v, %v", files, err)
	}
}

func TestWriteImageStream(t *testing.T) {
	archive := tarFixture(t, "docker image") + strings.Repeat("\x00", 512)
	m := testManager(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, archive) })
	for _, compress := range []bool{false, true} {
		var out strings.Builder
		if err := m.WriteImageContext(t.Context(), "alpine", &out, compress); err != nil {
			t.Fatal(err)
		}
		var src io.Reader = strings.NewReader(out.String())
		if compress {
			gz, err := gzip.NewReader(src)
			if err != nil {
				t.Fatal(err)
			}
			defer gz.Close()
			src = gz
		}
		if got, err := io.ReadAll(src); err != nil || string(got) != archive {
			t.Errorf("stream %q, %v", got, err)
		}
	}
}

func TestEmptyImageRejected(t *testing.T) {
	m := testManager(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	for _, compress := range []bool{false, true} {
		if err := m.WriteImageContext(t.Context(), "alpine", io.Discard, compress); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("expected empty image error, got %v", err)
		}
	}
}
