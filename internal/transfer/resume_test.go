package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
)

// Run the production shell fragments only against a private test directory.
// Docker is simulated at the load boundary, never invoked by this fixture.
var errInterrupted = errors.New("interrupted transport")

type localReceiver struct {
	mockSSHClient
	failAt       int64
	sent         int64
	loads        int
	corrupt      bool
	afterPublish func() error
}

func shell(cmd string, r io.Reader) (string, error) {
	c := exec.Command("sh", "-c", cmd)
	c.Stdin = r
	out, err := c.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%w: %s", err, out)
	}
	return string(out), nil
}

func (s *localReceiver) Execute(cmd string) (string, error) {
	if strings.HasPrefix(cmd, "docker load -i ") {
		s.loads++
		return "", nil
	}
	out, err := shell(cmd, nil)
	if err == nil && s.afterPublish != nil && strings.Contains(cmd, "mv data.part ") {
		err = s.afterPublish()
	}
	return out, err
}
func (s *localReceiver) ExecuteStream(cmd string, input io.Reader) (string, error) {
	if s.failAt > 0 {
		input = io.LimitReader(input, s.failAt)
	}
	b, err := io.ReadAll(input)
	if err != nil {
		return "", err
	}
	s.sent += int64(len(b))
	if s.corrupt && len(b) > 0 {
		b[0] ^= 1
	}
	out, err := shell(cmd, bytes.NewReader(b))
	if err == nil && s.failAt > 0 {
		return out, errInterrupted
	}
	return out, err
}

type diskSource struct {
	mockDockerManager
	payload []byte
}

func (s *diskSource) WriteImageContext(ctx context.Context, name string, w io.Writer, compress bool) error {
	_, err := w.Write(s.payload)
	return err
}

func resumeBatch(t *testing.T, dir string, data []byte, receiver *localReceiver, clean bool) *models.TaskStatus {
	t.Helper()
	m := newTestManager(&diskSource{payload: data})
	m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) { return receiver, nil }
	opts := models.TransferOptions{Resume: true, RemotePath: dir, CleanupAfterLoad: clean}
	if _, err := m.StartTransfer(singleImage("registry:5000/team/app", "v1"), defaultSSHConfig(), opts); err != nil {
		t.Fatal(err)
	}
	if !waitUntilDone(m, 10*time.Second) {
		m.StopTransfer()
		t.Fatal("resume stalled")
	}
	return m.GetTaskStatus()
}

func resumeDir(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("remote POSIX shell fixture")
	}
	if _, err := exec.LookPath("sha256sum"); err != nil {
		if _, err := exec.LookPath("shasum"); err != nil {
			t.Skip("no SHA-256 command")
		}
	}
	p := filepath.Join(t.TempDir(), "my team's $(false) files")
	if err := os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestResumeAcrossBatches(t *testing.T) {
	dir := resumeDir(t)
	data := bytes.Repeat([]byte("payload"), 100000)
	first := &localReceiver{failAt: 231109}
	if s := resumeBatch(t, dir, data, first, true); s.FailedImages != 1 || first.sent != first.failAt || first.loads != 0 {
		t.Fatalf("interruption %+v %v", s, first)
	}
	next := &localReceiver{}
	if s := resumeBatch(t, dir, data, next, true); s.CompletedImages != 1 || next.sent != int64(len(data))-first.sent || next.loads != 1 {
		t.Fatalf("resume %+v %v", s, next)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("cleanup: %v %v", files, err)
	}
}

func TestResumeRejectsDamagedContent(t *testing.T) {
	dir := resumeDir(t)
	data := bytes.Repeat([]byte("test"), 1024)
	bad := &localReceiver{corrupt: true}
	if s := resumeBatch(t, dir, data, bad, true); s.FailedImages != 1 || bad.loads != 0 || !strings.Contains(s.Tasks[0].Error, "checksum") {
		t.Fatalf("damaged archive: %+v", s)
	}
	next := &localReceiver{}
	if s := resumeBatch(t, dir, data, next, false); s.CompletedImages != 1 || next.sent != int64(len(data)) {
		t.Fatalf("invalid prefix reuse: %+v", s)
	}
}

func TestResumeExclusiveWithStream(t *testing.T) {
	m := newTestManager(&mockDockerManager{})
	if _, err := m.StartTransfer(singleImage("a", "1"), defaultSSHConfig(), models.TransferOptions{Resume: true, Stream: true}); err == nil {
		t.Fatal("mutually exclusive options accepted")
	}
}

func TestResumeHashesDuringExport(t *testing.T) {
	dir := resumeDir(t)
	src := &streamSource{export: func(_ context.Context, w io.Writer, compress bool) error {
		if !compress {
			t.Error("compression option lost")
		}
		_, err := io.WriteString(w, "test archive")
		return err
	}}
	receiver := &localReceiver{}
	m := newTestManager(src)
	m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) { return receiver, nil }
	_, err := m.StartTransfer(singleImage("a", "1"), defaultSSHConfig(), models.TransferOptions{Resume: true, RemotePath: dir, Compress: true})
	if err != nil {
		t.Fatal(err)
	}
	if !waitUntilDone(m, 10*time.Second) || m.GetTaskStatus().CompletedImages != 1 || src.saveCalled != 0 || receiver.sent != 12 {
		t.Fatalf("expected one-pass export: %+v", m.GetTaskStatus())
	}
}

func TestResumeRefusesUnsafePartial(t *testing.T) {
	for _, kind := range []string{"symlink", "hardlink", "busy", "public"} {
		t.Run(kind, func(t *testing.T) {
			dir := resumeDir(t)
			data := []byte("transfer")
			partial := filepath.Join(dir, fmt.Sprintf(".cratehop-%x", sha256.Sum256(data)))
			if err := os.Mkdir(partial, 0700); err != nil {
				t.Fatal(err)
			}
			other := filepath.Join(dir, "keep")
			if err := os.WriteFile(other, []byte("trans"), 0600); err != nil {
				t.Fatal(err)
			}
			var err error
			switch kind {
			case "symlink":
				err = os.Symlink(other, filepath.Join(partial, "data.part"))
			case "hardlink":
				err = os.Link(other, filepath.Join(partial, "data.part"))
			case "public":
				err = os.Chmod(partial, 0755)
			case "busy":
				err = os.Mkdir(filepath.Join(partial, "lock"), 0700)
			}
			if err != nil {
				t.Fatal(err)
			}
			receiver := &localReceiver{}
			if s := resumeBatch(t, dir, data, receiver, true); s.FailedImages != 1 || receiver.loads != 0 || receiver.sent != 0 {
				t.Fatalf("unsafe partial accepted: %+v", s)
			}
			if contents, err := os.ReadFile(other); err != nil || string(contents) != "trans" {
				t.Fatal("unrelated file modified")
			}
		})
	}
}

func TestResumeCanUseShasum(t *testing.T) {
	dir := resumeDir(t)
	bin := t.TempDir()
	for _, cmd := range strings.Fields("sh mkdir rmdir mv cat rm wc id stat uname shasum") {
		path, err := exec.LookPath(cmd)
		if err != nil {
			t.Skipf("%s is missing", cmd)
		}
		if err := os.Symlink(path, filepath.Join(bin, cmd)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	if status := resumeBatch(t, dir, []byte("image"), &localReceiver{}, true); status.CompletedImages != 1 {
		t.Fatalf("fallback failed: %s", status.Tasks[0].Error)
	}
}

func TestResumeRetryPolicy(t *testing.T) {
	if !retryableUpload(remoteFailure("resume directory busy\n", errors.New("exit 75"))) {
		t.Error("disconnect can leave a short-lived lock")
	}
	if retryableUpload(remoteFailure("unsafe resume directory", errors.New("exit 1"))) {
		t.Error("unsafe directory cannot be retried")
	}
	if retryableUpload(errors.New("disk full")) {
		t.Error("disk full cannot be retried")
	}
}

func TestResumeLostPublishAck(t *testing.T) {
	for _, scenario := range []string{"intact", "corrupt", "symlink"} {
		t.Run(scenario, func(t *testing.T) {
			dir := resumeDir(t)
			data := bytes.Repeat([]byte("archive"), 100000)
			r := &localReceiver{}
			dropped := false
			r.afterPublish = func() error {
				if dropped {
					return nil
				}
				files, err := os.ReadDir(dir)
				if err != nil || len(files) != 1 {
					return fmt.Errorf("expected one published file: %v %v", files, err)
				}
				file := filepath.Join(dir, files[0].Name())
				switch scenario {
				case "corrupt":
					err = os.WriteFile(file, make([]byte, len(data)), 0600)
				case "symlink":
					if err = os.Rename(file, file+".other"); err == nil {
						err = os.Symlink(file+".other", file)
					}
				}
				if err != nil {
					return err
				}
				dropped = true
				return io.EOF
			}
			status := resumeBatch(t, dir, data, r, true)
			if !dropped || r.sent != int64(len(data)) {
				t.Fatalf("dropped=%v sent=%d want=%d status=%+v", dropped, r.sent, len(data), status)
			}
			if scenario != "intact" {
				if r.loads != 0 || status.FailedImages != 1 {
					t.Fatalf("loaded unsafe archive: %+v", status)
				}
				return
			}
			if r.loads != 1 || status.CompletedImages != 1 {
				t.Fatalf("loads=%d status=%+v", r.loads, status)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
				t.Fatalf("cleanup: %v %v", files, err)
			}
		})
	}
}

func TestResumeExportDoesNotLeaveAnArchiveAfterHardStop(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows keeps the private name until the handle closes")
	}
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	src := &streamSource{export: func(_ context.Context, w io.Writer, _ bool) error {
		if _, err := io.WriteString(w, "partial"); err != nil {
			return err
		}
		// No cleanup callback can run if the process is killed inside export.
		entries, err := filepath.Glob(filepath.Join(root, "cratehop-*", "*"))
		if err != nil || len(entries) != 0 {
			t.Errorf("hard termination would leave a named archive: %v, %v", entries, err)
		}
		return io.ErrUnexpectedEOF
	}}
	m := newTestManager(src)
	_, err := m.StartTransfer(singleImage("a", "1"), defaultSSHConfig(), models.TransferOptions{Resume: true})
	if err != nil {
		t.Fatal(err)
	}
	if !waitUntilDone(m, 10*time.Second) || m.GetTaskStatus().FailedImages != 1 {
		t.Fatal("failed export did not stop the job")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("staging directory survived normal failure: %v, %v", entries, err)
	}
}
