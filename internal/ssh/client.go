package sshclient

import (
	"sync"
	"time"

	"github.com/chenjiexu/cratehop/internal/logger"
	"golang.org/x/crypto/ssh"
)

// Config holds the SSH connection configuration.
type Config struct {
	Host               string
	Port               int
	User               string
	AuthMethod         string // "password" or "key"
	Password           string
	KeyPath            string
	HostKeyFingerprint string
	Timeout            time.Duration
}

// Client wraps an SSH connection with logging support.
type Client struct {
	closeOnce sync.Once
	closeErr  error
	client    *ssh.Client
	logger    *logger.Logger
}
