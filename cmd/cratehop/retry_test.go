package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/chenjiexu/cratehop/internal/events"
	"github.com/chenjiexu/cratehop/internal/models"
	"github.com/chenjiexu/cratehop/internal/parser"
)

func TestSendDocumentsRetryFile(t *testing.T) {
	code, out, diag := invoke(t, "", "send", "--help")
	if code != 0 || diag != "" || !strings.Contains(out, "retry-file") {
		t.Fatal("a terminal interruption currently leaves no reusable manifest of unfinished images")
	}
}

func TestRejectInvalidRetryOptions(t *testing.T) {
	for _, opts := range [][]string{{"--retry-file="}, {"--retry-file", "-"}, {"--retry-file", " "}, {"--retry-file", "a", "--retry-file", "b"}} {
		code, _, diag := invoke(t, "", append(append([]string{"send", "--host", "test", "--yes"}, opts...), "alpine")...)
		if code != 2 || !strings.Contains(diag, "--retry-file") {
			t.Errorf("invalid retry option not diagnosed: %q, %q", opts, diag)
		}
	}
}

func TestRetryFileForwardedOnlyForSend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "next attempt.txt")
	called := 0
	c := cli{out: io.Discard, diag: io.Discard, send: func(_ context.Context, _ []string, images []models.ImageInfo, opts models.TransferOptions, file string) int {
		called++
		if file != path || len(images) != 1 || !opts.Resume {
			t.Fatalf("unexpected invocation: %q, %v, %+v", file, images, opts)
		}
		return 0
	}}
	if c.run(t.Context(), []string{"send", "--host", "lab", "--yes", "--retry-file", path, "--resume", "alpine", "alpine:latest"}) != 0 || called != 1 {
		t.Fatal("expected one send")
	}
	if c.run(t.Context(), []string{"plan", "--retry-file", path, "alpine"}) != 2 {
		t.Fatal("planning must be read-only")
	}
}

func TestRetryManifestBeforeAndAfterConcurrentEvents(t *testing.T) {
	m, err := parser.ParseManifest("alpine\nx:1\nregistry:5000/repo:tag\nbusybox\napp\nx:1")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "next.txt")
	retry, err := createRetryManifest(path, m.Images)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0600 {
			t.Fatalf("expected private file: %v / %v", st, err)
		}
	}
	if code, out, _ := invoke(t, "", "plan", "--file", path); code != 0 || !strings.HasPrefix(out, "alpine:latest\nx:1\nregistry:5000/repo:tag\nbusybox:latest\napp:latest\n5 image") {
		t.Fatalf("initial retry list: %d %s", code, out)
	}
	r := reporter{retry: retry, out: io.Discard}
	var wg sync.WaitGroup
	for _, e := range []events.TaskStatusChangedData{
		{ImageName: "x:1", NewStatus: "completed"},
		{ImageName: "x:1", NewStatus: "completed"},
		{ImageName: "unknown", NewStatus: "skipped"},
		{ImageName: "busybox:latest", NewStatus: "skipped"},
		{ImageName: "alpine:latest", NewStatus: "failed"},
		{ImageName: "app:latest", NewStatus: "cancelled"},
		{ImageName: "registry:5000/repo:tag", NewStatus: "loading"},
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.EmitTaskStatusChanged(e)
		}()
	}
	wg.Wait()
	check := func() {
		t.Helper()
		code, out, _ := invoke(t, "", "plan", "--file", path)
		if code != 0 || !strings.HasPrefix(out, "alpine:latest\nregistry:5000/repo:tag\napp:latest\n3 image") {
			t.Fatalf("replay: %d %s", code, out)
		}
	}
	check() // A terminated process cannot rely on deferred writes.
	if err := r.closeRetry(); err != nil {
		t.Fatal(err)
	}
	r.EmitTaskStatusChanged(events.TaskStatusChangedData{ImageName: "app:latest", NewStatus: "completed"})
	check()
}

func TestRetryManifestRefusesExistingAndUnreplayableFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.txt")
	if err := os.WriteFile(path, []byte("app"), 0600); err != nil {
		t.Fatal(err)
	}
	images := []models.ImageInfo{{Name: "app", Tag: "latest"}}
	if _, err := createRetryManifest(path, images); err == nil {
		t.Fatal("accepted an existing input")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "app" {
		t.Fatal("the original input changed")
	}
	var refs strings.Builder
	for i := 0; i < parser.MaxEntries; i++ {
		fmt.Fprintf(&refs, "%s%04d\n", strings.Repeat("a", 98), i)
	}
	m, err := parser.ParseManifest(refs.String())
	if err != nil || len(m.Images) != 10000 {
		t.Fatal("bad fixture", err)
	}
	if _, err := createRetryManifest(path+".retry", m.Images); err == nil {
		t.Fatal("canonical :latest tags pushed the list over 1 MiB")
	}
	if _, err := os.Stat(path + ".retry"); !os.IsNotExist(err) {
		t.Fatal("created unusable retry file")
	}
}

func TestRetryWriteFailureIsReported(t *testing.T) {
	retry, err := createRetryManifest(filepath.Join(t.TempDir(), "next.txt"), []models.ImageInfo{{Name: "a", Tag: "latest"}})
	if err != nil {
		t.Fatal(err)
	}
	r := reporter{retry: retry, out: io.Discard}
	if err := retry.file.Close(); err != nil {
		t.Fatal(err)
	}
	r.EmitTaskStatusChanged(events.TaskStatusChangedData{ImageName: "a:latest", NewStatus: "completed"})
	if err := r.closeRetry(); err == nil {
		t.Fatal("lost write error")
	}
}
