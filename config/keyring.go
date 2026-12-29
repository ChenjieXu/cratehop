package config

import (
	"fmt"

	"github.com/zalando/go-keyring"
)

const serviceName = "docker-mover"

// SetPassword stores a password in the system keyring for the given host ID.
func SetPassword(hostID, password string) error {
	if err := keyring.Set(serviceName, hostID, password); err != nil {
		return fmt.Errorf("set keyring password for host %s: %w", hostID, err)
	}
	return nil
}

// GetPassword retrieves a password from the system keyring for the given host ID.
// It returns an empty string without error if no password is found.
func GetPassword(hostID string) (string, error) {
	password, err := keyring.Get(serviceName, hostID)
	if err != nil {
		if err == keyring.ErrNotFound {
			return "", nil
		}
		return "", fmt.Errorf("get keyring password for host %s: %w", hostID, err)
	}
	return password, nil
}

// DeletePassword removes a password from the system keyring for the given host ID.
// It does not return an error if no password exists for the host.
func DeletePassword(hostID string) error {
	err := keyring.Delete(serviceName, hostID)
	if err != nil && err != keyring.ErrNotFound {
		return fmt.Errorf("delete keyring password for host %s: %w", hostID, err)
	}
	return nil
}
