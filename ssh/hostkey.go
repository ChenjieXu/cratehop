package sshclient

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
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

// Ask the same known_hosts matcher about the exact endpoint (including
// hashed names and ports). KeyError.Want lists matching keys. This local
// query only changes negotiation order; the real handshake still verifies
// the presented key and rejects revocations and mismatches.
func preferredHostKeys(check ssh.HostKeyCallback, addr string) []string {
	probe, err := ssh.NewPublicKey(make(ed25519.PublicKey, ed25519.PublicKeySize))
	if err != nil {
		return nil
	}
	var keys *knownhosts.KeyError
	if !errors.As(check(addr, &net.TCPAddr{}, probe), &keys) || len(keys.Want) == 0 {
		return nil
	}
	preferred := make(map[string]bool)
	for _, entry := range keys.Want {
		switch kind := entry.Key.Type(); kind {
		case ssh.KeyAlgoRSA:
			preferred[ssh.KeyAlgoRSASHA256] = true
			preferred[ssh.KeyAlgoRSASHA512] = true
		default:
			preferred[kind] = true
		}
	}
	algos := ssh.SupportedAlgorithms().HostKeys
	slices.SortStableFunc(algos, func(a, b string) int {
		if preferred[a] == preferred[b] {
			return 0
		}
		if preferred[a] {
			return -1
		}
		return 1
	})
	return algos
}
