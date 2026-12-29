package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/chenjiexu/cratehop/internal/models"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
)

type imageExporter interface {
	WriteImageContext(context.Context, string, io.Writer, bool) error
}

type streamExecutor interface {
	ExecuteStream(cmd string, stdin io.Reader) (string, error)
}

func (j *imageJob) stream(ctx context.Context) (int, error) {
	src, ok := j.mgr.dockerMgr.(imageExporter)
	if !ok {
		return 1, fmt.Errorf("Docker client cannot stream images")
	}
	j.begin(1, models.TaskSaving, "Preparing image stream")
	c, err := j.connect(ctx)
	if err != nil {
		return 2, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer closeOnCancel(ctx, c)()
	dest, ok := c.(streamExecutor)
	if !ok {
		return 2, fmt.Errorf("SSH client cannot stream images")
	}
	binary := j.opts.RemoteDockerPath
	if binary == "" {
		binary = "docker"
	}
	j.begin(2, models.TaskTransferring, "Streaming image to docker load")

	// io.Pipe has no internal buffer. A slow SSH receiver throttles export.
	r, w := io.Pipe()
	exported := make(chan error)
	go func() {
		dst := &streamProgress{Writer: w, job: j, meter: speedMeter{last: time.Now()}}
		err := src.WriteImageContext(ctx, j.name, dst, j.opts.Compress)
		if err == nil {
			j.progress(1, 100, 0, "Export complete")
			j.progress(2, 100, 0, "Stream sent")
			j.begin(3, models.TaskLoading, "Waiting for remote docker load")
		}
		w.CloseWithError(err)
		if err != nil {
			cancel()
		}
		exported <- err
	}()

	out, loadErr := dest.ExecuteStream(sshclient.ShellQuote(binary)+" load", r)
	// Unblock both a pending pipe write and a pending Docker read on early exit.
	r.Close()
	cancel()
	exportErr := <-exported
	if loadErr != nil {
		loadErr = fmt.Errorf("remote docker load: %w\nOutput: %s", loadErr, strings.TrimSpace(out))
	}
	if exportErr != nil {
		if loadErr != nil && (errors.Is(exportErr, io.ErrClosedPipe) || errors.Is(exportErr, context.Canceled)) {
			return 3, loadErr
		}
		return 1, errors.Join(fmt.Errorf("export image: %w", exportErr), loadErr)
	}
	if loadErr != nil {
		return 3, loadErr
	}
	j.progress(3, 100, 0, "Load complete")
	return 3, nil
}

// Docker does not provide the final archive size. Report bytes and speed
// without estimating a percentage from the uncompressed image metadata.
type streamProgress struct {
	io.Writer
	job   *imageJob
	meter speedMeter
	bytes int64
}

func (w *streamProgress) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	w.bytes += int64(n)
	if time.Since(w.meter.last) >= 100*time.Millisecond {
		w.job.progress(2, 0, w.meter.measure(w.bytes), fmt.Sprintf("Streaming image: %d bytes", w.bytes))
	}
	return n, err
}
