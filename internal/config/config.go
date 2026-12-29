package config

import (
	"crypto/sha256"

	"github.com/chenjiexu/cratehop/internal/models"
)

// Config represents the application configuration.
type Config struct {
	Hosts    []models.Host  `yaml:"hosts"`
	Transfer TransferConfig `yaml:"transfer"`
	Logging  LoggingConfig  `yaml:"logging"`
	SSH      SSHConfig      `yaml:"ssh"`
	Window   WindowConfig   `yaml:"window"`

	// Nil for in-memory defaults, all zeros for a missing configuration file.
	revision *[sha256.Size]byte
}

// TransferConfig holds settings for image transfer operations.
type TransferConfig struct {
	Concurrency      int    `yaml:"concurrency"`
	RemotePath       string `yaml:"remote_path"`
	Compress         bool   `yaml:"compress"`
	CompressFormat   string `yaml:"compress_format"`
	CleanupAfterLoad bool   `yaml:"cleanup_after_load"`
	SkipExisting     bool   `yaml:"skip_existing"`
	RemoteDockerPath string `yaml:"remote_docker_path"`
	RemoteUseSudo    bool   `yaml:"remote_use_sudo"`
}

// LoggingConfig holds logging settings.
type LoggingConfig struct {
	Level      string `yaml:"level"`
	FilePath   string `yaml:"file_path"`
	MaxEntries int    `yaml:"max_entries"`
}

// SSHConfig holds SSH connection settings.
type SSHConfig struct {
	TimeoutSeconds int `yaml:"timeout_seconds"`
}

// WindowConfig holds window dimension settings.
type WindowConfig struct {
	Width  int `yaml:"width"`
	Height int `yaml:"height"`
}

// DefaultConfig returns a Config populated with sensible defaults.
func DefaultConfig() *Config {
	return &Config{
		Hosts: []models.Host{},
		Transfer: TransferConfig{
			Concurrency:      3,
			RemotePath:       "/tmp",
			Compress:         false,
			CompressFormat:   "gzip",
			CleanupAfterLoad: false,
			SkipExisting:     false,
			RemoteDockerPath: "",
			RemoteUseSudo:    false,
		},
		Logging: LoggingConfig{
			Level:      "INFO",
			FilePath:   "",
			MaxEntries: 1000,
		},
		SSH: SSHConfig{
			TimeoutSeconds: 10,
		},
		Window: WindowConfig{
			Width:  1180,
			Height: 780,
		},
	}
}
