package docker

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/chenjiexu/cratehop/internal/parser"
	"github.com/chenjiexu/cratehop/models"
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
			name, tag := parser.ParseImageNameTag(repoTag)
			if name == "<none>" || tag == "<none>" {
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
	images, err := m.client.ImageList(ctx, image.ListOptions{Filters: filters.NewArgs(filters.Arg("reference", imageName))})
	if err != nil {
		return false, fmt.Errorf("failed to check local image %s: %w", imageName, err)
	}
	for _, img := range images {
		for _, ref := range img.RepoTags {
			if strings.Contains(ref, "<none>") {
				continue
			}
			if ref == imageName {
				return true, nil
			}
			name, _ := parser.ParseImageNameTag(ref)
			if name == imageName {
				return true, nil
			}
		}
	}
	return false, nil
}
