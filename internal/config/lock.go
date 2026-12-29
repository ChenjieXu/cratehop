package config

import (
	"errors"
	"os"
	"path/filepath"
)

var (
	ErrBusy = errors.New("Another CrateHop operation is using the configuration. Try again shortly.")
	errLock = errors.New("Cannot lock config.yaml. Check the configuration directory permissions.")
)

// Lock guards one profile transaction, including any keyring access.
// Never remove the lock file: config.yaml is replaced by rename and two
// processes must always lock the same file. Closing the handle releases it.
func (cfg *Config) Lock(write bool) (func(), error) {
	if !write && cfg.revision == nil {
		return func() {}, nil // in-memory defaults, no disk snapshot
	}
	dir, err := getConfigDir()
	if err != nil {
		return nil, errLock
	}
	if write {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, errLock
		}
	}
	path := filepath.Join(dir, ".config.lock")
	// Readers can share an existing read-only file. If the file is missing,
	// they must be able to create it before reading a saved password.
	flags := os.O_RDONLY
	if write {
		flags = os.O_RDWR
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		flags |= os.O_CREATE
	} else if err != nil || !info.Mode().IsRegular() {
		return nil, errLock
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return nil, errLock
	}
	if err := tryLock(f, write); err != nil {
		f.Close()
		if errors.Is(err, ErrBusy) {
			return nil, ErrBusy
		}
		return nil, errLock
	}
	// A different writer may have finished since this snapshot was loaded.
	if err := cfg.CheckCurrent(); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}
