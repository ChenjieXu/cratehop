package transfer

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/chenjiexu/cratehop/internal/events"
	"github.com/chenjiexu/cratehop/internal/models"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
)

const (
	StepPull     = "pulling"
	StepSave     = "saving"
	StepTransfer = "transferring"
	StepLoad     = "loading"
)

// runTasks executes all image transfer tasks with concurrency control.
func runTasks(ctx context.Context, mgr *Manager, images []models.ImageInfo, sshConfig sshclient.Config, options models.TransferOptions) {
	var existing map[string]bool
	var lookupErr error
	if options.SkipExisting && checkPause(ctx, mgr) {
		existing, lookupErr = mgr.inventory(ctx, sshConfig, options)
	}
	if lookupErr == nil && ctx.Err() == nil {
		runWorkers(ctx, mgr, images, sshConfig, options, existing)
	}

	// A failed check is one batch error. Keep the rows retryable without
	// dispatching thousands of jobs or attributing failure to a pull.
	var inventoryError string
	mgr.mu.Lock()
	if ctx.Err() != nil {
		for i := range mgr.taskStatus.Tasks {
			t := &mgr.taskStatus.Tasks[i]
			switch t.Status {
			case models.TaskCompleted, models.TaskSkipped, models.TaskFailed:
				continue
			}
			for j := range t.Steps {
				step := &t.Steps[j]
				if step.Status != models.TaskPending && step.Status != models.TaskCompleted {
					step.Status = models.TaskCancelled
					step.Message = "Cancelled"
				}
			}
			t.Status = models.TaskCancelled
			t.Speed = 0
			mgr.taskStatus.CancelledImages++
		}
	} else if lookupErr != nil {
		inventoryError = lookupErr.Error()
		for i := range mgr.taskStatus.Tasks {
			t := &mgr.taskStatus.Tasks[i]
			t.Status, t.Error = models.TaskFailed, inventoryError
		}
		mgr.taskStatus.FailedImages = len(images)
	}
	mgr.cancel()
	mgr.taskStatus.OverallProgress = CalculateOverallProgress(mgr.taskStatus)
	mgr.taskStatus.EndTime = time.Now()
	mgr.taskStatus.IsRunning = false
	mgr.isRunning = false
	status := mgr.taskStatus
	mgr.mu.Unlock()

	if inventoryError != "" {
		mgr.logger.Error("Batch stopped before transfer: %s", inventoryError)
	}
	duration := status.EndTime.Sub(status.StartTime).Seconds()
	mgr.logger.Info("Transfer completed: %d/%d succeeded, %d failed, %d skipped, %d cancelled (%.1fs)",
		status.CompletedImages, status.TotalImages, status.FailedImages, status.SkippedImages, status.CancelledImages, duration)

	mgr.emitter.EmitTaskCompleted(events.TaskCompletedData{
		TaskID:          status.ID,
		TotalImages:     status.TotalImages,
		CompletedImages: status.CompletedImages,
		FailedImages:    status.FailedImages,
		SkippedImages:   status.SkippedImages,
		CancelledImages: status.CancelledImages,
		InventoryError:  inventoryError,
		Duration:        duration,
	})
}

func runWorkers(ctx context.Context, mgr *Manager, images []models.ImageInfo, sshConfig sshclient.Config, options models.TransferOptions, existing map[string]bool) {
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(len(images), max(1, options.Concurrency)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				transferSingleImage(ctx, mgr, idx, images[idx], sshConfig, options, existing[images[idx].FullName()])
			}
		}()
	}
dispatch:
	for idx := range images {
		select {
		case <-ctx.Done():
			break dispatch
		case jobs <- idx:
		}
	}
	close(jobs)
	wg.Wait()
}

// checkPause blocks the calling goroutine while the manager is paused.
// It returns if the transfer is cancelled via context.
func checkPause(ctx context.Context, mgr *Manager) bool {
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	for mgr.isPaused && ctx.Err() == nil {
		mgr.pauseCond.Wait()
	}
	return ctx.Err() == nil
}

// Close the transport to interrupt a blocked remote command or file write.
func closeOnCancel(ctx context.Context, c SSHClient) func() {
	closeClient := sync.OnceFunc(func() { _ = c.Close() })
	stop := context.AfterFunc(ctx, closeClient)
	return func() { stop(); closeClient() }
}

// Inventory is a read-only snapshot shared by every worker in this batch.
func (m *Manager) inventory(ctx context.Context, cfg sshclient.Config, opts models.TransferOptions) (map[string]bool, error) {
	c, err := m.sshFactory(ctx, cfg, m.logger)
	if err != nil {
		return nil, fmt.Errorf("SSH connect for skip check: %w", err)
	}
	defer closeOnCancel(ctx, c)()
	tags, err := sshclient.ImageTags(c, opts.RemoteDockerPath, cfg.Password, opts.UseSudo)
	if err != nil {
		return nil, err
	}
	existing := make(map[string]bool, len(tags))
	for _, tag := range tags {
		existing[tag] = true
	}
	return existing, nil
}
