package service

import (
	"encoding/base64"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"unicode"

	"github.com/chenjiexu/cratehop/internal/models"
)

var (
	hostLabel = regexp.MustCompile(`^[A-Za-z0-9_](?:[A-Za-z0-9_-]{0,61}[A-Za-z0-9_])?$`)
	zoneName  = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

func validateEndpoint(host string, port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("SSH port must be 1–65535")
	}
	invalid := fmt.Errorf("enter a hostname or IP address without a URL, username or port")
	bracketed := strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]")
	if bracketed {
		host = host[1 : len(host)-1]
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if (bracketed && !addr.Is6()) || (addr.Zone() != "" && !zoneName.MatchString(addr.Zone())) {
			return invalid
		}
		return nil
	}
	host = strings.TrimSuffix(host, ".")
	malformedIPv4 := strings.Count(host, ".") == 3 && strings.Trim(host, "0123456789.") == ""
	if bracketed || len(host) > 253 || malformedIPv4 {
		return invalid
	}
	for _, label := range strings.Split(host, ".") {
		if !hostLabel.MatchString(label) {
			return invalid
		}
	}
	return nil
}

// ValidateHostForm validates only edits made through the desktop bridge.
// Existing configuration files can still be loaded without migration.
func ValidateHostForm(host models.Host, adding bool) error {
	if err := validateEndpoint(host.Host, host.Port); err != nil {
		return err
	}
	if strings.TrimSpace(host.Name) == "" || strings.IndexFunc(host.Name, unicode.IsControl) >= 0 {
		return fmt.Errorf("enter a host display name")
	}
	if strings.TrimSpace(host.User) == "" || strings.IndexFunc(host.User, unicode.IsControl) >= 0 {
		return fmt.Errorf("enter an SSH username")
	}
	switch host.AuthMethod {
	case "password":
		if adding && host.Password == "" {
			return fmt.Errorf("enter an SSH password")
		}
	case "key":
		if strings.TrimSpace(host.KeyPath) == "" || strings.IndexFunc(host.KeyPath, unicode.IsControl) >= 0 {
			return fmt.Errorf("enter an SSH private key path")
		}
	default:
		return fmt.Errorf("choose password or private key authentication")
	}
	if pin := host.HostKeyFingerprint; pin != "" {
		encoded, ok := strings.CutPrefix(pin, "SHA256:")
		if !ok || len(encoded) != 43 || strings.ContainsAny(encoded, "\r\n") {
			return fmt.Errorf("invalid SHA256 host fingerprint")
		}
		if _, err := base64.RawStdEncoding.Strict().DecodeString(encoded); err != nil {
			return fmt.Errorf("invalid SHA256 host fingerprint")
		}
	}
	return nil
}
