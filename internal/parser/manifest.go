package parser

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/chenjiexu/cratehop/internal/models"
	"github.com/distribution/reference"
)

const (
	MaxManifestBytes = 1 << 20
	MaxEntries       = 10000
)

// ParseManifest is shared by the desktop importer and the headless planner.
// It never contacts a registry and retains physical line numbers for editing.
func ParseManifest(text string) (models.Manifest, error) {
	if len(text) > MaxManifestBytes {
		return models.Manifest{}, errors.New("image list exceeds 1 MiB")
	}
	if !utf8.ValidString(text) {
		return models.Manifest{}, errors.New("image list must be UTF-8")
	}
	result := models.Manifest{Images: []models.ImageInfo{}, Issues: []models.ManifestIssue{}}
	seen := make(map[string]bool)
	var line, entries int
	for raw := range strings.SplitSeq(strings.TrimPrefix(text, "\ufeff"), "\n") {
		line++
		ref := strings.TrimSpace(raw)
		if ref == "" || strings.HasPrefix(ref, "#") {
			continue
		}
		entries++
		if entries > MaxEntries {
			return models.Manifest{}, errors.New("image list exceeds 10000 entries")
		}
		name, tag, ok := RepoTag(ref)
		if !ok {
			code := "invalid_reference"
			if strings.Contains(ref, "@sha256:") {
				code = "digest_unsupported"
			}
			result.Issues = append(result.Issues, models.ManifestIssue{Line: line, Code: code})
			continue
		}
		img := models.ImageInfo{Name: name, Tag: tag}
		key := img.FullName()
		if seen[key] {
			result.Duplicates++
			continue
		}
		seen[key] = true
		result.Images = append(result.Images, img)
	}
	return result, nil
}

// DefaultEmptyTag keeps the historical explicit trailing-colon behavior.
func DefaultEmptyTag(ref string) string {
	if strings.HasSuffix(ref, ":") && !strings.Contains(ref, "@") {
		return ref + "latest"
	}
	return ref
}

// RepoTag excludes digest references, which cannot be represented by ImageInfo.
func RepoTag(ref string) (string, string, bool) {
	named, err := reference.ParseNormalizedNamed(DefaultEmptyTag(ref))
	if err != nil {
		return "", "", false
	}
	if _, digest := named.(reference.Digested); digest {
		return "", "", false
	}
	tagged, ok := reference.TagNameOnly(named).(reference.Tagged)
	if !ok {
		return "", "", false
	}
	return reference.FamiliarName(named), tagged.Tag(), true
}
