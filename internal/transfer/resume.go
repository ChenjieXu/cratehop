package transfer

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
	"golang.org/x/crypto/ssh"
)

var errResumeBusy = errors.New("resume directory busy")

// A lost connection can leave the previous session finishing an append.
// Never break its lock or retry a permission, disk or checksum error.
func retryableUpload(err error) bool {
	var missing *ssh.ExitMissingError
	var network net.Error
	return errors.Is(err, errResumeBusy) || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) ||
		errors.As(err, &missing) || errors.As(err, &network)
}

// Hash the exported bytes, including gzip framing, in the same pass that
// writes the job-private file. Only a reused prefix needs a separate read.
func (j *imageJob) saveVerified(ctx context.Context, filename string) (string, error) {
	src, ok := j.mgr.dockerMgr.(imageExporter)
	if !ok {
		return "", errors.New("Docker client cannot export to a writer")
	}
	f, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	err = src.WriteImageContext(ctx, j.name, io.MultiWriter(f, h), j.opts.Compress)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func prefixDigest(ctx context.Context, f *os.File, size int64) (string, error) {
	source := io.LimitReader(f, size)
	h := sha256.New()
	buf := make([]byte, 256<<10)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := source.Read(buf)
		h.Write(buf[:n])
		total += int64(n)
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	if total != size {
		return "", io.ErrUnexpectedEOF
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// Keep resumable data in a private, content-addressed directory. Every
// command checks ownership and symlinks again before touching the partial.
// Use a directory lock for POSIX shells and release it on disconnect.
const archiveChecks = `
set -eu
umask 077
if command -v sha256sum >/dev/null; then
  checksum() { sha256sum; }
elif command -v shasum >/dev/null; then
  checksum() { shasum -a 256; }
else
  echo 'sha256sum or shasum required' >&2
  exit 1
fi
case "$(uname -s)" in
  Darwin) dir_mode() { stat -f '%u:%Lp' .; }
          file_mode() { stat -f '%u:%l:%Lp' "$1"; } ;;
  *) dir_mode() { stat -c '%u:%a' .; }
     file_mode() { stat -c '%u:%h:%a' "$1"; } ;;
esac
private_file() {
  test ! -L "$1" && test -f "$1" && test "$(file_mode "$1")" = "$(id -u):1:600"
}
verify() {
  test "$2" -eq "$total" || { echo 'incomplete archive' >&2; exit 1; }
  actual=$(checksum < "$1")
  test "${actual%% *}" = "$digest" || { echo 'archive checksum mismatch' >&2; exit 1; }
}
`

// A disconnect after mv can lose the success response. Recheck only
// this job's unique destination before creating another partial directory.
const checkPublished = `
if test -e "$final" || test -L "$final"; then
  private_file "$final" || { echo 'unsafe published archive' >&2; exit 1; }
  verify "$final" "$(wc -c < "$final")"
  echo published
  exit 0
fi
`

const guardPartial = `
if ! mkdir "$dir" 2>/dev/null; then
  test -d "$dir" && test ! -L "$dir" || exit 1
fi
cd "$dir"
test "$(dir_mode)" = "$(id -u):700" || { echo 'unsafe resume directory' >&2; exit 1; }
mkdir lock 2>/dev/null || { echo 'resume directory busy' >&2; exit 75; }
trap 'rmdir lock' EXIT
trap 'exit 1' HUP INT TERM
test ! -L data.part || exit 1
n=0
if test -e data.part; then
  private_file data.part || { echo 'unsafe partial archive' >&2; exit 1; }
  n=$(wc -c < data.part)
fi
`

func remoteFailure(out string, err error) error {
	if err == nil {
		return nil
	}
	out = strings.TrimSpace(out)
	switch out {
	case "":
		return err
	case errResumeBusy.Error():
		return errResumeBusy
	default:
		return fmt.Errorf("%w (%s)", err, out)
	}
}

func (j *imageJob) uploadVerified(ctx context.Context, c SSHClient, local, remote, digest string) error {
	stream, ok := c.(streamExecutor)
	if !ok {
		return fmt.Errorf("SSH client cannot resume uploads")
	}
	f, err := os.Open(local)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	total := info.Size()
	if total <= 0 {
		return io.ErrUnexpectedEOF
	}
	// Keep the absolute destination intact even if its parents contain symlinks.
	dir := remote[:strings.LastIndexByte(remote, '/')] + "/.cratehop-" + digest
	checks := fmt.Sprintf("dir=%s\nfinal=%s\ntotal=%d\ndigest=%s", sshclient.ShellQuote(dir), sshclient.ShellQuote(remote), total, sshclient.ShellQuote(digest)) + archiveChecks
	guard := checks + guardPartial
	out, err := c.Execute(checks + checkPublished + guardPartial + `
echo "$n"
if test "$n" -gt 0; then checksum < data.part; fi`)
	if err != nil {
		return remoteFailure(out, err)
	}
	if strings.TrimSpace(out) == "published" {
		return nil
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return errors.New("empty resume response")
	}
	n, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || n < 0 || (n > 0 && len(fields) != 3) || (n == 0 && len(fields) != 1) {
		return errors.New("invalid resume response")
	}
	offset := int64(0)
	if n > 0 && n <= total {
		prefix := digest
		if n < total {
			prefix, err = prefixDigest(ctx, f, n)
			if err != nil {
				return err
			}
		}
		if prefix == fields[1] {
			offset = n
		}
	}
	if offset > 0 {
		j.progress(2, min(99, 100*float64(offset)/float64(total)), 0, fmt.Sprintf("Resuming upload at %d bytes", offset))
		j.mgr.logger.Info("[%d] Reusing %d verified bytes", j.idx, offset)
	}
	if offset < total {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return err
		}
		// Refuse to overwrite a different worker's newly appended bytes.
		cmd := guard + fmt.Sprintf("\ntest \"$n\" -eq %d\n", n)
		if offset == 0 {
			cmd += "rm -f data.part\n"
		}
		cmd += "cat >> data.part"
		reader := &resumeReader{file: f, job: j, total: total, offset: offset, meter: speedMeter{last: time.Now()}}
		out, err = stream.ExecuteStream(cmd, reader)
		reader.stop()
		if err != nil {
			return remoteFailure(out, err)
		}
	}
	j.progress(2, 99, 0, "Verifying archive")
	// Publish only a complete verified file, with a unique per-job name.
	out, err = c.Execute(guard + fmt.Sprintf(`
verify data.part "$n"
test ! -e "$final" && test ! -L "$final" || exit 1
mv data.part "$final"
rmdir lock
trap - EXIT
cd ..
rmdir %s 2>/dev/null || :
`, sshclient.ShellQuote(path.Base(dir))))
	return remoteFailure(out, err)
}

type resumeReader struct {
	mu                  sync.Mutex
	stopped             bool
	file                *os.File
	job                 *imageJob
	total, offset, sent int64
	meter               speedMeter
}

func (r *resumeReader) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return 0, io.ErrClosedPipe
	}
	n, err := r.file.Read(p)
	r.sent += int64(n)
	if time.Since(r.meter.last) >= 100*time.Millisecond {
		r.job.progress(2, min(99, 100*float64(r.offset+r.sent)/float64(r.total)), r.meter.measure(r.sent), "Uploading archive")
	}
	return n, err
}

// A failed SSH command may return while the stdin copier is still running.
// Prevent late callbacks from updating the next transfer's progress.
func (r *resumeReader) stop() {
	r.mu.Lock()
	r.stopped = true
	r.mu.Unlock()
}
