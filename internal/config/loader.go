package config

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"
)

// getConfigDir returns the platform-specific configuration directory.
func getConfigDir() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("get home directory: %w", err)
		}
		return filepath.Join(home, "Library", "Application Support", "docker-mover"), nil
	case "windows":
		appData := os.Getenv("APPDATA")
		if appData == "" {
			return "", fmt.Errorf("APPDATA environment variable is not set")
		}
		return filepath.Join(appData, "docker-mover"), nil
	default: // linux and other unix-like systems
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("get home directory: %w", err)
		}
		return filepath.Join(home, ".config", "docker-mover"), nil
	}
}

// getConfigPath returns the full path to the config file.
func getConfigPath() (string, error) {
	dir, err := getConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.yaml"), nil
}

// Load reads the configuration from disk. If the config file does not exist,
// it returns DefaultConfig without error.
func Load() (*Config, error) {
	path, err := getConfigPath()
	if err != nil {
		return nil, fmt.Errorf("get config path: %w", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg := DefaultConfig()
			cfg.revision = new([sha256.Size]byte)
			return cfg, nil
		}
		return nil, fmt.Errorf("read config file: %w", err)
	}

	cfg := DefaultConfig()
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(cfg); err != nil && err != io.EOF {
		return nil, fmt.Errorf("parse config file: %w", err)
	}

	// Save writes one document. Never accept a partial snapshot that
	// would discard later hosts or settings on the next edit.
	if err := decoder.Decode(new(yaml.Node)); err != io.EOF {
		return nil, fmt.Errorf("config.yaml must contain a single YAML document")
	}
	// The keyring and desktop selection both use the host ID. Generating
	// a replacement here would silently detach existing credentials.
	ids := make(map[string]int, len(cfg.Hosts))
	for i, h := range cfg.Hosts {
		if strings.TrimSpace(h.ID) == "" {
			return nil, fmt.Errorf("config.yaml: empty host ID at entry %d", i+1)
		}
		if previous, ok := ids[h.ID]; ok {
			return nil, fmt.Errorf("config.yaml: duplicate host ID at entries %d and %d", previous, i+1)
		}
		ids[h.ID] = i + 1
	}
	digest := sha256.Sum256(data)
	cfg.revision = &digest
	return cfg, nil
}

var errConfigChanged = errors.New("config.yaml changed outside CrateHop. Reload in Settings before continuing.")

// CheckCurrent detects external edits, creation and deletion. It does
// not lock other processes out of the file or the system keyring.
func (cfg *Config) CheckCurrent() error {
	if cfg.revision == nil {
		return nil
	}
	path, err := getConfigPath()
	if err != nil {
		return errConfigChanged
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) && *cfg.revision == ([sha256.Size]byte{}) {
		return nil
	}
	if err != nil || sha256.Sum256(data) != *cfg.revision {
		return errConfigChanged
	}
	return nil
}
