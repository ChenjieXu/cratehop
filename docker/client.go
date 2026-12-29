package docker

import (
	"fmt"

	"github.com/chenjiexu/cratehop/logger"
	"github.com/docker/docker/client"
)

// Manager wraps the Docker SDK client and provides image operations.
type Manager struct {
	client *client.Client
	logger *logger.Logger
}

// NewManager creates a new Docker Manager using environment configuration.
func NewManager(log *logger.Logger) (*Manager, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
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
