package sshclient

import (
	"strings"
	"time"

	"al.essio.dev/pkg/shellescape"

	"github.com/chenjiexu/cratehop/models"
)

// BuildConfig constructs an SSH Config from a Host model.
// The timeout defaults to DefaultSSHTimeout if set to 0.
func BuildConfig(host models.Host, timeout time.Duration) Config {
	return Config{
		Host:               host.Host,
		Port:               host.Port,
		User:               host.User,
		AuthMethod:         host.AuthMethod,
		Password:           host.Password,
		KeyPath:            host.KeyPath,
		HostKeyFingerprint: host.HostKeyFingerprint,
		Timeout:            timeout,
	}
}

// ShellQuote escapes one literal argument for a POSIX remote shell.
func ShellQuote(s string) string { return shellescape.Quote(s) }

type commandRunner interface {
	Execute(string) (string, error)
	ExecuteWithInput(string, string) (string, error)
}

// RunDocker accepts trusted subcommands with individually quoted operands.
// Resolve nonstandard Docker installs on the current host only.
func RunDocker(c commandRunner, binary, args, password string, allowSudo bool) (string, error) {
	if binary == "" {
		binary = "docker"
	}
	cmd := ShellQuote(binary) + " " + args
	out, err := c.Execute(cmd)
	if err != nil && binary == "docker" && strings.Contains(strings.ToLower(out), "not found") {
		path, e := c.Execute("for p in /usr/bin/docker /usr/local/bin/docker /snap/bin/docker; do if test -x \"$p\"; then echo \"$p\"; break; fi; done")
		if e == nil {
			switch p := strings.TrimSpace(path); p {
			case "/usr/bin/docker", "/usr/local/bin/docker", "/snap/bin/docker":
				cmd = p + " " + args
				out, err = c.Execute(cmd)
			}
		}
	}
	if err == nil || !allowSudo || !strings.Contains(strings.ToLower(out), "permission denied") {
		return out, err
	}
	if password != "" {
		return c.ExecuteWithInput("sudo -S -p '' -- "+cmd, password+"\n")
	}
	return c.Execute("sudo -n -- " + cmd)
}
