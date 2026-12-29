package docker

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/chenjiexu/cratehop/models"
	"github.com/distribution/reference"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
)

// GetLocalImages returns all locally available Docker images, skipping untagged ones.
func (m *Manager) GetLocalImages() ([]models.ImageInfo, error) {
	images, err := m.client.ImageList(context.Background(), image.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list Docker images: %w", err)
	}

	var result []models.ImageInfo
	for _, img := range images {
		for _, repoTag := range img.RepoTags {
			name, tag, ok := repoTagParts(repoTag)
			if !ok {
				continue
			}
			result = append(result, models.ImageInfo{
				ID:      img.ID,
				Name:    name,
				Tag:     tag,
				Size:    img.Size,
				Created: strconv.FormatInt(img.Created, 10),
			})
		}
	}

	m.logger.Debug("Listed %d local images", len(result))
	return result, nil
}

// ImageExists checks whether an image with the given name exists locally.
func (m *Manager) ImageExists(imageName string) (bool, error) {
	return m.ImageExistsContext(context.Background(), imageName)
}

// ImageExistsContext requests only matching images. Check each returned tag
// because Docker may include all tags of the same image ID.
func (m *Manager) ImageExistsContext(ctx context.Context, imageName string) (bool, error) {
	// Keep the existing name-only query (any tag). An explicitly empty
	// tag, e.g. registry:5000/app:, means latest.
	name, tag, ok := repoTagParts(imageName)
	if !ok {
		return false, fmt.Errorf("invalid image tag %q", imageName)
	}
	anyTag := strings.LastIndex(imageName, ":") <= strings.LastIndex(imageName, "/")
	filter := name
	if !anyTag {
		filter += ":" + tag
	}
	images, err := m.client.ImageList(ctx, image.ListOptions{Filters: filters.NewArgs(filters.Arg("reference", filter))})
	if err != nil {
		return false, fmt.Errorf("failed to check local image %s: %w", imageName, err)
	}
	for _, img := range images {
		for _, ref := range img.RepoTags {
			repo, version, valid := repoTagParts(ref)
			if valid && repo == name && (anyTag || tag == version) {
				return true, nil
			}
		}
	}
	return false, nil
}

func defaultEmptyTag(ref string) string {
	if strings.HasSuffix(ref, ":") && !strings.Contains(ref, "@") {
		return ref + "latest"
	}
	return ref
}

// RepoTags excludes digest references, which cannot be represented by ImageInfo.
func repoTagParts(ref string) (string, string, bool) {
	named, err := reference.ParseNormalizedNamed(defaultEmptyTag(ref))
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
