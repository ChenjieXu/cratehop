package service

import (
	"fmt"

	"github.com/chenjiexu/cratehop/models"
	sshclient "github.com/chenjiexu/cratehop/ssh"
	"github.com/chenjiexu/cratehop/transfer"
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
