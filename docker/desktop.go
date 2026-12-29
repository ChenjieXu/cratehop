package docker

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/docker/docker/client"
)

// desktopHost is a narrow fallback for Docker Desktop without the /var/run
// symlink. Never use an arbitrary endpoint read from a CLI context.
func desktopHost(defaultSocket string) string {
	if os.Getenv(client.EnvOverrideHost) != "" {
		return ""
	}
	if _, err := os.Stat(defaultSocket); !os.IsNotExist(err) {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
	config := os.Getenv("DOCKER_CONFIG")
	if config == "" {
		config = filepath.Join(home, ".docker")
	}
	active := os.Getenv("DOCKER_CONTEXT")
	if active == "" {
		var cli struct{ CurrentContext string }
		data, err := os.ReadFile(filepath.Join(config, "config.json"))
		if err != nil || json.Unmarshal(data, &cli) != nil {
			return ""
		}
		active = cli.CurrentContext
	}
	if active != "desktop-linux" {
		return ""
	}

	// Docker CLI stores context metadata under the SHA-256 of the name.
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(active)))
	var meta struct {
		Name      string
		Endpoints struct{ Docker struct{ Host string } }
	}
	data, err := os.ReadFile(filepath.Join(config, "contexts", "meta", id, "meta.json"))
	if err != nil || json.Unmarshal(data, &meta) != nil || meta.Name != active {
		return ""
	}
	path := filepath.Join(home, ".docker", "run", "docker.sock")
	host := "unix://" + path
	if meta.Endpoints.Docker.Host != host {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		return ""
	}
	return host
}
