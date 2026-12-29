package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/chenjiexu/cratehop/config"
	"github.com/chenjiexu/cratehop/logger"
	"github.com/chenjiexu/cratehop/models"
	sshclient "github.com/chenjiexu/cratehop/ssh"
)

// SSHService handles SSH connectivity and remote Docker operations.
type SSHService struct {
	hosts *HostService
	log   *logger.Logger
}

// NewSSHService creates a new SSHService.
func NewSSHService(hosts *HostService, log *logger.Logger) *SSHService {
	return &SSHService{
		hosts: hosts,
		log:   log,
	}
}

// SSHTimeout returns the configured SSH timeout, or 0 to use the default.
func (s *SSHService) SSHTimeout() time.Duration {
	s.hosts.mu.RLock()
	defer s.hosts.mu.RUnlock()
	if s.hosts.cfg.SSH.TimeoutSeconds > 0 {
		return time.Duration(s.hosts.cfg.SSH.TimeoutSeconds) * time.Second
	}
	return 0
}

// Keep the endpoint and password in one snapshot. Host updates replace
// keyring entries under the same lock, even if the host ID is unchanged.
func (s *SSHService) resolveHost(hostID string) (*models.Host, error) {
	s.hosts.mu.RLock()
	defer s.hosts.mu.RUnlock()
	for _, host := range s.hosts.cfg.Hosts {
		if host.ID != hostID {
			continue
		}
		host.Password = ""
		if host.AuthMethod == "password" {
			password, err := config.GetPassword(host.ID)
			if err != nil {
				return nil, err
			}
			host.Password = password
		}
		return &host, nil
	}
	return nil, fmt.Errorf("host %s not found", hostID)
}

// remoteDockerCmd returns the configured remote docker binary path (no sudo prefix).
func (s *SSHService) remoteDockerCmd() string {
	s.hosts.mu.RLock()
	defer s.hosts.mu.RUnlock()
	if s.hosts.cfg.Transfer.RemoteDockerPath != "" {
		return s.hosts.cfg.Transfer.RemoteDockerPath
	}
	return "docker"
}

// newSSHClient creates an SSH client for the given host.
func (s *SSHService) newSSHClient(host *models.Host) (*sshclient.Client, error) {
	sshCfg := sshclient.BuildConfig(*host, s.SSHTimeout())
	return sshclient.NewClient(sshCfg, s.log)
}

// TestConnection checks Docker access without requesting elevated privileges.
func (s *SSHService) TestConnection(hostID string) (string, error) {
	host, err := s.resolveHost(hostID)
	if err != nil {
		return "", err
	}

	client, err := s.newSSHClient(host)
	if err != nil {
		return "", err
	}
	defer client.Close()

	if err := client.TestConnection(); err != nil {
		return "", err
	}

	if _, err := sshclient.RunDocker(client, s.remoteDockerCmd(), "info >/dev/null", "", false); err != nil {
		return "", fmt.Errorf("SSH OK, Docker unavailable: %w", err)
	}
	return "SSH OK, Docker OK", nil
}

// ListRemoteTags avoids transferring image metadata for a presence check.
func (s *SSHService) ListRemoteTags(hostID string, allowSudo bool) ([]string, error) {
	host, err := s.resolveHost(hostID)
	if err != nil {
		return nil, err
	}
	client, err := s.newSSHClient(host)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	output, err := sshclient.RunDocker(client, s.remoteDockerCmd(), "images --format '{{.Repository}}:{{.Tag}}'", host.Password, allowSudo)
	if err != nil {
		return nil, err
	}
	return strings.Fields(output), nil
}

// ProbeHostKey observes a key for manual comparison without accessing the keyring.
func (s *SSHService) ProbeHostKey(hostID string) (string, error) {
	for _, host := range s.hosts.GetHosts() {
		if host.ID == hostID {
			return sshclient.ProbeHostKey(host.Host, host.Port, s.SSHTimeout())
		}
	}
	return "", fmt.Errorf("host %s not found", hostID)
}
