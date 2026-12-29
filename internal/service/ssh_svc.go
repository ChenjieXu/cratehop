package service

import (
	"context"
	"fmt"
	"time"

	"github.com/chenjiexu/cratehop/internal/config"
	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	sshclient "github.com/chenjiexu/cratehop/internal/ssh"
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
	if err := s.hosts.checkCurrent(); err != nil {
		return nil, err
	}
	for _, host := range s.hosts.cfg.Hosts {
		if host.ID != hostID {
			continue
		}
		host.Password = ""
		if host.AuthMethod == "password" {
			release, err := s.hosts.cfg.Lock(false)
			if err != nil {
				return nil, err
			}
			defer release()
			password, err := config.GetPassword(host.ID)
			if err != nil {
				return nil, err
			}
			// An unlock prompt can outlive a concurrent host edit.
			if err := s.hosts.checkCurrent(); err != nil {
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

// Bound the entire interactive request, including opening session channels.
// Transfers use their own context and are not subject to this deadline.
func (s *SSHService) preview(hostID string, run func(*sshclient.Client, string) error) error {
	host, err := s.resolveHost(hostID)
	if err != nil {
		return err
	}
	timeout := s.SSHTimeout()
	if timeout <= 0 {
		timeout = sshclient.DefaultSSHTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	client, err := sshclient.NewClientContext(ctx, sshclient.BuildConfig(*host, timeout), s.log)
	if err != nil {
		return err
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()
	err = run(client, host.Password)
	if ctx.Err() != nil {
		return fmt.Errorf("SSH preview timed out after %s: %w", timeout, ctx.Err())
	}
	return err
}

// TestConnection checks Docker access without requesting elevated privileges.
func (s *SSHService) TestConnection(hostID string) (string, error) {
	err := s.preview(hostID, func(client *sshclient.Client, _ string) error {
		if err := client.TestConnection(); err != nil {
			return err
		}
		if _, err := sshclient.RunDocker(client, s.remoteDockerCmd(), "info >/dev/null", "", false); err != nil {
			return fmt.Errorf("SSH OK, Docker unavailable: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return "SSH OK, Docker OK", nil
}

// ListRemoteTags avoids transferring image metadata for a presence check.
func (s *SSHService) ListRemoteTags(hostID string, allowSudo bool) ([]string, error) {
	var tags []string
	err := s.preview(hostID, func(client *sshclient.Client, password string) error {
		var err error
		tags, err = sshclient.ImageTags(client, s.remoteDockerCmd(), password, allowSudo)
		return err
	})
	if err != nil {
		return nil, err
	}
	return tags, nil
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

// ProbeEndpoint inspects an unsaved host without loading credentials or
// persisting the observed key. The caller must verify it independently.
func (s *SSHService) ProbeEndpoint(host string, port int) (string, error) {
	if err := validateEndpoint(host, port); err != nil {
		return "", err
	}
	return sshclient.ProbeHostKey(host, port, s.SSHTimeout())
}
