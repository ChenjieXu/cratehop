package docker

import "context"

// PingContext checks Docker Engine availability without inspecting any images.
func (m *Manager) PingContext(ctx context.Context) error {
	_, err := m.client.Ping(ctx)
	return err
}
