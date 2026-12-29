package sshclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// An explicit pin is authoritative. Never retry a failed check with a
// different trust source, and never enroll a key while connecting.
func hostKeyCallback(pin string) (ssh.HostKeyCallback, error) {
	var check ssh.HostKeyCallback
	if pin == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("locate SSH known_hosts: %w", err)
		}
		check, err = knownhosts.New(filepath.Join(home, ".ssh", "known_hosts"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read SSH known_hosts: %w", err)
		}
	}
	return func(addr string, remote net.Addr, key ssh.PublicKey) error {
		fp := ssh.FingerprintSHA256(key)
		var err error
		switch {
		case pin != "":
			if pin == fp {
				return nil
			}
			err = errors.New("pinned fingerprint mismatch")
		case check != nil:
			err = check(addr, remote, key)
			if err == nil {
				return nil
			}
		default:
			err = errors.New("unknown host")
		}
		return fmt.Errorf("SSH host key verification failed for %s (%s): %w. Verify this fingerprint independently with the server administrator before trusting it", addr, fp, err)
	}, nil
}

// observedKey terminates key exchange before any authentication attempt.
type observedKey string

func (k observedKey) Error() string { return "observed SSH host key " + string(k) }

// ProbeHostKey returns an unverified fingerprint. No account name, password
// or private key is needed, and the result is never persisted here.
func ProbeHostKey(host string, port int, timeout time.Duration) (string, error) {
	client, err := dialSSH(context.Background(), address(host, port), &ssh.ClientConfig{
		Timeout:         timeout,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error { return observedKey(ssh.FingerprintSHA256(key)) },
	})
	if err == nil {
		client.Close()
		return "", errors.New("SSH probe unexpectedly authenticated")
	}
	var observed observedKey
	if errors.As(err, &observed) {
		return string(observed), nil
	}
	return "", err
}
