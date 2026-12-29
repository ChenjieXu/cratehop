package service

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/chenjiexu/cratehop/internal/config"
	"github.com/chenjiexu/cratehop/internal/logger"
	"github.com/chenjiexu/cratehop/internal/models"
	"github.com/google/uuid"
)

// HostService manages host CRUD operations.
type HostService struct {
	mu      sync.RWMutex
	cfg     *config.Config
	log     *logger.Logger
	loadErr error // protected by mu; blocks writes before any keyring operation
}

// NewHostService creates a new HostService.
func NewHostService(cfg *config.Config, log *logger.Logger) *HostService {
	return &HostService{
		cfg: cfg,
		log: log,
	}
}

// GetHosts returns all configured hosts.
func (s *HostService) GetHosts() []models.Host {
	hosts, _ := s.HostSnapshot()
	return hosts
}

// HostSnapshot never presents fallback defaults as a successfully loaded list.
func (s *HostService) HostSnapshot() ([]models.Host, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.loadErr != nil {
		return nil, s.loadErr
	}
	return append([]models.Host{}, s.cfg.Hosts...), nil
}

// Called with mu held before using credentials or changing saved state.
func (s *HostService) checkCurrent() error {
	if s.loadErr != nil {
		return s.loadErr
	}
	return s.cfg.CheckCurrent()
}

// Keep the process lock through persistence, cleanup and any rollback.
// Always acquire the in-memory mutex before opening the profile lock.
func (s *HostService) beginWrite() (func(), error) {
	s.mu.Lock()
	if s.loadErr != nil {
		err := s.loadErr
		s.mu.Unlock()
		return nil, err
	}
	release, err := s.cfg.Lock(true)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	return func() { release(); s.mu.Unlock() }, nil
}

// Publish a new host list only after the replacement config is durable.
func (s *HostService) persist(hosts []models.Host) error {
	next := *s.cfg
	next.Hosts = hosts
	if err := config.Save(&next); err != nil {
		return fmt.Errorf("save hosts: %w", err)
	}
	*s.cfg = next
	return nil
}

func (s *HostService) AddHost(host models.Host) (models.Host, error) {
	host.ID = uuid.NewString()
	err := s.put(host, true)
	host.Password = ""
	return host, err
}

func (s *HostService) UpdateHost(host models.Host) error { return s.put(host, false) }

func (s *HostService) put(host models.Host, add bool) error {
	release, err := s.beginWrite()
	if err != nil {
		return err
	}
	defer release()
	hosts := slices.Clone(s.cfg.Hosts)
	idx := slices.IndexFunc(hosts, func(h models.Host) bool { return h.ID == host.ID })
	if add {
		idx = len(hosts)
		hosts = append(hosts, models.Host{})
	} else if idx < 0 {
		return fmt.Errorf("host %s not found", host.ID)
	}
	old := hosts[idx]
	// A password must never silently follow a changed endpoint.
	changed := !add && (old.Host != host.Host || old.Port != host.Port || old.User != host.User || old.AuthMethod != host.AuthMethod)
	if changed && host.AuthMethod == "password" && host.Password == "" {
		return fmt.Errorf("enter a password for the new target")
	}
	if host.IsDefault {
		for i := range hosts {
			hosts[i].IsDefault = false
		}
	}
	secret := host.Password
	host.Password = ""
	hosts[idx] = host
	var previous string
	writesSecret := host.AuthMethod == "password" && secret != ""
	if writesSecret {
		if !add {
			var err error
			previous, err = config.GetPassword(host.ID)
			if err != nil {
				return err
			}
			// The user may have had to unlock the keyring.
			if err := s.checkCurrent(); err != nil {
				return err
			}
		}
		if err := config.SetPassword(host.ID, secret); err != nil {
			return err
		}
	}
	if err := s.persist(hosts); err != nil {
		if writesSecret {
			var rollback error
			if previous == "" {
				rollback = config.DeletePassword(host.ID)
			} else {
				rollback = config.SetPassword(host.ID, previous)
			}
			if rollback != nil {
				return fmt.Errorf("%w (keychain rollback failed: %v)", err, rollback)
			}
		}
		return err
	}
	if changed && !writesSecret && old.AuthMethod == "password" {
		s.removeSecret(host.ID)
	}
	return nil
}

func (s *HostService) removeSecret(id string) {
	if err := config.DeletePassword(id); err != nil {
		s.log.Warn("Failed to delete credential for %s: %v", id, err)
	}
}

func (s *HostService) DeleteHost(id string) error {
	release, err := s.beginWrite()
	if err != nil {
		return err
	}
	defer release()
	hosts := slices.Clone(s.cfg.Hosts)
	for i, h := range hosts {
		if h.ID == id {
			if err := s.persist(slices.Delete(hosts, i, i+1)); err != nil {
				return err
			}
			s.removeSecret(id)
			return nil
		}
	}
	return fmt.Errorf("host %s not found", id)
}

func (s *HostService) LoadConfig() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := config.Load()
	if err != nil {
		// YAML parse errors may contain values from the file.
		s.loadErr = errors.New("Cannot load config.yaml. Changes are disabled until you fix the file and reload.")
		return s.loadErr
	}
	s.loadErr = nil
	*s.cfg = *cfg
	if level, ok := logLevels[strings.ToUpper(cfg.Logging.Level)]; ok && s.log != nil {
		s.log.SetLevel(level)
	}
	return nil
}

type Settings struct {
	Timeout int    `json:"timeout"`
	Level   string `json:"level"`
}

func (s *HostService) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Settings{Timeout: s.cfg.SSH.TimeoutSeconds, Level: s.cfg.Logging.Level}
}

var logLevels = map[string]logger.LogLevel{"DEBUG": logger.DEBUG, "INFO": logger.INFO, "WARN": logger.WARN, "ERROR": logger.ERROR}

func (s *HostService) UpdateSettings(timeout int, level string) error {
	if timeout < 1 || timeout > 300 {
		return fmt.Errorf("SSH timeout must be 1–300 seconds")
	}
	value, ok := logLevels[level]
	if !ok {
		return fmt.Errorf("unknown log level")
	}
	release, err := s.beginWrite()
	if err != nil {
		return err
	}
	defer release()
	next := *s.cfg
	next.SSH.TimeoutSeconds = timeout
	next.Logging.Level = level
	if err := config.Save(&next); err != nil {
		return err
	}
	*s.cfg = next
	s.log.SetLevel(value)
	return nil
}
