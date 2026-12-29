package transfer

import (
	"context"
	"fmt"
	"strings"

	"sync/atomic"
	"testing"
	"time"

	"github.com/chenjiexu/cratehop/internal/events"
	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
)

// ---------------------------------------------------------------------------
// noOpEmitter is a test emitter that discards all events.
// ---------------------------------------------------------------------------

type noOpEmitter struct{}

func (noOpEmitter) EmitTaskProgress(events.TaskProgressData)           {}
func (noOpEmitter) EmitTaskStatusChanged(events.TaskStatusChangedData) {}
func (noOpEmitter) EmitTaskCompleted(events.TaskCompletedData)         {}
func (noOpEmitter) EmitTaskFailed(events.TaskFailedData)               {}

// ---------------------------------------------------------------------------
// Mock implementations
// ---------------------------------------------------------------------------

// mockDockerManager records calls and returns configurable results.
type mockDockerManager struct {
	pullErr      error
	saveErr      error
	existsResult bool
	existsErr    error
	pullCalled   int32
	saveCalled   int32
	existsCalled int32
	pullDelay    time.Duration
	saveDelay    time.Duration
}

func (m *mockDockerManager) PullImageContext(ctx context.Context, imageName string, onProgress func(current, total int64)) error {
	atomic.AddInt32(&m.pullCalled, 1)
	if m.pullDelay > 0 {
		select {
		case <-time.After(m.pullDelay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if onProgress != nil {
		onProgress(100, 100)
	}
	return m.pullErr
}

func (m *mockDockerManager) SaveImageContext(ctx context.Context, imageName, outputPath string, compress bool, onProgress func(written int64)) error {
	atomic.AddInt32(&m.saveCalled, 1)
	if m.saveDelay > 0 {
		time.Sleep(m.saveDelay)
	}
	if onProgress != nil {
		onProgress(1024)
	}
	return m.saveErr
}

func (m *mockDockerManager) ImageExistsContext(ctx context.Context, imageName string) (bool, error) {
	atomic.AddInt32(&m.existsCalled, 1)
	return m.existsResult, m.existsErr
}

// mockSSHClient records calls and returns configurable results.
type mockSSHClient struct {
	executeResult  string
	executeErr     error
	uploadErr      error
	executeCalled  int32
	uploadCalled   int32
	closeCalled    int32
	executeHandler func(cmd string) (string, error)
}

func (m *mockSSHClient) UploadFile(localPath, remotePath string, onProgress func(transferred, total int64)) error {
	atomic.AddInt32(&m.uploadCalled, 1)
	if onProgress != nil {
		onProgress(100, 100)
	}
	return m.uploadErr
}

func (m *mockSSHClient) Execute(cmd string) (string, error) {
	atomic.AddInt32(&m.executeCalled, 1)
	if m.executeHandler != nil {
		return m.executeHandler(cmd)
	}
	return m.executeResult, m.executeErr
}

func (m *mockSSHClient) Close() error {
	atomic.AddInt32(&m.closeCalled, 1)
	return nil
}

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func newTestManager(dockerMgr DockerManager) *Manager {
	log := logger.NewLogger(logger.DEBUG)
	mgr := NewManager(dockerMgr, noOpEmitter{}, log)
	return mgr
}

func defaultSSHConfig() sshclient.Config {
	return sshclient.Config{
		Host:       "localhost",
		Port:       22,
		User:       "test",
		AuthMethod: "password",
		Password:   "test",
	}
}

func singleImage(name, tag string) []models.ImageInfo {
	return []models.ImageInfo{{Name: name, Tag: tag}}
}

func defaultOptions() models.TransferOptions {
	return models.TransferOptions{
		Concurrency: 1,
		RemotePath:  "/tmp",
	}
}

// waitUntilRunning polls until the transfer goroutine finishes or timeout.
func waitUntilDone(mgr *Manager, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		status := mgr.GetTaskStatus()
		if status != nil && !status.IsRunning {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// ---------------------------------------------------------------------------
// Tests: CalculateOverallProgress
// ---------------------------------------------------------------------------

func TestCalculateOverallProgress_Empty(t *testing.T) {
	status := &models.TaskStatus{TotalImages: 0}
	got := CalculateOverallProgress(status)
	if got != 0 {
		t.Errorf("CalculateOverallProgress(empty) = %v, want 0", got)
	}
}

func TestCalculateOverallProgress_AllCompleted(t *testing.T) {
	status := &models.TaskStatus{
		TotalImages:     3,
		CompletedImages: 3,
		Tasks: []models.ImageTask{
			{Status: models.TaskCompleted, Progress: 100},
			{Status: models.TaskCompleted, Progress: 100},
			{Status: models.TaskCompleted, Progress: 100},
		},
	}
	got := CalculateOverallProgress(status)
	if got != 100 {
		t.Errorf("CalculateOverallProgress(all completed) = %v, want 100", got)
	}
}

func TestCalculateOverallProgress_Mixed(t *testing.T) {
	status := &models.TaskStatus{
		TotalImages: 4,
		Tasks: []models.ImageTask{
			{Status: models.TaskCompleted, Progress: 100},
			{Status: models.TaskFailed, Progress: 50},
			{Status: models.TaskPulling, Progress: 25},
			{Status: models.TaskSkipped, Progress: 100},
		},
	}
	// completed=100, failed=0, pulling=25, skipped=100 => 225/4 = 56.25
	got := CalculateOverallProgress(status)
	if got != 56.25 {
		t.Errorf("CalculateOverallProgress(mixed) = %v, want 56.25", got)
	}
}

func TestCalculateOverallProgress_AllPending(t *testing.T) {
	status := &models.TaskStatus{
		TotalImages: 2,
		Tasks: []models.ImageTask{
			{Status: models.TaskPending, Progress: 0},
			{Status: models.TaskPending, Progress: 0},
		},
	}
	got := CalculateOverallProgress(status)
	if got != 0 {
		t.Errorf("CalculateOverallProgress(all pending) = %v, want 0", got)
	}
}

func TestCalculateOverallProgress_InProgress(t *testing.T) {
	tests := []struct {
		name   string
		status *models.TaskStatus
		want   float64
	}{
		{
			name: "single task half done",
			status: &models.TaskStatus{
				TotalImages: 1,
				Tasks:       []models.ImageTask{{Status: models.TaskPulling, Progress: 50}},
			},
			want: 50,
		},
		{
			name: "two tasks one done one not started",
			status: &models.TaskStatus{
				TotalImages: 2,
				Tasks: []models.ImageTask{
					{Status: models.TaskCompleted, Progress: 100},
					{Status: models.TaskPending, Progress: 0},
				},
			},
			want: 50,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalculateOverallProgress(tt.status)
			if got != tt.want {
				t.Errorf("CalculateOverallProgress() = %v, want %v", got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Tests: sanitizeFileName
// ---------------------------------------------------------------------------

func TestSanitizeFileName(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"nginx", "nginx"},
		{"localhost:5000/myimage", "localhost_5000_myimage"},
		{"repo/image:tag", "repo_image_tag"},
		{"simple-name", "simple-name"},
		{`back\slash`, "back_slash"},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := sanitizeFileName(tt.input)
			if got != tt.want {
				t.Errorf("sanitizeFileName(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Tests: Manager state transitions
// ---------------------------------------------------------------------------

func TestStartTransfer_StateTransitions(t *testing.T) {
	dockerMock := &mockDockerManager{existsResult: true}
	sshMock := &mockSSHClient{}

	mgr := newTestManager(dockerMock)
	mgr.sshFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
		return sshMock, nil
	}

	status, err := mgr.StartTransfer(singleImage("nginx", "latest"), defaultSSHConfig(), defaultOptions())
	if err != nil {
		t.Fatalf("StartTransfer() error: %v", err)
	}
	if status.TotalImages != 1 {
		t.Errorf("TotalImages = %d, want 1", status.TotalImages)
	}
	if !status.IsRunning {
		t.Error("IsRunning should be true after start")
	}
	for _, task := range status.Tasks {
		if task.Status != models.TaskPending {
			t.Errorf("initial task status = %v, want pending", task.Status)
		}
	}

	if !waitUntilDone(mgr, 5*time.Second) {
		t.Fatal("transfer did not complete within timeout")
	}

	finalStatus := mgr.GetTaskStatus()
	if finalStatus.IsRunning {
		t.Error("IsRunning should be false after completion")
	}
	if finalStatus.CompletedImages != 1 {
		t.Errorf("CompletedImages = %d, want 1", finalStatus.CompletedImages)
	}

	task := finalStatus.Tasks[0]
	if task.Status != models.TaskCompleted {
		t.Errorf("task status = %v, want completed", task.Status)
	}
	if task.Progress != 100 {
		t.Errorf("task progress = %v, want 100", task.Progress)
	}

	// Verify all 4 steps completed
	for i, step := range task.Steps {
		if step.Status != models.TaskCompleted {
			t.Errorf("step[%d] status = %v, want completed", i, step.Status)
		}
	}
}

// ---------------------------------------------------------------------------
// Tests: Cancellation
// ---------------------------------------------------------------------------

func TestStopTransfer_CancelsRunningTask(t *testing.T) {
	// Make pull slow so we can cancel during it
	dockerMock := &mockDockerManager{
		existsResult: false,
		pullDelay:    5 * time.Second,
	}

	mgr := newTestManager(dockerMock)
	mgr.sshFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
		return &mockSSHClient{}, nil
	}

	_, err := mgr.StartTransfer(singleImage("nginx", "latest"), defaultSSHConfig(), defaultOptions())
	if err != nil {
		t.Fatalf("StartTransfer() error: %v", err)
	}

	// Cancel after a brief moment
	time.Sleep(50 * time.Millisecond)
	if err := mgr.StopTransfer(); err != nil {
		t.Fatalf("StopTransfer() error: %v", err)
	}

	if !waitUntilDone(mgr, 5*time.Second) {
		t.Fatal("transfer did not finish after cancellation")
	}

	status := mgr.GetTaskStatus()
	if status.IsRunning {
		t.Error("IsRunning should be false after stop")
	}
}

func TestStopTransfer_NoRunningTask(t *testing.T) {
	mgr := newTestManager(&mockDockerManager{})
	err := mgr.StopTransfer()
	if err == nil {
		t.Error("StopTransfer() should return error when no transfer is running")
	}
}

// ---------------------------------------------------------------------------
// Tests: Skip-existing
// ---------------------------------------------------------------------------

func TestTransfer_SkipExisting(t *testing.T) {
	dockerMock := &mockDockerManager{existsResult: true}

	// SSH mock returns that the image already exists on remote
	sshMock := &mockSSHClient{
		executeHandler: func(cmd string) (string, error) {
			if strings.Contains(cmd, "images") {
				return "nginx:latest\nredis:7.2\n", nil
			}
			return "", nil
		},
	}

	mgr := newTestManager(dockerMock)
	mgr.sshFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
		return sshMock, nil
	}

	opts := defaultOptions()
	opts.SkipExisting = true

	if _, err := mgr.StartTransfer(singleImage("nginx", "latest"), defaultSSHConfig(), opts); err != nil {
		t.Fatal(err)
	}
	if !waitUntilDone(mgr, 5*time.Second) {
		t.Fatal("transfer did not complete within timeout")
	}

	status := mgr.GetTaskStatus()
	if status.SkippedImages != 1 {
		t.Errorf("SkippedImages = %d, want 1", status.SkippedImages)
	}
	if status.Tasks[0].Status != models.TaskSkipped {
		t.Errorf("task status = %v, want skipped", status.Tasks[0].Status)
	}

	// Docker pull/save should NOT have been called
	if atomic.LoadInt32(&dockerMock.pullCalled) > 0 {
		t.Error("PullImage should not be called when image exists on remote")
	}
}

// ---------------------------------------------------------------------------
// Tests: Pause/Resume
// ---------------------------------------------------------------------------

func TestPauseResume(t *testing.T) {
	pullDone := make(chan struct{})
	// We'll use a custom docker mock that blocks on pull until signaled
	blockingDocker := &blockingDockerMock{pullDone: pullDone}

	sshMock := &mockSSHClient{}

	mgr := newTestManager(blockingDocker)
	mgr.sshFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
		return sshMock, nil
	}

	_, err := mgr.StartTransfer(singleImage("nginx", "latest"), defaultSSHConfig(), defaultOptions())
	if err != nil {
		t.Fatalf("StartTransfer() error: %v", err)
	}

	// Pause the transfer
	if err := mgr.PauseTransfer(); err != nil {
		t.Fatalf("PauseTransfer() error: %v", err)
	}

	// Signal pull to complete
	close(pullDone)

	// Give a moment for pull to finish and pause to take effect
	time.Sleep(100 * time.Millisecond)

	// Resume
	if err := mgr.ResumeTransfer(); err != nil {
		t.Fatalf("ResumeTransfer() error: %v", err)
	}

	if !waitUntilDone(mgr, 5*time.Second) {
		t.Fatal("transfer did not complete after resume")
	}

	status := mgr.GetTaskStatus()
	if status.CompletedImages != 1 {
		t.Errorf("CompletedImages = %d, want 1 after resume", status.CompletedImages)
	}
}

func TestPauseTransfer_NoRunningTask(t *testing.T) {
	mgr := newTestManager(&mockDockerManager{})
	err := mgr.PauseTransfer()
	if err == nil {
		t.Error("PauseTransfer() should return error when no transfer is running")
	}
}

func TestResumeTransfer_NoRunningTask(t *testing.T) {
	mgr := newTestManager(&mockDockerManager{})
	err := mgr.ResumeTransfer()
	if err == nil {
		t.Error("ResumeTransfer() should return error when no transfer is running")
	}
}

// blockingDockerMock blocks on PullImage until pullDone is closed.
type blockingDockerMock struct {
	pullDone     chan struct{}
	pullCalled   int32
	saveCalled   int32
	existsCalled int32
}

func (m *blockingDockerMock) PullImageContext(ctx context.Context, imageName string, onProgress func(current, total int64)) error {
	atomic.AddInt32(&m.pullCalled, 1)
	select {
	case <-m.pullDone:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

func (m *blockingDockerMock) SaveImageContext(ctx context.Context, imageName, outputPath string, compress bool, onProgress func(written int64)) error {
	atomic.AddInt32(&m.saveCalled, 1)
	return nil
}

func (m *blockingDockerMock) ImageExistsContext(ctx context.Context, imageName string) (bool, error) {
	atomic.AddInt32(&m.existsCalled, 1)
	return false, nil // force pull
}

// ---------------------------------------------------------------------------
// Tests: Concurrent transfers with semaphore limiting
// ---------------------------------------------------------------------------

func TestConcurrentTransfers_SemaphoreLimiting(t *testing.T) {
	var activeCount int32
	var maxActive int32

	dockerMock := &concurrentDockerMock{
		onPull: func() {
			cur := atomic.AddInt32(&activeCount, 1)
			defer atomic.AddInt32(&activeCount, -1)
			// Track max concurrent
			for {
				old := atomic.LoadInt32(&maxActive)
				if cur <= old {
					break
				}
				if atomic.CompareAndSwapInt32(&maxActive, old, cur) {
					break
				}
			}
			time.Sleep(50 * time.Millisecond) // simulate work
		},
		existsResult: false,
	}

	mgr := newTestManager(dockerMock)
	mgr.sshFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
		return &mockSSHClient{}, nil
	}

	images := []models.ImageInfo{
		{Name: "img1", Tag: "v1"},
		{Name: "img2", Tag: "v1"},
		{Name: "img3", Tag: "v1"},
		{Name: "img4", Tag: "v1"},
	}

	opts := defaultOptions()
	opts.Concurrency = 2

	_, err := mgr.StartTransfer(images, defaultSSHConfig(), opts)
	if err != nil {
		t.Fatalf("StartTransfer() error: %v", err)
	}

	if !waitUntilDone(mgr, 10*time.Second) {
		t.Fatal("transfer did not complete within timeout")
	}

	// Max concurrent pulls should not exceed concurrency limit
	max := atomic.LoadInt32(&maxActive)
	if max > 2 {
		t.Errorf("max concurrent transfers = %d, want <= 2", max)
	}

	status := mgr.GetTaskStatus()
	if status.CompletedImages != 4 {
		t.Errorf("CompletedImages = %d, want 4", status.CompletedImages)
	}
}

// concurrentDockerMock tracks concurrent access.
type concurrentDockerMock struct {
	onPull       func()
	existsResult bool
	saveCalled   int32
	existsCalled int32
}

func (m *concurrentDockerMock) PullImageContext(ctx context.Context, imageName string, onProgress func(current, total int64)) error {
	if m.onPull != nil {
		m.onPull()
	}
	return nil
}

func (m *concurrentDockerMock) SaveImageContext(ctx context.Context, imageName, outputPath string, compress bool, onProgress func(written int64)) error {
	atomic.AddInt32(&m.saveCalled, 1)
	return nil
}

func (m *concurrentDockerMock) ImageExistsContext(ctx context.Context, imageName string) (bool, error) {
	atomic.AddInt32(&m.existsCalled, 1)
	return m.existsResult, nil
}

// ---------------------------------------------------------------------------
// Tests: GetTaskStatus returns a copy
// ---------------------------------------------------------------------------

func TestGetTaskStatus_ReturnsCopy(t *testing.T) {
	mgr := newTestManager(&mockDockerManager{})

	// No status yet
	if status := mgr.GetTaskStatus(); status != nil {
		t.Error("GetTaskStatus() should return nil before any transfer")
	}

	// Re-create manager with a docker mock for a quick transfer
	mgr = newTestManager(&mockDockerManager{existsResult: true})
	mgr.sshFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
		return &mockSSHClient{}, nil
	}

	_, _ = mgr.StartTransfer(singleImage("nginx", "latest"), defaultSSHConfig(), defaultOptions())
	waitUntilDone(mgr, 5*time.Second)

	s1 := mgr.GetTaskStatus()
	s2 := mgr.GetTaskStatus()

	// Modifying the copy should not affect the original
	s1.Tasks[0].Progress = 999
	if s2.Tasks[0].Progress == 999 {
		t.Error("GetTaskStatus() should return a deep copy")
	}
}

// ---------------------------------------------------------------------------
// Tests: Double start is rejected
// ---------------------------------------------------------------------------

func TestStartTransfer_DoubleStart(t *testing.T) {
	dockerMock := &mockDockerManager{
		existsResult: false,
		pullDelay:    5 * time.Second,
	}

	mgr := newTestManager(dockerMock)
	mgr.sshFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
		return &mockSSHClient{}, nil
	}

	_, err := mgr.StartTransfer(singleImage("nginx", "latest"), defaultSSHConfig(), defaultOptions())
	if err != nil {
		t.Fatalf("first StartTransfer() error: %v", err)
	}

	// Second start should fail
	_, err = mgr.StartTransfer(singleImage("redis", "7.2"), defaultSSHConfig(), defaultOptions())
	if err == nil {
		t.Error("second StartTransfer() should return error")
	}

	// Clean up
	mgr.StopTransfer()
	waitUntilDone(mgr, 5*time.Second)
}

// ---------------------------------------------------------------------------
// Tests: Error during pull/save/upload/load
// ---------------------------------------------------------------------------

func TestTransfer_PullError(t *testing.T) {
	dockerMock := &mockDockerManager{
		existsResult: false,
		pullErr:      fmt.Errorf("pull failed"),
	}

	mgr := newTestManager(dockerMock)
	mgr.sshFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
		return &mockSSHClient{}, nil
	}

	_, err := mgr.StartTransfer(singleImage("nginx", "latest"), defaultSSHConfig(), defaultOptions())
	if err != nil {
		t.Fatalf("StartTransfer() error: %v", err)
	}

	if !waitUntilDone(mgr, 5*time.Second) {
		t.Fatal("transfer did not complete")
	}

	status := mgr.GetTaskStatus()
	if status.FailedImages != 1 {
		t.Errorf("FailedImages = %d, want 1", status.FailedImages)
	}
	if status.Tasks[0].Status != models.TaskFailed {
		t.Errorf("task status = %v, want failed", status.Tasks[0].Status)
	}
}

func TestTransfer_SaveError(t *testing.T) {
	dockerMock := &mockDockerManager{
		existsResult: true,
		saveErr:      fmt.Errorf("save failed"),
	}

	mgr := newTestManager(dockerMock)
	mgr.sshFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
		return &mockSSHClient{}, nil
	}

	_, err := mgr.StartTransfer(singleImage("nginx", "latest"), defaultSSHConfig(), defaultOptions())
	if err != nil {
		t.Fatalf("StartTransfer() error: %v", err)
	}

	if !waitUntilDone(mgr, 5*time.Second) {
		t.Fatal("transfer did not complete")
	}

	status := mgr.GetTaskStatus()
	if status.FailedImages != 1 {
		t.Errorf("FailedImages = %d, want 1", status.FailedImages)
	}
	// The save step should have the error
	if status.Tasks[0].Error == "" {
		t.Error("task error should not be empty on failure")
	}
}

func TestTransfer_UploadError(t *testing.T) {
	dockerMock := &mockDockerManager{existsResult: true}

	mgr := newTestManager(dockerMock)
	mgr.sshFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
		return &mockSSHClient{uploadErr: fmt.Errorf("upload failed")}, nil
	}

	_, err := mgr.StartTransfer(singleImage("nginx", "latest"), defaultSSHConfig(), defaultOptions())
	if err != nil {
		t.Fatalf("StartTransfer() error: %v", err)
	}

	if !waitUntilDone(mgr, 5*time.Second) {
		t.Fatal("transfer did not complete")
	}

	status := mgr.GetTaskStatus()
	if status.FailedImages != 1 {
		t.Errorf("FailedImages = %d, want 1", status.FailedImages)
	}
}

func TestTransfer_LoadError(t *testing.T) {
	dockerMock := &mockDockerManager{existsResult: true}

	mgr := newTestManager(dockerMock)
	mgr.sshFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
		return &mockSSHClient{
			executeHandler: func(cmd string) (string, error) {
				if strings.Contains(cmd, "load") {
					return "", fmt.Errorf("load failed")
				}
				return "", nil
			},
		}, nil
	}

	_, err := mgr.StartTransfer(singleImage("nginx", "latest"), defaultSSHConfig(), defaultOptions())
	if err != nil {
		t.Fatalf("StartTransfer() error: %v", err)
	}

	if !waitUntilDone(mgr, 5*time.Second) {
		t.Fatal("transfer did not complete")
	}

	status := mgr.GetTaskStatus()
	if status.FailedImages != 1 {
		t.Errorf("FailedImages = %d, want 1", status.FailedImages)
	}
}

func TestTransfer_SSHConnectError(t *testing.T) {
	dockerMock := &mockDockerManager{existsResult: true}

	mgr := newTestManager(dockerMock)
	mgr.sshFactory = func(ctx context.Context, cfg sshclient.Config, log *logger.Logger) (SSHClient, error) {
		return nil, fmt.Errorf("SSH connection refused")
	}

	_, err := mgr.StartTransfer(singleImage("nginx", "latest"), defaultSSHConfig(), defaultOptions())
	if err != nil {
		t.Fatalf("StartTransfer() error: %v", err)
	}

	if !waitUntilDone(mgr, 5*time.Second) {
		t.Fatal("transfer did not complete")
	}

	status := mgr.GetTaskStatus()
	if status.FailedImages != 1 {
		t.Errorf("FailedImages = %d, want 1", status.FailedImages)
	}
}

func (m *mockSSHClient) ExecuteWithInput(cmd, input string) (string, error) {
	return m.Execute(cmd)
}

func TestBatchInventoryAndSnapshot(t *testing.T) {
	m := newTestManager(&mockDockerManager{})
	c := &mockSSHClient{executeResult: "a:1\nb:2\n"}
	m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) { return c, nil }
	opts := defaultOptions()
	opts.SkipExisting = true
	opts.Concurrency = 3
	start, err := m.StartTransfer([]models.ImageInfo{{Name: "a", Tag: "1"}, {Name: "b", Tag: "2"}}, defaultSSHConfig(), opts)
	if err != nil || !waitUntilDone(m, time.Second) {
		t.Fatalf("batch: %v", err)
	}
	if c.executeCalled != 1 || m.GetTaskStatus().SkippedImages != 2 {
		t.Errorf("inventory calls %d, skipped %d", c.executeCalled, m.GetTaskStatus().SkippedImages)
	}
	if !start.IsRunning || start.Tasks[0].Status != models.TaskPending {
		t.Error("initial snapshot mutated")
	}
}

func TestStopPausedBatch(t *testing.T) {
	d := &blockingDockerMock{pullDone: make(chan struct{})}
	m := newTestManager(d)
	m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) {
		return &mockSSHClient{}, nil
	}
	_, err := m.StartTransfer([]models.ImageInfo{{Name: "a", Tag: "1"}, {Name: "b", Tag: "2"}}, defaultSSHConfig(), defaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for atomic.LoadInt32(&d.pullCalled) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if err := m.PauseTransfer(); err != nil {
		t.Fatal(err)
	}
	close(d.pullDone)
	for m.GetTaskStatus().Tasks[0].Progress != 25 && m.GetTaskStatus().Tasks[1].Progress != 25 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if err := m.StopTransfer(); err != nil {
		t.Fatal(err)
	}
	if !waitUntilDone(m, time.Second) {
		t.Fatal("stuck paused")
	}
	s := m.GetTaskStatus()
	if s.EndTime.IsZero() || s.Tasks[0].Status != models.TaskCancelled || s.Tasks[1].Status != models.TaskCancelled || atomic.LoadInt32(&d.saveCalled) != 0 {
		t.Errorf("incomplete stop: %+v", s)
	}
}

func TestDuplicateArchivePaths(t *testing.T) {
	m := newTestManager(&mockDockerManager{})
	paths := make(chan string, 2)
	m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) {
		return &mockSSHClient{executeHandler: func(cmd string) (string, error) { paths <- cmd; return "", nil }}, nil
	}
	opts := defaultOptions()
	opts.RemotePath = "/tmp/docker files"
	opts.Concurrency = 2
	img := models.ImageInfo{Name: "a", Tag: "1"}
	_, err := m.StartTransfer([]models.ImageInfo{img, img}, defaultSSHConfig(), opts)
	if err != nil || !waitUntilDone(m, time.Second) || len(paths) != 2 {
		t.Fatalf("batch: %v", err)
	}
	a, b := <-paths, <-paths
	if a == b || !strings.Contains(a, "'/tmp/docker files/") {
		t.Fatalf("unsafe or shared path %q %q", a, b)
	}
}

func TestSudoOptIn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		m := newTestManager(&mockDockerManager{})
		c := &mockSSHClient{executeHandler: func(cmd string) (string, error) {
			if strings.HasPrefix(cmd, "LC_ALL=C sudo ") {
				return "", nil
			}
			return "permission denied", fmt.Errorf("denied")
		}}
		m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) { return c, nil }
		opts := defaultOptions()
		opts.UseSudo = enabled
		_, err := m.StartTransfer(singleImage("a", "1"), defaultSSHConfig(), opts)
		if err != nil || !waitUntilDone(m, time.Second) {
			t.Fatal(err)
		}
		if (m.GetTaskStatus().CompletedImages == 1) != enabled {
			t.Errorf("sudo enabled=%v, calls=%d", enabled, c.executeCalled)
		}
	}
}

type stalledUpload struct {
	mockSSHClient
	started, closed chan struct{}
}

func (s *stalledUpload) UploadFile(local, remote string, progress func(int64, int64)) error {
	close(s.started)
	<-s.closed
	return fmt.Errorf("interrupted")
}
func (s *stalledUpload) Close() error { close(s.closed); return nil }

func TestStopInterruptsUpload(t *testing.T) {
	m := newTestManager(&mockDockerManager{})
	c := &stalledUpload{started: make(chan struct{}), closed: make(chan struct{})}
	m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) { return c, nil }
	if _, err := m.StartTransfer(singleImage("a", "1"), defaultSSHConfig(), defaultOptions()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.started:
	case <-time.After(time.Second):
		t.Fatal("no upload")
	}
	if err := m.StopTransfer(); err != nil {
		t.Fatal(err)
	}
	if !waitUntilDone(m, time.Second) {
		t.Fatal("upload stuck")
	}
	s := m.GetTaskStatus()
	if s.CancelledImages != 1 || s.FailedImages != 0 || s.Tasks[0].Steps[2].Status != models.TaskCancelled {
		t.Fatalf("unexpected: %+v", s)
	}
}

func BenchmarkBatchProgress(b *testing.B) {
	for _, n := range []int{100, 10000} {
		s := &models.TaskStatus{Tasks: make([]models.ImageTask, n), TotalImages: n}
		m := &Manager{taskStatus: s}
		b.Run(fmt.Sprintf("scan-%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				s.Tasks[i%n].Progress = float64(i % 101)
				s.OverallProgress = CalculateOverallProgress(s)
			}
		})
		b.Run(fmt.Sprintf("delta-%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				m.updateProgress(&s.Tasks[i%n], float64(i%101), 0)
			}
		})
	}
}

func TestControlLogCanReadStatus(t *testing.T) {
	m := newTestManager(&mockDockerManager{})
	c := &stalledUpload{started: make(chan struct{}), closed: make(chan struct{})}
	m.sshFactory = func(context.Context, sshclient.Config, *logger.Logger) (SSHClient, error) { return c, nil }
	if _, err := m.StartTransfer(singleImage("a", "1"), defaultSSHConfig(), defaultOptions()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.started:
	case <-time.After(time.Second):
		t.Fatal("no upload")
	}
	m.logger.SetLogCallback(func(_, _, _ string) { m.GetTaskStatus() })
	done := make(chan error, 1)
	go func() {
		for _, control := range []func() error{m.PauseTransfer, m.ResumeTransfer, m.StopTransfer} {
			if err := control(); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("status lookup in log callback blocked transfer controls")
	}
	if !waitUntilDone(m, time.Second) || m.GetTaskStatus().CancelledImages != 1 {
		t.Fatal("cancel failed")
	}
}
