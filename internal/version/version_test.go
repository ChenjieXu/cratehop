package version

import (
	"encoding/json"
	"os"
	"testing"
)

func TestDesktopAndCLIVersionsAgree(t *testing.T) {
	data, err := os.ReadFile("../../wails.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Info struct{ ProductVersion string }
	}
	if err = json.Unmarshal(data, &cfg); err != nil || Version == "" || cfg.Info.ProductVersion != Version {
		t.Fatalf("version mismatch between CLI %s and desktop %s: %v", Version, cfg.Info.ProductVersion, err)
	}
}
