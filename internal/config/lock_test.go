package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProfileLockStorage(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA"} {
		t.Setenv(key, home)
	}
	dir, err := getConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := DefaultConfig().Lock(false)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("reading defaults should not create a profile")
	}

	// A pre-lock release may have written config.yaml without a lock file.
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	unlock, err = cfg.Lock(false)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	lock := filepath.Join(dir, ".config.lock")
	if err := os.Chmod(lock, 0400); err != nil {
		t.Fatal(err)
	}
	unlock, err = cfg.Lock(false)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if err := os.Chmod(lock, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, 0700); err != nil {
		t.Fatal(err)
	}
	for _, write := range []bool{true, false} {
		if _, err := cfg.Lock(write); err != errLock {
			t.Errorf("expected lock error for invalid file: %v", err)
		}
	}
}
