package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/chenjiexu/cratehop/internal/config"
	"github.com/chenjiexu/cratehop/internal/docker"
	"github.com/chenjiexu/cratehop/internal/events"
	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	"github.com/chenjiexu/cratehop/internal/service"
	"github.com/chenjiexu/cratehop/internal/transfer"
)

func (c cli) doctor(ctx context.Context) int {
	host := os.Getenv("DOCKER_HOST")
	if host != "" && !strings.HasPrefix(host, "unix:///") && !strings.HasPrefix(host, "npipe:////./pipe/") {
		fmt.Fprintln(c.diag, "Docker: skipped a non-local endpoint.")
		return 1
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	d, err := docker.NewManager(logger.NewLogger(logger.ERROR))
	if err == nil {
		defer d.Close()
		err = d.PingContext(ctx)
	}
	if ctx.Err() == context.Canceled {
		return 130
	}
	if err != nil {
		fmt.Fprintln(c.diag, "Docker: unavailable. Check the local engine and socket permissions.")
		return 1
	}
	fmt.Fprintln(c.out, "Docker: ready.")
	return 0
}

func (c cli) hosts() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(c.diag, "Cannot read saved hosts. Check the desktop configuration.")
		return 1
	}
	if len(cfg.Hosts) == 0 {
		fmt.Fprintln(c.diag, "No saved hosts. Add a host in CrateHop Desktop.")
		return 0
	}
	for _, h := range cfg.Hosts {
		fmt.Fprintf(c.out, "%s\t%s\n", display(h.ID), display(h.Name))
	}
	return 0
}

func display(text string) string {
	if strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return strconv.Quote(text)
	}
	return text
}

// Never choose a host by position or allow a name to shadow another host's ID.
func hostID(hosts []models.Host, selector string) string {
	if selector == "" {
		return ""
	}
	var id string
	for _, h := range hosts {
		if h.ID == selector || h.Name == selector {
			if id != "" || h.ID == "" {
				return ""
			}
			id = h.ID
		}
	}
	count := 0
	for _, h := range hosts {
		if h.ID == id {
			count++
		}
	}
	if count != 1 {
		return ""
	}
	return id
}

func (c cli) transfer(ctx context.Context, host string, images []models.ImageInfo, opts models.TransferOptions, retryFile string) (code int) {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(c.diag, "Cannot read saved hosts. Check the desktop configuration.")
		return 1
	}
	id := hostID(cfg.Hosts, host)
	if id == "" {
		fmt.Fprintln(c.diag, "Host missing or ambiguous. Run cratehop hosts and choose a unique ID.")
		return 2
	}
	log := logger.NewLogger(logger.ERROR)
	d, err := docker.NewManager(log)
	if err != nil {
		fmt.Fprintln(c.diag, "Cannot initialize Docker. Run cratehop doctor.")
		return 1
	}
	defer d.Close()
	progress := &reporter{out: c.diag, done: make(chan events.TaskCompletedData, 1)}
	mgr := transfer.NewManager(d, progress, log)
	ssh := service.NewSSHService(service.NewHostService(cfg, log), log)
	svc := service.NewTransferService(mgr, ssh)
	if ctx.Err() != nil {
		return 130
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	if retryFile != "" {
		progress.retry, err = createRetryManifest(retryFile, images)
		if err != nil {
			if err == errRetrySize {
				fmt.Fprintln(c.diag, "Retry manifest exceeds 1 MiB. Split the batch before sending.")
				return 2
			}
			fmt.Fprintln(c.diag, "Cannot create --retry-file. Use a new writable path. No images were sent.")
			return 1
		}
		defer func() {
			if err := progress.closeRetry(); err != nil {
				fmt.Fprintln(c.diag, "Cannot update --retry-file. Review the manifest before resending.")
				if code == 0 {
					code = 1
				}
			}
		}()
		if ctx.Err() != nil {
			return 130
		}
	}
	if _, err := svc.StartTransfer(id, images, opts); err != nil {
		fmt.Fprintln(c.diag, "Cannot start transfer. Check saved credentials and transfer options.")
		return 1
	}
	select {
	case result := <-progress.done:
		return c.summary(result)
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := mgr.Shutdown(shutdown); err != nil {
			fmt.Fprintln(c.diag, "Shutdown timed out. Temporary archives may remain.")
		} else {
			fmt.Fprintln(c.diag, "Transfer cancelled.")
		}
		return 130
	}
}

func (c cli) summary(result events.TaskCompletedData) int {
	if result.InventoryError != "" {
		fmt.Fprintln(c.diag, failureHint(result.InventoryError), "No images were sent.")
	}
	fmt.Fprintf(c.out, "Completed %d, skipped %d, failed %d, cancelled %d\n", result.CompletedImages, result.SkippedImages, result.FailedImages, result.CancelledImages)
	if result.CancelledImages != 0 {
		return 130
	}
	if result.FailedImages != 0 {
		return 1
	}
	return 0
}

// Only render validated image names and known status values. Remote command
// output and log messages can contain sensitive connection details.
type reporter struct {
	mu    sync.Mutex
	out   io.Writer
	done  chan events.TaskCompletedData
	retry *retryManifest
}

func (r *reporter) EmitTaskProgress(events.TaskProgressData) {}

func failureHint(message string) string {
	switch {
	case strings.Contains(message, "remote inventory unavailable"):
		return "Check remote Docker access."
	case strings.Contains(message, "host key verification failed"):
		return "Verify the SSH host key independently before updating trust."
	case strings.Contains(message, "SSH connect"):
		return "Check SSH connectivity and credentials."
	case strings.Contains(message, "checksum mismatch"):
		return "Archive verification failed. Retry the transfer."
	case strings.HasPrefix(message, "upload file: scp handshake"):
		return "Check that scp is available in the remote SSH session."
	case strings.HasPrefix(message, "upload file:"):
		return "Check scp, the remote directory permissions and available disk space."
	case strings.HasPrefix(message, "verified upload:"):
		switch {
		case strings.Contains(message, "sha256sum or shasum required"):
			return "Install sha256sum or shasum on the remote host to use --resume."
		case strings.Contains(message, "resume directory busy"):
			return "Wait for the active upload to finish before retrying."
		default:
			return "Check remote directory permissions, disk space and checksum tools."
		}
	case strings.Contains(message, "remote docker load"):
		return "Check remote Docker access and disk space."
	case strings.Contains(message, "pull image"):
		return "Check the tag and local registry access."
	}
	return "Check the last transfer stage and host configuration."
}

func (r *reporter) EmitTaskFailed(data events.TaskFailedData) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fmt.Fprintf(r.out, "%s\t%s\n", data.ImageName, failureHint(data.Error))
}
func (r *reporter) EmitTaskStatusChanged(data events.TaskStatusChangedData) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.retry != nil && (data.NewStatus == string(models.TaskCompleted) || data.NewStatus == string(models.TaskSkipped)) {
		r.retry.acknowledge(data.ImageName)
	}
	fmt.Fprintf(r.out, "%s\t%s\n", data.ImageName, data.NewStatus)
}
func (r *reporter) EmitTaskCompleted(data events.TaskCompletedData) { r.done <- data }
