package models

// Host represents a remote Docker host connection configuration.
type Host struct {
	ID                 string `json:"id" yaml:"id"`
	Name               string `json:"name" yaml:"name"`
	Host               string `json:"host" yaml:"host"`
	Port               int    `json:"port" yaml:"port"`
	User               string `json:"user" yaml:"user"`
	AuthMethod         string `json:"authMethod" yaml:"authMethod"` // "password" or "key"
	Password           string `json:"password,omitempty" yaml:"-"`  // stored in keychain, never persisted to YAML
	KeyPath            string `json:"keyPath,omitempty" yaml:"keyPath,omitempty"`
	HostKeyFingerprint string `json:"hostKeyFingerprint" yaml:"hostKeyFingerprint,omitempty"`
	IsDefault          bool   `json:"isDefault" yaml:"isDefault"`
}
