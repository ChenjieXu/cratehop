package parser

import (
	"fmt"
	"strings"

	"github.com/chenjiexu/cratehop/internal/models"
)

// ParseImageNameTag splits "name:tag" into its components.
// Handles images with port numbers in registry, e.g. "localhost:5000/myimage:latest".
func ParseImageNameTag(nameTag string) (string, string) {
	lastColon := strings.LastIndex(nameTag, ":")
	if lastColon <= strings.LastIndex(nameTag, "/") {
		return nameTag, "latest"
	}
	return nameTag[:lastColon], nameTag[lastColon+1:]
}

// ParseSize converts a human-readable size string to bytes (approximate).
func ParseSize(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}

	multiplier := int64(1)
	s = strings.ToUpper(s)
	if strings.HasSuffix(s, "GB") {
		multiplier = 1024 * 1024 * 1024
		s = strings.TrimSuffix(s, "GB")
	} else if strings.HasSuffix(s, "MB") {
		multiplier = 1024 * 1024
		s = strings.TrimSuffix(s, "MB")
	} else if strings.HasSuffix(s, "KB") {
		multiplier = 1024
		s = strings.TrimSuffix(s, "KB")
	} else if strings.HasSuffix(s, "B") {
		s = strings.TrimSuffix(s, "B")
	}

	var val float64
	fmt.Sscanf(s, "%f", &val)
	return int64(val * float64(multiplier))
}

// ParseDockerImagesOutput parses the output of `docker images --format` into ImageInfo slices.
func ParseDockerImagesOutput(output string) []models.ImageInfo {
	var images []models.ImageInfo
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.Contains(line, "<none>") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 1 {
			continue
		}

		nameTag := parts[0]
		name, tag := ParseImageNameTag(nameTag)

		var id, size, created string
		if len(parts) >= 2 {
			id = parts[1]
		}
		if len(parts) >= 3 {
			size = parts[2]
		}
		if len(parts) >= 4 {
			created = strings.Join(parts[3:], " ")
		}

		images = append(images, models.ImageInfo{
			ID:      id,
			Name:    name,
			Tag:     tag,
			Created: created,
			Size:    ParseSize(size),
		})
	}
	return images
}
