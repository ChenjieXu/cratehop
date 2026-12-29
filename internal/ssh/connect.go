package sshclient

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chenjiexu/cratehop/internal/logger"
	"golang.org/x/crypto/ssh"
)

// DefaultSSHTimeout is the default connection timeout.
const DefaultSSHTimeout = 10 * time.Second

// NewClient creates a new SSH client and establishes a connection.
func NewClient(cfg Config, log *logger.Logger) (*Client, error) {
	return NewClientContext(context.Background(), cfg, log)
}

// NewClientContext bounds TCP setup and SSH negotiation together. After
// success the caller owns the connection independently of ctx.
func NewClientContext(ctx context.Context, cfg Config, log *logger.Logger) (*Client, error) {
	var authMethod ssh.AuthMethod

	switch cfg.AuthMethod {
	case "password":
		authMethod = ssh.Password(cfg.Password)
	case "key":
		if strings.HasPrefix(cfg.KeyPath, "~/") || strings.HasPrefix(cfg.KeyPath, `~\`) {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, fmt.Errorf("locate SSH private key: %w", err)
			}
			cfg.KeyPath = filepath.Join(home, cfg.KeyPath[2:])
		}
		keyData, err := os.ReadFile(cfg.KeyPath)
		if err != nil {
			return nil, fmt.Errorf("failed to read key file %s: %w", cfg.KeyPath, err)
		}
		signer, err := ssh.ParsePrivateKey(keyData)
		if err != nil {
			return nil, fmt.Errorf("failed to parse private key: %w", err)
		}
		authMethod = ssh.PublicKeys(signer)
	default:
		return nil, fmt.Errorf("unsupported auth method: %s", cfg.AuthMethod)
	}

	check, err := hostKeyCallback(cfg.HostKeyFingerprint)
	if err != nil {
		return nil, err
	}
	sshConfig := &ssh.ClientConfig{
		User:            cfg.User,
		Auth:            []ssh.AuthMethod{authMethod},
		HostKeyCallback: check,
		Timeout:         cfg.Timeout,
	}

	addr := address(cfg.Host, cfg.Port)
	if cfg.HostKeyFingerprint == "" {
		sshConfig.HostKeyAlgorithms = preferredHostKeys(check, addr)
	}
	log.Info("Connecting to SSH server at %s", addr)
	client, err := dialSSH(ctx, addr, sshConfig)
	if err != nil {
		return nil, err
	}
	log.Info("SSH connection established to %s", addr)
	return &Client{client: client, logger: log}, nil
}

func address(host string, port int) string {
	return net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port))
}

func dialSSH(ctx context.Context, addr string, sshConfig *ssh.ClientConfig) (*ssh.Client, error) {
	if sshConfig.Timeout <= 0 {
		sshConfig.Timeout = DefaultSSHTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, sshConfig.Timeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %s: %w", addr, err)
	}
	// ssh.NewClientConn has no context parameter. Close the socket to
	// interrupt a stalled banner exchange, key negotiation or authentication.
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	transport, chans, requests, err := ssh.NewClientConn(conn, addr, sshConfig)
	if !stop() || ctx.Err() != nil {
		conn.Close()
		return nil, fmt.Errorf("SSH handshake with %s: %w", addr, ctx.Err())
	}
	if err != nil {
		return nil, fmt.Errorf("SSH handshake with %s: %w", addr, err)
	}
	return ssh.NewClient(transport, chans, requests), nil
}

// TestConnection verifies the SSH connection by running a simple command.
func (c *Client) TestConnection() error {
	output, err := c.Execute("echo ok")
	if err != nil {
		return fmt.Errorf("connection test failed: %w", err)
	}
	if strings.TrimSpace(output) != "ok" {
		return fmt.Errorf("connection test returned unexpected output")
	}
	return nil
}

// Close interrupts all active sessions and is safe to call concurrently.
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		c.closeErr = c.client.Close()
	})
	return c.closeErr
}
