package docker

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/docker/docker/client"
)

// Manager wraps the Docker SDK client and provides image operations.
type Manager struct {
	client *client.Client
	logger *logger.Logger
}

// NewManager creates a new Docker Manager using environment configuration.
func NewManager(log *logger.Logger) (*Manager, error) {
	opts := []client.Opt{client.FromEnv, client.WithAPIVersionNegotiation()}
	if runtime.GOOS == "darwin" {
		if host := desktopHost(strings.TrimPrefix(client.DefaultDockerHost, "unix://")); host != "" {
			opts = append(opts, client.WithHost(host))
		}
	}
	cli, err := client.NewClientWithOpts(opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create Docker client: %w", err)
	}
	log.Info("Docker client initialized")
	return &Manager{
		client: cli,
		logger: log,
	}, nil
}

// Close releases the Docker client resources.
func (m *Manager) Close() error {
	if m.client != nil {
		return m.client.Close()
	}
	return nil
}
