package sshclient

import (
	"fmt"
	"strings"

	"github.com/chenjiexu/cratehop/internal/parser"
)

// ImageTags is shared by the queue preview and the fresh check before sending.
// Reject the whole snapshot on bad output. A partial list could overwrite tags.
func ImageTags(c commandRunner, binary, password string, allowSudo bool) ([]string, error) {
	output, err := RunDocker(c, binary, "images --format '{{.Repository}}:{{.Tag}}'", password, allowSudo)
	if err != nil {
		return nil, fmt.Errorf("remote inventory unavailable: %w", err)
	}
	var tags []string
	for raw := range strings.SplitSeq(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasSuffix(line, ":<none>") {
			continue
		}
		// Unlike manual input the Docker format always includes a tag.
		name, tag, ok := parser.RepoTag(line)
		if !ok || !strings.HasSuffix(line, ":"+tag) {
			return nil, fmt.Errorf("remote inventory unavailable: invalid Docker image list")
		}
		tags = append(tags, name+":"+tag)
	}
	return tags, nil
}
