package transfer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenjiexu/cratehop/internal/models"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
)

func (j *imageJob) archive(ctx context.Context) (int, error) {
	j.begin(1, models.TaskSaving, "Saving image to archive")
	dir, err := os.MkdirTemp("", "cratehop-*")
	if err != nil {
		return 1, err
	}
	defer os.RemoveAll(dir)
	name := j.archiveName()
	temp := filepath.Join(dir, name)
	var digest string
	if j.opts.Resume {
		defer j.closeVerified()
		digest, err = j.saveVerified(ctx, temp)
	} else {
		err = j.mgr.dockerMgr.SaveImageContext(ctx, j.name, temp, j.opts.Compress, nil)
	}
	if err != nil {
		return 1, fmt.Errorf("save image: %w", err)
	}
	j.progress(1, 100, 0, "Save complete")
	if !checkPause(ctx, j.mgr) {
		return 2, ctx.Err()
	}
	path := j.opts.RemotePath
	if path == "" {
		path = "/tmp"
	}
	remote := path + "/" + name
	j.begin(2, models.TaskTransferring, "Connecting to remote")
	for attempt := 0; ; attempt++ {
		step, err := j.sendArchive(ctx, temp, remote, digest)
		if err == nil || step != 2 || !j.opts.Resume || attempt >= 2 || !retryableUpload(err) {
			return step, err
		}
		j.mgr.logger.Warn("[%d] Interrupted upload, reconnecting (%d/2)", j.idx, attempt+1)
		select {
		case <-ctx.Done():
			return 2, ctx.Err()
		case <-time.After(time.Second << attempt):
		}
		if !checkPause(ctx, j.mgr) {
			return 2, ctx.Err()
		}
	}
}

func (j *imageJob) sendArchive(ctx context.Context, temp, remote, digest string) (int, error) {
	c, err := j.connect(ctx)
	if err != nil {
		return 2, err
	}
	defer closeOnCancel(ctx, c)()
	if j.opts.Resume {
		if err := j.uploadVerified(ctx, c, remote, digest); err != nil {
			return 2, fmt.Errorf("verified upload: %w", err)
		}
	} else {
		j.progress(2, 0, 0, "Uploading archive")
		speed := speedMeter{last: time.Now()}
		if err := c.UploadFile(temp, remote, func(n, total int64) {
			if total > 0 {
				j.progress(2, min(99, 100*float64(n)/float64(total)), speed.measure(n), "Uploading archive")
			}
		}); err != nil {
			return 2, fmt.Errorf("upload file: %w", err)
		}
	}
	j.closeVerified()
	j.progress(2, 100, 0, "Upload complete")
	os.Remove(temp)
	if !checkPause(ctx, j.mgr) {
		return 3, ctx.Err()
	}
	return 3, j.load(c, remote)
}

func (j *imageJob) load(c SSHClient, remote string) error {
	j.begin(3, models.TaskLoading, "Loading image on remote")
	out, err := sshclient.RunDocker(c, j.opts.RemoteDockerPath, "load -i "+sshclient.ShellQuote(remote), j.cfg.Password, j.opts.UseSudo)
	if err != nil {
		if strings.Contains(strings.ToLower(out), "permission denied") {
			return fmt.Errorf("remote docker load: permission denied. Check Docker access or enable Use Sudo for this transfer")
		}
		return fmt.Errorf("remote docker load: %w\nOutput: %s", err, strings.TrimSpace(out))
	}
	j.progress(3, 100, 0, "Load complete")
	if j.opts.CleanupAfterLoad {
		if _, err := c.Execute("rm -f -- " + sshclient.ShellQuote(remote)); err != nil {
			j.mgr.logger.Warn("[%d] Failed to cleanup remote file %s: %v", j.idx, remote, err)
		}
	}
	return nil
}

func (j *imageJob) archiveName() string {
	ext := ".tar"
	if j.opts.Compress {
		ext += ".gz"
	}
	label := sanitizeFileName(j.name)
	if len(label) > 96 {
		label = label[:96]
	}
	return "cratehop-" + label + "-" + j.id + ext
}

func sanitizeFileName(name string) string {
	return strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(name)
}
