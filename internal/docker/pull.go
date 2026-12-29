package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/chenjiexu/cratehop/internal/parser"
	"github.com/docker/docker/api/types/image"
)

type layerProgress struct {
	Current int64 `json:"current"`
	Total   int64 `json:"total"`
}

type pullProgress struct {
	Error       string `json:"error"`
	ErrorDetail struct {
		Message string `json:"message"`
	} `json:"errorDetail"`
	ProgressDetail layerProgress `json:"progressDetail"`
	ID             string        `json:"id"`
}

// PullImage pulls a Docker image and reports download progress via the onProgress callback.
func (m *Manager) PullImage(imageName string, onProgress func(current, total int64)) error {
	return m.PullImageContext(context.Background(), imageName, onProgress)
}

// PullImageContext streams progress and checks for daemon errors after HTTP success.
func (m *Manager) PullImageContext(ctx context.Context, imageName string, onProgress func(current, total int64)) error {
	m.logger.Info("Pulling image: %s", imageName)

	reader, err := m.client.ImagePull(ctx, parser.DefaultEmptyTag(imageName), image.PullOptions{})
	if err != nil {
		return fmt.Errorf("failed to initiate image pull for %s: %w", imageName, err)
	}
	defer reader.Close()

	// Track per-layer progress to compute totals.
	layers := make(map[string]layerProgress)
	var currentSum, totalSum int64

	decoder := json.NewDecoder(reader)
	for {
		var progress pullProgress
		if err := decoder.Decode(&progress); err != nil {
			if err == io.EOF {
				break
			}
			return fmt.Errorf("failed to decode pull progress: %w", err)
		}

		if progress.Error == "" {
			progress.Error = progress.ErrorDetail.Message
		}
		if progress.Error != "" {
			return fmt.Errorf("failed to pull %s: %s", imageName, progress.Error)
		}
		detail := progress.ProgressDetail
		if onProgress != nil && detail.Total > 0 && progress.ID != "" {
			previous := layers[progress.ID]
			currentSum += detail.Current - previous.Current
			totalSum += detail.Total - previous.Total
			layers[progress.ID] = detail
			onProgress(currentSum, totalSum)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	m.logger.Info("Successfully pulled image: %s", imageName)
	return nil
}
