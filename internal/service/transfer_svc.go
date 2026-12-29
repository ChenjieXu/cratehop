package service

import (
	"fmt"
	"strings"

	"github.com/chenjiexu/cratehop/internal/models"
	"github.com/chenjiexu/cratehop/internal/parser"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
	"github.com/chenjiexu/cratehop/internal/transfer"
)

// TransferService handles image transfer operations.
type TransferService struct {
	transferMgr *transfer.Manager
	sshSvc      *SSHService
}

// NewTransferService creates a new TransferService.
func NewTransferService(transferMgr *transfer.Manager, sshSvc *SSHService) *TransferService {
	return &TransferService{
		transferMgr: transferMgr,
		sshSvc:      sshSvc,
	}
}

// StartTransfer begins transferring images to a remote host.
func (s *TransferService) StartTransfer(hostID string, images []models.ImageInfo, options models.TransferOptions) (*models.TaskStatus, error) {
	if s.transferMgr == nil {
		return nil, fmt.Errorf("transfer manager not available (Docker may not be running)")
	}

	images, err := validateRequest(images, options)
	if err != nil {
		return nil, err
	}
	host, err := s.sshSvc.resolveHost(hostID)
	if err != nil {
		return nil, err
	}

	sshCfg := sshclient.BuildConfig(*host, s.sshSvc.SSHTimeout())

	// Fill in remote docker path from config if not set by frontend
	if options.RemoteDockerPath == "" {
		options.RemoteDockerPath = s.sshSvc.remoteDockerCmd()
	}

	return s.transferMgr.StartTransfer(images, sshCfg, options)
}

// PauseTransfer pauses the current transfer.
func (s *TransferService) PauseTransfer() error {
	if s.transferMgr == nil {
		return fmt.Errorf("transfer manager not available")
	}
	return s.transferMgr.PauseTransfer()
}

// ResumeTransfer resumes a paused transfer.
func (s *TransferService) ResumeTransfer() error {
	if s.transferMgr == nil {
		return fmt.Errorf("transfer manager not available")
	}
	return s.transferMgr.ResumeTransfer()
}

// StopTransfer cancels the current transfer.
func (s *TransferService) StopTransfer() error {
	if s.transferMgr == nil {
		return fmt.Errorf("transfer manager not available")
	}
	return s.transferMgr.StopTransfer()
}

// GetTaskStatus returns the current transfer task status.
func (s *TransferService) GetTaskStatus() *models.TaskStatus {
	if s.transferMgr == nil {
		return nil
	}
	return s.transferMgr.GetTaskStatus()
}

// Reject the complete request before resolving credentials or starting workers.
// UI clients may supply individual fields without using the text importer.
func validateRequest(images []models.ImageInfo, opts models.TransferOptions) ([]models.ImageInfo, error) {
	if len(images) == 0 {
		return nil, fmt.Errorf("no images selected")
	}
	if len(images) > parser.MaxEntries {
		return nil, fmt.Errorf("select at most %d images", parser.MaxEntries)
	}
	if opts.Concurrency < 1 || opts.Concurrency > 10 {
		return nil, fmt.Errorf("concurrency must be 1–10")
	}
	if opts.Stream && (opts.Resume || opts.UseSudo) {
		return nil, fmt.Errorf("resume and sudo require archive mode")
	}
	if !opts.Stream && opts.RemotePath != "" && (!strings.HasPrefix(opts.RemotePath, "/") || strings.ContainsAny(opts.RemotePath, "\x00\r\n")) {
		return nil, fmt.Errorf("remote directory must be an absolute path")
	}
	normalized := make([]models.ImageInfo, len(images))
	seen := make(map[string]bool, len(images))
	for i, img := range images {
		name, tag, ok := parser.RepoTag(img.FullName())
		if !ok || img.Name == "" || (img.Tag != "" && tag != img.Tag) {
			return nil, fmt.Errorf("invalid reference for image %d", i+1)
		}
		img.Name, img.Tag = name, tag
		key := img.FullName()
		if seen[key] {
			return nil, fmt.Errorf("duplicate reference for image %d", i+1)
		}
		seen[key] = true
		normalized[i] = img
	}
	return normalized, nil
}
