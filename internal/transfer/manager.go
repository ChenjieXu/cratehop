package transfer

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/chenjiexu/cratehop/internal/events"
	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
	"github.com/google/uuid"
)

// Manager coordinates the transfer of Docker images between hosts.
type Manager struct {
	dockerMgr  DockerManager
	emitter    EventEmitter
	logger     *logger.Logger
	mu         sync.RWMutex
	taskStatus *models.TaskStatus
	cancel     context.CancelFunc
	isRunning  bool
	closed     bool
	done       chan struct{}
	isPaused   bool
	pauseCond  *sync.Cond
	sshFactory SSHClientFactory
}

// NewManager creates a new transfer Manager.
func NewManager(dockerMgr DockerManager, emitter EventEmitter, log *logger.Logger) *Manager {
	mgr := &Manager{
		dockerMgr:  dockerMgr,
		emitter:    emitter,
		logger:     log,
		sshFactory: defaultSSHFactory,
	}
	mgr.pauseCond = sync.NewCond(&mgr.mu)
	return mgr
}

// StartTransfer begins transferring the given images to a remote host.
// It returns the initial TaskStatus and an error if the transfer cannot be started.
func (m *Manager) StartTransfer(images []models.ImageInfo, sshConfig sshclient.Config, options models.TransferOptions) (*models.TaskStatus, error) {
	if options.Resume && options.Stream {
		return nil, fmt.Errorf("resuming requires archive mode")
	}
	if options.UseSudo && options.Stream {
		return nil, fmt.Errorf("streaming cannot use sudo: choose archive mode or disable sudo")
	}
	if len(images) == 0 {
		return nil, fmt.Errorf("no images selected")
	}
	images = append([]models.ImageInfo(nil), images...)
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, fmt.Errorf("transfer manager is shut down")
	}
	if m.isRunning {
		m.mu.Unlock()
		return nil, fmt.Errorf("a transfer is already in progress")
	}

	taskID := uuid.New().String()
	tasks := make([]models.ImageTask, len(images))
	for i, img := range images {
		tasks[i] = models.ImageTask{
			ID:        fmt.Sprintf("%s-%d", taskID, i),
			ImageName: img.Name,
			ImageTag:  img.Tag,
			Status:    models.TaskPending,
			Progress:  0,
			Steps: []models.StepStatus{
				{Name: StepPull, Status: models.TaskPending},
				{Name: StepSave, Status: models.TaskPending},
				{Name: StepTransfer, Status: models.TaskPending},
				{Name: StepLoad, Status: models.TaskPending},
			},
		}
	}

	status := &models.TaskStatus{
		ID:          taskID,
		TotalImages: len(images),
		Tasks:       tasks,
		StartTime:   time.Now(),
		IsRunning:   true,
	}

	m.taskStatus = status
	m.isRunning = true
	m.isPaused = false

	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	done := make(chan struct{})
	m.done = done
	initial := cloneStatus(status)
	m.mu.Unlock()

	m.logger.Info("Starting transfer of %d images (task %s)", len(images), taskID)

	go func() {
		defer close(done)
		runTasks(ctx, m, images, sshConfig, options)
	}()

	return initial, nil
}

// StopTransfer cancels the current transfer operation.
func (m *Manager) StopTransfer() error {
	m.mu.Lock()
	if !m.isRunning {
		m.mu.Unlock()
		return fmt.Errorf("no transfer is running")
	}

	id := m.taskStatus.ID
	m.cancel()
	m.pauseCond.Broadcast()
	m.mu.Unlock()
	// Log callbacks may query status or block on the UI. Never hold m.mu
	// across them or wait for them before signalling cancellation.
	m.logger.Info("Stopping transfer %s", id)
	return nil
}

// PauseTransfer pauses the current transfer operation.
// In-flight steps finish their current work; new steps block until resumed.
func (m *Manager) PauseTransfer() error {
	m.mu.Lock()
	if !m.isRunning {
		m.mu.Unlock()
		return fmt.Errorf("no transfer is running")
	}

	m.isPaused = true
	m.mu.Unlock()
	m.logger.Info("Transfer paused")
	return nil
}

// ResumeTransfer resumes a paused transfer operation.
func (m *Manager) ResumeTransfer() error {
	m.mu.Lock()
	if !m.isRunning {
		m.mu.Unlock()
		return fmt.Errorf("no transfer is running")
	}

	m.isPaused = false
	m.pauseCond.Broadcast()
	m.mu.Unlock()
	m.logger.Info("Transfer resumed")
	return nil
}

// GetTaskStatus returns a copy of the current task status.
func (m *Manager) GetTaskStatus() *models.TaskStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.taskStatus == nil {
		return nil
	}

	return cloneStatus(m.taskStatus)
}

func cloneStatus(src *models.TaskStatus) *models.TaskStatus {
	status := *src
	tasks := make([]models.ImageTask, len(src.Tasks))
	for i, t := range src.Tasks {
		steps := make([]models.StepStatus, len(t.Steps))
		copy(steps, t.Steps)
		t.Steps = steps
		tasks[i] = t
	}
	status.Tasks = tasks
	return &status
}

// Verify interface satisfaction at compile time.
var _ EventEmitter = events.Emitter(nil)

// Shutdown rejects new transfers, interrupts active work and waits for cleanup.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	m.closed = true
	if m.isRunning {
		m.cancel()
		m.pauseCond.Broadcast()
	}
	done := m.done
	m.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
