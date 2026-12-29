package transfer

import (
	"context"
	"fmt"
	"time"

	"github.com/chenjiexu/cratehop/internal/events"
	"github.com/chenjiexu/cratehop/internal/models"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
)

// imageJob owns the pipeline for one image. Only status snapshots are shared.
type imageJob struct {
	mgr      *Manager
	idx      int
	id, name string
	cfg      sshclient.Config
	opts     models.TransferOptions
}

func transferSingleImage(ctx context.Context, mgr *Manager, idx int, img models.ImageInfo, cfg sshclient.Config, opts models.TransferOptions, skip bool, lookupErr error) {
	if !checkPause(ctx, mgr) {
		return
	}
	mgr.mu.RLock()
	id := mgr.taskStatus.Tasks[idx].ID
	mgr.mu.RUnlock()
	j := imageJob{mgr: mgr, idx: idx, id: id, name: img.FullName(), cfg: cfg, opts: opts}
	if lookupErr != nil {
		j.fail(ctx, 0, lookupErr)
		return
	}
	if skip {
		j.status(models.TaskSkipped)
		return
	}
	mgr.logger.Info("[%d] Starting transfer for %s", idx, j.name)
	if err := j.pull(ctx); err != nil {
		j.fail(ctx, 0, err)
		return
	}
	if !checkPause(ctx, mgr) {
		return
	}
	transfer := j.archive
	if opts.Stream {
		transfer = j.stream
	}
	if step, err := transfer(ctx); err != nil {
		j.fail(ctx, step, err)
		return
	}
	j.status(models.TaskCompleted)
	mgr.logger.Info("[%d] Transfer completed for %s", idx, j.name)
}

func (j *imageJob) status(status models.TaskStatusType) {
	m := j.mgr
	m.mu.Lock()
	t := &m.taskStatus.Tasks[j.idx]
	old := t.Status
	t.Status = status
	switch status {
	case models.TaskFailed:
		m.taskStatus.FailedImages++
		m.updateProgress(t, 0, 0)
	case models.TaskSkipped:
		m.taskStatus.SkippedImages++
		m.updateProgress(t, 100, 0)
	case models.TaskCompleted:
		m.taskStatus.CompletedImages++
	}
	m.mu.Unlock()
	m.emitter.EmitTaskStatusChanged(events.TaskStatusChangedData{TaskID: j.id, ImageName: j.name, OldStatus: string(old), NewStatus: string(status)})
}

func (j *imageJob) fail(ctx context.Context, idx int, err error) {
	if ctx.Err() != nil {
		return
	}
	m := j.mgr
	m.logger.Error("[%d] %s failed: %v", j.idx, j.name, err)
	m.mu.Lock()
	t := &m.taskStatus.Tasks[j.idx]
	t.Error = err.Error()
	step := &t.Steps[idx]
	step.Status, step.Progress, step.Message = models.TaskFailed, 0, err.Error()
	for i := range t.Steps {
		s := &t.Steps[i]
		if s.Status == models.TaskSaving || s.Status == models.TaskTransferring || s.Status == models.TaskLoading {
			s.Status = models.TaskCancelled
			s.Message = "Interrupted"
		}
	}
	m.mu.Unlock()
	j.status(models.TaskFailed)
	m.emitter.EmitTaskFailed(events.TaskFailedData{TaskID: j.id, ImageName: j.name, Error: err.Error()})
}

func (j *imageJob) begin(idx int, status models.TaskStatusType, msg string) {
	j.status(status)
	j.progress(idx, 0, 0, msg)
}

// Progress reports the current step as a percentage and the aggregate across four stages.
func (j *imageJob) progress(idx int, pct float64, speed int64, msg string) {
	m := j.mgr
	m.mu.Lock()
	t := &m.taskStatus.Tasks[j.idx]
	step := &t.Steps[idx]
	step.Progress, step.Message, step.Status = pct, msg, t.Status
	if pct == 100 {
		step.Status = models.TaskCompleted
	}
	overall := (100*float64(idx) + pct) / 4
	m.updateProgress(t, overall, speed)
	event := events.TaskProgressData{TaskID: j.id, ImageName: j.name, Step: step.Name, Progress: overall, Speed: speed, Message: msg}
	m.mu.Unlock()
	m.emitter.EmitTaskProgress(event)
}

func (j *imageJob) pull(ctx context.Context) error {
	j.begin(0, models.TaskPulling, "Checking local image")
	exists, err := j.mgr.dockerMgr.ImageExistsContext(ctx, j.name)
	if err != nil {
		return fmt.Errorf("check local image: %w", err)
	}
	if !exists {
		if !checkPause(ctx, j.mgr) {
			return ctx.Err()
		}
		j.progress(0, 0, 0, "Pulling image")
		var last time.Time
		err = j.mgr.dockerMgr.PullImageContext(ctx, j.name, func(current, total int64) {
			if total > 0 && time.Since(last) >= 100*time.Millisecond {
				last = time.Now()
				j.progress(0, min(99, 100*float64(current)/float64(total)), 0, "Pulling image")
			}
		})
		if err != nil {
			return fmt.Errorf("pull image: %w", err)
		}
	}
	j.progress(0, 100, 0, "Pull complete")
	return nil
}

func (j *imageJob) connect(ctx context.Context) (SSHClient, error) {
	c, err := j.mgr.sshFactory(ctx, j.cfg, j.mgr.logger)
	if err != nil {
		return nil, fmt.Errorf("SSH connect: %w", err)
	}
	return c, nil
}
