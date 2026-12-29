package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/chenjiexu/cratehop/config"
	"github.com/chenjiexu/cratehop/docker"
	"github.com/chenjiexu/cratehop/events"
	"github.com/chenjiexu/cratehop/logger"
	"github.com/chenjiexu/cratehop/models"
	"github.com/chenjiexu/cratehop/service"
	"github.com/chenjiexu/cratehop/transfer"
)

// App is the main application struct exposed to the frontend via Wails bindings.
type App struct {
	ctx         context.Context
	cfg         *config.Config
	log         *logger.Logger
	emitter     *events.Emitter
	dockerMgr   *docker.Manager
	transferMgr *transfer.Manager

	// Services
	sshSvc      *service.SSHService
	hostSvc     *service.HostService
	transferSvc *service.TransferService
}

// NewApp creates a new App instance.
func NewApp() *App {
	// Both startup and manual reload must retain the same write guard.
	a := &App{cfg: config.DefaultConfig(), log: logger.NewLogger(logger.INFO)}
	a.hostSvc = service.NewHostService(a.cfg, a.log)
	if err := a.hostSvc.LoadConfig(); err != nil {
		a.log.Warn("%v", err)
	} else if a.cfg.Logging.MaxEntries > 0 {
		a.log.SetMaxEntries(a.cfg.Logging.MaxEntries)
	}
	return a
}

// startup is called when the Wails app starts.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	if a.cfg.Logging.FilePath != "" {
		if err := a.log.SetOutput(a.cfg.Logging.FilePath); err != nil {
			fmt.Printf("Failed to set log file: %v\n", err)
		}
	}

	// Initialize event emitter
	a.emitter = events.NewEmitter(ctx)

	// Wire logger to emit log events to frontend
	a.log.SetLogCallback(func(level, message, timestamp string) {
		a.emitter.EmitLogMessage(events.LogMessageData{
			Level:     level,
			Message:   message,
			Timestamp: timestamp,
		})
	})

	// Initialize Docker manager
	dockerMgr, err := docker.NewManager(a.log)
	if err != nil {
		a.log.Warn("Docker not available: %v", err)
	}
	a.dockerMgr = dockerMgr

	// Initialize transfer manager
	if a.dockerMgr != nil {
		a.transferMgr = transfer.NewManager(a.dockerMgr, a.emitter, a.log)
	}

	// Wire services
	a.sshSvc = service.NewSSHService(a.hostSvc, a.log)
	a.transferSvc = service.NewTransferService(a.transferMgr, a.sshSvc)

	a.log.Info("CrateHop started")
}

// shutdown is called when the Wails app is closing.
func (a *App) shutdown(ctx context.Context) {
	if a.transferMgr != nil {
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := a.transferMgr.Shutdown(shutdown); err != nil {
			a.log.Warn("Stopping transfers: %v", err)
		}
	}
	if a.dockerMgr != nil {
		a.dockerMgr.Close()
	}
	a.log.Info("CrateHop shutting down")
	a.log.Close()
}

// --- Docker operations (delegated to DockerService) ---

func (a *App) GetLocalImages() ([]models.ImageInfo, error) {
	if a.dockerMgr == nil {
		return nil, fmt.Errorf("Docker unavailable")
	}
	return a.dockerMgr.GetLocalImages()
}

// --- SSH operations (delegated to SSHService) ---

func (a *App) TestConnection(hostID string) (string, error) { return a.sshSvc.TestConnection(hostID) }
func (a *App) ProbeHostKey(hostID string) (string, error)   { return a.sshSvc.ProbeHostKey(hostID) }
func (a *App) ProbeEndpoint(host string, port int) (string, error) {
	return a.sshSvc.ProbeEndpoint(host, port)
}
func (a *App) ListRemoteTags(hostID string, allowSudo bool) ([]string, error) {
	return a.sshSvc.ListRemoteTags(hostID, allowSudo)
}

// --- Transfer operations (delegated to TransferService) ---

func (a *App) StartTransfer(hostID string, images []models.ImageInfo, options models.TransferOptions) (*models.TaskStatus, error) {
	// Executable paths are local configuration, never supplied by the webview.
	options.RemoteDockerPath = ""
	if options.Concurrency < 1 || options.Concurrency > 10 {
		return nil, fmt.Errorf("concurrency must be 1–10")
	}
	if !options.Stream && options.RemotePath != "" && (!strings.HasPrefix(options.RemotePath, "/") || strings.ContainsAny(options.RemotePath, "\x00\r\n")) {
		return nil, fmt.Errorf("remote directory must be an absolute path")
	}
	return a.transferSvc.StartTransfer(hostID, images, options)
}
func (a *App) PauseTransfer() error              { return a.transferSvc.PauseTransfer() }
func (a *App) ResumeTransfer() error             { return a.transferSvc.ResumeTransfer() }
func (a *App) StopTransfer() error               { return a.transferSvc.StopTransfer() }
func (a *App) GetTaskStatus() *models.TaskStatus { return a.transferSvc.GetTaskStatus() }

// --- Host management (delegated to HostService) ---

func (a *App) GetHosts() ([]models.Host, error) { return a.hostSvc.HostSnapshot() }
func (a *App) AddHost(host models.Host) (models.Host, error) {
	if err := service.ValidateHostForm(host, true); err != nil {
		return models.Host{}, err
	}
	saved, err := a.hostSvc.AddHost(host)
	if err != nil {
		return models.Host{}, err
	}
	return saved, nil
}
func (a *App) UpdateHost(host models.Host) error {
	if err := service.ValidateHostForm(host, false); err != nil {
		return err
	}
	return a.hostSvc.UpdateHost(host)
}
func (a *App) DeleteHost(hostID string) error { return a.hostSvc.DeleteHost(hostID) }

// --- Config operations (app-level state) ---

func (a *App) GetSettings() service.Settings { return a.hostSvc.Settings() }
func (a *App) UpdateSettings(timeout int, level string) error {
	return a.hostSvc.UpdateSettings(timeout, level)
}
func (a *App) LoadConfig() error { return a.hostSvc.LoadConfig() }

// --- Logs (app-level state) ---

func (a *App) GetLogs() []logger.LogEntry { return a.log.GetEntries() }
